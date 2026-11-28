package task

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fremdesBoard sind Karten, wie sie aus einem anderen Werkzeug kommen: eigene
// Felder auf oberster Ebene, in der Schreibweise ihres Autors.
func fremdesBoard(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	schreibe(t, dir, "104-auth.md", fremdeKarte)
	schreibe(t, dir, "105-eigene-einrueckung.md",
		"---\nid: \"105\"\nstate: ready\nmeta:\n    ticket: INT-9\nowner: christian\n---\n\n## Beschreibung\n\nText.\n")
	schreibe(t, dir, "106-passt-schon.md",
		"---\nid: \"106\"\nstate: ready\nschema: 1\nmeta:\n  ticket: INT-3\n---\nText\n")
	return dir
}

func schreibe(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestImportTrockenSchreibtNichts: gezeigt wird, was umziehen würde.
func TestImportTrockenSchreibtNichts(t *testing.T) {
	dir := fremdesBoard(t)
	vorher, err := os.ReadFile(filepath.Join(dir, "104-auth.md"))
	if err != nil {
		t.Fatal(err)
	}

	rep, err := Import(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Checked != 3 || len(rep.Files) != 2 || rep.Pending() != 2 || rep.Done() != 0 {
		t.Fatalf("Bericht = %+v", rep)
	}
	if got := strings.Join(rep.Files[0].Moved, ","); got != "prioritaet,labels" {
		t.Fatalf("Felder = %q", got)
	}
	if rep.Files[0].ID != "104" {
		t.Fatalf("ID = %q", rep.Files[0].ID)
	}
	nachher, err := os.ReadFile(filepath.Join(dir, "104-auth.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(vorher) != string(nachher) {
		t.Fatalf("ohne --write wurde geschrieben:\n%s", nachher)
	}
}

// TestImportVerschiebtDenWortlaut ist die Zusage: verschoben wird, was
// dasteht — Listen, Verschachtelung, Kommentare. Danach lädt die Karte.
func TestImportVerschiebtDenWortlaut(t *testing.T) {
	dir := fremdesBoard(t)
	rep, err := Import(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Done() != 2 || rep.Refused() != 0 {
		t.Fatalf("Bericht = %+v", rep)
	}
	got, err := os.ReadFile(filepath.Join(dir, "104-auth.md"))
	if err != nil {
		t.Fatal(err)
	}
	want := `---
id: "104"
title: Aus fremdem Board
state: review
meta:
  # das kam aus dem alten Werkzeug
  prioritaet: hoch
  labels:
    - backend
    - security
---

## Beschreibung

Text.
`
	if string(got) != want {
		t.Fatalf("--- erwartet ---\n%s\n--- bekommen ---\n%s", want, got)
	}
	// Die Karte lädt jetzt, und die Felder gehören weiter dem Nutzer.
	tk, err := Load(filepath.Join(dir, "104-auth.md"))
	if err != nil {
		t.Fatalf("die Karte lädt nicht: %v", err)
	}
	if tk.Meta["prioritaet"] != "hoch" {
		t.Fatalf("meta = %+v", tk.Meta)
	}
	if labels, ok := tk.Meta["labels"].([]any); !ok || len(labels) != 2 {
		t.Fatalf("die Liste ist nicht durchgekommen: %+v", tk.Meta["labels"])
	}
}

// TestImportFolgtDerEinrueckung: wer `meta:` mit vier Leerzeichen geschrieben
// hat, bekommt vier Leerzeichen. Alles andere lädt nicht.
func TestImportFolgtDerEinrueckung(t *testing.T) {
	dir := fremdesBoard(t)
	if _, err := Import(dir, true); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "105-eigene-einrueckung.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "    ticket: INT-9\n    owner: christian\n") {
		t.Fatalf("Einrückung:\n%s", got)
	}
	if _, err := Load(filepath.Join(dir, "105-eigene-einrueckung.md")); err != nil {
		t.Fatalf("die Karte lädt nicht: %v", err)
	}
}

// TestImportIstIdempotent: der zweite Lauf hat nichts zu tun.
func TestImportIstIdempotent(t *testing.T) {
	dir := fremdesBoard(t)
	if _, err := Import(dir, true); err != nil {
		t.Fatal(err)
	}
	nach, err := os.ReadFile(filepath.Join(dir, "104-auth.md"))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Import(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Files) != 0 {
		t.Fatalf("der zweite Lauf findet noch etwas: %+v", rep.Files)
	}
	wieder, err := os.ReadFile(filepath.Join(dir, "104-auth.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(nach) != string(wieder) {
		t.Fatal("der zweite Lauf hat die Datei angefasst")
	}
}

// TestImportUeberschreibtNichts: ein Name, den `meta:` schon führt, wird nicht
// überschrieben — und dann bleibt die ganze Datei stehen.
func TestImportUeberschreibtNichts(t *testing.T) {
	dir := t.TempDir()
	src := "---\nid: \"104\"\nstate: ready\nticket: NEU-1\nmeta:\n  ticket: ALT-9\n---\nText\n"
	path := schreibe(t, dir, "104-doppelt.md", src)

	rep, err := Import(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Refused() != 1 || rep.Done() != 0 {
		t.Fatalf("Bericht = %+v", rep)
	}
	if !strings.Contains(rep.Files[0].Refused, "bereits") {
		t.Fatalf("Begründung = %q", rep.Files[0].Refused)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != src {
		t.Fatalf("die Datei wurde angefasst:\n%s", got)
	}
}

// TestImportLaesstKaputtesStehen: was auch nach dem Umzug nicht lädt, bleibt
// unberührt — sonst verschwände der Grund hinter einem halben Umzug.
func TestImportLaesstKaputtesStehen(t *testing.T) {
	dir := t.TempDir()
	// Ohne `id` lädt die Karte nicht, auch wenn das Fremdfeld umzieht.
	src := "---\ntitle: Ohne Kennung\nstate: ready\nowner: christian\n---\nText\n"
	path := schreibe(t, dir, "107-ohne-id.md", src)

	rep, err := Import(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Refused() != 1 || rep.Done() != 0 {
		t.Fatalf("Bericht = %+v", rep)
	}
	if !strings.Contains(rep.Files[0].Refused, "auch danach") {
		t.Fatalf("Begründung = %q", rep.Files[0].Refused)
	}
	if len(rep.Files[0].Moved) != 0 {
		t.Fatalf("ein halber Umzug wurde gemeldet: %+v", rep.Files[0])
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != src {
		t.Fatalf("die Datei wurde angefasst:\n%s", got)
	}
}

// TestImportUebergehtWasKeineKarteIst: eine Notiz ohne Frontmatter ist nicht
// die Sache dieses Kommandos. Sie wird genannt, hält aber den Exitcode nicht
// oben — sonst bliebe ein Projekt für immer rot, obwohl die Arbeit getan ist.
func TestImportUebergehtWasKeineKarteIst(t *testing.T) {
	dir := fremdesBoard(t)
	schreibe(t, dir, "notizen.md", "nur Prosa, keine Karte\n")

	rep, err := Import(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Skipped) != 1 || rep.Skipped[0] != "notizen.md" {
		t.Fatalf("Skipped = %v", rep.Skipped)
	}
	if rep.Refused() != 0 {
		t.Fatalf("eine Datei ohne Frontmatter zählt als Ablehnung: %+v", rep.Files)
	}
	if rep.Checked != 4 {
		t.Fatalf("geprüft = %d", rep.Checked)
	}
}

// TestImportOhneVerzeichnis: ein Projekt ohne Aufgaben ist kein Fehler.
func TestImportOhneVerzeichnis(t *testing.T) {
	rep, err := Import(filepath.Join(t.TempDir(), "gibtsnicht"), true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Checked != 0 || len(rep.Files) != 0 {
		t.Fatalf("Bericht = %+v", rep)
	}
}
