package engine

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/scaffold"
	"github.com/meander-ai/gewerk/internal/task"
)

// workingRoleTestCfg: dev-junior und dev-senior wirken beide in "doing"
// (über assign an den ausgehenden Kanten), adrleser nirgends. Neue Aufgaben
// landen im Startzustand doing.
const workingRoleTestCfg = `{
 "version": 1,
 "board": {"states": ["doing", "review", "done"], "start": "doing", "end": "done"},
 "transitions": [
   {"from": "doing", "to": "review", "assign": "dev-junior"},
   {"from": "doing", "to": "done", "assign": "dev-senior"},
   {"from": "review", "to": "done"}
 ],
 "roles": {"dev-junior": {}, "dev-senior": {}, "adrleser": {}}
}`

func workingRoleProject(t *testing.T) *Project {
	t.Helper()
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, root)
	if _, err := scaffold.Init(root); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(workingRoleTestCfg), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Open(root, func() time.Time { return time.Date(2026, 8, 23, 10, 0, 0, 0, time.UTC) })
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// TestWorkingRoleBevorzugtAssignee prüft den Default in der Schleife: Der
// assignee der Aufgabe geht vor, solange seine Rolle in der Spalte wirkt;
// ohne brauchbaren assignee bleibt es bei der ersten wirkenden Rolle.
func TestWorkingRoleBevorzugtAssignee(t *testing.T) {
	p := workingRoleProject(t)
	if _, err := p.Create("104", "Demo", Human()); err != nil {
		t.Fatal(err)
	}
	// Ohne assignee: erste wirkende Rolle in RoleNames-Reihenfolge.
	if got, ok := WorkingRole(p, "104", "doing"); !ok || got != "dev-junior" {
		t.Fatalf("ohne assignee = %q (ok %v), erwartet dev-junior", got, ok)
	}
	tk, err := task.Find(p.TasksDir(), "104")
	if err != nil {
		t.Fatal(err)
	}
	// Mit assignee: der geht vor der Reihenfolge.
	tk.Assignee = "dev-senior"
	if err := tk.Save(); err != nil {
		t.Fatal(err)
	}
	if got, ok := WorkingRole(p, "104", "doing"); !ok || got != "dev-senior" {
		t.Fatalf("mit assignee = %q (ok %v), erwartet dev-senior", got, ok)
	}
	// Assignee, der in der Spalte nicht wirkt: Fallback bleibt bestehen.
	tk.Assignee = "adrleser"
	if err := tk.Save(); err != nil {
		t.Fatal(err)
	}
	if got, ok := WorkingRole(p, "104", "doing"); !ok || got != "dev-junior" {
		t.Fatalf("assignee ohne Wirkung = %q (ok %v), erwartet Fallback dev-junior", got, ok)
	}
}

// TestKanteMitAssignUebergibtDenAssignee ist ADR 0039: Eine Kante mit
// `assign` übergibt die Aufgabe an diese Rolle und schreibt sie als assignee
// ins Frontmatter — der Cache folgt dem Zug wie der State, denn das Log
// vermerkt die Übergabe ohnehin (assigned_to). Kanten ohne `assign` lassen
// einen vorhandenen assignee stehen; eine Kante mit `assign` überschreibt ihn.
func TestKanteMitAssignUebergibtDenAssignee(t *testing.T) {
	p := workingRoleProject(t)
	assigneeVon := func(id string) string {
		t.Helper()
		tk, err := task.Find(p.TasksDir(), id)
		if err != nil {
			t.Fatal(err)
		}
		return tk.Assignee
	}

	// Kante mit assign übergibt: doing -> review trägt dev-junior.
	if _, err := p.Create("105", "Übergabe", Human()); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Move("105", "review", "", Human()); err != nil {
		t.Fatal(err)
	}
	if got := assigneeVon("105"); got != "dev-junior" {
		t.Fatalf("assignee = %q, erwartet dev-junior", got)
	}

	// Kante ohne assign lässt den assignee stehen: review -> done hat keins.
	if _, err := p.Move("105", "done", "", Human()); err != nil {
		t.Fatal(err)
	}
	if got := assigneeVon("105"); got != "dev-junior" {
		t.Fatalf("assignee = %q, erwartet unverändert dev-junior", got)
	}

	// Kante mit assign überschreibt einen von Hand gesetzten assignee.
	if _, err := p.Create("106", "Überschreiben", Human()); err != nil {
		t.Fatal(err)
	}
	tk, err := task.Find(p.TasksDir(), "106")
	if err != nil {
		t.Fatal(err)
	}
	tk.Assignee = "adrleser"
	if err := tk.Save(); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Move("106", "done", "", Human()); err != nil {
		t.Fatal(err)
	}
	if got := assigneeVon("106"); got != "dev-senior" {
		t.Fatalf("assignee = %q, erwartet überschrieben dev-senior", got)
	}
}

// TestAdvanceUebergibtDenAssignee: Auch `advance` läuft durch dasselbe
// commit und schreibt den assignee der gewählten Kante.
func TestAdvanceUebergibtDenAssignee(t *testing.T) {
	p := setup(t, `{
      "version": 1,
      "board": {"states": ["backlog", "doing", "done"]},
      "transitions": [
        {"from": "backlog", "to": "doing", "assign": "dev"},
        {"from": "doing", "to": "done"}
      ],
      "roles": {"dev": {}}
    }`)
	if _, err := p.Create("1", "Linear", Human()); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Advance("1", "", Human()); err != nil {
		t.Fatal(err)
	}
	tk, err := task.Find(p.TasksDir(), "1")
	if err != nil {
		t.Fatal(err)
	}
	if tk.Assignee != "dev" {
		t.Fatalf("assignee = %q, erwartet dev", tk.Assignee)
	}
}
