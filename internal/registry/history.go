package registry

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/pricing"
	"github.com/meander-ai/gewerk/internal/prompt"
	"github.com/meander-ai/gewerk/internal/render"
	"github.com/meander-ai/gewerk/internal/stats"
	"github.com/meander-ai/gewerk/internal/transcript"
)

// HistoryEntry ist ein Eintrag der Zeitleiste einer Aufgabe.
type HistoryEntry struct {
	At      string `json:"at"`
	Kind    string `json:"kind"`             // created | moved | run | gate | denied | drift
	Summary string `json:"summary"`          // eine Zeile für Menschen
	Run     string `json:"run,omitempty"`    // bei kind=run und bei denied mit Lauf
	Failed  bool   `json:"failed,omitempty"` // run nicht ok, gate nicht bestanden, denied
	Judge   bool   `json:"judge,omitempty"`  // bei kind=run: Richterlauf
	Gate    string `json:"gate,omitempty"`   // bei Richterläufen: das Gate
}

// HistoryView ist die Antwort von task.history.
type HistoryView struct {
	Task    string         `json:"task"`
	Entries []HistoryEntry `json:"entries"` // chronologisch, älteste zuerst
}

// RunCall ist ein Modellaufruf eines Laufs (ein llm_request).
type RunCall struct {
	Model      string  `json:"model"`
	Provider   string  `json:"provider,omitempty"`
	API        string  `json:"api,omitempty"`
	Input      int     `json:"input"`
	Output     int     `json:"output"`
	CacheRead  int     `json:"cache_read"`
	CacheWrite int     `json:"cache_write"`
	Cost       float64 `json:"cost"`
	CostKnown  bool    `json:"cost_known"`
}

// RunDenial ist eine Ablehnung des Käfigs während eines Laufs.
type RunDenial struct {
	At     string `json:"at"`
	Tool   string `json:"tool"`
	Path   string `json:"path,omitempty"`
	Reason string `json:"reason"`
}

// RunView ist die Antwort von run.show.
type RunView struct {
	Run      string `json:"run"`
	Task     string `json:"task"`
	Role     string `json:"role"`
	State    string `json:"state"`
	Runner   string `json:"runner"`
	Actor    string `json:"actor"`
	Kind     string `json:"kind,omitempty"`
	Gate     string `json:"gate,omitempty"`
	Started  string `json:"started"`
	Finished string `json:"finished,omitempty"`
	OK       bool   `json:"ok"`
	Error    string `json:"error,omitempty"`
	// Planned ist model_planned aus dem Log; Level und From kommen aus der
	// heutigen Config, falls die noch dasselbe Modell auflöst.
	Planned config.ModelChoice `json:"planned"`
	Calls   []RunCall          `json:"calls"`
	Cost    float64            `json:"cost"`
	// CostKnown ist false, sobald ein Aufruf ohne Preissatz dabei ist.
	CostKnown bool `json:"cost_known"`
	// Currency ist die Währung der Preistabelle; leer ohne Tabelle.
	Currency string `json:"currency,omitempty"`
	// Mismatch nennt benutzte Modelle, die nicht model_planned sind; leer,
	// wenn nichts vorgesehen war.
	Mismatch        []string           `json:"mismatch"`
	Context         string             `json:"context"`
	ContextFormat   string             `json:"context_format,omitempty"`
	Messages        []render.Message   `json:"messages,omitempty"`
	ContextState    string             `json:"context_state"` // ok | fehlt | verändert
	Transcript      []transcript.Entry `json:"transcript"`
	TranscriptState string             `json:"transcript_state"` // ok | fehlt | unvollständig
	Denied          []RunDenial        `json:"denied"`
}

// relatedTo sagt, ob das Ereignis eine Relation auf obj hat.
func relatedTo(e event.Event, obj string) bool {
	for _, r := range e.Rel {
		if r.Object == obj {
			return true
		}
	}
	return false
}

// runOf liest die Lauf-Kennung aus einer run-<id>-Relation.
func runOf(e event.Event) string {
	for _, r := range e.Rel {
		if id, ok := strings.CutPrefix(r.Object, "run-"); ok {
			return id
		}
	}
	return ""
}

func attrStr(e event.Event, k string) string {
	s, _ := e.Attrs[k].(string)
	return s
}

// attrInt liest eine Zahl; aus dem Log gelesen ist sie float64, frisch
// geschrieben int.
func attrInt(e event.Event, k string) int {
	switch n := e.Attrs[k].(type) {
	case int:
		return n
	case float64:
		return int(n)
	}
	return 0
}

func taskHistory(c *Ctx, id string) (*HistoryView, error) {
	evs, err := c.Project.Events.All()
	if err != nil {
		return nil, err
	}
	v := &HistoryView{Task: id, Entries: []HistoryEntry{}}
	runIdx := map[string]int{}
	finished := map[string]bool{}
	obj := event.TaskObj(id)
	for _, e := range evs {
		if !relatedTo(e, obj) {
			continue
		}
		switch e.Type {
		case event.TypeTaskCreated:
			v.Entries = append(v.Entries, HistoryEntry{At: e.Time, Kind: "created",
				Summary: fmt.Sprintf("angelegt in %s", attrStr(e, "state"))})
		case event.TypeTaskMoved:
			s := fmt.Sprintf("%s → %s", attrStr(e, "from"), attrStr(e, "to"))
			if n := attrStr(e, "note"); n != "" {
				s += " (" + n + ")"
			}
			v.Entries = append(v.Entries, HistoryEntry{At: e.Time, Kind: "moved", Summary: s})
		case event.TypeGateEvaluated:
			pass, _ := e.Attrs["pass"].(bool)
			word := "bestanden"
			if !pass {
				word = "abgelehnt"
			}
			s := fmt.Sprintf("Gate %s %s", attrStr(e, "gate"), word)
			if r := attrStr(e, "reason"); r != "" {
				s += ": " + r
			}
			v.Entries = append(v.Entries, HistoryEntry{At: e.Time, Kind: "gate", Summary: s, Failed: !pass})
		case event.TypeToolDenied:
			s := "Käfig lehnt " + attrStr(e, "tool")
			if p := attrStr(e, "path"); p != "" {
				s += " " + p
			}
			s += " ab: " + attrStr(e, "reason")
			v.Entries = append(v.Entries, HistoryEntry{At: e.Time, Kind: "denied", Summary: s,
				Run: runOf(e), Failed: true})
		case event.TypeDriftDetected:
			v.Entries = append(v.Entries, HistoryEntry{At: e.Time, Kind: "drift",
				Summary: fmt.Sprintf("Frontmatter %s, Log %s", attrStr(e, "cached"), attrStr(e, "actual"))})
		case event.TypeRunStarted, event.TypeRunFinished:
			run := runOf(e)
			i, seen := runIdx[run]
			if !seen {
				runIdx[run] = len(v.Entries)
				v.Entries = append(v.Entries, HistoryEntry{At: e.Time, Kind: "run", Run: run})
				i = len(v.Entries) - 1
			}
			en := &v.Entries[i]
			if e.Type == event.TypeRunStarted {
				en.At = e.Time
				en.Summary = fmt.Sprintf("Lauf %s in %s (%s)", attrStr(e, "role"), attrStr(e, "state"), attrStr(e, "runner"))
				en.Judge, en.Gate = attrStr(e, "kind") == "judge", attrStr(e, "gate")
			} else {
				finished[run] = true
				if ok, _ := e.Attrs["ok"].(bool); !ok {
					en.Failed = true
					if m := attrStr(e, "error"); m != "" {
						en.Summary += ": " + firstLineOf(m)
					}
				}
				if en.Summary == "" {
					en.Summary = fmt.Sprintf("Lauf %s (%s)", attrStr(e, "role"), attrStr(e, "runner"))
				}
			}
		}
	}
	// Ein Lauf ohne run_finished läuft noch oder wurde unterbrochen. Das ist
	// kein Fehlschlag, den das Log belegt, also nicht Failed.
	for run, i := range runIdx {
		if !finished[run] {
			v.Entries[i].Summary += LaufOhneEnde
		}
	}
	return v, nil
}

// LaufOhneEnde steht hinter der Zusammenfassung eines Laufs ohne
// run_finished. Die Kommandozeile zeigt es so; die UI erkennt daran den
// offenen Lauf und sagt dafür ihr eines Wort "offen".
const LaufOhneEnde = " — läuft noch oder wurde unterbrochen"

func firstLineOf(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

// callFrom baut den Aufruf aus einem llm_request. Der einzige Weg dahin: was
// `run.show` und `problems` über einen Lauf sagen, kommt aus derselben Zeile.
func callFrom(e event.Event, table *pricing.Table) RunCall {
	amount, missing := stats.EventCost(e, table)
	return RunCall{
		Model: attrStr(e, "model"), Provider: attrStr(e, "provider"), API: attrStr(e, "api"),
		Input: attrInt(e, "input"), Output: attrInt(e, "output"),
		CacheRead: attrInt(e, "cache_read"), CacheWrite: attrInt(e, "cache_write"),
		Cost: amount, CostKnown: len(missing) == 0,
	}
}

func runShow(c *Ctx, run string) (*RunView, error) {
	dir, err := engine.RunDir(c.Project.Root, run)
	if err != nil {
		return nil, err
	}
	evs, err := c.Project.Events.All()
	if err != nil {
		return nil, err
	}
	table, err := pricing.Load(c.Project.Root)
	if err != nil {
		return nil, err
	}
	v := &RunView{Run: run, Calls: []RunCall{}, Mismatch: []string{}, Denied: []RunDenial{},
		Transcript: []transcript.Entry{}, CostKnown: true}
	if table != nil {
		v.Currency = table.Currency
	}
	var started bool
	var wantSum string
	obj := event.RunObj(run)
	for _, e := range evs {
		if !relatedTo(e, obj) {
			continue
		}
		switch e.Type {
		case event.TypeRunStarted:
			started = true
			v.Started = e.Time
			v.Task = taskOf(e)
			v.Role, v.State = attrStr(e, "role"), attrStr(e, "state")
			v.Runner, v.Actor = attrStr(e, "runner"), attrStr(e, "actor")
			v.Kind, v.Gate = attrStr(e, "kind"), attrStr(e, "gate")
			v.Planned.Model = attrStr(e, "model_planned")
			v.ContextFormat = attrStr(e, "context_format")
			wantSum = attrStr(e, "context_sha256")
		case event.TypeRunFinished:
			v.Finished = e.Time
			v.OK, _ = e.Attrs["ok"].(bool)
			v.Error = attrStr(e, "error")
		case event.TypeLLMRequest:
			call := callFrom(e, table)
			if !call.CostKnown {
				v.CostKnown = false
			}
			v.Cost += call.Cost
			v.Calls = append(v.Calls, call)
		case event.TypeToolDenied:
			v.Denied = append(v.Denied, RunDenial{At: e.Time, Tool: attrStr(e, "tool"),
				Path: attrStr(e, "path"), Reason: attrStr(e, "reason")})
		}
	}
	if !started {
		return nil, &engine.Error{Code: engine.CodeInternal, Message: fmt.Sprintf("lauf %q ist nicht im Log", run)}
	}

	if mc, err := c.Project.Config.ModelFor(v.Role, v.State, taskModelOf(c, v.Task)); err == nil && v.Planned.Model != "" && mc.Model == v.Planned.Model {
		v.Planned = mc
	}
	if v.Planned.Model != "" {
		seen := map[string]bool{}
		for _, call := range v.Calls {
			if !call.matchesModel(v.Planned.Model) && !seen[call.Model] {
				seen[call.Model] = true
				v.Mismatch = append(v.Mismatch, call.Model)
			}
		}
	}

	// Kontext: die zum protokollierten Format gehörende Datei gegen den Hash
	// aus dem Log. Fehlt das Format, ist es ein alter Markdown-Lauf (ADR 0033).
	v.ContextState = "fehlt"
	contextName := engine.ContextFileName
	switch v.ContextFormat {
	case "", prompt.FormatMarkdown:
	case prompt.FormatMessages:
		contextName = engine.MessagesFileName
	default:
		contextName = ""
		v.ContextState = "verändert"
	}
	if contextName != "" {
		if b, err := os.ReadFile(filepath.Join(dir, contextName)); err == nil && wantSum != "" {
			sum := sha256.Sum256(b)
			v.Context = string(b)
			v.ContextState = "ok"
			hashOK := hex.EncodeToString(sum[:]) == wantSum
			if !hashOK {
				v.ContextState = "verändert"
			}
			// Strukturierte Messages werden nur nach erfolgreicher Hashprüfung
			// veröffentlicht. Der Rohtext bleibt als Diagnose sichtbar,
			// aber ein veränderter gültiger JSON-Text gilt nicht als Kontext.
			if v.ContextFormat == prompt.FormatMessages && hashOK {
				var messages []render.Message
				if err := json.Unmarshal(b, &messages); err != nil || len(messages) == 0 {
					v.ContextState = "verändert"
				} else {
					v.Messages = messages
				}
			}
		}
	}

	es, skipped, err := transcript.ReadFile(filepath.Join(dir, engine.TranscriptFileName))
	switch {
	case errors.Is(err, os.ErrNotExist):
		v.TranscriptState = "fehlt"
	case err != nil:
		v.TranscriptState = "unvollständig"
	default:
		v.TranscriptState = "ok"
		if skipped > 0 {
			v.TranscriptState = "unvollständig"
		}
	}
	if es != nil {
		v.Transcript = es
	}
	return v, nil
}

// taskOf liest die Aufgabe aus der task-<id>-Relation.
func taskOf(e event.Event) string {
	for _, r := range e.Rel {
		if id, ok := strings.CutPrefix(r.Object, "task-"); ok {
			return id
		}
	}
	return ""
}

func historyHuman(v any) string {
	h := v.(*HistoryView)
	var b strings.Builder
	for _, e := range h.Entries {
		mark := " "
		if e.Failed {
			mark = "!"
		}
		sum := e.Summary
		if e.Judge {
			sum = "Richter · " + e.Gate + ": " + sum
		}
		fmt.Fprintf(&b, "%s %s  %-8s %s\n", mark, e.At, e.Kind, sum)
	}
	return b.String()
}

func runShowHuman(v any) string {
	r := v.(*RunView)
	var b strings.Builder
	fmt.Fprintf(&b, "%s  task %s, %s in %s (%s)\n", r.Run, r.Task, r.Role, r.State, r.Runner)
	status := "läuft noch oder wurde unterbrochen"
	switch {
	case r.Finished != "" && r.OK:
		status = "ok"
	case r.Finished != "":
		status = "gescheitert: " + firstLineOf(r.Error)
	}
	fmt.Fprintf(&b, "  status       %s\n", status)
	if r.Planned.Model != "" {
		fmt.Fprintf(&b, "  vorgesehen   %s\n", r.Planned.Model)
	}
	for _, c := range r.Calls {
		fmt.Fprintf(&b, "  aufruf       %s  ein %d, aus %d\n", c.Model, c.Input, c.Output)
	}
	if len(r.Mismatch) > 0 {
		fmt.Fprintf(&b, "  abweichung   benutzt: %s\n", strings.Join(r.Mismatch, ", "))
	}
	cost := fmt.Sprintf("%.4f", r.Cost)
	if r.Currency != "" {
		cost += " " + r.Currency
	}
	if !r.CostKnown {
		cost += " (unvollständig, Preissatz fehlt)"
	}
	fmt.Fprintf(&b, "  kosten       %s\n", cost)
	fmt.Fprintf(&b, "  kontext      %s\n", r.ContextState)
	if r.ContextFormat != "" {
		fmt.Fprintf(&b, "  format       %s\n", r.ContextFormat)
	}
	fmt.Fprintf(&b, "  verlauf      %s, %d Einträge\n", r.TranscriptState, len(r.Transcript))
	for _, d := range r.Denied {
		fmt.Fprintf(&b, "  abgelehnt    %s %s: %s\n", d.Tool, d.Path, d.Reason)
	}
	return b.String()
}

// matchesModel sagt, ob der Aufruf zum vorgesehenen Modell passt. `model` steht
// in der Config so, wie pi.sh es erwartet — `anbieter/modell` —, Pi meldet
// Anbieter und Modell aber getrennt. Beide Schreibweisen gelten (ADR 0026).
func (c RunCall) matchesModel(planned string) bool {
	return planned == c.Model || (c.Provider != "" && planned == c.Provider+"/"+c.Model)
}
