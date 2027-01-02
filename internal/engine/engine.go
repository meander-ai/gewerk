// Package engine ist die Zustandsmaschine: sie verbindet Config, Task-Dateien
// und Event-Log.
//
// Die tragende Stelle ist Move(): der Ist-Zustand einer Aufgabe wird
// ausschließlich aus der Projektion über dem Event-Log gelesen, nie aus dem
// Frontmatter. HANDOVER.md §2, Invariante 2 — "Der `state` im Frontmatter ist
// ein Cache". Ein Cache darf eine Entscheidung nicht begründen.
package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/gate"
	"github.com/meander-ai/gewerk/internal/projection"
	"github.com/meander-ai/gewerk/internal/projectlock"
	"github.com/meander-ai/gewerk/internal/workspace"
	// Der Alias ist erforderlich: Der gc verbietet einen Importnamen, der
	// mit einer paketweiten Deklaration kollidiert — hier die Test-Hilfsfunktion
	// snapshot() in reconcile_test.go. Ohne Alias schlagen go vet und go test
	// mit "snapshot already declared through import of package snapshot" fehl
	// (nachprüft). Die fremde Testdatei bleibt unangetastet.
	boardcache "github.com/meander-ai/gewerk/internal/snapshot"
	"github.com/meander-ai/gewerk/internal/task"
)

// Fehlercodes. §5.2 verlangt "Fehler mit Handlungsanweisung" — der Code ist
// maschinenlesbar, Hint und AllowedNext sagen dem Agenten, was er tun kann.
const (
	CodeNoSuchTask  = "NO_SUCH_TASK"
	CodeNoSuchState = "NO_SUCH_STATE"
	CodeNoSuchADR   = "NO_SUCH_ADR"
	CodeADRInvalid  = "ADR_INVALID"
	CodeADRExists   = "ADR_EXISTS"
	CodeADRConflict = "ADR_CONFLICT"
	// CodeStateNotEmpty hält eine Spaltenänderung auf, die Aufgaben
	// zurücklassen würde.
	CodeStateNotEmpty = "STATE_NOT_EMPTY"
	// CodeTaskStranded meldet eine Aufgabe in einer Spalte, die es nicht
	// mehr gibt.
	CodeTaskStranded     = "TASK_STRANDED"
	CodeNoSuchRole       = "NO_SUCH_ROLE"
	CodeRunFailed        = "RUN_FAILED"
	CodeCommandDenied    = "COMMAND_DENIED"
	CodeNothingToDo      = "NOTHING_TO_DO"
	CodeNoSuchTransition = "NO_SUCH_TRANSITION"
	// CodeStateChanged meldet, dass sich der Zustand einer Aufgabe zwischen
	// der Vorbereitung und dem Schreiben geändert hat: ein paralleler Zug
	// hat die Ausgangs-spalte bereits verlassen. Der Schreibpfad prüft unter
	// der Zustands-Sperre nach, bevor er schreibt.
	CodeStateChanged = "STATE_CHANGED"
	// CodeNoRoute meldet, dass `advance` keine offene Kante gefunden hat.
	// Anders als NO_SUCH_TRANSITION ist das kein Irrtum des Aufrufers: er hat
	// gar kein Ziel genannt.
	CodeNoRoute        = "NO_ROUTE"
	CodeGateFailed     = "GATE_FAILED"
	CodeGateBroken     = "GATE_BROKEN"
	CodeRequiresHuman  = "REQUIRES_HUMAN"
	CodeTaskExists     = "TASK_EXISTS"
	CodeNotInitialized = "NOT_INITIALIZED"
	CodeConfigInvalid  = "CONFIG_INVALID"
	// CodeToolDenied ist die Antwort des Käfigs (ADR 0018). Getrennt von
	// COMMAND_DENIED: das eine verwehrt ein gewerk-Kommando, das andere ein
	// Werkzeug des Harness.
	CodeToolDenied = "TOOL_DENIED"
	// CodeBudgetExhausted: ein judge-Gate hat sein Budget für diese Aufgabe
	// verbraucht. Kein Urteil über die Aufgabe und kein Defekt des Gates —
	// ein Mensch entscheidet, ob mehr ausgegeben wird (ADR 0024).
	CodeBudgetExhausted = "BUDGET_EXHAUSTED"
	// CodeAdvanceDenied: der runner-seitige Advance ist an einer Prüfung
	// gescheitert (advance-check). Kein Urteil über die Aufgabe — die
	// Prüfung sagt nur, dass die Voraussetzungen nicht vorliegen; ein
	// Mensch kann den Übergang weiterhin selbst auslösen.
	CodeAdvanceDenied = "ADVANCE_DENIED"
	// CodeDrift ist die Antwort von `reconcile`, wenn Befunde stehen bleiben.
	// Kein Irrtum des Aufrufers, sondern ein Urteil über das Projekt — und
	// der Exitcode, an dem `pre-commit` und CI das Kommando aufhängen.
	CodeDrift = "DRIFT"
	// CodeMigrationPending meldet Dateien, die noch auf einer älteren
	// Schemaversion stehen (§8).
	CodeMigrationPending = "MIGRATION_PENDING"
	// CodeSchemaTooNew meldet das Gegenteil: eine Datei ist neuer als dieses
	// Programm. Dagegen hilft kein Migrationsschritt, nur ein neues Binary.
	// Getrennt von MIGRATION_BLOCKED, weil nur hier ein Update die Antwort
	// ist — "aktualisiere das Programm" auf ein kaputtes Frontmatter zu
	// antworten schickt den Nutzer an die falsche Stelle.
	CodeSchemaTooNew = "SCHEMA_TOO_NEW"
	// CodeSchemaInvalid meldet eine Task-Datei, die auch nach dem Umzug der
	// Fremdfelder nicht lädt (`task import`). Dann ist es kein Fremdfeld
	// mehr, sondern ein Schaden in der Datei.
	CodeSchemaInvalid = "SCHEMA_INVALID"
	// CodeMigrationBlocked meldet alles andere, was eine Migration aufhält:
	// eine unlesbare Datei, eine Lücke in den Schritten, ein gescheiterter
	// Schritt, ein Ergebnis das nicht lädt.
	CodeMigrationBlocked = "MIGRATION_BLOCKED"
	CodeInternal         = "INTERNAL"

	// Auslieferung (ADR 0029): das Release ist nicht erreichbar, das Asset
	// fehlt für die Plattform, die Prüfsumme passt nicht oder das Ersetzen
	// ist gescheitert. Die installierte Binary bleibt in jedem Fall
	// unangetastet, solange das Ersetzen nicht selbst fehlschlägt.
	CodeUpdateFailed = "UPDATE_FAILED"

	// Sprints: eine Sprint-Datei fehlt, gibt es schon oder trägt Werte, die
	// nicht gelten; eine Aufgabe steht schon in einem anderen offenen Sprint.
	CodeNoSuchSprint  = "NO_SUCH_SPRINT"
	CodeSprintExists  = "SPRINT_EXISTS"
	CodeSprintInvalid = "SPRINT_INVALID"
	CodeTaskInSprint  = "TASK_IN_SPRINT"
	// CodeSprintRunning: für diesen Sprint läuft schon eine Schleife.
	CodeSprintRunning = "SPRINT_RUNNING"
)

// Error ist ein Fehler mit Handlungsanweisung (§5.2).
type Error struct {
	Code        string   `json:"code"`
	Message     string   `json:"message"`
	Gate        string   `json:"gate,omitempty"`
	AllowedNext []string `json:"allowed_next,omitempty"`
	Hint        string   `json:"hint,omitempty"`
	// Reasons nennt mehrere Gründe nebeneinander, wo Hint einen nennt.
	//
	// Der Unterschied ist inhaltlich: ein Hint sagt, was zu tun wäre; Reasons
	// sagen, was alles im Weg steht. Wer nur den ersten Grund sieht, hebt ihn
	// auf und wundert sich, dass sich nichts ändert.
	Reasons []string `json:"reasons,omitempty"`
}

func (e *Error) Error() string { return e.Message }

func errf(code, hint string, format string, a ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, a...), Hint: hint}
}

// Actor beschreibt, wer eine Änderung auslöst.
type Actor struct {
	Name string // "human" oder ein Rollenname
	Role string // optional, für die role-Relation im Log
}

// Human ist der Standard-Akteur der CLI.
func Human() Actor { return Actor{Name: "human"} }

// IsHuman gilt für Übergänge mit requireHuman (§4.1).
func (a Actor) IsHuman() bool { return a.Name == "" || a.Name == "human" }

// Project ist ein geöffnetes Zielprojekt.
type Project struct {
	Root   string
	Config *config.Config
	Events *event.Store
	now    func() time.Time
}

// Dir gibt einen Pfad unterhalb von `.gewerk/` zurück.
func (p *Project) Dir(parts ...string) string {
	return filepath.Join(append([]string{p.Root, brand.Dir}, parts...)...)
}

// TasksDir ist das Verzeichnis der Task-Dateien (§3).
func (p *Project) TasksDir() string { return p.Dir("tasks") }

// FindRoot sucht von start aufwärts nach einem Projekt.
//
// Die Reihenfolge ist bedeutungstragend (ADR 0036): GEWERK_ROOT überschreibt
// alles, die Aufwärts-Suche gewinnt gegen die zentrale Ablage. Wer in einem
// Repo-Projekt steht, soll dort bleiben, auch wenn anderswo ein aktives
// zentrales Projekt existiert. Erst wenn die Suche am Dateisystemwurzel
// endet, darf das aktive zentrale Projekt antworten — und erst danach wird
// NOT_INITIALIZED gemeldet wie zuvor.
func FindRoot(start string) (string, error) {
	if env := os.Getenv(brand.EnvRoot); env != "" {
		return env, nil
	}
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		// Projektmarker ist das Paar aus .gewerk/ UND config.json, nicht das
		// Verzeichnis allein. Grund (Bug nach v0.27.0): Die zentrale Ablage
		// heißt ebenfalls .gewerk (~/ .gewerk mit projects.json, active,
		// projects/), und die Aufwärts-Suche erkannte dadurch das Home-
		// verzeichnis als Projekt — Migrationen suchten dann
		// ~/.gewerk/config.json statt der echten Projektpfade. scaffold.Init
		// schreibt config.json in jedes echte Projekt, daher bleibt die
		// Präzisierung für alle Bestandspfade wirkungslos.
		if st, err := os.Stat(filepath.Join(dir, brand.Dir, "config.json")); err == nil && !st.IsDir() {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			// Letzter Fallback: das aktive zentrale Projekt. Jeder Fehler
			// hier — keine Ablage, kein aktives Projekt, kaputte Registry —
			// fällt auf den bisherigen NOT_INITIALIZED zurück. Ein
			// Standalone-Projekt darf die bisherige Fehlerform nicht
			// verändern, solange es keines gibt.
			if home, err := workspace.Home(); err == nil {
				if root, err := workspace.ResolveActive(home); err == nil {
					return root, nil
				}
			}
			return "", errf(CodeNotInitialized,
				fmt.Sprintf("`%s init` im Projektwurzelverzeichnis ausführen", brand.Name),
				"kein %s-Projekt gefunden (von %s aufwärts gesucht)", brand.Name, start)
		}
		dir = parent
	}
}

// Open lädt ein Projekt. now ist injizierbar, damit Tests eine feste Uhr
// setzen können.
func Open(root string, now func() time.Time) (*Project, error) {
	cfg, err := config.Load(root)
	if err != nil {
		return nil, &Error{Code: CodeConfigInvalid, Message: err.Error()}
	}
	if now == nil {
		now = time.Now
	}
	p := &Project{Root: root, Config: cfg, now: now}
	p.Events = event.NewStore(p.Dir("events"), now)
	return p, nil
}

// Board projiziert den aktuellen Board-Zustand aus dem Log.
//
// Der Lesepfad benutzt den abgeleiteten Snapshot unter
// .gewerk/events/compact/, wenn er gültig und kompatibel ist, und liest
// nur die danach angehängten Rohereignisse nach (ADR 0031). Fehlt er oder
// ist er unbrauchbar, fällt der Pfad auf die volle Projektion über
// Events.All() zurück — bei intaktem append-only Log ist das Ergebnis in
// beiden Fällen dasselbe. Stats, Export und Historie lesen weiterhin
// einzelne Rohereignisse über Events.All(); der Snapshot ersetzt sie
// bewusst nicht.
func (p *Project) Board() (*projection.Board, error) {
	return boardcache.ReadBoard(p.Events)
}

// Create legt eine Aufgabe an: erst das Event, dann die Datei.
func (p *Project) Create(id, title string, actor Actor) (*task.Task, error) {
	if id == "" {
		return nil, errf(CodeNoSuchTask, "eine ID angeben, etwa 104", "task-id fehlt")
	}
	board, err := p.Board()
	if err != nil {
		return nil, err
	}
	if _, exists := board.Task(id); exists {
		return nil, errf(CodeTaskExists,
			fmt.Sprintf("`%s task show %s` zeigt die vorhandene Aufgabe", brand.Name, id),
			"task %s existiert bereits", id)
	}
	// Eine vorhandene Datei wird nicht überschrieben.
	//
	// Die Prüfung über dem Log allein genügte nicht: eine von Hand
	// geschriebene Datei steht im Log nicht, und `Save()` schriebe sie
	// kommentarlos neu. Weg wären die Prosa und der `meta:`-Block — das
	// einzige im System, was nicht aus dem Log wiederherstellbar ist. Der
	// Weg für so eine Datei ist `task adopt` (ADR 0021).
	if paths := task.Paths(p.TasksDir(), id); len(paths) > 0 {
		return nil, &Error{
			Code: CodeTaskExists,
			Message: fmt.Sprintf("zu task %s liegt schon eine Datei: %s",
				id, relPath(p.Root, paths[0])),
			Hint: fmt.Sprintf("`%s task adopt %s` nimmt sie ins Log auf, ohne sie anzufassen",
				brand.Name, id),
		}
	}
	if title == "" {
		title = id
	}

	start := p.Config.Board.Start
	if _, err := p.Events.Append(event.TypeTaskCreated,
		map[string]any{"title": title, "state": start, "actor": actor.Name, "source": event.SourceCLI},
		relFor(id, actor)); err != nil {
		return nil, err
	}

	t := &task.Task{
		ID:     id,
		Title:  title,
		State:  start,
		Schema: task.SchemaVersion,
		Path:   filepath.Join(p.TasksDir(), task.FileName(id, title)),
		Body:   defaultBody(),
	}
	if err := t.Save(); err != nil {
		return nil, err
	}
	return t, nil
}

// MoveResult beschreibt einen ausgeführten Übergang.
type MoveResult struct {
	Task  string        `json:"task"`
	From  string        `json:"from"`
	To    string        `json:"to"`
	Gates []gate.Result `json:"gates"`
	Event string        `json:"event"`
	// Drift meldet, dass das Frontmatter vom Log abwich.
	Drift string `json:"drift,omitempty"`
	// Route sagt, wie das Ziel zustande kam. Nur bei `advance` gesetzt — bei
	// `move` hat der Aufrufer es genannt, da gibt es nichts zu erklären.
	Route *RouteInfo `json:"route,omitempty"`
}

// Move führt einen Zustandsübergang aus.
//
// Schreibreihenfolge: das Event ist der Punkt, ab dem der Übergang gilt. Der
// Frontmatter-Cache wird danach nachgezogen; schlägt das fehl, ist der
// Übergang trotzdem geschehen und die Datei hinkt hinterher. Genau diesen Fall
// sieht §6 vor — er wird als Abweichung gemeldet und von `reconcile`
// aufgesogen. Andersherum entstünde ein Zustand im Frontmatter, den das Log
// nie gesehen hat, und das wäre die Invariante 2 auf den Kopf gestellt.
func (p *Project) Move(id, to, note string, actor Actor) (*MoveResult, error) {
	return p.move(id, to, note, actor, event.SourceCLI)
}

// move ist Move mit der Herkunft des Zugs. `reconcile` zieht über denselben
// Weg — dieselben Gates, dasselbe Log —, nur mit source manual_edit.
func (p *Project) move(id, to, note string, actor Actor, source string) (*MoveResult, error) {
	s, err := p.prepare(id, actor)
	if err != nil {
		return nil, err
	}
	s.source = source
	cur := s.cur.State

	if !p.Config.HasState(to) {
		return nil, &Error{
			Code:        CodeNoSuchState,
			Message:     fmt.Sprintf("%q ist keine Spalte dieses Boards", to),
			AllowedNext: p.Config.AllowedNext(cur),
			Hint:        "board.states in " + config.Path(p.Root),
		}
	}
	tr, ok := p.Config.Transition(cur, to)
	if !ok {
		return nil, &Error{
			Code:        CodeNoSuchTransition,
			Message:     fmt.Sprintf("kein Übergang von %q nach %q", cur, to),
			AllowedNext: p.Config.AllowedNext(cur),
			Hint:        "erlaubte Ziele stehen in allowed_next",
		}
	}
	if tr.RequireHuman && !actor.IsHuman() {
		return nil, &Error{
			Code:    CodeRequiresHuman,
			Message: fmt.Sprintf("der Übergang %s -> %s ist Menschen vorbehalten", cur, to),
			Hint:    "ein Mensch muss diesen Übergang auslösen",
		}
	}

	passed, rejected, broken := p.tryGates(s, tr, actor)
	if broken != nil {
		return nil, brokenError(broken)
	}
	if rejected != nil {
		return nil, &Error{
			Code:        CodeGateFailed,
			Message:     fmt.Sprintf("gate %q hat den Übergang %s -> %s abgelehnt: %s", rejected.Gate, cur, to, rejected.Reason),
			Gate:        rejected.Gate,
			AllowedNext: allowedExcept(p.Config, cur, to),
			Hint:        "Ursache beheben und erneut versuchen; die Aufgabe bleibt in " + cur,
		}
	}
	return p.commit(s, tr, note, actor, passed, nil)
}

// step ist ein vorbereiteter Zug: alles, was `move` und `advance` gemeinsam
// brauchen, bevor das erste Gate läuft.
//
// Beide Wege durch dasselbe Nadelöhr zu führen ist kein Aufräumen, sondern
// Bedingung: liefen sie getrennt, hätte das Projekt zwei Schreibpfade ins Log,
// und Invariante 2 wäre an genau einer Stelle zu viel zu wahren.
type step struct {
	id    string
	cur   *projection.Task
	file  *task.Task
	drift string
	req   gate.Request
	// source steht am task_moved-Ereignis; leer heißt cli.
	source string
}

// prepare liest den Ist-Zustand und hält eine Abweichung fest.
//
// Die Abweichung wird *vor* den Gates protokolliert, aus zwei Gründen. Das
// Ereignis beschreibt den Zustand vor dem Zug; danach geschrieben verwiese es
// auf eine Spalte, in der die Aufgabe nicht mehr steht. Und sie ist auch dann
// geschehen, wenn gleich ein Gate ablehnt — die Kennzahl aus §6 soll nicht
// davon abhängen, ob der Zug gelang.
func (p *Project) prepare(id string, actor Actor) (*step, error) {
	board, err := p.Board()
	if err != nil {
		return nil, err
	}
	// Invariante 2: der Ist-Zustand kommt aus der Projektion, nicht aus dem
	// Frontmatter.
	cur, ok := board.Task(id)
	if !ok {
		return nil, errf(CodeNoSuchTask,
			fmt.Sprintf("`%s task create %s` legt sie an", brand.Name, id),
			"task %s ist im Event-Log unbekannt", id)
	}
	// Eine Aufgabe kann in einer Spalte stehen, die aus der Config
	// verschwunden ist — von Hand entfernt, ohne sie abzuräumen. Ohne diese
	// Prüfung bekäme der Aufrufer NO_SUCH_TRANSITION zu sehen und suchte den
	// Fehler bei seinem Zug statt bei der Config.
	if !p.Config.HasState(cur.State) {
		return nil, &Error{
			Code:    CodeTaskStranded,
			Message: fmt.Sprintf("task %s steht in %q, und diese Spalte gibt es im Board nicht mehr", id, cur.State),
			Hint:    strandedHint(cur.State),
		}
	}

	s := &step{id: id, cur: cur}
	// Die Task-Datei wird für die Gate-Eingabe gebraucht; ihr Fehlen ist kein
	// Grund, den Zug zu verweigern — das Log ist die Wahrheit.
	t, loadErr := task.Find(p.TasksDir(), id)
	if loadErr == nil {
		s.file = t
		if t.State != cur.State {
			s.drift = fmt.Sprintf("frontmatter stand auf %q, das Log auf %q — Frontmatter folgt dem Log", t.State, cur.State)
			// Dasselbe Ereignis wie in `reconcile`, geschrieben an einer
			// Stelle: `stats` zählt es als Kennzahl aus §6, und die darf
			// nicht davon abhängen, auf welchem Weg die Abweichung auffiel.
			if _, err := p.logDrift(id, t.State, cur.State, actor); err != nil {
				fmt.Fprintf(os.Stderr, "warnung: abweichung nicht protokolliert: %v\n", err)
			}
		}
	} else {
		s.drift = fmt.Sprintf("keine Task-Datei zu %s gefunden: %v", id, loadErr)
	}

	s.req = gate.Request{From: cur.State, Root: p.Root, Workspace: p.codeWorkspace()}
	if t != nil {
		s.req.Task = map[string]any{
			"id": t.ID, "title": t.Title, "state": cur.State,
			"path": relPath(p.Root, t.Path), "kb": t.KB, "meta": t.Meta,
			"artifacts": relPath(p.Root, ArtifactDir(p.TasksDir(), id)),
		}
	} else {
		s.req.Task = map[string]any{"id": id, "state": cur.State,
			"artifacts": relPath(p.Root, ArtifactDir(p.TasksDir(), id))}
	}
	if tail, err := p.Events.Tail(gate.TailSize); err == nil {
		s.req.EventLogTail = tail
	}
	return s, nil
}

// tryGates läuft die Gates einer Kante und unterscheidet die drei Fälle, die
// §4.3 unterscheidet: alle bestanden, eines hat abgelehnt, eines ist kaputt.
//
// Die Unterscheidung ist der Grund für die drei Rückgabewerte. Für `move` ist
// eine Ablehnung das Ende; für `advance` ist sie nur die Auskunft, dass diese
// Kante zubleibt und die nächste dran ist. Ein Defekt ist in beiden Fällen das
// Ende — er sagt nichts über die Aufgabe (ADR 0004).
func (p *Project) tryGates(s *step, tr *config.Transition, actor Actor) ([]gate.Result, *gate.Result, error) {
	req := s.req
	req.To, req.Transition = tr.To, *tr
	var done []gate.Result
	for _, g := range tr.Gates {
		var gr gate.Result
		var err error
		if g.Type == config.GateTypeJudge {
			// Ein Richter ist ein Lauf, kein Prozess mit Urteil auf
			// stdout — das kann nur die Engine (ADR 0024).
			gr, err = p.runJudge(s, tr, g, actor)
		} else {
			gr, err = gate.Run(g, req)
		}
		if err != nil {
			p.logGate(s.id, g.ID(), tr.From, tr.To, false, "gate defekt: "+err.Error(), nil, actor)
			return done, nil, fmt.Errorf("gate %q: %w", g.ID(), err)
		}
		p.logGate(s.id, g.ID(), tr.From, tr.To, gr.Pass, gr.Reason, gr.Evidence, actor)
		if !gr.Pass {
			return done, &gr, nil
		}
		done = append(done, gr)
	}
	return done, nil, nil
}

// commit schreibt den Zug: erst das Log, dann der Frontmatter-Cache.
//
// Andersherum entstünde bei einem Fehler dazwischen ein Zustand im
// Frontmatter, den das Log nie gesehen hat — Invariante 2 auf den Kopf
// gestellt. Schlägt das Speichern der Datei fehl, ist der Übergang trotzdem
// geschehen und die Datei hinkt hinterher; genau diesen Fall sieht §6 vor.
func (p *Project) commit(s *step, tr *config.Transition, note string, actor Actor,
	gates []gate.Result, route *RouteInfo) (*MoveResult, error) {

	res := &MoveResult{Task: s.id, From: tr.From, To: tr.To, Gates: gates, Route: route}

	source := s.source
	if source == "" {
		source = event.SourceCLI
	}
	attrs := map[string]any{"from": tr.From, "to": tr.To, "actor": actor.Name, "source": source}
	if note != "" {
		attrs["note"] = note
	}
	if tr.Assign != "" {
		attrs["assign"] = tr.Assign
	}
	rel := relFor(s.id, actor)
	if tr.Assign != "" {
		rel = append(rel, event.Rel{Object: event.RoleObj(tr.Assign), Qualifier: "assigned_to"})
	}
	run, runRel := currentRunMove()
	if run != "" {
		attrs["run"] = run
		rel = append(rel, runRel...)
	}
	var ev event.Event
	err := func() error {
		unlock, lockErr := projectlock.LockState(p.Root)
		if lockErr != nil {
			return lockErr
		}
		defer unlock()
		// Read-Check-Write unter der Sperre: `prepare` las den Zustand vor
		// den Gates. Ein paralleler Zug kann ihn zwischenzeitlich verändert
		// haben; ohne diese Prüfung stünde im Log zwei task_moved von
		// derselben Ausgangs-spalte.
		board, boardErr := p.Board()
		if boardErr != nil {
			return boardErr
		}
		cur, ok := board.Task(s.id)
		if !ok || cur.State != tr.From {
			return &Error{
				Code:        CodeStateChanged,
				Message:     fmt.Sprintf("task %s steht nicht mehr in %q", s.id, tr.From),
				AllowedNext: p.Config.AllowedNext(tr.From),
				Hint:        "der Zustand hat sich seit der Vorbereitung geändert; den Zug erneut anstoßen",
			}
		}
		var appendErr error
		ev, appendErr = p.Events.Append(event.TypeTaskMoved, attrs, rel)
		return appendErr
	}()
	if err != nil {
		return nil, err
	}
	res.Event = ev.ID
	res.Drift = s.drift

	if s.file == nil {
		return res, nil
	}
	// §6: Handedits werden nicht bekämpft, sondern gemeldet. Hier folgt der
	// Cache dem Zug, den dieser Aufruf gerade gemacht hat; eine Abweichung
	// an einer Aufgabe, die niemand mehr anfasst, findet `reconcile`.
	s.file.State = tr.To
	// ADR 0039: Eine Kante mit `assign` übergibt die Aufgabe an diese Rolle —
	// der assignee folgt dem Zug wie der State-Cache, denn das Log vermerkt
	// die Übergabe ohnehin (assigned_to). Kanten ohne `assign` lassen einen
	// vorhandenen assignee unangetastet; überschrieben wird er nur von einer
	// Kante, die explizit eine Rolle nennt.
	if tr.Assign != "" {
		s.file.Assignee = tr.Assign
	}
	if err := s.file.Save(); err != nil {
		return nil, err
	}
	return res, nil
}

func (p *Project) logGate(id, gateID, from, to string, pass bool, reason string, evidence []any, actor Actor) {
	attrs := map[string]any{"gate": gateID, "pass": pass, "reason": reason, "from": from, "to": to, "actor": actor.Name}
	if len(evidence) > 0 {
		attrs["evidence"] = evidence
	}
	rel := append(relFor(id, actor), event.Rel{Object: event.GateObj(gateID), Qualifier: "evaluated_by"})
	if _, err := p.Events.Append(event.TypeGateEvaluated, attrs, rel); err != nil {
		// Ein nicht schreibbares Log ist ein Umgebungsproblem; der
		// eigentliche Fehler, der gerade gemeldet wird, ist wichtiger.
		fmt.Fprintf(os.Stderr, "warnung: gate-event nicht geschrieben: %v\n", err)
	}
}

// allowedExcept listet die erreichbaren Zustände ohne except.
//
// §5.2 verlangt Fehler mit Handlungsanweisung. Ein abgelehntes Gate darf sein
// eigenes Ziel nicht als "möglich" ausweisen — ein Agent, der allowed_next
// glaubt, versuchte sonst genau denselben Zug erneut und liefe im Kreis.
func allowedExcept(c *config.Config, state, except string) []string {
	all := c.AllowedNext(state)
	out := make([]string, 0, len(all))
	for _, s := range all {
		if s != except {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		// Leer statt einer irreführenden Liste: das Feld entfällt im JSON.
		return nil
	}
	return out
}

// ArtifactDir ist das Verzeichnis für die Ergebnisdateien einer Aufgabe
// (§3: `tasks/104/`). §2, Invariante 6: ein Lauf schreibt genau eine Datei
// darin, die kein anderer Lauf anfasst.
func ArtifactDir(tasksDir, id string) string { return filepath.Join(tasksDir, id) }

// currentRunMove liefert die Run-Zuordnung für einen Move, der im
// Umgebungskontext eines Agenten erfolgt. Menschliche CLI-Züge haben keine
// GEWERK_RUN-Umgebung und bleiben deshalb außerhalb des Laufes.
func currentRunMove() (string, []event.Rel) {
	run := strings.TrimPrefix(os.Getenv("GEWERK_RUN"), "run-")
	if run == "" {
		return "", nil
	}
	return run, []event.Rel{{Object: event.RunObj(run), Qualifier: "run"}}
}

// relFor baut die Relationen, die jedes task-bezogene Event trägt.
//
// §4.4: die Board-Spalte ist kein Objekt, sondern ein Attribut von task. Der
// Qualifier `subject` bezeichnet die Aufgabe, um die es geht — bewusst
// getrennt von `charged_to`, das §4.5 für Kostenzurechnung vorsieht.
func relFor(id string, actor Actor) []event.Rel {
	rel := []event.Rel{{Object: event.TaskObj(id), Qualifier: "subject"}}
	if actor.Role != "" {
		rel = append(rel, event.Rel{Object: event.RoleObj(actor.Role), Qualifier: "acting_as"})
	}
	return rel
}

func relPath(root, p string) string {
	if r, err := filepath.Rel(root, p); err == nil {
		return r
	}
	return p
}

func defaultBody() string {
	// §4.8: die Datei wächst abschnittsweise. Angelegt wird nur, was ein
	// Mensch beim Anlegen füllt.
	return "\n## Beschreibung\n\n\n## Akzeptanzkriterien\n\n- [ ] \n"
}

// AsError verpackt einen beliebigen Fehler in die Envelope-Form (§5.2).
func AsError(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return &Error{Code: CodeInternal, Message: err.Error()}
}

// brokenError macht aus dem Fehler eines Gates die Antwort an den Aufrufer.
//
// Ein Fehler, der schon einen eigenen Code trägt — etwa ein erschöpftes
// Budget —, behält ihn. Sonst stünde dort „das Gate ist fehlerhaft", und
// jemand suchte einen Defekt, wo eine Entscheidung fällig ist.
func brokenError(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return &Error{Code: CodeGateBroken, Message: err.Error(),
		Hint: "das Gate selbst ist fehlerhaft, nicht die Aufgabe"}
}

// codeWorkspace ist der Stand, über den Gates und Richter urteilen.
//
// Ohne Isolation die Wurzel. Mit Isolation übergibt ein Agent aus seinem
// Worktree heraus, und der Runner hat GEWERK_WORKSPACE gesetzt (ADR 0013).
// Angenommen wird der Wert nur, wenn er im Projekt liegt — die Config lässt
// Worktrees ohnehin nur dort zu. Ein beliebiges Verzeichnis aus der Umgebung
// wäre ein Weg, ein `cmd`-Gate woanders laufen zu lassen als dort, wo
// gearbeitet wurde.
func (p *Project) codeWorkspace() string {
	ws := os.Getenv("GEWERK_WORKSPACE")
	if ws != "" {
		ws = filepath.Clean(ws)
		if st, err := os.Stat(ws); err != nil || !st.IsDir() {
			return p.Root
		}
		if ws == p.Root || strings.HasPrefix(ws, p.Root+string(filepath.Separator)) {
			return ws
		}
		return p.Root
	}
	// Neu (ADR 0036): die Registry-Verknüpfung eines zentralen Projekts.
	// Sie wurde vom Nutzer selbst über `project create --workspace`
	// angelegt und ist damit eine andere Vertrauensstufe als eine
	// Prozessumgebung — der Code darf hier außerhalb der Projektwurzel
	// liegen, sonst wäre die Verknüpfung wertlos. Fehlt sie oder ist das
	// Verzeichnis zwischenzeitlich weg, bleibt es beim bisherigen
	// Verhalten: die Projektwurzel.
	if linked := workspace.WorkspaceFor(p.Root); linked != "" {
		if st, err := os.Stat(linked); err == nil && st.IsDir() {
			return linked
		}
	}
	return p.Root
}
