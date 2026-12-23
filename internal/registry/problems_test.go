package registry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/pricing"
)

func problemsOf(t *testing.T, c *Ctx) []Problem {
	t.Helper()
	v, err := problems(c)
	if err != nil {
		t.Fatal(err)
	}
	if v.Problems == nil {
		t.Fatal("Problems ist nil")
	}
	return v.Problems
}

func kinds(ps []Problem) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Kind)
	}
	return out
}

// probGate schreibt eine Gate-Ablehnung für die Aufgabe ins Log.
func probGate(t *testing.T, c *Ctx, task, gate, reason string) {
	t.Helper()
	time.Sleep(2 * time.Millisecond) // Zeitstempel haben Millisekunden
	_, err := c.Project.Events.Append(event.TypeGateEvaluated, map[string]any{
		"gate": gate, "pass": false, "reason": reason, "from": "backlog", "to": "ready", "actor": "human",
	}, []event.Rel{
		{Object: event.TaskObj(task), Qualifier: "subject"},
		{Object: event.GateObj(gate), Qualifier: "evaluated_by"},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func probDenied(t *testing.T, c *Ctx, task, run, tool, path string) {
	t.Helper()
	time.Sleep(2 * time.Millisecond)
	c.Project.LogDenied(&engine.Verdict{Task: task, Tool: tool, Path: path, Reasons: []string{"nicht erlaubt"}}, run)
}

func TestProblemeLeeresProjekt(t *testing.T) {
	c := histOpen(t)
	v, err := problems(c)
	if err != nil {
		t.Fatal(err)
	}
	if v.Problems == nil || len(v.Problems) != 0 {
		t.Fatalf("Problems = %#v", v.Problems)
	}
	b, _ := json.Marshal(v)
	if !strings.Contains(string(b), `"problems":[]`) {
		t.Fatal(string(b))
	}
	if got := problemsHuman(v); !strings.Contains(got, "keine Probleme") {
		t.Fatal(got)
	}
}

func TestProblemGescheiterterLauf(t *testing.T) {
	c := histOpen(t)
	if err := histRun(t, c, "1", "f1", "", "echo kaputt >&2\nexit 3\n"); err == nil {
		t.Fatal("Lauf hätte scheitern müssen")
	}
	ps := problemsOf(t, c)
	if len(ps) != 1 || ps[0].Kind != ProblemRunFailed || ps[0].Severity != 2 {
		t.Fatalf("%+v", ps)
	}
	p := ps[0]
	if p.Run != "f1" || p.Task != "1" || p.Summary == "" || strings.Contains(p.Summary, "\n") {
		t.Fatalf("%+v", p)
	}
	if p.Role != "dev" || p.At == "" {
		t.Fatalf("%+v", p)
	}
}

func TestProblemGateZusammengefasst(t *testing.T) {
	c := histOpen(t)
	probGate(t, c, "1", "tests", "erste\nZeile")
	probGate(t, c, "1", "tests", "zweite")
	probGate(t, c, "1", "tests", "dritte\nmehr")
	probGate(t, c, "1", "review", "anderes Gate")
	ps := problemsOf(t, c)
	var tests *Problem
	for i := range ps {
		if ps[i].Gate == "tests" {
			tests = &ps[i]
		}
	}
	if len(ps) != 2 || tests == nil {
		t.Fatalf("%+v", ps)
	}
	if tests.Kind != ProblemGateRejected || tests.Severity != 4 || tests.Count != 3 || tests.Task != "1" || tests.Summary != "dritte" {
		t.Fatalf("%+v", tests)
	}
}

func TestProblemErledigtNachZug(t *testing.T) {
	c := histOpen(t)
	probGate(t, c, "1", "tests", "nein")
	if len(problemsOf(t, c)) != 1 {
		t.Fatal("Ablehnung fehlt")
	}
	next := c.Project.Config.AllowedNext(c.Project.Config.Board.Start)
	if _, err := c.Project.Move("1", next[0], "", engine.Human()); err != nil {
		t.Fatal(err)
	}
	if ps := problemsOf(t, c); len(ps) != 0 {
		t.Fatalf("%+v", ps)
	}
	// Eine neue Ablehnung nach dem Zug zählt wieder, die alte nicht mehr.
	probGate(t, c, "1", "tests", "wieder")
	ps := problemsOf(t, c)
	if len(ps) != 1 || ps[0].Count != 1 {
		t.Fatalf("%+v", ps)
	}
}

func TestProblemErledigtImEndzustand(t *testing.T) {
	c := histOpen(t)
	if err := histRun(t, c, "1", "f1", "", "exit 1\n"); err == nil {
		t.Fatal("Lauf hätte scheitern müssen")
	}
	probGate(t, c, "1", "tests", "nein")
	probDenied(t, c, "1", "f1", "write", "a.txt")
	if len(problemsOf(t, c)) != 3 {
		t.Fatalf("%+v", problemsOf(t, c))
	}
	// Ein Zug ins Ziel erledigt alles; ein Zug ohne spätere Probleme genügt
	// nicht als Beleg, deshalb danach noch eine Ablehnung im Endzustand.
	end := c.Project.Config.Board.End
	if _, err := c.Project.Events.Append(event.TypeTaskMoved, map[string]any{"from": "backlog", "to": end},
		[]event.Rel{{Object: event.TaskObj("1"), Qualifier: "subject"}}); err != nil {
		t.Fatal(err)
	}
	// Die Datei folgt dem Log, sonst wäre der von Hand geschriebene Zug Drift.
	if _, err := c.Project.Reconcile(true); err != nil {
		t.Fatal(err)
	}
	probGate(t, c, "1", "tests", "spät")
	if ps := problemsOf(t, c); len(ps) != 0 {
		t.Fatalf("%+v", ps)
	}
}

func TestProblemKaefig(t *testing.T) {
	c := histOpen(t)
	if err := histRun(t, c, "1", "a2", "", histOK); err != nil {
		t.Fatal(err)
	}
	probDenied(t, c, "1", "a2", "write", "a.txt")
	probDenied(t, c, "1", "a2", "write", "b.txt")
	ps := problemsOf(t, c)
	if len(ps) != 1 {
		t.Fatalf("%+v", ps)
	}
	p := ps[0]
	if p.Kind != ProblemToolDenied || p.Severity != 5 || p.Count != 2 || p.Run != "a2" || p.Task != "1" {
		t.Fatalf("%+v", p)
	}
	if !strings.Contains(p.Summary, "write") || !strings.Contains(p.Summary, "b.txt") {
		t.Fatalf("Summary = %q", p.Summary)
	}
}

func TestProblemModellAbweichung(t *testing.T) {
	c := histOpen(t)
	rep := func(model string) string {
		return "printf '%s' '{\"usage\":[{\"model\":\"" + model + "\",\"provider\":\"anthropic\",\"input\":1,\"output\":1}]}'\n"
	}
	if err := histRun(t, c, "1", "b1", "anthropic/m1", rep("m2")); err != nil {
		t.Fatal(err)
	}
	if err := histRun(t, c, "1", "b2", "anthropic/m1", rep("m1")); err != nil {
		t.Fatal(err)
	}
	ps := problemsOf(t, c)
	if len(ps) != 1 || ps[0].Kind != ProblemModelMismatch || ps[0].Severity != 6 || ps[0].Run != "b1" {
		t.Fatalf("%+v", ps)
	}
	if !strings.Contains(ps[0].Summary, "vorgesehen anthropic/m1") || !strings.Contains(ps[0].Summary, "benutzt m2") {
		t.Fatalf("Summary = %q", ps[0].Summary)
	}
}

func TestProblemModellKonflikt(t *testing.T) {
	c := histOpen(t)
	cfg := c.Project.Config
	if cfg.Roles == nil {
		cfg.Roles = map[string]config.Role{}
	}
	cfg.Roles["setzer"] = config.Role{}
	cfg.Gewerke = map[string]config.Gewerk{
		"a": {Roles: []string{"setzer"}, States: []string{"review"}, Model: "m-a"},
		"b": {Roles: []string{"setzer"}, States: []string{"review"}, Model: "m-b"},
	}
	ps := problemsOf(t, c)
	var got []Problem
	for _, p := range ps {
		if p.Kind == ProblemModelConflict {
			got = append(got, p)
		}
	}
	if len(got) != 1 {
		t.Fatalf("%+v", ps)
	}
	p := got[0]
	if p.Task != "" || p.Role != "setzer" || p.State != "review" || p.Severity != 6 || !strings.Contains(p.Summary, "mehrdeutig") {
		t.Fatalf("%+v", p)
	}
}

func TestProblemDrift(t *testing.T) {
	c := histOpen(t)
	files, _ := filepath.Glob(filepath.Join(c.Project.TasksDir(), "1*.md"))
	if len(files) != 1 {
		t.Fatalf("Aufgabendatei: %v", files)
	}
	b, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	start := c.Project.Config.Board.Start
	edited := strings.Replace(string(b), "state: "+start, "state: "+c.Project.Config.Board.End, 1)
	if edited == string(b) {
		t.Fatal("Frontmatter nicht gefunden")
	}
	if err := os.WriteFile(files[0], []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	ps := problemsOf(t, c)
	if len(ps) != 1 || ps[0].Kind != ProblemDrift || ps[0].Severity != 7 || ps[0].Task != "1" || ps[0].Summary == "" {
		t.Fatalf("%+v", ps)
	}
	if _, err := c.Project.Reconcile(true); err != nil {
		t.Fatal(err)
	}
	if ps := problemsOf(t, c); len(ps) != 0 {
		t.Fatalf("%+v", ps)
	}
}

func TestProblemReihenfolge(t *testing.T) {
	c := histOpen(t)
	if _, err := c.Project.Create("2", "Zwei", engine.Human()); err != nil {
		t.Fatal(err)
	}
	probDenied(t, c, "1", "x", "write", "a")
	probGate(t, c, "1", "tests", "nein")
	if err := histRun(t, c, "1", "f1", "", "exit 1\n"); err == nil {
		t.Fatal("Lauf hätte scheitern müssen")
	}
	probGate(t, c, "2", "tests", "nein")
	ps := problemsOf(t, c)
	want := []string{ProblemRunFailed, ProblemGateRejected, ProblemGateRejected, ProblemToolDenied}
	if got := kinds(ps); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("%v", got)
	}
	if ps[1].Task != "2" || ps[2].Task != "1" {
		t.Fatalf("jüngstes zuerst: %+v", ps)
	}
}

// kaputtePreise legt einen gescheiterten Lauf an und verdirbt danach die
// Preistabelle. Erst der Lauf: er liest die Tabelle womöglich selbst.
func kaputtePreise(t *testing.T) *Ctx {
	t.Helper()
	c := histOpen(t)
	if err := histRun(t, c, "1", "f1", "", "echo kaputt >&2\nexit 3\n"); err == nil {
		t.Fatal("Lauf hätte scheitern müssen")
	}
	if err := os.WriteFile(pricing.Path(c.Root), []byte("{kaputt"), 0o644); err != nil {
		t.Fatal(err)
	}
	return c
}

// Probleme brauchen keine Preise: eine kaputte pricing.json darf die Liste
// nicht verhindern.
func TestProblemeTrotzKaputterPreistabelle(t *testing.T) {
	ps := problemsOf(t, kaputtePreise(t))
	if len(ps) != 1 || ps[0].Kind != ProblemRunFailed || ps[0].Run != "f1" {
		t.Fatalf("%+v", ps)
	}
}

// Die Laufliste braucht von callFrom nur Modell und Anbieter.
func TestRunListTrotzKaputterPreistabelle(t *testing.T) {
	rs := listOf(t, kaputtePreise(t), Args{})
	if len(rs) != 1 || rs[0].Run != "f1" || rs[0].Status != "gescheitert" {
		t.Fatalf("%+v", rs)
	}
}

// === Task 5: Probleme 1 und 3 ===

// sprintDeferred schreibt die Events, die eine Zurückstellung auslösen,
// so wie die Schleife sie schreiben würde.
func sprintDeferred(t *testing.T, c *Ctx, sprintName, id string, attempts int) {
	t.Helper()
	for i := 0; i < attempts; i++ {
		appendAttempt(t, c, sprintName, id, "gescheitert", "backlog", "backlog")
	}
	_, err := c.Project.Events.Append(event.TypeTaskDeferred,
		map[string]any{"sprint": sprintName, "attempts": attempts},
		[]event.Rel{{Object: event.TaskObj(id), Qualifier: "subject"},
			{Object: event.SprintObj(sprintName), Qualifier: "sprint"}})
	if err != nil {
		t.Fatal(err)
	}
}

// sprintFinished schreibt sprint_started und sprint_finished mit Grund,
// wie die Schleife sie schreiben würde.
func sprintFinished(t *testing.T, c *Ctx, sprintName, reason string) {
	t.Helper()
	rel := []event.Rel{{Object: event.SprintObj(sprintName), Qualifier: "subject"}}
	if _, err := c.Project.Events.Append(event.TypeSprintStarted, nil, rel); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Project.Events.Append(event.TypeSprintFinished,
		map[string]any{"reason": reason}, rel); err != nil {
		t.Fatal(err)
	}
}

func TestProblemZurueckgestellt(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, nil)
	sprintDeferred(t, c, "s1", "1", 2)
	ps := problemsOf(t, c)
	if len(ps) != 1 {
		t.Fatalf("%+v", ps)
	}
	p := ps[0]
	if p.Kind != ProblemDeferred || p.Severity != 1 || p.Task != "1" || p.Sprint != "s1" {
		t.Fatalf("%+v", p)
	}
	if !strings.Contains(p.Summary, "2 Versuchen") || !strings.Contains(p.Summary, "s1") {
		t.Fatalf("Summary = %q", p.Summary)
	}
}

func TestProblemZurueckgestelltEndetMitRetry(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, nil)
	sprintDeferred(t, c, "s1", "1", 2)
	if len(problemsOf(t, c)) != 1 {
		t.Fatal("Zurückstellung fehlt")
	}
	mustDo(t, c, "sprint.retry", Args{"name": "s1", "task": "1"})
	if ps := problemsOf(t, c); len(ps) != 0 {
		t.Fatalf("%+v", ps)
	}
}

func TestProblemKostenlimit(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, Args{"budget": "1.0"})
	writePricing(t, c)
	// Ein Lauf des Sprints mit 2 EUR, danach das Limit.
	rel := []event.Rel{
		{Object: event.RunObj("k1"), Qualifier: "subject"},
		{Object: event.TaskObj("1"), Qualifier: "works_on"},
		{Object: event.RoleObj("dev"), Qualifier: "acting_as"},
	}
	if _, err := c.Project.Events.Append(event.TypeRunStarted,
		map[string]any{"role": "dev", "state": "backlog", "sprint": "s1", "actor": "human"}, rel); err != nil {
		t.Fatal(err)
	}
	llmRequest(t, c, "k1", "1", "m-teuer", 2_000_000) // 2 EUR
	sprintFinished(t, c, "s1", "kostenlimit")
	ps := problemsOf(t, c)
	if len(ps) != 1 {
		t.Fatalf("%+v", ps)
	}
	p := ps[0]
	if p.Kind != ProblemBudgetLimit || p.Severity != 3 || p.Sprint != "s1" || p.Task != "" {
		t.Fatalf("%+v", p)
	}
	if p.Summary != "Kostenlimit erreicht: 2 von 1" {
		t.Fatalf("Summary = %q", p.Summary)
	}
	// Nicht prüfbar hat einen eigenen Text.
	c2 := loopCtx(t, loopCfg, 1, Args{"budget": "1.0"})
	sprintFinished(t, c2, "s1", "budget_nicht_pruefbar")
	ps = problemsOf(t, c2)
	if len(ps) != 1 || ps[0].Summary != "Kostenlimit nicht prüfbar" {
		t.Fatalf("%+v", ps)
	}
}

func TestProblemKostenlimitEndetMitNeustart(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, Args{"budget": "1.0"})
	writePricing(t, c)
	sprintFinished(t, c, "s1", "kostenlimit")
	if len(problemsOf(t, c)) != 1 {
		t.Fatal("Kostenlimit-Problem fehlt")
	}
	// Ein Neustart nach dem Limit beendet das Problem.
	rel := []event.Rel{{Object: event.SprintObj("s1"), Qualifier: "subject"}}
	if _, err := c.Project.Events.Append(event.TypeSprintStarted, nil, rel); err != nil {
		t.Fatal(err)
	}
	if ps := problemsOf(t, c); len(ps) != 0 {
		t.Fatalf("%+v", ps)
	}
	// Nochmal Limit, dann Close: auch das beendet das Problem.
	sprintFinished(t, c, "s1", "kostenlimit")
	if len(problemsOf(t, c)) != 1 {
		t.Fatal("Kostenlimit-Problem fehlt nach Neustart")
	}
	if _, err := c.Project.Events.Append(event.TypeSprintClosed, nil, rel); err != nil {
		t.Fatal(err)
	}
	if ps := problemsOf(t, c); len(ps) != 0 {
		t.Fatalf("%+v", ps)
	}
}

func TestProblemReihenfolgeMitSprints(t *testing.T) {
	c := loopCtx(t, loopCfg, 2, Args{"budget": "1.0"})
	writePricing(t, c)
	// deferred (Schwere 1) an Aufgabe 1.
	sprintDeferred(t, c, "s1", "1", 1)
	// run_failed (Schwere 2) an Aufgabe 2.
	if err := histRun(t, c, "2", "f1", "", "exit 1\n"); err == nil {
		t.Fatal("Lauf hätte scheitern müssen")
	}
	// budget_limit (Schwere 3).
	sprintFinished(t, c, "s1", "kostenlimit")
	// gate_rejected (Schwere 4) an Aufgabe 2.
	probGate(t, c, "2", "tests", "nein")
	ps := problemsOf(t, c)
	want := []string{ProblemDeferred, ProblemRunFailed, ProblemBudgetLimit, ProblemGateRejected}
	if got := kinds(ps); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("%v", got)
	}
}

// TestProblemReihenfolgeDeterministisch sichert, dass die Probleme-Liste
// bei mehreren Sprints reproduzierbar sortiert ist. Die feste Uhr gibt allen
// Events denselben Zeitstempel — dann muss der Sprint als Tie-Breaker
// entscheiden, nicht die Map-Reihenfolge.
func TestProblemReihenfolgeDeterministisch(t *testing.T) {
	c := loopCtx(t, loopCfg, 1, Args{"budget": "1.0"})
	mustDo(t, c, "sprint.create", Args{"name": "s2", "budget": "1.0"})
	fixed := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	p, err := engine.Open(c.Root, func() time.Time { return fixed })
	if err != nil {
		t.Fatal(err)
	}
	c.Project = p
	sprintDeferred(t, c, "s1", "1", 1)
	sprintDeferred(t, c, "s2", "1", 1)
	sprintFinished(t, c, "s1", "kostenlimit")
	sprintFinished(t, c, "s2", "kostenlimit")
	order := func() []string {
		var out []string
		for _, p := range problemsOf(t, c) {
			out = append(out, p.Kind+"/"+p.Sprint)
		}
		return out
	}
	want := []string{"deferred/s1", "deferred/s2", "budget_limit/s1", "budget_limit/s2"}
	for i := 0; i < 10; i++ {
		if got := order(); !reflect.DeepEqual(got, want) {
			t.Fatalf("Aufruf %d: %v, erwartet %v", i, got, want)
		}
	}
}
