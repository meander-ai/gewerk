package registry

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/projection"
	"github.com/meander-ai/gewerk/internal/sprint"
)

// sprintOpen sagt, ob ein Sprint offen ist: nicht geschlossen und nicht alles
// im Endzustand. Ein Sprint ohne Aufgaben ist offen — er ist gerade erst
// angelegt. Eine Aufgabe, die das Board nicht kennt, ist nicht fertig.
func sprintOpen(b *projection.Board, cfg *config.Config, s *sprint.Sprint) bool {
	if s.Closed {
		return false
	}
	if len(s.Tasks) == 0 {
		return true
	}
	for _, id := range s.Tasks {
		if t, ok := b.Task(id); !ok || t.State != cfg.Board.End {
			return true
		}
	}
	return false
}

// loadSprint lädt einen Sprint und übersetzt Fehler in Handlungsanweisungen.
func loadSprint(c *Ctx, name string) (*sprint.Sprint, error) {
	s, err := sprint.Load(c.Root, name)
	switch {
	case err == nil:
		return s, nil
	case errors.Is(err, sprint.ErrName):
		return nil, &engine.Error{Code: engine.CodeSprintInvalid, Message: err.Error()}
	case errors.Is(err, os.ErrNotExist):
		return nil, &engine.Error{Code: engine.CodeNoSuchSprint,
			Message: fmt.Sprintf("kein Sprint %q", name),
			Hint:    "`gewerk sprint list` zeigt die vorhandenen, `gewerk sprint create` legt einen an"}
	}
	return nil, err
}

func sprintInvalid(format string, a ...any) *engine.Error {
	return &engine.Error{Code: engine.CodeSprintInvalid, Message: fmt.Sprintf(format, a...)}
}

// setSprintValues übernimmt die Flags, die gesetzt sind; ein leerer Wert
// setzt zurück.
func setSprintValues(s *sprint.Sprint, a Args) error {
	var err error
	if v, ok := a["retries"]; ok {
		if s.Retries, err = parseOptInt("retries", v); err != nil {
			return err
		}
	}
	if v, ok := a["parallel"]; ok {
		if s.Parallel, err = parseOptInt("parallel", v); err != nil {
			return err
		}
	}
	if v, ok := a["budget"]; ok {
		s.Budget = nil
		if v != "" {
			f, perr := strconv.ParseFloat(v, 64)
			if perr != nil {
				return sprintInvalid("budget: %q ist keine Zahl", v)
			}
			s.Budget = &f
		}
	}
	if v, ok := a["start"]; ok {
		s.Start = v
	}
	if v, ok := a["end"]; ok {
		s.End = v
	}
	if v, ok := a["note"]; ok {
		s.Note = v
	}
	if err := s.Check(); err != nil {
		return &engine.Error{Code: engine.CodeSprintInvalid, Message: err.Error()}
	}
	return nil
}

func parseOptInt(name, v string) (*int, error) {
	if v == "" {
		return nil, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return nil, sprintInvalid("%s: %q ist keine ganze Zahl", name, v)
	}
	return &n, nil
}

func sprintCreate(c *Ctx, a Args) (any, error) {
	name := a.Str("name")
	p, err := sprint.Path(c.Root, name)
	if err != nil {
		return nil, &engine.Error{Code: engine.CodeSprintInvalid, Message: err.Error()}
	}
	if _, err := os.Stat(p); err == nil {
		return nil, &engine.Error{Code: engine.CodeSprintExists,
			Message: fmt.Sprintf("Sprint %q gibt es schon", name),
			Hint:    "`gewerk sprint set` ändert die Werte, `gewerk sprint add` fügt Aufgaben hinzu"}
	}
	s := &sprint.Sprint{Name: name, Tasks: []string{}}
	if err := setSprintValues(s, a); err != nil {
		return nil, err
	}
	return s, s.Save(c.Root)
}

func sprintAdd(c *Ctx, a Args) (any, error) {
	s, err := loadSprint(c, a.Str("name"))
	if err != nil {
		return nil, err
	}
	id, before := a.Str("task"), a.Str("before")
	if s.Closed {
		return nil, &engine.Error{Code: engine.CodeSprintInvalid,
			Message: fmt.Sprintf("Sprint %q ist geschlossen", s.Name),
			Hint:    "für neue Aufgaben einen neuen Sprint anlegen"}
	}
	b, err := c.Project.Board()
	if err != nil {
		return nil, err
	}
	if _, ok := b.Task(id); !ok {
		return nil, &engine.Error{Code: engine.CodeNoSuchTask,
			Message: fmt.Sprintf("keine Aufgabe %q", id),
			Hint:    "`gewerk task list` zeigt die Aufgaben"}
	}
	if slices.Contains(s.Tasks, id) {
		return nil, sprintInvalid("Aufgabe %s steht schon in Sprint %q", id, s.Name)
	}
	at := len(s.Tasks)
	if before != "" {
		if at = slices.Index(s.Tasks, before); at < 0 {
			return nil, sprintInvalid("--before %s: die Aufgabe steht nicht in Sprint %q", before, s.Name)
		}
	}
	others, err := sprint.List(c.Root)
	if err != nil {
		return nil, err
	}
	for _, o := range others {
		if o.Name != s.Name && slices.Contains(o.Tasks, id) && sprintOpen(b, c.Project.Config, o) {
			return nil, &engine.Error{Code: engine.CodeTaskInSprint,
				Message: fmt.Sprintf("Aufgabe %s steht schon im offenen Sprint %q", id, o.Name),
				Hint:    fmt.Sprintf("erst `gewerk sprint remove %s %s` oder den Sprint schließen", o.Name, id)}
		}
	}
	s.Tasks = slices.Insert(s.Tasks, at, id)
	return s, s.Save(c.Root)
}

// Ob eine Schleife läuft, prüft Task 4 hier, bevor etwas herausgenommen wird.
func sprintRemove(c *Ctx, a Args) (any, error) {
	s, err := loadSprint(c, a.Str("name"))
	if err != nil {
		return nil, err
	}
	i := slices.Index(s.Tasks, a.Str("task"))
	if i < 0 {
		return nil, sprintInvalid("Aufgabe %s steht nicht in Sprint %q", a.Str("task"), s.Name)
	}
	s.Tasks = slices.Delete(s.Tasks, i, i+1)
	return s, s.Save(c.Root)
}

func sprintSet(c *Ctx, a Args) (any, error) {
	s, err := loadSprint(c, a.Str("name"))
	if err != nil {
		return nil, err
	}
	if err := setSprintValues(s, a); err != nil {
		return nil, err
	}
	return s, s.Save(c.Root)
}

// sprintClose schließt den Sprint. Zurückstellungen, die dann noch offen sind,
// enden mit dem Grund `geschlossen`: ohne Sprint gibt es nichts, wofür eine
// Aufgabe zurückgestellt bleiben könnte.
func sprintClose(c *Ctx, a Args) (any, error) {
	s, err := loadSprint(c, a.Str("name"))
	if err != nil {
		return nil, err
	}
	if s.Closed {
		return nil, sprintInvalid("Sprint %q ist schon geschlossen", s.Name)
	}
	evs, err := c.Project.Events.All()
	if err != nil {
		return nil, err
	}
	// Die Reihenfolge der ersten Zurückstellung ist für die Ausgabe stabil.
	// Ob sie noch offen ist, wird später aus dem gesamten Log bestimmt:
	// auch ein menschlicher Zug ohne eigenes task_undeferred-Ereignis beendet
	// sie (R-C).
	var order []string
	seen := map[string]bool{}
	for _, e := range evs {
		if e.Type != event.TypeTaskDeferred || !inSprint(e, s.Name) {
			continue
		}
		id := taskOf(e)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		order = append(order, id)
	}
	s.Closed = true
	if err := s.Save(c.Root); err != nil {
		return nil, err
	}
	for _, id := range order {
		if !deferred(evs, s.Name, id) {
			continue
		}
		if _, err := c.Project.Events.Append(event.TypeTaskUndeferred,
			map[string]any{"sprint": s.Name, "reason": "geschlossen"},
			[]event.Rel{{Object: event.TaskObj(id), Qualifier: "subject"},
				{Object: event.SprintObj(s.Name), Qualifier: "sprint"}}); err != nil {
			return nil, err
		}
	}
	if _, err := c.Project.Events.Append(event.TypeSprintClosed, nil,
		[]event.Rel{{Object: event.SprintObj(s.Name), Qualifier: "subject"}}); err != nil {
		return nil, err
	}
	return s, nil
}

// SprintRow ist eine Zeile der Sprint-Liste. Spätere Aufgaben ergänzen Felder.
type SprintRow struct {
	Name     string   `json:"name"`
	Tasks    int      `json:"tasks"`
	Done     int      `json:"done"` // Aufgaben im Endzustand
	Open     bool     `json:"open"`
	Closed   bool     `json:"closed"`
	Retries  *int     `json:"retries,omitempty"`
	Budget   *float64 `json:"budget,omitempty"`
	Parallel *int     `json:"parallel,omitempty"`
	Start    string   `json:"start,omitempty"`
	End      string   `json:"end,omitempty"`
	Note     string   `json:"note,omitempty"`
}

// SprintListView ist die Antwort von sprint.list.
type SprintListView struct {
	Sprints []SprintRow `json:"sprints"` // nach Name, nie nil
}

func sprintList(c *Ctx, a Args) (any, error) {
	all, err := sprint.List(c.Root)
	if err != nil {
		return nil, err
	}
	b, err := c.Project.Board()
	if err != nil {
		return nil, err
	}
	v := &SprintListView{Sprints: []SprintRow{}}
	for _, s := range all {
		r := SprintRow{Name: s.Name, Tasks: len(s.Tasks), Open: sprintOpen(b, c.Project.Config, s),
			Closed: s.Closed, Retries: s.Retries, Budget: s.Budget, Parallel: s.Parallel,
			Start: s.Start, End: s.End, Note: s.Note}
		for _, id := range s.Tasks {
			if t, ok := b.Task(id); ok && t.State == c.Project.Config.Board.End {
				r.Done++
			}
		}
		v.Sprints = append(v.Sprints, r)
	}
	return v, nil
}

func sprintListHuman(v any) string {
	rows := v.(*SprintListView).Sprints
	if len(rows) == 0 {
		return "keine Sprints\n"
	}
	var b strings.Builder
	for _, r := range rows {
		status := "offen"
		switch {
		case r.Closed:
			status = "geschlossen"
		case !r.Open:
			status = "fertig"
		}
		fmt.Fprintf(&b, "%-20s %-12s %d von %d fertig\n", r.Name, status, r.Done, r.Tasks)
	}
	return b.String()
}

func sprintHuman(v any) string {
	s := v.(*sprint.Sprint)
	return fmt.Sprintf("Sprint %s: %s\n", s.Name, zahlwort(len(s.Tasks), "eine Aufgabe", "%d Aufgaben"))
}

// sprintValueArgs sind die Flags, die create und set gemeinsam haben.
func sprintValueArgs(verb string) []Arg {
	reset := ""
	if verb == "set" {
		reset = " (leer: zurücksetzen)"
	}
	return []Arg{
		{Name: "retries", Type: TypeStr, Desc: "Versuche je Aufgabe, mindestens 1" + reset},
		{Name: "budget", Type: TypeStr, Desc: "Kostenlimit des Laufs, größer als 0" + reset},
		{Name: "parallel", Type: TypeStr, Desc: "gleichzeitige Aufgaben, mindestens 1" + reset},
		{Name: "start", Type: TypeStr, Desc: "Beginn als Datum, nur zur Anzeige" + reset},
		{Name: "end", Type: TypeStr, Desc: "Ende als Datum, nur zur Anzeige" + reset},
		{Name: "note", Type: TypeStr, Desc: "Notiz" + reset},
	}
}

func init() {
	nameArg := Arg{Name: "name", Type: TypeStr, Required: true, Desc: "Name des Sprints, a-z, 0-9 und -"}
	taskArg := Arg{Name: "task", Type: TypeTaskRef, Required: true, Desc: "Kennung der Aufgabe"}
	commands = append(commands,
		Command{Name: "sprint.create", Summary: "legt einen Sprint an",
			Args:         append([]Arg{nameArg}, sprintValueArgs("create")...),
			NeedsProject: true, Effect: sprintCreate, Human: sprintHuman},
		Command{Name: "sprint.add", Summary: "hängt eine Aufgabe an einen Sprint (oder vor eine andere)",
			Args: []Arg{nameArg, taskArg,
				{Name: "before", Type: TypeTaskRef, Desc: "vor dieser Aufgabe einfügen"}},
			NeedsProject: true, Effect: sprintAdd, Human: sprintHuman},
		Command{Name: "sprint.remove", Summary: "nimmt eine Aufgabe aus einem Sprint",
			Args:         []Arg{nameArg, taskArg},
			NeedsProject: true, Effect: sprintRemove, Human: sprintHuman},
		Command{Name: "sprint.set", Summary: "ändert die Werte eines Sprints",
			Args:         append([]Arg{nameArg}, sprintValueArgs("set")...),
			NeedsProject: true, Effect: sprintSet, Human: sprintHuman},
		Command{Name: "sprint.close", Summary: "schließt einen Sprint und beendet seine Zurückstellungen",
			Args:         []Arg{nameArg},
			NeedsProject: true, Effect: sprintClose, Human: sprintHuman},
		Command{Name: "sprint.list", Summary: "listet die Sprints mit Kurzstatus",
			NeedsProject: true, Effect: sprintList, Human: sprintListHuman},
	)
}
