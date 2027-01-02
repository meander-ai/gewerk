package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/pricing"
	"github.com/meander-ai/gewerk/internal/projectlock"
	"github.com/meander-ai/gewerk/internal/prompt"
	"github.com/meander-ai/gewerk/internal/runner"
	"github.com/meander-ai/gewerk/internal/usage"
	"github.com/meander-ai/gewerk/internal/worktree"
)

// RunResult beschreibt einen ausgeführten Lauf.
type RunResult struct {
	Run      string       `json:"run"`
	Task     string       `json:"task"`
	Role     string       `json:"role"`
	State    string       `json:"state"`
	Runner   string       `json:"runner"`
	Usage    usage.Totals `json:"usage"`
	Note     string       `json:"note,omitempty"`
	Duration string       `json:"duration"`
	Output   string       `json:"output,omitempty"`

	// Worktree und Branch, falls die Rolle isoliert läuft. Das Zurückführen
	// ist laut §4.9 ausdrücklich nicht Agentensache.
	Worktree string `json:"worktree,omitempty"`
	Branch   string `json:"branch,omitempty"`

	// StderrFile ist der Pfad (relativ zur Projektwurzel) der Datei im
	// Run-Verzeichnis, in der die stderr-Ausgabe des Runners liegt — sofern
	// er etwas geschrieben hat. Ablehnungsgründe des Adapters sollen nicht
	// unsichtbar bleiben.
	StderrFile string `json:"stderr_file,omitempty"`
	// RunnerAdvance sagt, ob der Lauf mit GEWERK_RUNNER_ADVANCE gestartet
	// wurde: dann prüft der Runner nach dem Lauf selbst und übergibt, statt
	// es dem Agenten zu überlassen. Die Abschlussmeldung richtet sich danach.
	RunnerAdvance bool `json:"runner_advance,omitempty"`
}

// ExecuteRun startet einen Agenten und schreibt, was dabei anfällt, ins Log.
//
// Der Lauf bewegt die Aufgabe nicht. §4.8 ist dabei ausdrücklich: es gibt
// keinen Orchestrator. Der Agent löst den Übergang selbst über die CLI aus,
// und erst dort prüfen die Gates — darunter das Artefakt-Gate, das seine
// Ergebnisdatei verlangt.
func (p *Project) ExecuteRun(spec runner.Spec, req runner.Request, actor Actor) (result *RunResult, retErr error) {
	if err := req.Validate(); err != nil {
		return nil, &Error{Code: CodeConfigInvalid, Message: "ungültige Runner-Anfrage: " + err.Error()}
	}
	// Ein Richterlauf bringt seine Kennung mit: das Gate muss die
	// Urteilsdatei kennen, bevor der Lauf beginnt (ADR 0024).
	if req.Run == "" {
		req.Run = mintRunID(req.Task, req.Role, p.now())
	}
	req.Root = p.Root
	dir, err := RunDir(p.Root, req.Run)
	if err != nil {
		return nil, err
	}
	used, err := p.runIDUsed(req.Run)
	if err != nil {
		return nil, fmt.Errorf("laufkennung prüfen: %w", err)
	}
	if used {
		return nil, &Error{Code: CodeConfigInvalid,
			Message: "lauf " + req.Run + " ist bereits im Event-Log vergeben",
			Hint:    "eine neue Lauf-Kennung verwenden; das Event-Log bleibt die Wahrheit"}
	}
	// Die Kennung wird vor der Isolation atomar reserviert. So kann ein
	// doppelter Lauf weder einen Worktree anlegen noch mit einem anderen
	// Format oder einer parallelen Ausführung zusammenfallen.
	if err := ensureRunsDir(p.Root); err != nil {
		return nil, fmt.Errorf("laufverzeichnis anlegen: %w", err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		if os.IsExist(err) {
			return nil, &Error{Code: CodeConfigInvalid,
				Message: "lauf " + req.Run + " ist bereits vergeben",
				Hint:    "eine neue Lauf-Kennung verwenden; Läufe und ihre Artefakte bleiben getrennt"}
		}
		return nil, fmt.Errorf("laufverzeichnis anlegen: %w", err)
	}
	keepDir := false
	defer func() {
		if keepDir {
			return
		}
		// Bis run_started ist das Verzeichnis nur eine frische Reservierung.
		// Bei jedem vorherigen Fehler darf sie keinen späteren Lauf blockieren.
		if err := os.RemoveAll(dir); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("laufverzeichnis aufräumen: %w", err))
			result = nil
		}
	}()
	// Ein Richterlauf entsteht im `task advance` des Agenten, nicht in der
	// Schleife. Er erbt den Sprint aus der Umgebung, die die Schleife dem
	// Agenten gesetzt hat, und gibt ihn an seinen eigenen Runner weiter
	// (ADR 0028, R-F). Nur Richter erben sie: Ein manueller Lauf in einer
	// Shell mit gesetzter Variable darf nicht versehentlich zum Sprint zählen.
	if req.Sprint == "" && req.Kind == runner.KindJudge {
		req.Sprint = os.Getenv(brand.EnvSprint)
	}
	// Ebenso den Arbeitsbereich: ein Richter beurteilt den Stand, in dem
	// gearbeitet wurde — unter Isolation der Worktree, nicht die Wurzel.
	// Der Default kommt aus codeWorkspace: bei Repo-Projekten die Wurzel
	// wie bisher, bei zentralen Projekten der verknüpfte Code (ADR 0036).
	if req.Workspace == "" {
		req.Workspace = p.codeWorkspace()
	}

	// Isolation (§4.9). Der Code wandert in einen Worktree, der Zustand
	// nicht: Log, Config und Artefakte bleiben unter p.Root. Der Worktree
	// selbst braucht ein Git-Repo und entsteht deshalb am Code-Ort —
	// req.Workspace, nicht zwingend p.Root. Bei Repo-Projekten ist beides
	// dasselbe; bei zentralen Projekten liegt das Repo im verknüpften
	// Workspace (ADR 0036). Ohne Workspace scheitert requireGit ehrlich,
	// statt einen Worktree im Zustandsverzeichnis zu versuchen.
	var wt *worktree.Result
	if iso := p.Config.Roles[req.Role].Isolation; iso != nil && iso.Type == config.IsolationWorktree {
		r := iso.Resolved()
		var err error
		wt, err = worktree.Ensure(worktree.Spec{
			Root:   req.Workspace,
			Path:   worktree.Expand(r.Path, req.Task),
			Branch: worktree.Expand(r.Branch, req.Task),
			Base:   r.Base,
		})
		if err != nil {
			return nil, &Error{Code: CodeRunFailed, Message: err.Error(),
				Hint: "die Isolation ist gescheitert, der Lauf hat nicht stattgefunden"}
		}
		req.Workspace = wt.Path
	}

	// Der Lauf hinterlässt sein reserviertes Verzeichnis: darin der Kontext,
	// wie er gerendert wurde, und der Pfad für den Verlauf. Siehe ADR 0025.
	req.RunDir = dir
	req.Transcript = filepath.Join(dir, TranscriptFileName)
	// Manche Runner erwarten einen Pfad statt eines Stroms. Je nach Format
	// wird genau eine Serialisierung festgehalten (ADR 0033).
	var contextSum string
	contextName := ContextFileName
	var contextBytes []byte
	if req.ContextFormat == prompt.FormatMessages {
		contextName = MessagesFileName
		contextBytes = []byte(prompt.JSON(req.Messages))
	} else if req.Context != "" {
		contextBytes = []byte(req.Context)
	}
	if len(contextBytes) > 0 {
		req.ContextFile = filepath.Join(dir, contextName)
		if err := os.WriteFile(req.ContextFile, contextBytes, 0o600); err != nil {
			return nil, fmt.Errorf("kontextdatei schreiben: %w", err)
		}
		sum := sha256.Sum256(contextBytes)
		contextSum = hex.EncodeToString(sum[:])
	}

	table, err := pricing.Load(p.Root)
	if err != nil {
		return nil, err
	}
	priceVersion := pricing.VersionOf(table)

	runRel := []event.Rel{
		{Object: event.RunObj(req.Run), Qualifier: "subject"},
		{Object: event.TaskObj(req.Task), Qualifier: "works_on"},
		{Object: event.RoleObj(req.Role), Qualifier: "acting_as"},
	}
	startAttrs := map[string]any{
		"role": req.Role, "state": req.State, "runner": spec.Name, "actor": actor.Name,
	}
	startAttrs["run_dir"] = relTo(p.Root, dir)
	if req.Model != "" {
		// Das Vorgesehene, nicht das Benutzte — das steht in den
		// Nutzungsereignissen. Die Herkunft rechnet `run.show` nach.
		startAttrs["model_planned"] = req.Model
	}
	if req.ContextFormat != "" {
		startAttrs["context_format"] = req.ContextFormat
	}
	if contextSum != "" {
		// Der Hash belegt, dass die ausgewählte Kontextdatei die des Laufs ist.
		startAttrs["context_sha256"] = contextSum
	}
	if wt != nil {
		startAttrs["worktree"] = relTo(p.Root, wt.Path)
		startAttrs["branch"] = wt.Branch
	}
	if req.Kind != "" {
		startAttrs["kind"] = req.Kind
	}
	if req.Gate != "" {
		// Das Budget eines judge-Gates rechnet über genau diese Läufe.
		startAttrs["gate"] = req.Gate
	}
	if req.Sprint != "" {
		// Daran hängt die Kostenzuordnung des Sprints.
		startAttrs["sprint"] = req.Sprint
	}
	// Schleifenläufe (Sprint gesetzt, kein Richterlauf): Auswahl und Start
	// müssen atomar sein. Unter der Zustands-Sperre wird nachgeprüft, ob die
	// Aufgabe noch in req.State steht und req.Role dort noch die arbeitetende
	// Rolle ist (WorkingRole schließt RoleActsIn und den Fanout-Stand
	// !delivered ein); erst dann wird run_started geschrieben. Ein zwischen
	// Auswahl und Start veralteter Job wird so verworfen, statt mit falscher
	// Rolle zu laufen. Manuelle und Richterläufe bleiben ausgenommen.
	if req.Sprint != "" && req.Kind == "" {
		err := func() error {
			unlock, lockErr := projectlock.LockState(p.Root)
			if lockErr != nil {
				return lockErr
			}
			defer unlock()
			board, boardErr := p.Board()
			if boardErr != nil {
				return boardErr
			}
			t, ok := board.Task(req.Task)
			if !ok || t.State != req.State {
				return &Error{Code: CodeStateChanged,
					Message: fmt.Sprintf("task %s steht nicht mehr in %q", req.Task, req.State),
					Hint:    "die Sprint-Schleife wählt den Lauf neu aus"}
			}
			role, ok := WorkingRole(p, req.Task, t.State)
			if !ok || role != req.Role {
				return &Error{Code: CodeStateChanged,
					Message: fmt.Sprintf("rolle %q ist nicht mehr die arbeitetende Rolle in %q", req.Role, t.State),
					Hint:    "die Sprint-Schleife wählt die Rolle neu aus"}
			}
			_, appendErr := p.Events.Append(event.TypeRunStarted, startAttrs, runRel)
			return appendErr
		}()
		if err != nil {
			return nil, err
		}
	} else if _, err := p.Events.Append(event.TypeRunStarted, startAttrs, runRel); err != nil {
		return nil, err
	}
	// Ab diesem Punkt ist der Lauf im Log belegt; sein Verzeichnis bleibt
	// auch bei einem später fehlgeschlagenen Runner erhalten.
	keepDir = true

	res, runErr := runner.Run(spec, req)

	// Der stderr des Runners gehört ins Run-Verzeichnis: Adapter-Meldungen
	// (etwa die Ablehnungsgründe des advance-check) darf der Operator
	// nachlesen können, statt dass sie in einem Puffer verschwinden.
	var stderrRel string
	if res != nil && res.Stderr != "" {
		stderrPath := filepath.Join(dir, RunnerStderrFileName)
		if err := os.WriteFile(stderrPath, []byte(res.Stderr), 0o600); err != nil {
			fmt.Fprintf(os.Stderr, "warnung: runner-stderr nicht geschrieben: %v\n", err)
		} else {
			stderrRel = relTo(p.Root, stderrPath)
		}
	}
	// Unlesbare message_end-Ereignisse zählt der Bericht nicht mit. Der Lauf
	// selbst bleibt davon unberührt (ein Accounting-Loch ist kein
	// Modellaufruf-Fehler), aber es muss laut werden.
	if res != nil && len(res.Report.Unparsed) > 0 {
		fmt.Fprintf(os.Stderr, "warnung: lauf %s: message_end-Ereignisse unlesbar (%d), in den Usage-Summen nicht enthalten\n",
			req.Run, len(res.Report.Unparsed))
	}

	// Der Runner-Prozess kann fehlerfrei enden und trotzdem melden, dass die
	// Modellaufrufe gescheitert sind. Beides ist ein Fehlschlag, aber aus
	// verschiedenen Gründen, und der Hinweis muss sie auseinanderhalten:
	// beim einen ist der Adapter zu prüfen, beim anderen der Anbieter.
	hint := "der Runner selbst ist gescheitert; die Aufgabe steht unverändert in " + req.State
	if runErr == nil && res != nil && len(res.Report.Errors) > 0 {
		runErr = fmt.Errorf("die Modellaufrufe sind gescheitert:\n  %s",
			strings.Join(res.Report.Errors, "\n  "))
		hint = "der Runner lief, aber das Modell hat nicht geantwortet — die Meldung stammt vom Anbieter; " +
			"die Aufgabe steht unverändert in " + req.State
	}

	out := &RunResult{Run: req.Run, Task: req.Task, Role: req.Role, State: req.State, Runner: spec.Name,
		StderrFile: stderrRel, RunnerAdvance: runnerAdvanceRequested()}
	if wt != nil {
		out.Worktree = relTo(p.Root, wt.Path)
		out.Branch = wt.Branch
	}
	if res != nil {
		p.recordUsage(req, res.Report, priceVersion)
		out.Usage = usage.Sum(res.Report.Usage)
		out.Note = res.Report.Note
		out.Output = res.Output
		out.Duration = res.Duration.Round(time.Millisecond).String()
	}

	finish := map[string]any{"role": req.Role, "runner": spec.Name, "actor": actor.Name}
	if stderrRel != "" {
		finish["stderr_file"] = stderrRel
	}
	if res != nil && len(res.Report.Unparsed) > 0 {
		finish["unparsed"] = len(res.Report.Unparsed)
	}
	if runErr != nil {
		finish["ok"] = false
		finish["error"] = runErr.Error()
	} else {
		finish["ok"] = true
		finish["calls"] = out.Usage.Calls
	}
	if _, err := p.Events.Append(event.TypeRunFinished, finish, runRel); err != nil {
		return nil, err
	}
	if runErr != nil {
		return nil, &Error{Code: CodeRunFailed, Message: runErr.Error(), Hint: hint}
	}
	// Die Spalte *nach* dem Lauf. Der Agent hat in der Zwischenzeit womöglich
	// übergeben; die Spalte vom Start zu melden hieße, dem Menschen zu sagen,
	// es sei nichts passiert, während das Log einen Übergang zeigt.
	if b, err := p.Board(); err == nil {
		if tk, ok := b.Task(req.Task); ok {
			out.State = tk.State
		}
	}
	return out, nil
}

// recordUsage schreibt die Nutzungsereignisse.
//
// §4.5 in drei Punkten: Token-Klassen einzeln, kein Geldbetrag im Log (nur
// die Preisversion, damit später umgerechnet werden kann), und Divergenz
// nicht beim Schreiben auflösen — ein Aufruf, der mehrere Aufgaben berührt,
// trägt alle Relationen.
func (p *Project) recordUsage(req runner.Request, rep usage.Report, priceVersion string) {
	for _, u := range rep.Usage {
		attrs := map[string]any{
			"model":       u.Model,
			"input":       u.Input,
			"output":      u.Output,
			"cache_read":  u.CacheRead,
			"cache_write": u.CacheWrite,
		}
		if u.Provider != "" {
			attrs["provider"] = u.Provider
		}
		if u.API != "" {
			attrs["api"] = u.API
		}
		if u.CacheWrite1h > 0 {
			attrs["cache_write_1h"] = u.CacheWrite1h
		}
		if u.Reasoning > 0 {
			attrs["reasoning"] = u.Reasoning
		}
		if u.LatencyMs > 0 {
			attrs["latency_ms"] = u.LatencyMs
		}
		if priceVersion != "" {
			attrs["pricing_version"] = priceVersion
		}
		// Der Betrag des Anbieters, deutlich als solcher benannt. §4.5
		// verbietet, *nur* einen Dollarbetrag zu speichern — nicht, ihn
		// zusätzlich zu führen. Er ist die Gegenprobe für die eigene
		// Rechnung und die Quelle, aus der `pricing learn` Sätze
		// zurückrechnet; verbindlich sind die Token darüber.
		if c := u.Cost; c != nil {
			if c.Currency != "" {
				attrs["provider_cost_currency"] = c.Currency
			}
			for k, v := range map[string]int64{
				"provider_cost_input_micros":       c.Input,
				"provider_cost_output_micros":      c.Output,
				"provider_cost_cache_read_micros":  c.CacheRead,
				"provider_cost_cache_write_micros": c.CacheWrite,
				"provider_cost_total_micros":       c.Total,
			} {
				if v != 0 {
					attrs[k] = v
				}
			}
		}

		rel := []event.Rel{
			{Object: event.RunObj(req.Run), Qualifier: "emitted_by"},
			{Object: event.RoleObj(req.Role), Qualifier: "acting_as"},
		}
		tasks := u.Tasks
		if len(tasks) == 0 {
			tasks = []string{req.Task}
		}
		for _, t := range tasks {
			rel = append(rel, event.Rel{Object: event.TaskObj(t), Qualifier: "charged_to"})
		}
		if _, err := p.Events.Append(event.TypeLLMRequest, attrs, rel); err != nil {
			fmt.Fprintf(os.Stderr, "warnung: nutzungsereignis nicht geschrieben: %v\n", err)
		}
	}

	for _, c := range rep.Compactions {
		attrs := map[string]any{}
		if c.Before > 0 {
			attrs["tokens_before"] = c.Before
		}
		if c.After > 0 {
			attrs["tokens_after"] = c.After
		}
		// §4.5: "Compaction ist ein eigener Event-Typ mit Relation nur zum
		// `run`, nie zum Task. Sonst verzerrt Kontext-Management die
		// Task-Kosten." Deshalb hier bewusst keine Task-Relation.
		if _, err := p.Events.Append(event.TypeCompaction, attrs,
			[]event.Rel{{Object: event.RunObj(req.Run), Qualifier: "emitted_by"}}); err != nil {
			fmt.Fprintf(os.Stderr, "warnung: compaction-ereignis nicht geschrieben: %v\n", err)
		}
	}
}

func relTo(root, p string) string {
	if r, err := filepath.Rel(root, p); err == nil {
		return filepath.ToSlash(r)
	}
	return p
}

// runnerAdvanceRequested liest das Opt-in für den runner-seitigen Advance
// aus der Umgebung — denselben Kanal, über den proc.Run die Variable an den
// Runner durchreicht. Werte wie im Template: 1, on, true, ja, yes
// (Groß-/Kleinschreibung egal, alles andere heißt aus).
func runnerAdvanceRequested() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("GEWERK_RUNNER_ADVANCE"))) {
	case "1", "on", "true", "ja", "yes":
		return true
	}
	return false
}

// runIDUsed prüft die Wahrheit des Logs, nicht nur das Dateisystem. Ein
// gelöschtes Laufverzeichnis darf eine bereits protokollierte Kennung nicht
// wieder freigeben. Mkdir bleibt trotzdem nötig: Zwei neue Läufe können die
// Logprüfung gleichzeitig passieren und werden dann atomar auseinandergehalten.
func (p *Project) runIDUsed(run string) (bool, error) {
	evs, err := p.Events.All()
	if err != nil {
		return false, err
	}
	obj := event.RunObj(run)
	for _, e := range evs {
		if e.Type != event.TypeRunStarted {
			continue
		}
		for _, rel := range e.Rel {
			if rel.Qualifier == "subject" && rel.Object == obj {
				return true, nil
			}
		}
	}
	return false, nil
}

// mintRunID bildet eine Lauf-Kennung aus Aufgabe, Rolle und Zeit.
func mintRunID(task, role string, t time.Time) string {
	sum := sha256.Sum256([]byte(task + "\x00" + role + "\x00" + t.UTC().Format(time.RFC3339Nano)))
	return hex.EncodeToString(sum[:])[:6]
}
