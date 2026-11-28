package task

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// handgeschrieben ist eine Datei, wie ein Mensch sie schreibt: eigene
// Reihenfolge im `meta:`-Block, ein Kommentar darin, zwei Leerzeichen
// Einrückung.
const handgeschrieben = `---
id: "104"
title: OAuth Refresh
state: ready
schema: 1
meta:
  zebra: letztes
  # das hier erklärt etwas
  alpha: erstes
  verschachtelt:
    b: 2
    a: 1
---

## Beschreibung

Der Token läuft ab.
`

// TestMetaBleibtUnangetastet ist die Zusage aus §2, Invariante 1: der
// `meta:`-Block gehört dem Nutzer. Ein Kommando, das `state` setzt, darf dort
// nicht umsortieren, nicht einrücken und keinen Kommentar verlieren.
//
// Dass das eine eigene Zusage braucht, zeigt `Save()`: es erzeugt das
// Frontmatter neu und liefert den Block alphabetisch sortiert, vier Leerzeichen
// eingerückt und ohne den Kommentar zurück.
func TestMetaBleibtUnangetastet(t *testing.T) {
	f, body, err := ParseFront(handgeschrieben)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Set("state", "doing"); err != nil {
		t.Fatal(err)
	}
	got := f.Document(body)

	want := strings.Replace(handgeschrieben, "state: ready", "state: doing", 1)
	if got != want {
		t.Fatalf("Datei weicht über die eine Zeile hinaus ab:\n--- erwartet ---\n%s\n--- bekommen ---\n%s", want, got)
	}
}

// TestSaveSortiertMeta hält fest, warum dieses Paket Front braucht. Ändert
// sich das Verhalten von Save(), ist diese Begründung hinfällig — dann soll
// der Test auffallen und nicht die Begründung im Kommentar stehen bleiben.
func TestSaveSortiertMeta(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "104-oauth.md")
	if err := os.WriteFile(path, []byte(handgeschrieben), 0o644); err != nil {
		t.Fatal(err)
	}
	tk, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := tk.Save(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "erklärt etwas") {
		t.Skip("Save() hält Kommentare — Front ist dafür nicht mehr nötig")
	}
	if !strings.Contains(string(raw), "    alpha: erstes") {
		t.Fatalf("Save() rückt anders ein als erwartet:\n%s", raw)
	}
}

// TestUnveraendertOhneAenderung: Lesen und Schreiben ohne Änderung ergibt
// dieselbe Datei. Ohne das wäre jeder Lauf von `reconcile --write` ein Diff.
func TestUnveraendertOhneAenderung(t *testing.T) {
	f, body, err := ParseFront(handgeschrieben)
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Document(body); got != handgeschrieben {
		t.Fatalf("Durchlauf ändert die Datei:\n%q", got)
	}
}

// TestEinfuegenAnSeinemPlatz: ein Feld, das es noch nicht gab, kommt an seine
// Stelle in Canonical und nicht ans Ende — sonst stünde `schema` hinter `meta`.
func TestEinfuegenAnSeinemPlatz(t *testing.T) {
	src := `---
id: "7"
title: Ohne Schema
state: backlog
meta:
  wer: mensch
---
Text
`
	f, body, err := ParseFront(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Set("schema", 1); err != nil {
		t.Fatal(err)
	}
	got := f.Document(body)
	if !strings.Contains(got, "state: backlog\nschema: 1\nmeta:") {
		t.Fatalf("schema steht nicht zwischen state und meta:\n%s", got)
	}
	if err := f.Validate(); err != nil {
		t.Fatalf("Ergebnis lädt nicht: %v", err)
	}
}

// TestKommentarBleibtBeiSeinemFeld: wird vor einem Feld eingefügt, über dem
// ein Kommentar steht, gehört der Kommentar weiter zu diesem Feld.
func TestKommentarBleibtBeiSeinemFeld(t *testing.T) {
	src := `---
id: "7"
state: backlog
# was der Nutzer hier ablegt, geht uns nichts an
meta:
  wer: mensch
---
`
	f, body, err := ParseFront(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Set("schema", 1); err != nil {
		t.Fatal(err)
	}
	if got := f.Document(body); !strings.Contains(got, "schema: 1\n# was der Nutzer") {
		t.Fatalf("Kommentar steht nicht mehr über meta:\n%s", got)
	}
}

// TestUmbenennenBehaeltPlatzUndWert ist der Handgriff, den eine
// Schemaänderung am häufigsten braucht.
func TestUmbenennenBehaeltPlatzUndWert(t *testing.T) {
	src := `---
id: "7"
state: backlog
kb:
  - docs/auth.md
  - docs/token.md
schema: 1
---
`
	f, body, err := ParseFront(src)
	if err != nil {
		t.Fatal(err)
	}
	if !f.Rename("kb", "wissen") {
		t.Fatal("Rename hat nichts gefunden")
	}
	got := f.Document(body)
	if !strings.Contains(got, "state: backlog\nwissen:\n  - docs/auth.md\n  - docs/token.md\nschema: 1") {
		t.Fatalf("Umbenennen hat mehr geändert als den Namen:\n%s", got)
	}
	if f.Rename("gibtsnicht", "egal") {
		t.Fatal("Rename meldet Erfolg für ein Feld, das es nicht gibt")
	}
}

// TestWertUndKennung: `id: "104"` bleibt eine Zeichenkette. Ein `104` ohne
// Anführungszeichen wäre eine Zahl, und die Datei trüge eine andere Kennung
// als ihr Name.
func TestWertUndKennung(t *testing.T) {
	enc, err := EncodeScalar("104")
	if err != nil {
		t.Fatal(err)
	}
	if enc != `"104"` {
		t.Fatalf("EncodeScalar(%q) = %s", "104", enc)
	}
	if enc, err := EncodeScalar("ready"); err != nil || enc != "ready" {
		t.Fatalf("EncodeScalar(ready) = %q, %v", enc, err)
	}
	if enc, err := EncodeScalar(2); err != nil || enc != "2" {
		t.Fatalf("EncodeScalar(2) = %q, %v", enc, err)
	}
}

// TestValidateLehntFremdfeldAb: Invariante 1 gilt auch für das Ergebnis eines
// Migrationsschritts. Ein Schritt, der ein Feld auf oberster Ebene erfindet,
// soll auffallen, bevor die Datei geschrieben wird.
func TestValidateLehntFremdfeldAb(t *testing.T) {
	f, _, err := ParseFront(handgeschrieben)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Set("prioritaet", "hoch"); err != nil {
		t.Fatal(err)
	}
	err = f.Validate()
	if err == nil {
		t.Fatal("ein unbekanntes Systemfeld wurde angenommen")
	}
	if !strings.Contains(err.Error(), "meta") {
		t.Fatalf("die Meldung nennt den Ausweg nicht: %v", err)
	}
}

// TestLoadFrontUndSchreiben prüft den Weg über die Datei samt Nachbardatei.
func TestLoadFrontUndSchreiben(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "104-oauth.md")
	if err := os.WriteFile(path, []byte(handgeschrieben), 0o644); err != nil {
		t.Fatal(err)
	}
	f, body, err := LoadFront(path)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := f.Value("state"); !ok || v != "ready" {
		t.Fatalf("Value(state) = %q, %v", v, ok)
	}
	if err := f.Set("state", "done"); err != nil {
		t.Fatal(err)
	}
	if err := WriteFront(path, f, body); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != strings.Replace(handgeschrieben, "state: ready", "state: done", 1) {
		t.Fatalf("geschriebene Datei:\n%s", raw)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("die Nachbardatei blieb liegen: %d Dateien", len(entries))
	}
	// Dieselbe Datei muss weiter durch den regulären Leser gehen.
	if tk, err := Load(path); err != nil || tk.State != "done" {
		t.Fatalf("Load nach WriteFront: %v, state=%v", err, tk)
	}
}

// TestFehlendesFrontmatter: eine Datei ohne Frontmatter ist kein Task.
func TestFrontmatterFehlt(t *testing.T) {
	if _, _, err := ParseFront("nur Prosa\n"); err == nil {
		t.Fatal("eine Datei ohne Frontmatter wurde angenommen")
	}
}
