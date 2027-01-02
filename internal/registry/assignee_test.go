package registry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/scaffold"
	"github.com/meander-ai/gewerk/internal/task"
)

// assigneeTestCfg: dev-junior und dev-senior wirken beide in "doing" (über
// assign an den ausgehenden Kanten); neue Aufgaben landen im Startzustand
// doing. So ist die explizite Rollenwahl von der assignee-Auswahl
// unterscheidbar.
const assigneeTestCfg = `{
 "version": 1,
 "board": {"states": ["doing", "review", "done"], "start": "doing", "end": "done"},
 "transitions": [
   {"from": "doing", "to": "review", "assign": "dev-junior"},
   {"from": "doing", "to": "done", "assign": "dev-senior"},
   {"from": "review", "to": "done"}
 ],
 "roles": {"dev-junior": {}, "dev-senior": {}}
}`

func assigneeTestProject(t *testing.T) (*Ctx, *engine.Project) {
	t.Helper()
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, root)
	if _, err := scaffold.Init(root); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(assigneeTestCfg), 0o644); err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return time.Date(2026, 8, 23, 10, 0, 0, 0, time.UTC) }
	p, err := engine.Open(root, now)
	if err != nil {
		t.Fatal(err)
	}
	return &Ctx{Root: root, Project: p, Actor: engine.Human(), Now: now}, p
}

// setAssigneeTest schreibt den assignee über das Task-Objekt ins Frontmatter.
func setAssigneeTest(t *testing.T, p *engine.Project, id, rolle string) {
	t.Helper()
	tk, err := task.Find(p.TasksDir(), id)
	if err != nil {
		t.Fatal(err)
	}
	tk.Assignee = rolle
	if err := tk.Save(); err != nil {
		t.Fatal(err)
	}
}

// TestDefaultRole prüft die Auflösungsregel: explizite CLI-Angabe gewinnt,
// sonst gilt der assignee, sonst bleibt es leer.
func TestDefaultRole(t *testing.T) {
	c, p := assigneeTestProject(t)
	if _, err := p.Create("104", "Demo", engine.Human()); err != nil {
		t.Fatal(err)
	}
	if got, err := defaultRole(c, "104", "dev-junior"); err != nil || got != "dev-junior" {
		t.Fatalf("explizit = %q, %v", got, err)
	}
	if got, err := defaultRole(c, "104", ""); err != nil || got != "" {
		t.Fatalf("ohne alles = %q, %v — erwartet leer", got, err)
	}
	setAssigneeTest(t, p, "104", "dev-senior")
	if got, err := defaultRole(c, "104", ""); err != nil || got != "dev-senior" {
		t.Fatalf("assignee = %q, %v", got, err)
	}
	if got, err := defaultRole(c, "104", "dev-junior"); err != nil || got != "dev-junior" {
		t.Fatalf("explizit über assignee = %q, %v", got, err)
	}
	if _, err := defaultRole(c, "999", ""); err == nil {
		t.Fatal("unbekannte Aufgabe ohne Fehler")
	} else if e, ok := err.(*engine.Error); !ok || e.Code != engine.CodeNoSuchTask {
		t.Fatalf("unbekannte Aufgabe: %v", err)
	}
}

// TestShowNextAssigneeDefault prüft den Default-Modus von `next`: nackig
// (Mensch) nimmt die älteste Aufgabe mit wirkendem assignee, eine explizite
// Rolle übersteuert ihn, und Agenten müssen ihre Rolle nennen.
func TestShowNextAssigneeDefault(t *testing.T) {
	c, p := assigneeTestProject(t)
	if _, err := p.Create("104", "Demo", engine.Human()); err != nil {
		t.Fatal(err)
	}
	setAssigneeTest(t, p, "104", "dev-senior")

	v, err := showNext(c, Args{})
	if err != nil {
		t.Fatalf("nackiges next: %v", err)
	}
	if v.Task != "104" || v.Role != "dev-senior" {
		t.Fatalf("nackiges next = task %q rolle %q, erwartet 104/dev-senior", v.Task, v.Role)
	}

	// Explizite Rolle übersteuert den assignee.
	v, err = showNext(c, Args{"role": "dev-junior"})
	if err != nil {
		t.Fatalf("explizites next: %v", err)
	}
	if v.Role != "dev-junior" || v.Task != "104" {
		t.Fatalf("explizites next = rolle %q task %q", v.Role, v.Task)
	}

	// Agent ohne Rollenangabe: abgewiesen — er nennt seine Rolle explizit.
	c.Actor = engine.Actor{Name: "dev-junior", Role: "dev-junior"}
	if _, err := showNext(c, Args{}); err == nil {
		t.Fatal("nackiges next als Agent nicht abgewiesen")
	} else if e, ok := err.(*engine.Error); !ok || e.Code != engine.CodeCommandDenied {
		t.Fatalf("agenten-abweisung: %v", err)
	}

	// Ohne irgendeinen assignee: NOTHING_TO_DO mit Hinweis auf den assignee.
	c2, p2 := assigneeTestProject(t)
	if _, err := p2.Create("105", "Ohne", engine.Human()); err != nil {
		t.Fatal(err)
	}
	if _, err := showNext(c2, Args{}); err == nil || !strings.Contains(err.Error(), "assignee") {
		t.Fatalf("ohne assignee: %v", err)
	}
}

// TestProblemsMeldetUndefiniertenAssignee: `problems` führt Aufgaben, deren
// assignee keine definierte Rolle ist — `run` scheitert daran sonst nur zur
// Laufzeit, `next` und die Schleife fallen still zurück.
func TestProblemsMeldetUndefiniertenAssignee(t *testing.T) {
	c, p := assigneeTestProject(t)
	if _, err := p.Create("104", "Demo", engine.Human()); err != nil {
		t.Fatal(err)
	}
	setAssigneeTest(t, p, "104", "gibtsnicht")
	found := false
	for _, pr := range problemsOf(t, c) {
		if pr.Kind == ProblemAssigneeUnknown && pr.Task == "104" {
			found = true
			if !strings.Contains(pr.Summary, "gibtsnicht") {
				t.Errorf("summary ohne Rollennamen: %q", pr.Summary)
			}
		}
	}
	if !found {
		t.Fatal("assignee_unknown fehlt in problems")
	}
	// Definierter assignee: kein Problem mehr.
	setAssigneeTest(t, p, "104", "dev-senior")
	for _, pr := range problemsOf(t, c) {
		if pr.Kind == ProblemAssigneeUnknown {
			t.Fatalf("assignee_unknown trotz definierter Rolle: %+v", pr)
		}
	}
}

// TestBoardShowReichtAssigneeNach: board.show trägt den assignee aus der
// Datei an die projizierten Aufgaben — wie den Titel Datei-Wissen, nicht wie
// den State. Ohne assignee bleibt das Feld leer (omitempty).
func TestBoardShowReichtAssigneeNach(t *testing.T) {
	c, p := assigneeTestProject(t)
	if _, err := p.Create("106", "Karte", engine.Human()); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Create("107", "Ohne", engine.Human()); err != nil {
		t.Fatal(err)
	}
	setAssigneeTest(t, p, "106", "dev-senior")
	v, err := showBoard(c)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	for _, col := range v.Columns {
		for _, tk := range col.Tasks {
			seen[tk.ID] = tk.Assignee
		}
	}
	if got := seen["106"]; got != "dev-senior" {
		t.Fatalf("assignee = %q, erwartet dev-senior", got)
	}
	if got := seen["107"]; got != "" {
		t.Fatalf("assignee ohne Vorlage = %q, erwartet leer", got)
	}
}
