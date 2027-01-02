package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/brand"
)

// assigneeCliCfg: dev-junior und dev-senior wirken beide in "doing" (über
// assign an den ausgehenden Kanten); dev-junior darf zusätzlich `next`
// (für den Agenten-Guard). Neue Aufgaben landen im Startzustand doing.
const assigneeCliCfg = `{
 "version": 1,
 "board": {"states": ["doing", "review", "done"], "start": "doing", "end": "done"},
 "transitions": [
   {"from": "doing", "to": "review", "assign": "dev-junior"},
   {"from": "doing", "to": "done", "assign": "dev-senior"},
   {"from": "review", "to": "done"}
 ],
 "roles": {
   "dev-junior": {"commands": ["next"]},
   "dev-senior": {}
 }
}`

func assigneeCliProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, root)
	if c, _, e := run(t, root, "init"); c != 0 {
		t.Fatalf("init: %s", e)
	}
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(assigneeCliCfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if c, _, e := run(t, root, "task", "create", "104", "Demo"); c != 0 {
		t.Fatalf("task create: %s", e)
	}
	return root
}

// setAssignee schreibt `assignee: <rolle>` von Hand ins Frontmatter der
// Aufgabe — so, wie ein Mensch es täte (wie bei grant/tools/model gibt es
// kein Kommando dafür).
func setAssignee(t *testing.T, root, id, rolle string) {
	t.Helper()
	dir := filepath.Join(root, brand.Dir, "tasks")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), id+"-") {
			continue
		}
		p := filepath.Join(dir, e.Name())
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		done := false
		for _, z := range strings.Split(string(raw), "\n") {
			out = append(out, z)
			if !done && strings.HasPrefix(z, "state:") {
				out = append(out, "assignee: "+rolle)
				done = true
			}
		}
		if !done {
			t.Fatalf("keine state-Zeile in %s", p)
		}
		if err := os.WriteFile(p, []byte(strings.Join(out, "\n")), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatalf("keine Task-Datei für %s gefunden", id)
}

// TestAssigneeDefaultUndOverride prüft über die echte CLI: Die Rolle ist ein
// optionsfähiger Slot (nackiger Aufruf ist kein Aufruffehler mehr), der
// assignee wirkt als Default, und eine explizite Angabe — positionell wie als
// Flag — übersteuert ihn.
func TestAssigneeDefaultUndOverride(t *testing.T) {
	root := assigneeCliProject(t)

	// Nackiger Aufruf ohne assignee: Rollenfehler (1), kein Aufruffehler (2).
	if c, _, e := run(t, root, "context", "104"); c != 1 || !strings.Contains(e, "assignee") {
		t.Fatalf("context 104 ohne assignee: exit = %d, stderr: %s", c, e)
	}
	// Explizit positionell und als Flag funktioniert weiter.
	for _, argv := range [][]string{
		{"context", "104", "dev-senior"},
		{"context", "--task", "104", "--role", "dev-senior"},
	} {
		if c, _, e := run(t, root, argv...); c != 0 {
			t.Fatalf("%v: exit = %d, stderr: %s", argv, c, e)
		}
	}
	// Zu viele positions_argumente bleiben ein Aufruffehler.
	if c, _, _ := run(t, root, "context", "104", "dev-senior", "zusatz"); c != 2 {
		t.Fatalf("zu viele Argumente: exit = %d, erwartet 2", c)
	}

	// Mit assignee wirkt er als Default.
	setAssignee(t, root, "104", "dev-senior")
	if c, out, e := run(t, root, "context", "104", "--json"); c != 0 {
		t.Fatalf("context 104 mit assignee: exit = %d, stderr: %s", c, e)
	} else if !strings.Contains(out, `"role": "dev-senior"`) {
		t.Fatalf("rolle nicht aus assignee aufgelöst: %s", out)
	}
	// Explizite Angabe übersteuert den assignee.
	if c, out, e := run(t, root, "context", "104", "dev-junior", "--json"); c != 0 {
		t.Fatalf("context 104 dev-junior: exit = %d, stderr: %s", c, e)
	} else if !strings.Contains(out, `"role": "dev-junior"`) {
		t.Fatalf("explizite Rolle übersteuert nicht: %s", out)
	}

	// next nackig (Mensch) nimmt die Aufgabe mit ihrem assignee.
	if c, out, e := run(t, root, "next", "--json"); c != 0 {
		t.Fatalf("next nackig: exit = %d, stderr: %s", c, e)
	} else if !strings.Contains(out, `"task": "104"`) || !strings.Contains(out, `"role": "dev-senior"`) {
		t.Fatalf("next nackig: %s", out)
	}
	// next explizit übersteuert.
	if c, out, e := run(t, root, "next", "dev-junior", "--json"); c != 0 {
		t.Fatalf("next dev-junior: exit = %d, stderr: %s", c, e)
	} else if !strings.Contains(out, `"role": "dev-junior"`) {
		t.Fatalf("next explizit: %s", out)
	}

	// run nackig ohne assignee: Rollenfehler vor jeder Ausführung.
	if c, _, e := run(t, root, "task", "create", "105", "Ohne"); c != 0 {
		t.Fatalf("task create 105: %s", e)
	}
	if c, _, e := run(t, root, "run", "105"); c != 1 || !strings.Contains(e, "assignee") {
		t.Fatalf("run 105 ohne assignee: exit = %d, stderr: %s", c, e)
	}
	// run nackig mit assignee, aber ohne Runner: der Runner-Fehler zeigt,
	// dass die Auflösung greift — ausgeführt wird trotzdem nichts.
	if c, _, e := run(t, root, "run", "104"); c != 1 || !strings.Contains(e, "runner") {
		t.Fatalf("run 104 mit assignee ohne runner: exit = %d, stderr: %s", c, e)
	}
}

// TestNextNackigNurFuerMenschen: Ein Agent (--actor gesetzt, `next` in
// seinen Kommandos) darf `next` nicht ohne Rollenangabe aufrufen — die
// Auswahl wäre dann nicht seine eigene. (GEWERK_ROLE allein macht außerhalb
// eines Laufs noch keinen Agenten; der Ausweis läuft über --actor.)
func TestNextNackigNurFuerMenschen(t *testing.T) {
	root := assigneeCliProject(t)
	setAssignee(t, root, "104", "dev-senior")

	if c, _, e := run(t, root, "next", "--actor", "dev-junior"); c != 1 || !strings.Contains(e, "Menschen") {
		t.Fatalf("nackiges next als Agent: exit = %d, stderr: %s", c, e)
	}
	// Mit expliziter eigener Rolle geht es.
	if c, _, e := run(t, root, "next", "dev-junior", "--actor", "dev-junior"); c != 0 {
		t.Fatalf("next dev-junior als Agent: exit = %d, stderr: %s", c, e)
	}
}

// TestTaskEditAssigneeUndShow: Komfort — `task edit --assignee` setzt,
// validiert gegen die definierten Rollen und entfernt mit leerem Wert;
// `task show` weist den assignee aus; `problems` meldet einen von Hand
// geschriebenen undefinierten.
func TestTaskEditAssigneeUndShow(t *testing.T) {
	root := assigneeCliProject(t)

	if c, _, e := run(t, root, "task", "edit", "104", "--assignee", "dev-senior"); c != 0 {
		t.Fatalf("task edit --assignee: exit = %d, stderr: %s", c, e)
	}
	if c, out, _ := run(t, root, "task", "show", "104"); c != 0 || !strings.Contains(out, "dev-senior") {
		t.Fatalf("task show ohne assignee-Anzeige: %s", out)
	}
	if c, out, _ := run(t, root, "task", "show", "104", "--json"); c != 0 || !strings.Contains(out, `"assignee": "dev-senior"`) {
		t.Fatalf("task show --json: %s", out)
	}
	// Undefinierte Rolle wird schon beim Schreiben abgelehnt.
	if c, _, e := run(t, root, "task", "edit", "104", "--assignee", "nobody"); c != 1 || !strings.Contains(e, "nicht definiert") {
		t.Fatalf("task edit --assignee nobody: exit = %d, stderr: %s", c, e)
	}
	// Leer entfernt den assignee.
	if c, _, e := run(t, root, "task", "edit", "104", "--assignee", ""); c != 0 {
		t.Fatalf("task edit --assignee leer: exit = %d, stderr: %s", c, e)
	}
	if c, out, _ := run(t, root, "task", "show", "104"); c != 0 || strings.Contains(out, "assignee") {
		t.Fatalf("assignee nicht entfernt: %s", out)
	}
	// problems meldet einen von Hand geschriebenen undefinierten assignee.
	setAssignee(t, root, "104", "gibtsnicht")
	if c, out, _ := run(t, root, "problems"); c != 0 || !strings.Contains(out, "assignee_unknown") {
		t.Fatalf("problems ohne assignee_unknown: exit = %d, out: %s", c, out)
	}
}
