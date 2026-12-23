package registry

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/pricing"
	"github.com/meander-ai/gewerk/internal/projectlock"
	"github.com/meander-ai/gewerk/internal/runner"
	"github.com/meander-ai/gewerk/internal/scaffold"
	"github.com/meander-ai/gewerk/internal/sprint"
	"github.com/meander-ai/gewerk/internal/task"
)

// Die Schleife über Attrappen: sprintRunOne wird ersetzt durch eine Funktion,
// die tut, was ein Agent täte — Ereignisse schreiben und die Aufgabe selbst
// über die Engine bewegen. Die Schleife sieht nur das Log.

// loopCfg: dev zieht von backlog bis review, rev von review nach done oder
// zurück nach doing (Nacharbeit).
const loopCfg = `{
 "version":1,
 "board":{"states":["backlog","doing","review","done"]},
 "transitions":[
   {"from":"backlog","to":"doing","assign":"dev"},
   {"from":"doing","to":"review","assign":"dev"},
   {"from":"review","to":"doing","assign":"rev"},
   {"from":"review","to":"done","assign":"rev"}],
 "runners":{"probe":{"run":"sh RUNNER","timeout":"1m"}},
 "roles":{
   "dev":{"runner":"probe","commands":["task.advance"]},
   "rev":{"runner":"probe","commands":["task.advance"]}}}`

// humanCfg: aus doing führt vorwärts nur eine Kante, die ein Mensch auslösen
// muss.
const humanCfg = `{
 "version":1,
 "board":{"states":["backlog","doing","done"]},
 "transitions":[
   {"from":"backlog","to":"doing","assign":"dev"},
   {"from":"doing","to":"done","assign":"dev","requireHuman":true}],
 "roles":{"dev":{"commands":["task.advance"]}}}`

// fanoutLoopCfg: in review arbeiten zwei Perspektiven.
const fanoutLoopCfg = `{
 "version":1,
 "board":{"states":["backlog","review","done"]},
 "transitions":[
   {"from":"backlog","to":"review","assign":"dev"},
   {"from":"review","to":"done","fanout":["sec","a11y"],
    "gates":[{"name":"quorum","type":"quorum","artifact":"review.${role}.md",
              "require":"all","blockOn":"any_reject","reject":"ABGELEHNT"}]}],
 "roles":{
   "dev":{"commands":["task.advance"]},
   "sec":{"commands":["task.advance"]},
   "a11y":{"commands":["task.advance"]}}}`

// loopCtx legt ein Projekt mit der Config und den Aufgaben 1..n an und einen
// Sprint s1 mit diesen Aufgaben in dieser Reihenfolge. vals sind Werte für
// sprint.create.
func loopCtx(t *testing.T, cfgJSON string, n int, vals Args) *Ctx {
	t.Helper()
	root := t.TempDir()
	if _, err := scaffold.Init(root); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(root, "probe.sh")
	cfgJSON = strings.ReplaceAll(cfgJSON, "RUNNER", script)
	if err := os.WriteFile(filepath.Join(root, ".gewerk", "config.json"), []byte(cfgJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := engine.Open(root, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	c := &Ctx{Root: root, Project: p, Actor: engine.Human(), Now: time.Now}
	a := Args{"name": "s1"}
	for k, v := range vals {
		a[k] = v
	}
	mustDo(t, c, "sprint.create", a)
	for i := 1; i <= n; i++ {
		id := fmt.Sprint(i)
		if _, err := p.Create(id, "Aufgabe "+id, engine.Human()); err != nil {
			t.Fatal(err)
		}
		mustDo(t, c, "sprint.add", Args{"name": "s1", "task": id})
	}
	return c
}

// setRunOne ersetzt die Testnaht für die Dauer des Tests.
func setRunOne(t *testing.T, f func(c *Ctx, task, role, sprint string) (*engine.RunResult, error)) {
	t.Helper()
	old := sprintRunOne
	sprintRunOne = f
	t.Cleanup(func() { sprintRunOne = old })
}

var fakeRunSeq atomic.Int64

// fakeRun schreibt run_started und run_finished, wie ExecuteRun es täte, und
// dazwischen, was act tut. Zurück kommt die Spalte danach.
func fakeRun(c *Ctx, id, role, sprintName string, ok bool, act func(run string)) (*engine.RunResult, error) {
	run := fmt.Sprintf("f%d", fakeRunSeq.Add(1))
	rel := []event.Rel{
		{Object: event.RunObj(run), Qualifier: "subject"},
		{Object: event.TaskObj(id), Qualifier: "works_on"},
		{Object: event.RoleObj(role), Qualifier: "acting_as"},
	}
	start := map[string]any{"role": role, "runner": "attrappe", "actor": "human"}
	if sprintName != "" {
		start["sprint"] = sprintName
	}
	if _, err := c.Project.Events.Append(event.TypeRunStarted, start, rel); err != nil {
		return nil, err
	}
	if act != nil {
		act(run)
	}
	if _, err := c.Project.Events.Append(event.TypeRunFinished,
		map[string]any{"role": role, "ok": ok}, rel); err != nil {
		return nil, err
	}
	if !ok {
		return nil, &engine.Error{Code: engine.CodeRunFailed, Message: "attrappe gescheitert"}
	}
	b, err := c.Project.Board()
	if err != nil {
		return nil, err
	}
	tk, _ := b.Task(id)
	return &engine.RunResult{Run: run, Task: id, Role: role, State: tk.State}, nil
}

func agent(role string) engine.Actor { return engine.Actor{Name: role, Role: role} }

// vorwaerts ist eine Attrappe, die die Aufgabe je Lauf eine Spalte weiterzieht.
func vorwaerts(c *Ctx, id, role, s string) (*engine.RunResult, error) {
	return fakeRun(c, id, role, s, true, func(string) {
		_, _ = c.Project.Advance(id, "", agent(role))
	})
}

// stillstand ist eine Attrappe, die nie bewegt.
func stillstand(c *Ctx, id, role, s string) (*engine.RunResult, error) {
	return fakeRun(c, id, role, s, true, nil)
}

func stopNow(t *testing.T, c *Ctx) {
	p, err := sprint.StopPath(c.Root, "s1")
	if err != nil {
		t.Error(err)
		return
	}
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Error(err)
	}
}

func loopRun(t *testing.T, c *Ctx) *LoopResult {
	t.Helper()
	cmd, ok := Lookup("sprint.run")
	if !ok {
		t.Fatal("sprint.run fehlt")
	}
	v, err := cmd.Effect(c, Args{"name": "s1"})
	if err != nil {
		t.Fatalf("sprint.run: %v", err)
	}
	return v.(*LoopResult)
}

func allEvents(t *testing.T, c *Ctx) []event.Event {
	t.Helper()
	evs, err := c.Project.Events.All()
	if err != nil {
		t.Fatal(err)
	}
	return evs
}

func countType(evs []event.Event, typ string) int {
	n := 0
	for _, e := range evs {
		if e.Type == typ {
			n++
		}
	}
	return n
}

func outcomes(r *LoopResult, id string) []string {
	var out []string
	for _, a := range r.Attempts {
		if id == "" || a.Task == id {
			out = append(out, a.Outcome)
		}
	}
	return out
}

func stateOf(t *testing.T, c *Ctx, id string) string {
	t.Helper()
	b, err := c.Project.Board()
	if err != nil {
		t.Fatal(err)
	}
	tk, ok := b.Task(id)
	if !ok {
		t.Fatalf("keine Aufgabe %s", id)
	}
	return tk.State
}

func TestSchleifeArbeitetBisFertig(t *testing.T) {
	c := loopCtx(t, loopCfg, 2, nil)
	setRunOne(t, vorwaerts)
	r := loopRun(t, c)
	if r.Reason != "fertig" {
		t.Fatalf("reason %q, %+v", r.Reason, r)
	}
	if got := outcomes(r, ""); len(got) != 6 || strings.Join(got, ",") != strings.Repeat("fortschritt,", 5)+"fortschritt" {
		t.Fatalf("Versuche %v", got)
	}
	evs := allEvents(t, c)
	if countType(evs, event.TypeSprintStarted) != 1 || countType(evs, event.TypeSprintFinished) != 1 ||
		countType(evs, event.TypeSprintAttempt) != 6 {
		t.Fatalf("Ereignisse fehlen")
	}
	for _, e := range evs {
		if e.Type == event.TypeSprintFinished && attrStr(e, "reason") != "fertig" {
			t.Fatalf("%+v", e)
		}
	}
	// Die Rolle kommt aus der Spalte: in review handelt rev.
	if a := r.Attempts[2]; a.Role != "rev" || a.From != "review" || a.To != "done" {
		t.Fatalf("%+v", a)
	}
}

func TestSchleifeStelltNachRetriesZurueck(t *testing.T) {
	c := loopCtx(t, loopCfg, 2, nil)
	setRunOne(t, func(c *Ctx, id, role, s string) (*engine.RunResult, error) {
		if id == "1" {
			return stillstand(c, id, role, s)
		}
		return vorwaerts(c, id, role, s)
	})
	r := loopRun(t, c)
	if r.Reason != "nichts_lauffaehig" {
		t.Fatalf("reason %q", r.Reason)
	}
	if got := outcomes(r, "1"); strings.Join(got, ",") != "kein_fortschritt,kein_fortschritt,kein_fortschritt" {
		t.Fatalf("Versuche an 1: %v", got)
	}
	if len(r.Deferred) != 1 || r.Deferred[0] != "1" {
		t.Fatalf("Deferred %v", r.Deferred)
	}
	if stateOf(t, c, "2") != "done" {
		t.Fatal("Aufgabe 2 lief nicht weiter")
	}
	evs := allEvents(t, c)
	if countType(evs, event.TypeTaskDeferred) != 1 || !deferred(evs, "s1", "1") || deferred(evs, "s1", "2") {
		t.Fatal("task_deferred fehlt oder falsch")
	}
}

func TestRetriesAusDerAufgabe(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, Args{"retries": "5"})
	tk, err := task.Find(c.Project.TasksDir(), "1")
	if err != nil {
		t.Fatal(err)
	}
	one := 1
	tk.Retries = &one
	if err := tk.Save(); err != nil {
		t.Fatal(err)
	}
	setRunOne(t, stillstand)
	r := loopRun(t, c)
	if len(r.Attempts) != 1 || len(r.Deferred) != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestFortschrittSetztZaehlerZurueck(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, nil)
	n := 0
	setRunOne(t, func(c *Ctx, id, role, s string) (*engine.RunResult, error) {
		n++
		if n == 3 {
			return vorwaerts(c, id, role, s)
		}
		if n == 5 {
			stopNow(t, c)
		}
		return stillstand(c, id, role, s)
	})
	r := loopRun(t, c)
	if r.Reason != "angehalten" {
		t.Fatalf("reason %q", r.Reason)
	}
	want := "kein_fortschritt,kein_fortschritt,fortschritt,kein_fortschritt,kein_fortschritt"
	if got := strings.Join(outcomes(r, "1"), ","); got != want {
		t.Fatalf("%s", got)
	}
	evs := allEvents(t, c)
	if deferred(evs, "s1", "1") || len(r.Deferred) != 0 {
		t.Fatal("zurückgestellt trotz Fortschritt dazwischen")
	}
	if n := attemptsInRow(evs, "s1", "1"); n != 2 {
		t.Fatalf("in Folge %d", n)
	}
}

func TestNacharbeitZaehltAlsKeinFortschritt(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, nil)
	for _, to := range []string{"doing", "review"} {
		if _, err := c.Project.Move("1", to, "", engine.Human()); err != nil {
			t.Fatal(err)
		}
	}
	setRunOne(t, func(c *Ctx, id, role, s string) (*engine.RunResult, error) {
		stopNow(t, c)
		return fakeRun(c, id, role, s, true, func(string) {
			if _, err := c.Project.Move(id, "doing", "", agent(role)); err != nil {
				t.Error(err)
			}
		})
	})
	r := loopRun(t, c)
	if len(r.Attempts) != 1 {
		t.Fatalf("%+v", r)
	}
	a := r.Attempts[0]
	if a.Outcome != "kein_fortschritt" || a.From != "review" || a.To != "doing" || a.Role != "rev" {
		t.Fatalf("%+v", a)
	}
	if n := attemptsInRow(allEvents(t, c), "s1", "1"); n != 1 {
		t.Fatalf("in Folge %d", n)
	}
}

func TestMenschlicherZugNachLaufendeWirdNichtDemLaufzugerechnet(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, Args{"retries": "1"})
	setRunOne(t, func(c *Ctx, id, role, s string) (*engine.RunResult, error) {
		res, err := vorwaerts(c, id, role, s)
		if err != nil {
			return nil, err
		}
		// Der Lauf ist mit run_finished beendet. Der menschliche Rückzug
		// geschieht erst danach und darf seinen Ausgang nicht verändern.
		if _, err := c.Project.Events.Append(event.TypeTaskMoved,
			map[string]any{"from": "doing", "to": "backlog", "actor": "human"},
			[]event.Rel{{Object: event.TaskObj(id), Qualifier: "subject"}}); err != nil {
			return nil, err
		}
		stopNow(t, c)
		return res, nil
	})
	r := loopRun(t, c)
	if len(r.Attempts) != 1 {
		t.Fatalf("Versuche: %+v", r.Attempts)
	}
	a := r.Attempts[0]
	if a.From != "backlog" || a.To != "doing" || a.Outcome != "fortschritt" {
		t.Fatalf("Lauf-Endzustand vermischt: %+v", a)
	}
	if deferred(allEvents(t, c), "s1", "1") {
		t.Fatal("menschlicher Nachzug wurde fälschlich als kein Fortschritt gezählt")
	}
}

func TestMenschlicherZugWaehrendLaufsWirdNichtDemLaufzugerechnet(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, nil)
	const run = "lauf-mit-mensch"
	rel := []event.Rel{
		{Object: event.RunObj(run), Qualifier: "subject"},
		{Object: event.TaskObj("1"), Qualifier: "works_on"},
		{Object: event.RoleObj("dev"), Qualifier: "acting_as"},
	}
	setRunOne(t, func(c *Ctx, id, role, s string) (*engine.RunResult, error) {
		if _, err := c.Project.Events.Append(event.TypeRunStarted,
			map[string]any{"role": role, "state": "backlog", "sprint": s}, rel); err != nil {
			return nil, err
		}
		if _, err := c.Project.Events.Append(event.TypeTaskMoved,
			map[string]any{"from": "backlog", "to": "doing", "actor": "human"},
			[]event.Rel{{Object: event.TaskObj(id), Qualifier: "subject"}}); err != nil {
			return nil, err
		}
		if _, err := c.Project.Events.Append(event.TypeRunFinished,
			map[string]any{"role": role, "ok": true}, rel); err != nil {
			return nil, err
		}
		stopNow(t, c)
		return &engine.RunResult{Run: run, Task: id, Role: role, State: "backlog"}, nil
	})
	r := loopRun(t, c)
	if len(r.Attempts) != 1 || r.Attempts[0].To != "backlog" || r.Attempts[0].Outcome != "kein_fortschritt" {
		t.Fatalf("menschlicher Zug während des Laufs vermischt: %+v", r.Attempts)
	}
}

func TestMenschlicherZugNachFehlversuchSetztZaehlerZurueck(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, Args{"retries": "1"})
	setRunOne(t, func(c *Ctx, id, role, s string) (*engine.RunResult, error) {
		res, err := stillstand(c, id, role, s)
		if err != nil {
			return nil, err
		}
		// Der Zug liegt nach run_finished, aber vor dem Anhängen des
		// sprint_attempt. Fachlich folgt er dem Versuch und setzt seinen
		// Zähler zurück.
		if _, err := c.Project.Events.Append(event.TypeTaskMoved,
			map[string]any{"from": "backlog", "to": "doing", "actor": "human"},
			[]event.Rel{{Object: event.TaskObj(id), Qualifier: "subject"}}); err != nil {
			return nil, err
		}
		stopNow(t, c)
		return res, nil
	})
	r := loopRun(t, c)
	if len(r.Attempts) != 1 || r.Attempts[0].Outcome != "kein_fortschritt" {
		t.Fatalf("Versuch: %+v", r.Attempts)
	}
	evs := allEvents(t, c)
	if deferred(evs, "s1", "1") || attemptsInRow(evs, "s1", "1") != 0 {
		t.Fatalf("menschlicher Zug nach run_finished zählt nicht: deferred=%v, n=%d",
			deferred(evs, "s1", "1"), attemptsInRow(evs, "s1", "1"))
	}
}

func TestDeferUndMenschlicherZugSindAtomar(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, Args{"retries": "1"})
	rel := []event.Rel{
		{Object: event.TaskObj("1"), Qualifier: "subject"},
		{Object: event.SprintObj("s1"), Qualifier: "sprint"},
	}
	if _, err := c.Project.Events.Append(event.TypeSprintAttempt,
		map[string]any{"task": "1", "role": "dev", "outcome": "kein_fortschritt",
			"from": "backlog", "to": "backlog"}, rel); err != nil {
		t.Fatal(err)
	}
	l := &loop{c: c, name: "s1", res: &LoopResult{Attempts: []LoopAttempt{}, Deferred: []string{}}}
	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		_, _, err := l.deferIfExhausted("1", "backlog")
		errs <- err
	}()
	go func() {
		defer wg.Done()
		<-start
		_, err := c.Project.Move("1", "doing", "", engine.Human())
		errs <- err
	}()
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if deferred(allEvents(t, c), "s1", "1") {
		t.Fatal("Defer überleben den gleichzeitigen menschlichen Zug")
	}
}

func TestRequireHumanIstWarten(t *testing.T) {
	c := loopCtx(t, humanCfg, 1, nil)
	if _, err := c.Project.Move("1", "doing", "", engine.Human()); err != nil {
		t.Fatal(err)
	}
	setRunOne(t, vorwaerts) // Advance scheitert an requireHuman
	r := loopRun(t, c)
	if r.Reason != "nichts_lauffaehig" {
		t.Fatalf("reason %q", r.Reason)
	}
	if got := outcomes(r, "1"); len(got) != 1 || got[0] != "wartet" {
		t.Fatalf("%v", got)
	}
	evs := allEvents(t, c)
	if countType(evs, event.TypeTaskDeferred) != 0 {
		t.Fatal("wartende Aufgabe zurückgestellt")
	}
	// Ein zweiter Durchgang startet sie nicht noch einmal: sie wartet, bis
	// sich etwas bewegt.
	r = loopRun(t, c)
	if len(r.Attempts) != 0 || r.Reason != "nichts_lauffaehig" {
		t.Fatalf("%+v", r)
	}
}

func TestFanoutAlleGeliefertIstWarten(t *testing.T) {
	c := loopCtx(t, fanoutLoopCfg, 1, nil)
	if _, err := c.Project.Move("1", "review", "", engine.Human()); err != nil {
		t.Fatal(err)
	}
	setRunOne(t, func(c *Ctx, id, role, s string) (*engine.RunResult, error) {
		return fakeRun(c, id, role, s, true, func(string) {
			dir := engine.ArtifactDir(c.Project.TasksDir(), id)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Error(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "review."+role+".md"), []byte("OK\n"), 0o644); err != nil {
				t.Error(err)
			}
		})
	})
	r := loopRun(t, c)
	if r.Reason != "nichts_lauffaehig" {
		t.Fatalf("reason %q", r.Reason)
	}
	if len(r.Attempts) != 2 || r.Attempts[0].Role != "a11y" || r.Attempts[1].Role != "sec" {
		t.Fatalf("%+v", r.Attempts)
	}
	if r.Attempts[1].Outcome != "wartet" {
		t.Fatalf("%+v", r.Attempts[1])
	}
	if len(r.Deferred) != 0 {
		t.Fatal("zurückgestellt")
	}
}

// llmRequest schreibt einen Modellaufruf des Laufs.
func llmRequest(t *testing.T, c *Ctx, run, id, model string, input int) {
	if _, err := c.Project.Events.Append(event.TypeLLMRequest,
		map[string]any{"model": model, "input": input, "output": 0, "cache_read": 0, "cache_write": 0},
		[]event.Rel{{Object: event.RunObj(run), Qualifier: "emitted_by"},
			{Object: event.TaskObj(id), Qualifier: "charged_to"}}); err != nil {
		t.Error(err)
	}
}

func writePricing(t *testing.T, c *Ctx) {
	t.Helper()
	tbl := `{"version":"t","currency":"EUR","per":1000000,"models":{"m-teuer":{"input":1,"output":1}}}`
	if err := os.WriteFile(pricing.Path(c.Root), []byte(tbl), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestKostenlimitHaeltAn(t *testing.T) {
	c := loopCtx(t, loopCfg, 2, Args{"budget": "1.0"})
	writePricing(t, c)
	setRunOne(t, func(c *Ctx, id, role, s string) (*engine.RunResult, error) {
		return fakeRun(c, id, role, s, true, func(run string) {
			llmRequest(t, c, run, id, "m-teuer", 2_000_000) // 2 EUR
			_, _ = c.Project.Advance(id, "", agent(role))
		})
	})
	r := loopRun(t, c)
	if r.Reason != "kostenlimit" {
		t.Fatalf("reason %q", r.Reason)
	}
	// Der Lauf, der das Limit überschritt, lief zu Ende.
	if len(r.Attempts) != 1 || r.Attempts[0].Outcome != "fortschritt" {
		t.Fatalf("%+v", r.Attempts)
	}
	if !r.CostKnown || r.Cost < 1.99 || r.Cost > 2.01 {
		t.Fatalf("Kosten %v %v", r.Cost, r.CostKnown)
	}
	// Ein Lauf ohne Sprint zählt nicht; das Budget selbst steht nicht im Log.
	evs := allEvents(t, c)
	for _, e := range evs {
		if e.Type == event.TypeSprintStarted {
			if _, present := e.Attrs["budget"]; present {
				t.Fatalf("Geldbetrag im Sprint-Log: %+v", e)
			}
		}
	}
	tbl, _ := pricing.Load(c.Root)
	if spent, known := sprintSpent(evs, "s2", tbl); spent != 0 || !known {
		t.Fatalf("fremder Sprint: %v %v", spent, known)
	}
}

func TestBudgetOhnePreissatz(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, Args{"budget": "1.0"})
	writePricing(t, c)
	setRunOne(t, func(c *Ctx, id, role, s string) (*engine.RunResult, error) {
		return fakeRun(c, id, role, s, true, func(run string) {
			llmRequest(t, c, run, id, "m-unbekannt", 10)
		})
	})
	r := loopRun(t, c)
	if r.Reason != "budget_nicht_pruefbar" || len(r.Attempts) != 1 || r.CostKnown {
		t.Fatalf("%+v", r)
	}
	// Ohne Preistabelle ist das Budget von Anfang an nicht prüfbar — dieselbe
	// Strenge wie beim Richter.
	if err := os.Remove(pricing.Path(c.Root)); err != nil {
		t.Fatal(err)
	}
	if r := loopRun(t, c); r.Reason != "budget_nicht_pruefbar" || len(r.Attempts) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestBudgetMitKaputterPreistabelleIstNichtPruefbar(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, Args{"budget": "1.0"})
	if err := os.WriteFile(pricing.Path(c.Root), []byte("{kaputt"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := loopRun(t, c)
	if r.Reason != "budget_nicht_pruefbar" || len(r.Attempts) != 0 || r.CostKnown {
		t.Fatalf("kaputte Preistabelle nicht als nicht prüfbar behandelt: %+v", r)
	}
	evs := allEvents(t, c)
	if countType(evs, event.TypeSprintFinished) != 1 {
		t.Fatal("sprint_finished fehlt")
	}
	for _, e := range evs {
		if e.Type == event.TypeSprintFinished && attrStr(e, "reason") != "budget_nicht_pruefbar" {
			t.Fatalf("falscher Grund: %+v", e)
		}
	}
}

func TestHaltedatei(t *testing.T) {
	c := loopCtx(t, loopCfg, 2, nil)
	// Eine Haltedatei vom letzten Mal hält die neue Schleife nicht an.
	stopNow(t, c)
	setRunOne(t, func(c *Ctx, id, role, s string) (*engine.RunResult, error) {
		stopNow(t, c)
		return vorwaerts(c, id, role, s)
	})
	r := loopRun(t, c)
	if r.Reason != "angehalten" || len(r.Attempts) != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestNeustartZaehltWeiter(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, nil)
	n := 0
	setRunOne(t, func(c *Ctx, id, role, s string) (*engine.RunResult, error) {
		n++
		if n == 2 {
			stopNow(t, c)
		}
		return stillstand(c, id, role, s)
	})
	r := loopRun(t, c)
	if r.Reason != "angehalten" || len(r.Attempts) != 2 || len(r.Deferred) != 0 {
		t.Fatalf("erster Durchgang %+v", r)
	}
	r = loopRun(t, c)
	if len(r.Attempts) != 1 || len(r.Deferred) != 1 || r.Reason != "nichts_lauffaehig" {
		t.Fatalf("zweiter Durchgang %+v", r)
	}
}

func TestNeustartRekonstruiertBeendetenLaufOhneAttempt(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, Args{"retries": "1"})
	const run = "crash1"
	rel := []event.Rel{
		{Object: event.RunObj(run), Qualifier: "subject"},
		{Object: event.TaskObj("1"), Qualifier: "works_on"},
		{Object: event.RoleObj("dev"), Qualifier: "acting_as"},
	}
	if _, err := c.Project.Events.Append(event.TypeRunStarted,
		map[string]any{"role": "dev", "state": "backlog", "sprint": "s1", "actor": "human"}, rel); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Project.Events.Append(event.TypeRunFinished,
		map[string]any{"role": "dev", "ok": false, "error": "abgestürzt"}, rel); err != nil {
		t.Fatal(err)
	}
	runs := 0
	setRunOne(t, func(c *Ctx, id, role, s string) (*engine.RunResult, error) {
		runs++
		return stillstand(c, id, role, s)
	})
	loopRun(t, c)
	if runs != 0 {
		t.Fatalf("beendeter Lauf wurde noch einmal gestartet: %d", runs)
	}
	evs := allEvents(t, c)
	var attempts []event.Event
	for _, e := range evs {
		if e.Type == event.TypeSprintAttempt {
			attempts = append(attempts, e)
		}
	}
	if len(attempts) != 1 || runOf(attempts[0]) != run || attrStr(attempts[0], "outcome") != "gescheitert" {
		t.Fatalf("Attempt nicht rekonstruiert: %+v", attempts)
	}
	if !deferred(evs, "s1", "1") {
		t.Fatal("rekonstruierter Versuch löste keine Zurückstellung aus")
	}
}

func TestNeustartLaesstOffenenLaufUnberuehrt(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, Args{"retries": "1"})
	const run = "offen1"
	rel := []event.Rel{
		{Object: event.RunObj(run), Qualifier: "subject"},
		{Object: event.TaskObj("1"), Qualifier: "works_on"},
		{Object: event.RoleObj("dev"), Qualifier: "acting_as"},
	}
	if _, err := c.Project.Events.Append(event.TypeRunStarted,
		map[string]any{"role": "dev", "state": "backlog", "sprint": "s1", "actor": "human"}, rel); err != nil {
		t.Fatal(err)
	}
	runs := 0
	setRunOne(t, func(c *Ctx, id, role, s string) (*engine.RunResult, error) {
		runs++
		return stillstand(c, id, role, s)
	})
	e := doErr(t, c, "sprint.run", Args{"name": "s1"})
	if e.Code != engine.CodeSprintRunning || runs != 0 {
		t.Fatalf("offener Lauf nicht sicher abgelehnt: %v, runs=%d", e, runs)
	}
	evs := allEvents(t, c)
	if countType(evs, event.TypeRunFinished) != 0 || countType(evs, event.TypeSprintAttempt) != 0 {
		t.Fatalf("offener Lauf wurde verändert: %+v", evs)
	}
}

func TestNeustartStelltAttemptOhneDeferredZurueck(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, Args{"retries": "1"})
	rel := []event.Rel{
		{Object: event.TaskObj("1"), Qualifier: "subject"},
		{Object: event.SprintObj("s1"), Qualifier: "sprint"},
	}
	// Simuliert den Absturz genau zwischen sprint_attempt und task_deferred.
	if _, err := c.Project.Events.Append(event.TypeSprintAttempt,
		map[string]any{"task": "1", "role": "dev", "outcome": "kein_fortschritt",
			"from": "backlog", "to": "backlog"}, rel); err != nil {
		t.Fatal(err)
	}
	runs := 0
	setRunOne(t, func(c *Ctx, id, role, s string) (*engine.RunResult, error) {
		runs++
		return stillstand(c, id, role, s)
	})
	r := loopRun(t, c)
	if runs != 0 || len(r.Attempts) != 0 {
		t.Fatalf("nach Absturz ein zu vieler Lauf: runs=%d, attempts=%+v", runs, r.Attempts)
	}
	evs := allEvents(t, c)
	if !deferred(evs, "s1", "1") || countType(evs, event.TypeTaskDeferred) != 1 {
		t.Fatalf("fehlende Zurückstellung wurde nicht rekonstruiert: %+v", evs)
	}
}

func TestNeustartNutztVersuchsspalteFuerRetries(t *testing.T) {
	cfg := strings.Replace(loopCfg, "\"roles\":{", "\"states\":{\"review\":{\"retries\":1},\"doing\":{\"retries\":3}},\"roles\":{", 1)
	c := loopCtx(t, cfg, 1, nil)
	for _, to := range []string{"doing", "review", "doing"} {
		if _, err := c.Project.Move("1", to, "", engine.Human()); err != nil {
			t.Fatal(err)
		}
	}
	rel := []event.Rel{
		{Object: event.TaskObj("1"), Qualifier: "subject"},
		{Object: event.SprintObj("s1"), Qualifier: "sprint"},
	}
	// Der Versuch begann in review und endete nach einem Rückschritt in
	// doing. Beim Restart steht das Board bereits in doing.
	if _, err := c.Project.Events.Append(event.TypeSprintAttempt,
		map[string]any{"task": "1", "role": "rev", "outcome": "kein_fortschritt",
			"from": "review", "to": "doing"}, rel); err != nil {
		t.Fatal(err)
	}
	runs := 0
	setRunOne(t, func(c *Ctx, id, role, s string) (*engine.RunResult, error) {
		runs++
		stopNow(t, c)
		return stillstand(c, id, role, s)
	})
	r := loopRun(t, c)
	if runs != 0 || len(r.Attempts) != 0 {
		t.Fatalf("falsche Spalte für die Retry-Schwelle: runs=%d, attempts=%+v", runs, r.Attempts)
	}
	if !deferred(allEvents(t, c), "s1", "1") {
		t.Fatal("die Schwelle von review wurde nicht angewendet")
	}
}

func TestZweiteProjektSchleifeWirdAbgewiesen(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, nil)
	unlock, err := projectlock.TryLoop(c.Root)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	e := doErr(t, c, "sprint.run", Args{"name": "s1"})
	if e.Code != engine.CodeSprintRunning {
		t.Fatalf("fehlercode %q", e.Code)
	}
}

func TestZweiteSchleifeWirdAbgewiesen(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, nil)
	p, err := sprint.LockPath(c.Root, "s1")
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(p, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	setRunOne(t, func(c *Ctx, id, role, s string) (*engine.RunResult, error) {
		t.Error("Lauf trotz Sperre")
		return stillstand(c, id, role, s)
	})
	if e := doErr(t, c, "sprint.run", Args{"name": "s1"}); e.Code != engine.CodeSprintRunning {
		t.Fatalf("%v", e)
	}
	if countType(allEvents(t, c), event.TypeSprintStarted) != 0 {
		t.Fatal("sprint_started trotz Sperre")
	}
}

func TestSprintClosedEndetZurueckstellungAusDemLog(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, Args{"retries": "1"})
	rel := []event.Rel{
		{Object: event.TaskObj("1"), Qualifier: "subject"},
		{Object: event.SprintObj("s1"), Qualifier: "sprint"},
	}
	if _, err := c.Project.Events.Append(event.TypeSprintAttempt,
		map[string]any{"task": "1", "role": "dev", "outcome": "kein_fortschritt"}, rel); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Project.Events.Append(event.TypeTaskDeferred,
		map[string]any{"sprint": "s1", "attempts": 1}, rel); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Project.Events.Append(event.TypeSprintClosed, nil,
		[]event.Rel{{Object: event.SprintObj("s1"), Qualifier: "subject"}}); err != nil {
		t.Fatal(err)
	}
	evs := allEvents(t, c)
	if deferred(evs, "s1", "1") || attemptsInRow(evs, "s1", "1") != 0 {
		t.Fatal("sprint_closed beendet Zurückstellung und Zähler nicht")
	}
}

func TestGeschlossenerSprintLaeuftNicht(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, nil)
	mustDo(t, c, "sprint.close", Args{"name": "s1"})
	if e := doErr(t, c, "sprint.run", Args{"name": "s1"}); e.Code != engine.CodeSprintInvalid {
		t.Fatalf("%v", e)
	}
}

func TestCloseWaehrendLaufStopptWeitereLaeufe(t *testing.T) {
	c := loopCtx(t, loopCfg, 2, Args{"retries": "1"})
	runs := 0
	setRunOne(t, func(c *Ctx, id, role, s string) (*engine.RunResult, error) {
		runs++
		if runs > 1 {
			return stillstand(c, id, role, s)
		}
		res, err := stillstand(c, id, role, s)
		if err != nil {
			return nil, err
		}
		cmd, _ := Lookup("sprint.close")
		if _, err := cmd.Effect(c, Args{"name": "s1"}); err != nil {
			return nil, err
		}
		return res, nil
	})
	r := loopRun(t, c)
	if runs != 1 || len(r.Attempts) != 1 || r.Reason != "angehalten" {
		t.Fatalf("nach close weitergelaufen: runs=%d, result=%+v", runs, r)
	}
	if n := countType(allEvents(t, c), event.TypeTaskDeferred); n != 0 {
		t.Fatalf("nach sprint_closed eine neue Zurückstellung: %d", n)
	}
}

func TestFatalerFehlerSchreibtSprintFinished(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, nil)
	setRunOne(t, func(c *Ctx, id, role, s string) (*engine.RunResult, error) {
		path, err := sprint.Path(c.Root, "s1")
		if err != nil {
			return nil, err
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
		return stillstand(c, id, role, s)
	})
	cmd, _ := Lookup("sprint.run")
	if _, err := cmd.Effect(c, Args{"name": "s1"}); err == nil {
		t.Fatal("fataler Fehler wurde verschluckt")
	}
	var finished []event.Event
	for _, e := range allEvents(t, c) {
		if e.Type == event.TypeSprintFinished {
			finished = append(finished, e)
		}
	}
	if len(finished) != 1 || attrStr(finished[0], "reason") != "fehler" {
		t.Fatalf("sprint_finished mit fehlergrund fehlt: %+v", finished)
	}
}

func runStartedAttr(evs []event.Event, k string) []string {
	var out []string
	for _, e := range evs {
		if e.Type == event.TypeRunStarted {
			out = append(out, attrStr(e, k))
		}
	}
	return out
}

const sprintSkript = `printf '%s' "$GEWERK_SPRINT" > "$GEWERK_ROOT/sprint.txt"
echo '{}'
`

func TestSprintAttributImLauf(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, Args{"retries": "1"})
	if err := os.WriteFile(filepath.Join(c.Root, "probe.sh"), []byte(sprintSkript), 0o755); err != nil {
		t.Fatal(err)
	}
	r := loopRun(t, c)
	if len(r.Attempts) != 1 || r.Attempts[0].Run == "" {
		t.Fatalf("%+v", r)
	}
	if got := runStartedAttr(allEvents(t, c), "sprint"); len(got) != 1 || got[0] != "s1" {
		t.Fatalf("run_started.sprint = %v", got)
	}
	if raw, _ := os.ReadFile(filepath.Join(c.Root, "sprint.txt")); string(raw) != "s1" {
		t.Fatalf("GEWERK_SPRINT = %q", raw)
	}
	// Das Kommando `run` bleibt ohne Sprint.
	cmd, _ := Lookup("run")
	if _, err := cmd.Effect(c, Args{"task": "1", "role": "dev"}); err != nil {
		t.Fatal(err)
	}
	if got := runStartedAttr(allEvents(t, c), "sprint"); len(got) != 2 || got[1] != "" {
		t.Fatalf("run_started.sprint = %v", got)
	}
}

func TestManuellerLaufErbtKeinenSprintAusDerUmgebung(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, nil)
	if err := os.WriteFile(filepath.Join(c.Root, "probe.sh"), []byte(sprintSkript), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GEWERK_SPRINT", "s1")
	cmd, _ := Lookup("run")
	if _, err := cmd.Effect(c, Args{"task": "1", "role": "dev"}); err != nil {
		t.Fatal(err)
	}
	for _, e := range allEvents(t, c) {
		if e.Type == event.TypeRunStarted && attrStr(e, "sprint") != "" {
			t.Fatalf("manueller Lauf wurde dem Sprint zugerechnet: %+v", e)
		}
	}
}

func TestRichterlaufErbtDenSprint(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, nil)
	script := filepath.Join(c.Root, "probe.sh")
	if err := os.WriteFile(script, []byte(sprintSkript), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GEWERK_SPRINT", "s1")
	_, err := c.Project.ExecuteRun(runner.Spec{Name: "probe", Command: "sh " + script, Timeout: 10 * time.Second},
		runner.Request{Task: "1", Role: "rev", State: "backlog", Kind: runner.KindJudge, Gate: "judge-rev"},
		engine.Actor{Name: "dev", Role: "dev"})
	if err != nil {
		t.Fatal(err)
	}
	if got := runStartedAttr(allEvents(t, c), "sprint"); len(got) != 1 || got[0] != "s1" {
		t.Fatalf("run_started.sprint = %v", got)
	}
	if raw, _ := os.ReadFile(filepath.Join(c.Root, "sprint.txt")); string(raw) != "s1" {
		t.Fatalf("GEWERK_SPRINT = %q", raw)
	}
}

func TestParallelZwei(t *testing.T) {
	cfg := strings.Replace(loopCfg, "\"dev\":{\"runner\"", "\"dev\":{\"isolation\":{\"type\":\"worktree\"},\"runner\"", 1)
	cfg = strings.Replace(cfg, "\"rev\":{\"runner\"", "\"rev\":{\"isolation\":{\"type\":\"worktree\"},\"runner\"", 1)
	c := loopCtx(t, cfg, 3, Args{"parallel": "2"})
	var mu sync.Mutex
	busy := map[string]bool{}
	most := 0
	setRunOne(t, func(c *Ctx, id, role, s string) (*engine.RunResult, error) {
		mu.Lock()
		if busy[id] {
			t.Errorf("Aufgabe %s doppelt", id)
		}
		busy[id] = true
		if len(busy) > most {
			most = len(busy)
		}
		mu.Unlock()
		time.Sleep(20 * time.Millisecond)
		r, err := vorwaerts(c, id, role, s)
		mu.Lock()
		delete(busy, id)
		mu.Unlock()
		return r, err
	})
	r := loopRun(t, c)
	if r.Reason != "fertig" {
		t.Fatalf("reason %q", r.Reason)
	}
	if len(r.Attempts) != 9 {
		t.Fatalf("%d Versuche", len(r.Attempts))
	}
	for _, a := range r.Attempts {
		if a.Outcome != "fortschritt" {
			t.Fatalf("%+v", a)
		}
	}
	if most != 2 {
		t.Fatalf("höchstens %d gleichzeitig", most)
	}
}

func TestParallelOhneIsolationWirdAbgelehnt(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, Args{"parallel": "2"})
	e := doErr(t, c, "sprint.run", Args{"name": "s1"})
	if e.Code != engine.CodeSprintInvalid {
		t.Fatalf("fehlercode %q", e.Code)
	}
	if countType(allEvents(t, c), event.TypeSprintStarted) != 0 {
		t.Fatal("nicht isolierte Parallelität hat Sprint gestartet")
	}
}

func TestParallelMitGemeinsamemWorktreeWirdAbgelehnt(t *testing.T) {
	cfg := &config.Config{
		Board:       config.Board{States: []string{"backlog", "done"}},
		Transitions: []config.Transition{{From: "backlog", To: "done", Assign: "dev"}},
		Roles: map[string]config.Role{
			"dev": {Isolation: &config.Isolation{Type: config.IsolationWorktree,
				Path: ".worktrees/shared", Branch: "task/shared"}},
		},
	}
	if err := checkParallelIsolation(cfg, 2); err == nil {
		t.Fatal("gemeinsamer Worktree-Pfad wurde für Parallelität akzeptiert")
	}
}

func TestParallelErlaubtReineJudgeRolleOhneIsolation(t *testing.T) {
	cfg := &config.Config{
		Board: config.Board{States: []string{"backlog", "done"}},
		Transitions: []config.Transition{{
			From: "backlog", To: "done", Assign: "dev",
			Gates: []config.Gate{{Type: config.GateTypeJudge, Role: "richter"}},
		}},
		Roles: map[string]config.Role{
			"dev":     {Isolation: &config.Isolation{Type: config.IsolationWorktree}},
			"richter": {},
		},
	}
	if err := checkParallelIsolation(cfg, 2); err != nil {
		t.Fatalf("reine Judge-Rolle blockiert Parallelität: %v", err)
	}
}

func TestZurueckgestelltEndetMitMenschlichemZug(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, Args{"retries": "1"})
	setRunOne(t, stillstand)
	r := loopRun(t, c)
	if len(r.Deferred) != 1 {
		t.Fatalf("%+v", r)
	}
	evs := allEvents(t, c)
	if !deferred(evs, "s1", "1") || attemptsInRow(evs, "s1", "1") != 1 {
		t.Fatal("nicht zurückgestellt")
	}
	// Ein Agentenzug beendet die Zurückstellung nicht.
	if _, err := c.Project.Move("1", "doing", "", agent("dev")); err != nil {
		t.Fatal(err)
	}
	if evs := allEvents(t, c); !deferred(evs, "s1", "1") {
		t.Fatal("Agentenzug beendete die Zurückstellung")
	}
	if _, err := c.Project.Move("1", "review", "", engine.Human()); err != nil {
		t.Fatal(err)
	}
	evs = allEvents(t, c)
	if deferred(evs, "s1", "1") || attemptsInRow(evs, "s1", "1") != 0 {
		t.Fatal("menschlicher Zug beendete die Zurückstellung nicht")
	}
	// Wieder ein Kandidat.
	r = loopRun(t, c)
	if len(r.Attempts) != 1 || r.Attempts[0].From != "review" {
		t.Fatalf("%+v", r)
	}
}

func TestSetupFehlerZaehltNichtAlsVersuch(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, nil)
	setRunOne(t, func(c *Ctx, id, role, s string) (*engine.RunResult, error) {
		return nil, &engine.Error{Code: engine.CodeConfigInvalid, Message: "kein Runner"}
	})
	cmd, _ := Lookup("sprint.run")
	if _, err := cmd.Effect(c, Args{"name": "s1"}); err == nil {
		t.Fatal("Setup-Fehler wurde als Agent-Versuch behandelt")
	}
	evs := allEvents(t, c)
	if countType(evs, event.TypeSprintAttempt) != 0 || countType(evs, event.TypeTaskDeferred) != 0 {
		t.Fatalf("Setup-Fehler verbraucht Versuche: %+v", evs)
	}
	for _, e := range evs {
		if e.Type == event.TypeSprintFinished && attrStr(e, "reason") != "fehler" {
			t.Fatalf("falscher Abschlussgrund: %+v", e)
		}
	}
}

// TestLastRunNachAttemptErbtKeinenAltenLauf prüft die Lognaht direkt: Nach
// einem Versuch darf kein älterer Lauf als laufender neuer Versuch erscheinen.
func TestLastRunNachAttemptErbtKeinenAltenLauf(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, nil)
	rel := func(run string) []event.Rel {
		return []event.Rel{
			{Object: event.RunObj(run), Qualifier: "subject"},
			{Object: event.TaskObj("1"), Qualifier: "works_on"},
			{Object: event.RoleObj("dev"), Qualifier: "acting_as"},
		}
	}
	if _, err := c.Project.Events.Append(event.TypeRunStarted,
		map[string]any{"role": "dev", "state": "backlog", "sprint": "s1"}, rel("alt")); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Project.Events.Append(event.TypeSprintAttempt,
		map[string]any{"task": "1", "role": "dev", "run": "alt", "outcome": "kein_fortschritt"},
		[]event.Rel{{Object: event.TaskObj("1"), Qualifier: "subject"},
			{Object: event.SprintObj("s1"), Qualifier: "sprint"},
			{Object: event.RunObj("alt"), Qualifier: "run"}}); err != nil {
		t.Fatal(err)
	}
	if got := lastRun(allEvents(t, c), "s1", "1"); got != "" {
		t.Fatalf("alter Lauf geerbt: %q", got)
	}
	if _, err := c.Project.Events.Append(event.TypeRunStarted,
		map[string]any{"role": "dev", "state": "backlog", "sprint": "s1"}, rel("neu")); err != nil {
		t.Fatal(err)
	}
	if got := lastRun(allEvents(t, c), "s1", "1"); got != "neu" {
		t.Fatalf("neuer Lauf nicht gefunden: %q", got)
	}
}

// TestRevalidateJobVerwirftVeralteteAuswahl sichert die Revalidierung beim
// Worker-Start: zwischen der Auswahl in next und dem Start kann ein Zug die
// Aufgabe in eine andere Spalte gebracht haben. Der Job muss dann
// übersprungen werden, statt mit veralteter Spalte und Rolle zu starten.
func TestRevalidateJobVerwirftVeralteteAuswahl(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, nil)
	l := &loop{c: c, name: "s1", res: &LoopResult{Sprint: "s1", Attempts: []LoopAttempt{}, Deferred: []string{}}}
	job := loopJob{id: "1", role: "dev", from: "backlog"}
	skipped, err := l.revalidateJob(c, job)
	if err != nil || skipped {
		t.Fatalf("gültiger Job übersprungen: skipped=%v err=%v", skipped, err)
	}
	// Ein Zug verändert die Spalte zwischen Auswahl und Worker-Start.
	if _, err := c.Project.Move("1", "doing", "", engine.Human()); err != nil {
		t.Fatal(err)
	}
	skipped, err = l.revalidateJob(c, job)
	if err != nil {
		t.Fatal(err)
	}
	if !skipped {
		t.Fatal("veraltete Auswahl (andere Spalte) wurde nicht übersprungen")
	}
}

// TestNeustartOffenerLaufMitAttemptWirdAbgelehnt sichert die Reihenfolge in
// recoverAttempts: ein Lauf ohne run_finished ist offen, auch wenn bereits ein
// sprint_attempt dafür steht (etwa wenn das Schreiben von run_finished nach
// einem Absturz fehlschlug). Der Attempt-Shortcut darf die Offenheit nicht
// überdecken.
func TestNeustartOffenerLaufMitAttemptWirdAbgelehnt(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, Args{"retries": "1"})
	const run = "offen2"
	rel := []event.Rel{
		{Object: event.RunObj(run), Qualifier: "subject"},
		{Object: event.TaskObj("1"), Qualifier: "works_on"},
		{Object: event.RoleObj("dev"), Qualifier: "acting_as"},
	}
	// run_started ohne run_finished.
	if _, err := c.Project.Events.Append(event.TypeRunStarted,
		map[string]any{"role": "dev", "state": "backlog", "sprint": "s1", "actor": "human"}, rel); err != nil {
		t.Fatal(err)
	}
	// Ein sprint_attempt steht schon dafür — das darf die Offenheit nicht
	// überdecken.
	attemptRel := []event.Rel{
		{Object: event.TaskObj("1"), Qualifier: "subject"},
		{Object: event.SprintObj("s1"), Qualifier: "sprint"},
		{Object: event.RunObj(run), Qualifier: "run"},
	}
	if _, err := c.Project.Events.Append(event.TypeSprintAttempt,
		map[string]any{"task": "1", "role": "dev", "run": run, "outcome": "gescheitert",
			"from": "backlog", "to": "backlog"}, attemptRel); err != nil {
		t.Fatal(err)
	}
	runs := 0
	setRunOne(t, func(c *Ctx, id, role, s string) (*engine.RunResult, error) {
		runs++
		return stillstand(c, id, role, s)
	})
	e := doErr(t, c, "sprint.run", Args{"name": "s1"})
	if e.Code != engine.CodeSprintRunning || runs != 0 {
		t.Fatalf("offener Lauf mit Attempt nicht abgelehnt: %v, runs=%d", e, runs)
	}
}

// TestWorkMarkiertVeraltetenStartAlsUebersprungen sichert, dass ein
// CODE_STATE_CHANGED vom Startpfad (ExecuteRun) als übersprungener Job
// behandelt wird: kein Lauf, kein Versuch, kein fataler Fehler.
func TestWorkMarkiertVeraltetenStartAlsUebersprungen(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, nil)
	l := &loop{c: c, name: "s1", res: &LoopResult{Sprint: "s1", Attempts: []LoopAttempt{}, Deferred: []string{}}}
	setRunOne(t, func(c *Ctx, id, role, s string) (*engine.RunResult, error) {
		return nil, &engine.Error{Code: engine.CodeStateChanged, Message: "veraltet"}
	})
	out := make(chan loopDone, 1)
	l.work(loopJob{id: "1", role: "dev", from: "backlog"}, c.Root, c.Actor, c.Now, out)
	d := <-out
	if !d.skipped {
		t.Fatalf("StateChanged wurde nicht als übersprungen markiert: %+v", d)
	}
}
