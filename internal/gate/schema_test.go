package gate

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/meander-ai/gewerk/internal/config"
)

func TestHasText(t *testing.T) {
	for line, want := range map[string]bool{
		"":                     false,
		"- [ ]":                false,
		"- [ ] ":               false,
		"* [x]":                false,
		"1.":                   false,
		"-":                    false,
		"- [ ] Login klappt":   true,
		"- Login klappt":       true,
		"1. erst das":          true,
		"Fließtext":            true,
		"- [x] erledigt: Test": true,
	} {
		if got := hasText(line); got != want {
			t.Errorf("hasText(%q) = %v, erwartet %v", line, got, want)
		}
	}
}

func TestSchemaGate(t *testing.T) {
	root := t.TempDir()
	write := func(body string) {
		if err := os.WriteFile(filepath.Join(root, "1.md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	g := config.Gate{Type: config.GateTypeSchema, Sections: []string{"Beschreibung", "Akzeptanzkriterien"}}
	req := Request{Workspace: root, Task: map[string]any{"id": "1", "path": "1.md"}}

	// Die Vorlage: Überschriften da, aber nur Platzhalter darunter.
	write("---\nid: \"1\"\n---\n\n## Beschreibung\n\n\n## Akzeptanzkriterien\n\n- [ ]\n")
	r, err := Run(g, req)
	if err != nil || r.Pass {
		t.Fatalf("leere Vorlage bestanden: %+v %v", r, err)
	}

	write("## Beschreibung\n\nLogin reparieren.\n\n## Akzeptanzkriterien\n\n- [ ]\n")
	if r, _ := Run(g, req); r.Pass {
		t.Fatal("ohne Kriterium bestanden")
	}

	write("## Beschreibung\n\nLogin reparieren.\n\n## Akzeptanzkriterien\n\n- [ ] Login mit gültigem Passwort klappt\n")
	if r, _ := Run(g, req); !r.Pass {
		t.Fatalf("vollständige Aufgabe abgelehnt: %s", r.Reason)
	}

	// Ohne Task-Datei: abgelehnt, nicht defekt.
	r, err = Run(g, Request{Workspace: root, Task: map[string]any{"id": "2"}})
	if err != nil || r.Pass {
		t.Fatalf("ohne Datei: %+v %v", r, err)
	}
}
