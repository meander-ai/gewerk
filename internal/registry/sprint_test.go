package registry

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/pricing"
	"github.com/meander-ai/gewerk/internal/projectlock"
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

func TestSprintCloseRecoverNachLogVorDatei(t *testing.T) {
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
	// Simuliert den Absturz direkt nach sprint_closed, bevor die
	// Zurückstellung beendet wurde: Das Log trägt closed, die Datei ist
	// noch offen, die Zurückstellung steht noch. Der Sprint gilt als
	// geschlossen; der erneute Close beendet die Zurückstellung und
	// repariert die Datei, ohne closed zu duplizieren.
	if _, err := c.Project.Events.Append(event.TypeSprintClosed, nil,
		[]event.Rel{{Object: event.SprintObj("s1"), Qualifier: "subject"}}); err != nil {
		t.Fatal(err)
	}
	mustDo(t, c, "sprint.close", Args{"name": "s1"})
	evs := allEvents(t, c)
	if countType(evs, event.TypeTaskUndeferred) != 1 || countType(evs, event.TypeSprintClosed) != 1 {
		t.Fatalf("Close nicht vollendet oder dupliziert: %+v", evs)
	}
	var undeferred event.Event
	for _, e := range evs {
		if e.Type == event.TypeTaskUndeferred {
			undeferred = e
		}
	}
	if attrStr(undeferred, "reason") != "geschlossen" || taskOf(undeferred) != "1" {
		t.Fatalf("undeferred: %+v", undeferred)
	}
	s, err := sprint.Load(c.Root, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if !s.Closed {
		t.Fatal("Close hat die offene Datei nicht repariert")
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

// === Task 4: Start, Halt, Wiederaufnahme und der Stand eines Sprints ===

// doValue ruft ein Kommando auf und liefert sein Ergebnis.
func doValue(t *testing.T, c *Ctx, name string, a Args) any {
	t.Helper()
	cmd, _ := Lookup(name)
	v, err := cmd.Effect(c, a)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return v
}

// mockSpawnLoop ersetzt spawnLoop durch eine Attrappe, die die Sperre der
// Schleife hält — wie die echte Schleife es mit flock täte. Die Sperre bleibt
// bis zum Ende des Tests gehalten.
func mockSpawnLoop(t *testing.T) {
	t.Helper()
	old := spawnLoop
	spawnLoop = func(root, name string) (int, error) {
		unlock, err := lockSprint(root, name)
		if err != nil {
			return 0, err
		}
		t.Cleanup(unlock)
		return os.Getpid(), nil
	}
	t.Cleanup(func() { spawnLoop = old })
}

// appendAttempt schreibt einen sprint_attempt so, wie die Schleife ihn
// schreiben würde.
func appendAttempt(t *testing.T, c *Ctx, sprintName, id, outcome, from, to string) {
	t.Helper()
	_, err := c.Project.Events.Append(event.TypeSprintAttempt,
		map[string]any{"task": id, "role": "dev", "outcome": outcome, "from": from, "to": to},
		[]event.Rel{{Object: event.TaskObj(id), Qualifier: "subject"},
			{Object: event.SprintObj(sprintName), Qualifier: "sprint"}})
	if err != nil {
		t.Fatal(err)
	}
}

func TestStartStartetEineSchleife(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, nil)
	mockSpawnLoop(t)
	v := doValue(t, c, "sprint.start", Args{"name": "s1"}).(*SprintView)
	if !v.Running || v.PID == 0 {
		t.Fatalf("SprintView nicht laufend: %+v", v)
	}
	if !v.Open {
		t.Fatalf("Sprint nicht offen: %+v", v)
	}
}

func TestStartZweimalNurEine(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, nil)
	mockSpawnLoop(t)
	doValue(t, c, "sprint.start", Args{"name": "s1"})
	if e := doErr(t, c, "sprint.start", Args{"name": "s1"}); e.Code != engine.CodeSprintRunning {
		t.Fatalf("%v", e)
	}
}

func TestStartGeschlossenerSprint(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, nil)
	mustDo(t, c, "sprint.close", Args{"name": "s1"})
	mockSpawnLoop(t)
	if e := doErr(t, c, "sprint.start", Args{"name": "s1"}); e.Code != engine.CodeSprintInvalid {
		t.Fatalf("%v", e)
	}
}

func TestStartAlleFertig(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, nil)
	for _, to := range []string{"doing", "review", "done"} {
		if _, err := c.Project.Move("1", to, "", engine.Human()); err != nil {
			t.Fatal(err)
		}
	}
	mockSpawnLoop(t)
	if e := doErr(t, c, "sprint.start", Args{"name": "s1"}); e.Code != engine.CodeSprintInvalid {
		t.Fatalf("%v", e)
	}
}

func TestStartParallelNurEine(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, nil)
	mockSpawnLoop(t)
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			cmd, _ := Lookup("sprint.start")
			_, err := cmd.Effect(c, Args{"name": "s1"})
			results <- err
		}()
	}
	success, running := 0, 0
	for i := 0; i < 2; i++ {
		err := <-results
		if err == nil {
			success++
		} else if e, ok := err.(*engine.Error); ok && e.Code == engine.CodeSprintRunning {
			running++
		} else {
			t.Fatalf("unerwarteter Fehler: %v", err)
		}
	}
	if success != 1 || running != 1 {
		t.Fatalf("Erfolge=%d SPRINT_RUNNING=%d, erwartet 1/1", success, running)
	}
}

func TestStopLegtHaltedateiAn(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, nil)
	// Ohne laufende Schleife: Hinweis, kein Fehler; die Datei wird gelegt.
	v := doValue(t, c, "sprint.stop", Args{"name": "s1"}).(*StopView)
	if v.Running {
		t.Fatalf("meldet laufende Schleife: %+v", v)
	}
	p, err := sprint.StopPath(c.Root, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("Haltedatei fehlt: %v", err)
	}
	// Mit laufender Schleife wird das gemeldet. Der Mock hält die Sperre,
	// sobald er aufgerufen wird — so wie die echte Schleife es täte.
	mockSpawnLoop(t)
	if _, err := spawnLoop(c.Root, "s1"); err != nil {
		t.Fatal(err)
	}
	v = doValue(t, c, "sprint.stop", Args{"name": "s1"}).(*StopView)
	if !v.Running {
		t.Fatalf("laufende Schleife nicht gemeldet: %+v", v)
	}
}

func TestRetryHebtZurueckstellungAuf(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, Args{"retries": "1"})
	setRunOne(t, func(c *Ctx, id, role, s string) (*engine.RunResult, error) {
		return fakeRun(c, id, role, s, false, nil)
	})
	loopRun(t, c)
	if !deferred(allEvents(t, c), "s1", "1") {
		t.Fatal("Aufgabe nicht zurückgestellt")
	}
	mustDo(t, c, "sprint.retry", Args{"name": "s1", "task": "1"})
	evs := allEvents(t, c)
	if deferred(evs, "s1", "1") {
		t.Fatal("Zurückstellung nicht aufgehoben")
	}
	var last event.Event
	for _, e := range evs {
		if e.Type == event.TypeTaskUndeferred && inSprint(e, "s1") {
			last = e
		}
	}
	if attrStr(last, "reason") != "retry" {
		t.Fatalf("reason %q, erwartet retry", attrStr(last, "reason"))
	}
	if n := attemptsInRow(evs, "s1", "1"); n != 0 {
		t.Fatalf("Versuchszaehler %d, erwartet 0", n)
	}
	// Ein erneuter retry ohne Zurückstellung scheitert.
	if e := doErr(t, c, "sprint.retry", Args{"name": "s1", "task": "1"}); e.Code != engine.CodeSprintInvalid {
		t.Fatalf("%v", e)
	}
}

func TestShowZeigtStatusJeAufgabe(t *testing.T) {
	c := loopCtx(t, humanCfg, 6, Args{"retries": "2"})
	// 1: fertig — bis in den Endzustand bewegt.
	for _, to := range []string{"doing", "done"} {
		if _, err := c.Project.Move("1", to, "", engine.Human()); err != nil {
			t.Fatal(err)
		}
	}
	// 2: zurückgestellt — zwei fehlgeschlagene Versuche und eine Zurückstellung.
	appendAttempt(t, c, "s1", "2", "gescheitert", "backlog", "backlog")
	appendAttempt(t, c, "s1", "2", "gescheitert", "backlog", "backlog")
	if _, err := c.Project.Events.Append(event.TypeTaskDeferred,
		map[string]any{"sprint": "s1", "attempts": 2},
		[]event.Rel{{Object: event.TaskObj("2"), Qualifier: "subject"},
			{Object: event.SprintObj("s1"), Qualifier: "sprint"}}); err != nil {
		t.Fatal(err)
	}
	// 3: wartet auf Mensch — in doing, letzter Versuch wartet.
	if _, err := c.Project.Move("3", "doing", "", engine.Human()); err != nil {
		t.Fatal(err)
	}
	appendAttempt(t, c, "s1", "3", "wartet", "doing", "doing")
	// 4: wartet — in backlog, letzter Versuch wartet (dort führt keine
	// menschenvorbehaltene Vorwärtskante).
	appendAttempt(t, c, "s1", "4", "wartet", "backlog", "backlog")
	// 5: läuft — run_started ohne run_finished.
	rel := []event.Rel{
		{Object: event.RunObj("lauf5"), Qualifier: "subject"},
		{Object: event.TaskObj("5"), Qualifier: "works_on"},
		{Object: event.RoleObj("dev"), Qualifier: "acting_as"},
	}
	if _, err := c.Project.Events.Append(event.TypeRunStarted,
		map[string]any{"role": "dev", "state": "backlog", "sprint": "s1", "actor": "human"}, rel); err != nil {
		t.Fatal(err)
	}
	// 6: bereit — unverändert.
	v := doValue(t, c, "sprint.show", Args{"name": "s1"}).(*SprintView)
	want := map[string]string{"1": "fertig", "2": "zurückgestellt", "3": "wartet auf Mensch",
		"4": "wartet", "5": "läuft", "6": "bereit"}
	if len(v.Tasks) != 6 {
		t.Fatalf("%d Aufgaben in der View: %+v", len(v.Tasks), v.Tasks)
	}
	for _, tv := range v.Tasks {
		if tv.Status != want[tv.Task] {
			t.Errorf("Aufgabe %s: Status %q, erwartet %q", tv.Task, tv.Status, want[tv.Task])
		}
		if tv.Task == "2" && (tv.Attempts != 2 || tv.Retries != 2) {
			t.Errorf("Aufgabe 2: Attempts/Retries %d/%d, erwartet 2/2", tv.Attempts, tv.Retries)
		}
	}
}

func TestShowKosten(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, Args{"budget": "10.0"})
	writePricing(t, c)
	rel := []event.Rel{
		{Object: event.RunObj("k1"), Qualifier: "subject"},
		{Object: event.TaskObj("1"), Qualifier: "works_on"},
		{Object: event.RoleObj("dev"), Qualifier: "acting_as"},
	}
	if _, err := c.Project.Events.Append(event.TypeRunStarted,
		map[string]any{"role": "dev", "state": "backlog", "sprint": "s1", "actor": "human"}, rel); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Project.Events.Append(event.TypeRunFinished,
		map[string]any{"role": "dev", "ok": true}, rel); err != nil {
		t.Fatal(err)
	}
	llmRequest(t, c, "k1", "1", "m-teuer", 2_000_000) // 2 EUR
	v := doValue(t, c, "sprint.show", Args{"name": "s1"}).(*SprintView)
	if !v.CostKnown || v.Cost < 1.99 || v.Cost > 2.01 || v.Currency != "EUR" {
		t.Fatalf("Kosten: %+v", v)
	}
	if len(v.Tasks) != 1 || v.Tasks[0].Cost < 1.99 || v.Tasks[0].Cost > 2.01 {
		t.Fatalf("Aufgabenkosten: %+v", v.Tasks)
	}
	// Ohne Preistabelle: nicht prüfbar, nicht null.
	if err := os.Remove(pricing.Path(c.Root)); err != nil {
		t.Fatal(err)
	}
	v = doValue(t, c, "sprint.show", Args{"name": "s1"}).(*SprintView)
	if v.CostKnown || v.Cost != 0 {
		t.Fatalf("ohne Preistabelle: %+v", v)
	}
}

func TestRemoveWaehrendLauf(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, nil)
	// Die projektweite Schleifen-Sperre wird gehalten: eine Schleife läuft.
	unlock, err := projectlock.TryLoop(c.Root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unlock)
	if e := doErr(t, c, "sprint.remove", Args{"name": "s1", "task": "1"}); e.Code != engine.CodeSprintRunning {
		t.Fatalf("%v", e)
	}
}

func TestSpawnLoopEcht(t *testing.T) {
	if testing.Short() {
		t.Skip("echtes Binary — mit -short übersprungen")
	}
	c := loopCtx(t, loopCfg, 0, nil) // Sprint ohne Aufgaben: die Schleife endet "fertig".
	exe := filepath.Join(t.TempDir(), "gewerk")
	build := exec.Command("go", "build", "-o", exe, "github.com/meander-ai/gewerk/cmd/gewerk")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	// Der Start geht durch sprint.start; nur das Binary wird ausgetauscht,
	// damit der Test nicht das Test-Binary startet.
	old := spawnLoop
	spawnLoop = func(root, name string) (int, error) { return spawnLoopExe(exe, root, name) }
	t.Cleanup(func() { spawnLoop = old })
	v := doValue(t, c, "sprint.start", Args{"name": "s1"}).(*SprintView)
	if !v.Running {
		t.Fatalf("nach sprint.start nicht laufend: %+v", v)
	}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if countType(allEvents(t, c), event.TypeSprintFinished) > 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	evs := allEvents(t, c)
	if countType(evs, event.TypeSprintStarted) != 1 || countType(evs, event.TypeSprintFinished) != 1 {
		t.Fatalf("Log unvollständig: started=%d finished=%d",
			countType(evs, event.TypeSprintStarted), countType(evs, event.TypeSprintFinished))
	}
	for _, e := range evs {
		if e.Type == event.TypeSprintFinished && attrStr(e, "reason") != "fertig" {
			t.Fatalf("Grund %q, erwartet fertig", attrStr(e, "reason"))
		}
	}
	// Nach dem Ende darf die Probe nicht mehr laufend melden: das Kind ist
	// reappt, auch wenn der Parent (hier: der Test) weiter lebt — ein
	// Zombie würde kill(pid, 0) Erfolg liefern.
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if _, running := sprintRunning(c.Root, "s1"); !running {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if _, running := sprintRunning(c.Root, "s1"); running {
		t.Fatal("nach sprint_finished meldet die Probe noch laufend")
	}
	lp, err := sprint.LogPath(c.Root, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(lp); err != nil {
		t.Fatalf("Schleifen-Log fehlt: %v", err)
	}
}

// === Minor-Punkte: Testlücken und kaputte Sprint-Dateien ===

func TestSprintAddAufGeschlossenenSprint(t *testing.T) {
	c := sprintCtx(t)
	mustDo(t, c, "sprint.create", Args{"name": "s1"})
	mustDo(t, c, "sprint.close", Args{"name": "s1"})
	if e := doErr(t, c, "sprint.add", Args{"name": "s1", "task": "1"}); e.Code != engine.CodeSprintInvalid {
		t.Fatalf("%v", e)
	}
	if got := tasksOf(t, c, "s1"); len(got) != 0 {
		t.Fatalf("%v", got)
	}
}

func TestSprintAddBeforeUnbekannt(t *testing.T) {
	c := sprintCtx(t)
	mustDo(t, c, "sprint.create", Args{"name": "s1"})
	mustDo(t, c, "sprint.add", Args{"name": "s1", "task": "1"})
	if e := doErr(t, c, "sprint.add", Args{"name": "s1", "task": "2", "before": "3"}); e.Code != engine.CodeSprintInvalid {
		t.Fatalf("%v", e)
	}
	if got := tasksOf(t, c, "s1"); !reflect.DeepEqual(got, []string{"1"}) {
		t.Fatalf("%v", got)
	}
}

func TestSprintRemoveFehlendeAufgabe(t *testing.T) {
	c := sprintCtx(t)
	mustDo(t, c, "sprint.create", Args{"name": "s1"})
	mustDo(t, c, "sprint.add", Args{"name": "s1", "task": "1"})
	if e := doErr(t, c, "sprint.remove", Args{"name": "s1", "task": "2"}); e.Code != engine.CodeSprintInvalid {
		t.Fatalf("%v", e)
	}
	if got := tasksOf(t, c, "s1"); !reflect.DeepEqual(got, []string{"1"}) {
		t.Fatalf("%v", got)
	}
}

// kaputteSprintDatei legt eine nicht lesbare Sprint-Datei an.
func kaputteSprintDatei(t *testing.T, c *Ctx, name string) {
	t.Helper()
	p := filepath.Join(sprint.Dir(c.Root), name+".json")
	if err := os.MkdirAll(sprint.Dir(c.Root), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("{kein json"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSprintListZeigtKaputteDatei(t *testing.T) {
	c := sprintCtx(t)
	mustDo(t, c, "sprint.create", Args{"name": "s1"})
	kaputteSprintDatei(t, c, "kaputt")
	cmd, _ := Lookup("sprint.list")
	v, err := cmd.Effect(c, Args{})
	if err != nil {
		t.Fatalf("kaputte Datei blockiert die Liste: %v", err)
	}
	rows := v.(*SprintListView).Sprints
	if len(rows) != 2 {
		t.Fatalf("%d Zeilen, erwartet 2: %+v", len(rows), rows)
	}
	var kaputt *SprintRow
	for i := range rows {
		if rows[i].Name == "kaputt" {
			kaputt = &rows[i]
		}
	}
	if kaputt == nil || kaputt.Error == "" {
		t.Fatalf("kaputter Sprint nicht als Fehler ausgewiesen: %+v", rows)
	}
	if !strings.Contains(cmd.Human(v), "kaputt") {
		t.Fatal(cmd.Human(v))
	}
}

func TestSprintAddBlockiertBeiKaputtemFremdenSprint(t *testing.T) {
	c := sprintCtx(t)
	mustDo(t, c, "sprint.create", Args{"name": "s1"})
	kaputteSprintDatei(t, c, "kaputt")
	//add kann nicht prüfen, ob die Aufgabe schon im kaputten Sprint steht.
	if e := doErr(t, c, "sprint.add", Args{"name": "s1", "task": "1"}); e.Code != engine.CodeSprintInvalid {
		t.Fatalf("add bei kaputtem fremden Sprint nicht abgelehnt: %v", e)
	}
}

func TestSprintAddAufKaputtenZielSprint(t *testing.T) {
	c := sprintCtx(t)
	kaputteSprintDatei(t, c, "kaputt")
	// Der Ziel-Sprint selbst ist kaputt: konsistent SPRINT_INVALID, kein
	// roher Dateifehler.
	if e := doErr(t, c, "sprint.add", Args{"name": "kaputt", "task": "1"}); e.Code != engine.CodeSprintInvalid {
		t.Fatalf("%v", e)
	}
	if e := doErr(t, c, "sprint.set", Args{"name": "kaputt", "note": "x"}); e.Code != engine.CodeSprintInvalid {
		t.Fatalf("%v", e)
	}
	if e := doErr(t, c, "sprint.close", Args{"name": "kaputt"}); e.Code != engine.CodeSprintInvalid {
		t.Fatalf("%v", e)
	}
}
