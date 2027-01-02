package ui

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/task"
)

// TestAssigneeImAufgabenEditor: Der Reiter "Beschreibung" trägt ein
// Formularfeld für den assignee. Es geht über dieselbe Route wie die CLI
// (task.edit), bietet die definierten Rollen als Optionen, lehnt undefinierte
// Namen ab und entfernt den assignee mit leerem Wert. Ein von Hand
// geschriebener undefinierter Name geht im Feld nicht still verloren.
func TestAssigneeImAufgabenEditor(t *testing.T) {
	s, root := server(t)
	cfg := `{
	  "board": {"states": ["backlog", "doing", "done"]},
	  "transitions": [{"from": "backlog", "to": "doing"}, {"from": "doing", "to": "done"}],
	  "roles": {"dev": {}, "reviewer": {}}
	}`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, env := post(t, s, Route("task.create"),
		map[string]any{"task": "1", "title": "Erste"}); code != http.StatusOK {
		t.Fatalf("create: %d %+v", code, env.Error)
	}

	// Das Feld ist da: beide Rollen als Optionen, keine Vorauswahl.
	p := seite(t, s, "/aufgabe/1?tab=text")
	for _, want := range []string{
		`id="assignee"`, `data-alt=""`,
		`<option value="dev">dev</option>`,
		`<option value="reviewer">reviewer</option>`,
		"— keine —",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("Seite ohne %q", want)
		}
	}

	// Setzen über die API-Route — derselbe Effect wie `task edit --assignee`.
	if code, env := post(t, s, Route("task.edit"),
		map[string]any{"task": "1", "assignee": "dev"}); code != http.StatusOK {
		t.Fatalf("assignee setzen: %d %+v", code, env.Error)
	}
	p = seite(t, s, "/aufgabe/1?tab=text")
	if !strings.Contains(p, `<option value="dev" selected>dev</option>`) || !strings.Contains(p, `data-alt="dev"`) {
		t.Error("gesetzter assignee ist im Feld nicht vorausgewählt")
	}

	// Undefinierte Rolle wird abgelehnt, wie auf der CLI.
	if code, env := post(t, s, Route("task.edit"),
		map[string]any{"task": "1", "assignee": "nobody"}); code == http.StatusOK {
		t.Fatal("undefinierte Rolle lief durch")
	} else if env.Error == nil || env.Error.Code != "NO_SUCH_ROLE" {
		t.Fatalf("falscher Fehler: %+v", env.Error)
	}

	// Von Hand geschriebener undefinierter assignee: eigene Option statt
	// stillem Verlust — sonst könnte man ihn im Feld nicht mehr sehen.
	tk, err := task.Find(filepath.Join(root, brand.Dir, "tasks"), "1")
	if err != nil {
		t.Fatal(err)
	}
	tk.Assignee = "nobody"
	if err := tk.Save(); err != nil {
		t.Fatal(err)
	}
	p = seite(t, s, "/aufgabe/1?tab=text")
	if !strings.Contains(p, `<option value="nobody" selected>nobody (nicht definiert)</option>`) {
		t.Error("undefinierter assignee erscheint nicht als eigene Option")
	}

	// Leerer Wert entfernt den assignee.
	if code, env := post(t, s, Route("task.edit"),
		map[string]any{"task": "1", "assignee": ""}); code != http.StatusOK {
		t.Fatalf("assignee leeren: %d %+v", code, env.Error)
	}
	p = seite(t, s, "/aufgabe/1?tab=text")
	if !strings.Contains(p, `data-alt=""`) || strings.Contains(p, " selected>") {
		t.Error("assignee wurde nicht entfernt")
	}
}

// TestAssigneeChipAufDerBoardkarte: Die Board-Karte zeigt den assignee als
// Chip — über den echten Pfad: task.edit setzt ihn, board.show reicht ihn
// aus der Datei nach, das Partial boardTask rendert ihn.
func TestAssigneeChipAufDerBoardkarte(t *testing.T) {
	s, root := server(t)
	cfg := `{
	  "board": {"states": ["backlog", "doing", "done"]},
	  "transitions": [{"from": "backlog", "to": "doing"}, {"from": "doing", "to": "done"}],
	  "roles": {"dev": {}, "reviewer": {}}
	}`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, env := post(t, s, Route("task.create"),
		map[string]any{"task": "1", "title": "Erste"}); code != http.StatusOK {
		t.Fatalf("create: %d %+v", code, env.Error)
	}
	// Ohne assignee: kein Chip. (Geprüft wird das Markup mit class="…" —
	// der Klassenname steht durch die Stil-Regel auch ohne Chip im HTML.)
	if p := seite(t, s, "/board"); strings.Contains(p, `class="board-task-assignee"`) {
		t.Fatal("Chip ohne assignee")
	}
	if code, env := post(t, s, Route("task.edit"),
		map[string]any{"task": "1", "assignee": "dev"}); code != http.StatusOK {
		t.Fatalf("assignee setzen: %d %+v", code, env.Error)
	}
	p := seite(t, s, "/board")
	if !strings.Contains(p, `class="board-task-assignee"`) || !strings.Contains(p, ">dev</span>") {
		t.Fatal("assignee-Chip fehlt auf der Board-Karte")
	}
}
