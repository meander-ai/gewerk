package task

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAssigneeFrontmatter prüft den neuen Systemfeld-Vertrag: `assignee`
// gehört zu den Systemfeldern, lädt, überlebt den Save-Roundtrip — und
// unbekannte Felder bleiben weiter verboten (Invariante 1).
func TestAssigneeFrontmatter(t *testing.T) {
	if !IsSystemField("assignee") {
		t.Fatal("assignee ist kein Systemfeld — Canonical fehlt er")
	}
	dir := t.TempDir()
	pfad := filepath.Join(dir, "104-demo.md")
	inhalt := "---\n" +
		"id: \"104\"\n" +
		"title: Demo\n" +
		"state: doing\n" +
		"assignee: dev-senior\n" +
		"schema: 1\n" +
		"---\n\n" +
		"## Beschreibung\n\nText.\n"
	if err := os.WriteFile(pfad, []byte(inhalt), 0o644); err != nil {
		t.Fatal(err)
	}
	tk, err := Load(pfad)
	if err != nil {
		t.Fatalf("laden mit assignee: %v", err)
	}
	if tk.Assignee != "dev-senior" {
		t.Fatalf("assignee = %q, erwartet dev-senior", tk.Assignee)
	}
	// Roundtrip: Save darf den assignee nicht verlieren.
	if err := tk.Save(); err != nil {
		t.Fatal(err)
	}
	tk2, err := Load(pfad)
	if err != nil {
		t.Fatalf("reload nach save: %v", err)
	}
	if tk2.Assignee != "dev-senior" {
		t.Fatalf("assignee nach roundtrip = %q", tk2.Assignee)
	}
	// Ein fremdes Feld (hier: agent statt assignee) bleibt verboten.
	fremd := strings.Replace(inhalt, "assignee: dev-senior", "agent: dev-senior", 1)
	if err := os.WriteFile(pfad, []byte(fremd), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(pfad); err == nil {
		t.Fatal("unbekanntes Feld `agent` wurde nicht abgelehnt")
	}
}
