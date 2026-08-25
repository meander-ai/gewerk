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
	"time"

	"github.com/easyt1ger/gewerk/internal/brand"
	"github.com/easyt1ger/gewerk/internal/config"
	"github.com/easyt1ger/gewerk/internal/event"
	"github.com/easyt1ger/gewerk/internal/gate"
	"github.com/easyt1ger/gewerk/internal/projection"
	"github.com/easyt1ger/gewerk/internal/task"
)

// Fehlercodes. §5.2 verlangt "Fehler mit Handlungsanweisung" — der Code ist
// maschinenlesbar, Hint und AllowedNext sagen dem Agenten, was er tun kann.
const (
	CodeNoSuchTask  = "NO_SUCH_TASK"
	CodeNoSuchState = "NO_SUCH_STATE"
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
	CodeGateFailed       = "GATE_FAILED"
	CodeGateBroken       = "GATE_BROKEN"
	CodeRequiresHuman    = "REQUIRES_HUMAN"
	CodeTaskExists       = "TASK_EXISTS"
	CodeNotInitialized   = "NOT_INITIALIZED"
	CodeConfigInvalid    = "CONFIG_INVALID"
	CodeInternal         = "INTERNAL"
)

// Error ist ein Fehler mit Handlungsanweisung (§5.2).
type Error struct {
	Code        string   `json:"code"`
	Message     string   `json:"message"`
	Gate        string   `json:"gate,omitempty"`
	AllowedNext []string `json:"allowed_next,omitempty"`
	Hint        string   `json:"hint,omitempty"`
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
func FindRoot(start string) (string, error) {
	if env := os.Getenv(brand.EnvRoot); env != "" {
		return env, nil
	}
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		if st, err := os.Stat(filepath.Join(dir, brand.Dir)); err == nil && st.IsDir() {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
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
func (p *Project) Board() (*projection.Board, error) {
	evs, err := p.Events.All()
	if err != nil {
		return nil, err
	}
	return projection.Project(evs), nil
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
	if title == "" {
		title = id
	}

	start := p.Config.Board.Start
	if _, err := p.Events.Append(event.TypeTaskCreated,
		map[string]any{"title": title, "state": start, "actor": actor.Name, "source": event.SourceCLI},
		relFor(id, actor)); err != nil {
		return nil, err
	}

	name := id
	if s := task.Slug(title); s != "" && s != id {
		name = id + "-" + s
	}
	t := &task.Task{
		ID:     id,
		Title:  title,
		State:  start,
		Schema: task.SchemaVersion,
		Path:   filepath.Join(p.TasksDir(), name+".md"),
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
}

// Move führt einen Zustandsübergang aus.
//
// Schreibreihenfolge: das Event ist der Punkt, ab dem der Übergang gilt. Der
// Frontmatter-Cache wird danach nachgezogen; schlägt das fehl, ist der
// Übergang trotzdem geschehen und die Datei hinkt hinterher. Genau diesen Fall
// sieht §6 vor — er wird als Abweichung gemeldet und später von `reconcile`
// aufgesogen. Andersherum entstünde ein Zustand im Frontmatter, den das Log
// nie gesehen hat, und das wäre die Invariante 2 auf den Kopf gestellt.
func (p *Project) Move(id, to, note string, actor Actor) (*MoveResult, error) {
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
	if !p.Config.HasState(to) {
		return nil, &Error{
			Code:        CodeNoSuchState,
			Message:     fmt.Sprintf("%q ist keine Spalte dieses Boards", to),
			AllowedNext: p.Config.AllowedNext(cur.State),
			Hint:        "board.states in " + config.Path(p.Root),
		}
	}
	tr, ok := p.Config.Transition(cur.State, to)
	if !ok {
		return nil, &Error{
			Code:        CodeNoSuchTransition,
			Message:     fmt.Sprintf("kein Übergang von %q nach %q", cur.State, to),
			AllowedNext: p.Config.AllowedNext(cur.State),
			Hint:        "erlaubte Ziele stehen in allowed_next",
		}
	}
	if tr.RequireHuman && !actor.IsHuman() {
		return nil, &Error{
			Code:    CodeRequiresHuman,
			Message: fmt.Sprintf("der Übergang %s -> %s ist Menschen vorbehalten", cur.State, to),
			Hint:    "ein Mensch muss diesen Übergang auslösen",
		}
	}

	// Die Task-Datei wird für die Gate-Eingabe gebraucht; ihr Fehlen ist kein
	// Grund, den Übergang zu verweigern — das Log ist die Wahrheit.
	t, loadErr := task.Find(p.TasksDir(), id)

	// Abweichung früh festhalten, vor den Gates.
	//
	// Zwei Gründe für diese Stelle. Erstens beschreibt das Ereignis den
	// Zustand *vor* dem Zug; danach geschrieben verwiese es auf eine Spalte,
	// in der die Aufgabe nicht mehr steht. Zweitens ist die Abweichung auch
	// dann geschehen, wenn ein Gate den Übergang gleich ablehnt — die
	// Kennzahl aus §6 soll nicht davon abhängen, ob der Zug gelang.
	drift := ""
	if loadErr == nil && t.State != cur.State {
		drift = fmt.Sprintf("frontmatter stand auf %q, das Log auf %q — Frontmatter folgt dem Log", t.State, cur.State)
		if _, err := p.Events.Append(event.TypeDriftDetected, map[string]any{
			"cached": t.State, "actual": cur.State,
			"actor": actor.Name, "source": event.SourceManualEdit,
		}, relFor(id, actor)); err != nil {
			fmt.Fprintf(os.Stderr, "warnung: abweichung nicht protokolliert: %v\n", err)
		}
	}

	res := &MoveResult{Task: id, From: cur.State, To: to}
	req := gate.Request{From: cur.State, To: to, Workspace: p.Root, Transition: *tr}
	if t != nil {
		req.Task = map[string]any{
			"id": t.ID, "title": t.Title, "state": cur.State,
			"path": relPath(p.Root, t.Path), "kb": t.KB, "meta": t.Meta,
			"artifacts": relPath(p.Root, ArtifactDir(p.TasksDir(), id)),
		}
	} else {
		req.Task = map[string]any{"id": id, "state": cur.State,
			"artifacts": relPath(p.Root, ArtifactDir(p.TasksDir(), id))}
	}
	if tail, err := p.Events.Tail(gate.TailSize); err == nil {
		req.EventLogTail = tail
	}

	for _, g := range tr.Gates {
		gr, err := gate.Run(g, req)
		if err != nil {
			// Das Gate selbst ist kaputt (§4.3). Das ist etwas anderes als
			// ein Urteil und wird auch anders gemeldet.
			p.logGate(id, g.ID(), cur.State, to, false, "gate defekt: "+err.Error(), nil, actor)
			return nil, &Error{Code: CodeGateBroken, Message: err.Error(), Gate: g.ID(),
				Hint: "das Gate selbst ist fehlerhaft, nicht die Aufgabe"}
		}
		res.Gates = append(res.Gates, gr)
		p.logGate(id, g.ID(), cur.State, to, gr.Pass, gr.Reason, gr.Evidence, actor)
		if !gr.Pass {
			return nil, &Error{
				Code:        CodeGateFailed,
				Message:     fmt.Sprintf("gate %q hat den Übergang %s -> %s abgelehnt: %s", g.ID(), cur.State, to, gr.Reason),
				Gate:        g.ID(),
				AllowedNext: allowedExcept(p.Config, cur.State, to),
				Hint:        "Ursache beheben und erneut versuchen; die Aufgabe bleibt in " + cur.State,
			}
		}
	}

	attrs := map[string]any{"from": cur.State, "to": to, "actor": actor.Name, "source": event.SourceCLI}
	if note != "" {
		attrs["note"] = note
	}
	if tr.Assign != "" {
		attrs["assign"] = tr.Assign
	}
	rel := relFor(id, actor)
	if tr.Assign != "" {
		rel = append(rel, event.Rel{Object: event.RoleObj(tr.Assign), Qualifier: "assigned_to"})
	}
	// Erst das Log, dann der Cache. Andersherum entstünde bei einem Fehler
	// dazwischen ein Zustand im Frontmatter, den das Log nie gesehen hat.
	ev, err := p.Events.Append(event.TypeTaskMoved, attrs, rel)
	if err != nil {
		return nil, err
	}
	res.Event = ev.ID

	if loadErr != nil {
		res.Drift = fmt.Sprintf("keine Task-Datei zu %s gefunden: %v", id, loadErr)
		return res, nil
	}
	// §6: Handedits werden nicht bekämpft, sondern gemeldet. Das Aufsaugen
	// per `reconcile` ist ein eigener Meilenstein; festgehalten ist die
	// Abweichung oben bereits als Ereignis.
	res.Drift = drift
	t.State = to
	if err := t.Save(); err != nil {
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
