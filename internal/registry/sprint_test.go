package registry

import (
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/sprint"
)

// sprintCtx öffnet ein Projekt mit den Aufgaben 1 bis 3.
func sprintCtx(t *testing.T) *Ctx {
	t.Helper()
	c := histOpen(t)
	for _, id := range []string{"2", "3"} {
		if _, err := c.Project.Create(id, "Aufgabe "+id, engine.Human()); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

func mustDo(t *testing.T, c *Ctx, name string, a Args) {
	t.Helper()
	cmd, _ := Lookup(name)
	if _, err := cmd.Effect(c, a); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

func doErr(t *testing.T, c *Ctx, name string, a Args) *engine.Error {
	t.Helper()
	cmd, _ := Lookup(name)
	_, err := cmd.Effect(c, a)
	e, ok := err.(*engine.Error)
	if !ok {
		t.Fatalf("%s: erwartet engine.Error, bekam %v", name, err)
	}
	return e
}

func tasksOf(t *testing.T, c *Ctx, name string) []string {
	t.Helper()
	s, err := sprint.Load(c.Root, name)
	if err != nil {
		t.Fatal(err)
	}
	return s.Tasks
}

func TestSprintAddReihenfolge(t *testing.T) {
	c := sprintCtx(t)
	mustDo(t, c, "sprint.create", Args{"name": "s1"})
	mustDo(t, c, "sprint.add", Args{"name": "s1", "task": "3"})
	mustDo(t, c, "sprint.add", Args{"name": "s1", "task": "1"})
	mustDo(t, c, "sprint.add", Args{"name": "s1", "task": "2", "before": "1"})
	if got := tasksOf(t, c, "s1"); !reflect.DeepEqual(got, []string{"3", "2", "1"}) {
		t.Fatalf("%v", got)
	}
	mustDo(t, c, "sprint.remove", Args{"name": "s1", "task": "2"})
	if got := tasksOf(t, c, "s1"); !reflect.DeepEqual(got, []string{"3", "1"}) {
		t.Fatalf("%v", got)
	}
	if e := doErr(t, c, "sprint.create", Args{"name": "s1"}); e.Code != engine.CodeSprintExists {
		t.Fatalf("%v", e)
	}
}

func TestSprintAddUnbekannteAufgabe(t *testing.T) {
	c := sprintCtx(t)
	mustDo(t, c, "sprint.create", Args{"name": "s1"})
	if e := doErr(t, c, "sprint.add", Args{"name": "s1", "task": "99"}); e.Code != engine.CodeNoSuchTask {
		t.Fatalf("%v", e)
	}
	if got := tasksOf(t, c, "s1"); len(got) != 0 {
		t.Fatalf("%v", got)
	}
}

func TestAufgabeNurInEinemOffenenSprint(t *testing.T) {
	c := sprintCtx(t)
	mustDo(t, c, "sprint.create", Args{"name": "s1"})
	mustDo(t, c, "sprint.create", Args{"name": "s2"})
	mustDo(t, c, "sprint.add", Args{"name": "s1", "task": "1"})
	e := doErr(t, c, "sprint.add", Args{"name": "s2", "task": "1"})
	if !strings.Contains(e.Message, "s1") {
		t.Fatalf("Meldung nennt s1 nicht: %v", e)
	}
	mustDo(t, c, "sprint.close", Args{"name": "s1"})
	mustDo(t, c, "sprint.add", Args{"name": "s2", "task": "1"})
}

func TestGleichzeitigesAddErlaubtNurEinenOffenenSprint(t *testing.T) {
	c := sprintCtx(t)
	mustDo(t, c, "sprint.create", Args{"name": "s1"})
	mustDo(t, c, "sprint.create", Args{"name": "s2"})
	cmd, _ := Lookup("sprint.add")
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, name := range []string{"s1", "s2"} {
		wg.Add(1)
		go func(name string) {
			defer wg.Done()
			_, err := cmd.Effect(c, Args{"name": name, "task": "1"})
			errs <- err
		}(name)
	}
	wg.Wait()
	close(errs)
	succeeded, failed := 0, 0
	for err := range errs {
		if err == nil {
			succeeded++
		} else {
			failed++
			if e, ok := err.(*engine.Error); !ok || e.Code != engine.CodeTaskInSprint {
				t.Fatalf("unerwarteter Fehler: %v", err)
			}
		}
	}
	if succeeded != 1 || failed != 1 {
		t.Fatalf("Erfolge=%d Fehler=%d", succeeded, failed)
	}
	memberships := 0
	for _, name := range []string{"s1", "s2"} {
		s, err := sprint.Load(c.Root, name)
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(s.Tasks, "1") {
			memberships++
		}
	}
	if memberships != 1 {
		t.Fatalf("Aufgabe in %d offenen Sprints", memberships)
	}
}

func TestSprintIstFertigWennAllesDone(t *testing.T) {
	c := sprintCtx(t)
	mustDo(t, c, "sprint.create", Args{"name": "s1"})
	mustDo(t, c, "sprint.create", Args{"name": "s2"})
	mustDo(t, c, "sprint.add", Args{"name": "s1", "task": "1"})
	s, _ := sprint.Load(c.Root, "s1")
	b, _ := c.Project.Board()
	if !sprintOpen(b, c.Project.Config, s) {
		t.Fatal("frischer Sprint gilt nicht als offen")
	}
	end := c.Project.Config.Board.End
	if _, err := c.Project.Events.Append(event.TypeTaskMoved, map[string]any{"to": end},
		[]event.Rel{{Object: event.TaskObj("1"), Qualifier: "subject"}}); err != nil {
		t.Fatal(err)
	}
	b, _ = c.Project.Board()
	if sprintOpen(b, c.Project.Config, s) {
		t.Fatal("Sprint mit lauter fertigen Aufgaben gilt als offen")
	}
	// Ohne close darf die Aufgabe in einen anderen Sprint.
	mustDo(t, c, "sprint.add", Args{"name": "s2", "task": "1"})
	// Ein leerer Sprint ist offen.
	e, _ := sprint.Load(c.Root, "s1")
	e.Tasks = nil
	if !sprintOpen(b, c.Project.Config, e) {
		t.Fatal("leerer Sprint gilt nicht als offen")
	}
	e.Closed = true
	if sprintOpen(b, c.Project.Config, e) {
		t.Fatal("geschlossener Sprint gilt als offen")
	}
}

func TestSprintSetSetztZurueck(t *testing.T) {
	c := sprintCtx(t)
	mustDo(t, c, "sprint.create", Args{"name": "s1", "retries": "2", "budget": "5.5", "parallel": "3", "note": "x", "start": "2026-12-01"})
	s, _ := sprint.Load(c.Root, "s1")
	if s.Retries == nil || *s.Retries != 2 || *s.Budget != 5.5 || *s.Parallel != 3 || s.Note != "x" || s.Start != "2026-12-01" {
		t.Fatalf("%+v", s)
	}
	mustDo(t, c, "sprint.set", Args{"name": "s1", "retries": "", "note": "", "budget": "7"})
	s, _ = sprint.Load(c.Root, "s1")
	if s.Retries != nil || s.Note != "" || *s.Budget != 7 || *s.Parallel != 3 || s.Start != "2026-12-01" {
		t.Fatalf("%+v", s)
	}
	if e := doErr(t, c, "sprint.set", Args{"name": "s1", "retries": "0"}); e.Code != engine.CodeSprintInvalid {
		t.Fatalf("%v", e)
	}
	if e := doErr(t, c, "sprint.set", Args{"name": "s1", "parallel": "abc"}); e.Code != engine.CodeSprintInvalid {
		t.Fatalf("%v", e)
	}
	if e := doErr(t, c, "sprint.set", Args{"name": "nope"}); e.Code != engine.CodeNoSuchSprint {
		t.Fatalf("%v", e)
	}
}

func TestSprintCloseBeendetZurueckstellungen(t *testing.T) {
	c := sprintCtx(t)
	mustDo(t, c, "sprint.create", Args{"name": "s1"})
	mustDo(t, c, "sprint.add", Args{"name": "s1", "task": "1"})
	mustDo(t, c, "sprint.add", Args{"name": "s1", "task": "2"})
	rels := func(task string) []event.Rel {
		return []event.Rel{{Object: event.TaskObj(task), Qualifier: "subject"}, {Object: event.SprintObj("s1"), Qualifier: "sprint"}}
	}
	for _, id := range []string{"1", "2"} {
		if _, err := c.Project.Events.Append(event.TypeTaskDeferred, map[string]any{"sprint": "s1", "attempts": 3}, rels(id)); err != nil {
			t.Fatal(err)
		}
	}
	// Aufgabe 2 ist schon wieder dabei.
	if _, err := c.Project.Events.Append(event.TypeTaskUndeferred, map[string]any{"sprint": "s1", "reason": "retry"}, rels("2")); err != nil {
		t.Fatal(err)
	}
	mustDo(t, c, "sprint.close", Args{"name": "s1"})
	evs, _ := c.Project.Events.All()
	var undef, closed []event.Event
	for _, e := range evs {
		switch e.Type {
		case event.TypeTaskUndeferred:
			if attrStr(e, "reason") == "geschlossen" {
				undef = append(undef, e)
			}
		case event.TypeSprintClosed:
			closed = append(closed, e)
		}
	}
	if len(undef) != 1 || taskOf(undef[0]) != "1" || len(closed) != 1 {
		t.Fatalf("undeferred %v, closed %v", undef, closed)
	}
	if s, _ := sprint.Load(c.Root, "s1"); !s.Closed {
		t.Fatal("nicht geschlossen")
	}
	// Ein erneuter Aufruf vollendet nichts doppelt.
	mustDo(t, c, "sprint.close", Args{"name": "s1"})
	evs, _ = c.Project.Events.All()
	if countType(evs, event.TypeSprintClosed) != 1 || countType(evs, event.TypeTaskUndeferred) != 2 {
		t.Fatalf("idempotenter Close dupliziert Events: %+v", evs)
	}
}

func TestSprintCloseRecoverNachDateispeicherung(t *testing.T) {
	c := sprintCtx(t)
	mustDo(t, c, "sprint.create", Args{"name": "s1"})
	mustDo(t, c, "sprint.add", Args{"name": "s1", "task": "1"})
	rel := []event.Rel{
		{Object: event.TaskObj("1"), Qualifier: "subject"},
		{Object: event.SprintObj("s1"), Qualifier: "sprint"},
	}
	if _, err := c.Project.Events.Append(event.TypeTaskDeferred,
		map[string]any{"sprint": "s1", "attempts": 3}, rel); err != nil {
		t.Fatal(err)
	}
	// Simuliert den Absturz nach Closed=true, aber vor den Log-Ereignissen.
	s, err := sprint.Load(c.Root, "s1")
	if err != nil {
		t.Fatal(err)
	}
	s.Closed = true
	if err := s.Save(c.Root); err != nil {
		t.Fatal(err)
	}
	mustDo(t, c, "sprint.close", Args{"name": "s1"})
	evs := allEvents(t, c)
	if countType(evs, event.TypeTaskUndeferred) != 1 || countType(evs, event.TypeSprintClosed) != 1 {
		t.Fatalf("Close nicht vollendet: %+v", evs)
	}
}

func TestLogClosedSchliesstBeiOffenerDatei(t *testing.T) {
	c := sprintCtx(t)
	mustDo(t, c, "sprint.create", Args{"name": "s1"})
	mustDo(t, c, "sprint.create", Args{"name": "s2"})
	mustDo(t, c, "sprint.add", Args{"name": "s1", "task": "1"})
	if _, err := c.Project.Events.Append(event.TypeSprintClosed, nil,
		[]event.Rel{{Object: event.SprintObj("s1"), Qualifier: "subject"}}); err != nil {
		t.Fatal(err)
	}
	// Das Log gewinnt: die Aufgabe darf in den anderen Sprint, der alte
	// Sprint ist für Runs geschlossen.
	mustDo(t, c, "sprint.add", Args{"name": "s2", "task": "1"})
	if e := doErr(t, c, "sprint.run", Args{"name": "s1"}); e.Code != engine.CodeSprintInvalid {
		t.Fatalf("Log-geschlossener Sprint läuft: %v", e)
	}
	mustDo(t, c, "sprint.close", Args{"name": "s1"})
	raw, err := sprint.Load(c.Root, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if !raw.Closed {
		t.Fatal("Close hat die offene Datei nicht repariert")
	}
}

func TestSprintCloseBeendetKeineZurueckstellungNachMenschlichemZug(t *testing.T) {
	c := sprintCtx(t)
	mustDo(t, c, "sprint.create", Args{"name": "s1"})
	mustDo(t, c, "sprint.add", Args{"name": "s1", "task": "1"})
	rel := []event.Rel{
		{Object: event.TaskObj("1"), Qualifier: "subject"},
		{Object: event.SprintObj("s1"), Qualifier: "sprint"},
	}
	if _, err := c.Project.Events.Append(event.TypeTaskDeferred,
		map[string]any{"sprint": "s1", "attempts": 3}, rel); err != nil {
		t.Fatal(err)
	}
	// Ein menschlicher Zug beendet die Zurückstellung bereits, ohne dass
	// sprint retry oder ein anderes Kommando dazwischenliegt.
	if _, err := c.Project.Events.Append(event.TypeTaskMoved,
		map[string]any{"from": "backlog", "to": "ready", "actor": "human"},
		[]event.Rel{{Object: event.TaskObj("1"), Qualifier: "subject"}}); err != nil {
		t.Fatal(err)
	}
	mustDo(t, c, "sprint.close", Args{"name": "s1"})
	for _, e := range allEvents(t, c) {
		if e.Type == event.TypeTaskUndeferred && attrStr(e, "reason") == "geschlossen" {
			t.Fatalf("nach menschlichem Zug zusätzlich beendet: %+v", e)
		}
	}
}

func TestSprintList(t *testing.T) {
	c := sprintCtx(t)
	mustDo(t, c, "sprint.create", Args{"name": "s1"})
	mustDo(t, c, "sprint.add", Args{"name": "s1", "task": "1"})
	cmd, _ := Lookup("sprint.list")
	v, err := cmd.Effect(c, Args{})
	if err != nil {
		t.Fatal(err)
	}
	rows := v.(*SprintListView).Sprints
	if len(rows) != 1 || rows[0].Name != "s1" || rows[0].Tasks != 1 || !rows[0].Open || rows[0].Done != 0 {
		t.Fatalf("%+v", rows)
	}
	if !strings.Contains(cmd.Human(v), "s1") {
		t.Fatal(cmd.Human(v))
	}
}
