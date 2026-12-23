package registry

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/event"
)

func listOf(t *testing.T, c *Ctx, a Args) []RunSummary {
	t.Helper()
	v, err := runList(c, a)
	if err != nil {
		t.Fatal(err)
	}
	if v.Runs == nil {
		t.Fatal("Runs ist nil")
	}
	return v.Runs
}

func runIDs(rs []RunSummary) []string {
	out := []string{}
	for _, r := range rs {
		out = append(out, r.Run)
	}
	return out
}

// listOffen schreibt nur run_started, ohne Ende.
func listOffen(t *testing.T, c *Ctx, task, run, role string, extra map[string]any) {
	t.Helper()
	time.Sleep(2 * time.Millisecond) // Zeitstempel haben Millisekunden
	attrs := map[string]any{"role": role, "state": "backlog", "runner": "probe", "actor": "human"}
	for k, v := range extra {
		attrs[k] = v
	}
	if _, err := c.Project.Events.Append(event.TypeRunStarted, attrs,
		[]event.Rel{{Object: event.RunObj(run), Qualifier: "subject"},
			{Object: event.TaskObj(task), Qualifier: "works_on"},
			{Object: event.RoleObj(role), Qualifier: "acting_as"}}); err != nil {
		t.Fatal(err)
	}
}

func TestRunListJuengsterZuerst(t *testing.T) {
	c := histOpen(t)
	for _, id := range []string{"a1", "a2", "a3"} {
		time.Sleep(2 * time.Millisecond)
		if err := histRun(t, c, "1", id, "", histOK); err != nil {
			t.Fatal(err)
		}
	}
	if got := runIDs(listOf(t, c, Args{})); !reflect.DeepEqual(got, []string{"a3", "a2", "a1"}) {
		t.Fatalf("%v", got)
	}
}

func TestRunListLeer(t *testing.T) {
	if rs := listOf(t, histOpen(t), Args{}); len(rs) != 0 {
		t.Fatalf("%v", rs)
	}
}

func TestRunListFilter(t *testing.T) {
	c := histOpen(t)
	if _, err := c.Project.Create("2", "Zweite", c.Actor); err != nil {
		t.Fatal(err)
	}
	if err := histRun(t, c, "1", "a1", "", histOK); err != nil {
		t.Fatal(err)
	}
	if err := histRun(t, c, "1", "a2", "", "exit 3\n"); err == nil {
		t.Fatal("hätte scheitern müssen")
	}
	if err := histRun(t, c, "2", "b1", "", "exit 3\n"); err == nil {
		t.Fatal("hätte scheitern müssen")
	}
	listOffen(t, c, "2", "b2", "lektor", nil)

	for _, tc := range []struct {
		name string
		args Args
		want []string
	}{
		{"task", Args{"task": "1"}, []string{"a2", "a1"}},
		{"role", Args{"role": "lektor"}, []string{"b2"}},
		{"failed", Args{"failed": "true"}, []string{"b1", "a2"}},
		{"task und failed", Args{"task": "2", "failed": "true"}, []string{"b1"}},
		{"task und role", Args{"task": "1", "role": "lektor"}, []string{}},
	} {
		if got := runIDs(listOf(t, c, tc.args)); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %v, will %v", tc.name, got, tc.want)
		}
	}
}

func TestRunListStatus(t *testing.T) {
	c := histOpen(t)
	if err := histRun(t, c, "1", "a1", "", histOK); err != nil {
		t.Fatal(err)
	}
	if err := histRun(t, c, "1", "a2", "", "exit 3\n"); err == nil {
		t.Fatal("hätte scheitern müssen")
	}
	listOffen(t, c, "1", "a3", "dev", nil)
	got := map[string]string{}
	for _, r := range listOf(t, c, Args{}) {
		got[r.Run] = r.Status
	}
	want := map[string]string{"a1": "ok", "a2": "gescheitert", "a3": "offen"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
}

func TestRunListRichterlauf(t *testing.T) {
	c := histOpen(t)
	listOffen(t, c, "1", "j1", "lektor", map[string]any{"kind": "judge", "gate": "review"})
	if err := histRun(t, c, "1", "a1", "", histOK); err != nil {
		t.Fatal(err)
	}
	by := map[string]RunSummary{}
	for _, r := range listOf(t, c, Args{}) {
		by[r.Run] = r
	}
	if j := by["j1"]; j.Kind != "judge" || j.Gate != "review" || j.Role != "lektor" || j.Task != "1" {
		t.Fatalf("%+v", j)
	}
	if a := by["a1"]; a.Kind != "" || a.Gate != "" {
		t.Fatalf("%+v", a)
	}
}

func TestRunListAbweichung(t *testing.T) {
	c := histOpen(t)
	if err := histRun(t, c, "1", "b1", "anthropic/m1", histBericht("anthropic", "m2")); err != nil {
		t.Fatal(err)
	}
	if err := histRun(t, c, "1", "b2", "anthropic/m1", histBericht("anthropic", "m1")); err != nil {
		t.Fatal(err)
	}
	if err := histRun(t, c, "1", "b3", "", histBericht("anthropic", "m1")); err != nil {
		t.Fatal(err)
	}
	by := map[string]RunSummary{}
	for _, r := range listOf(t, c, Args{}) {
		by[r.Run] = r
	}
	if r := by["b1"]; !r.Mismatch || r.Planned != "anthropic/m1" || !reflect.DeepEqual(r.Models, []string{"m2"}) {
		t.Fatalf("%+v", r)
	}
	if r := by["b2"]; r.Mismatch || !reflect.DeepEqual(r.Models, []string{"m1"}) {
		t.Fatalf("%+v", r)
	}
	if r := by["b3"]; r.Mismatch || r.Planned != "" {
		t.Fatalf("%+v", r)
	}
}

func TestHistoryRichterlaufTraegtFelder(t *testing.T) {
	c := histOpen(t)
	listOffen(t, c, "1", "j1", "lektor", map[string]any{"kind": "judge", "gate": "review"})
	h, err := taskHistory(c, "1")
	if err != nil {
		t.Fatal(err)
	}
	e := h.Entries[len(h.Entries)-1]
	if e.Kind != "run" || !e.Judge || e.Gate != "review" || strings.Contains(e.Summary, "Richter") {
		t.Fatalf("%+v", e)
	}
	if !strings.Contains(historyHuman(h), "Richter · review") {
		t.Fatal(historyHuman(h))
	}
}
