package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/brand"
)

// handgeschriebeneConfig: eigene Reihenfolge, eigene Zeilenumbrüche, ein
// Abschnitt, den kein Kommando anfasst.
const handgeschriebeneConfig = `{
  "$schema": "./config.schema.json",
  "board": {
    "states": ["backlog", "doing", "done"]
  },
  "transitions": [
    { "from": "backlog", "to": "doing" },
    { "from": "doing", "to": "done" }
  ],
  "deny": ["secrets/**"],
  "roles": {
    "dev": { "commands": ["task.advance"] },
    "analyst": { "commands": ["task.show"] }
  }
}
`

func docFor(t *testing.T, body string) (string, *Doc) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, brand.Dir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(root), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := LoadDoc(root)
	if err != nil {
		t.Fatal(err)
	}
	return root, d
}

// TestDocVersionFehlendIstNull ist der Unterschied zu `Load`: dort wird eine
// fehlende Version zur aktuellen. Für `migrate` ist "steht nicht drin" eine
// Angabe.
func TestDocVersionFehlendIstNull(t *testing.T) {
	_, d := docFor(t, handgeschriebeneConfig)
	if got := d.Version(); got != 0 {
		t.Fatalf("Version = %d, erwartet 0", got)
	}
	c, err := Load(filepath.Dir(filepath.Dir(d.Path())))
	if err != nil {
		t.Fatal(err)
	}
	if c.Version != Version {
		t.Fatalf("Load liest %d — die Begründung für Doc ist hinfällig", c.Version)
	}
}

// TestDocSchreibtNurDenEintrag: alles, was ein Schritt nicht anfasst, bleibt
// Zeichen für Zeichen stehen (dieselbe Zusage wie ADR 0015).
func TestDocSchreibtNurDenEintrag(t *testing.T) {
	root, d := docFor(t, handgeschriebeneConfig)
	d.SetVersion(1)
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(Path(root))
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(handgeschriebeneConfig,
		`"$schema": "./config.schema.json",`,
		"\"$schema\": \"./config.schema.json\",\n  \"version\": 1,", 1)
	if string(raw) != want {
		t.Fatalf("mehr als der eine Eintrag geändert:\n--- erwartet ---\n%s\n--- bekommen ---\n%s", want, raw)
	}
	if entries, _ := os.ReadDir(filepath.Join(root, brand.Dir)); len(entries) != 1 {
		t.Fatalf("die Nachbardatei blieb liegen: %d Dateien", len(entries))
	}
}

// TestDocVersionAnIhremPlatz: eine Config, die mit `board` beginnt, bekommt
// die Version davor und nicht ans Ende.
func TestDocVersionAnIhremPlatz(t *testing.T) {
	_, d := docFor(t, "{\n  \"board\": { \"states\": [\"a\", \"b\"] },\n  \"transitions\": [{ \"from\": \"a\", \"to\": \"b\" }]\n}\n")
	d.SetVersion(1)
	got := string(d.Bytes())
	if !strings.HasPrefix(got, "{\n  \"version\": 1,\n  \"board\"") {
		t.Fatalf("Version steht nicht an ihrem Platz:\n%s", got)
	}
}

// TestDocUmbenennenUndEntfernen sind die Handgriffe einer Schemaänderung.
func TestDocUmbenennenUndEntfernen(t *testing.T) {
	_, d := docFor(t, handgeschriebeneConfig)
	if !d.Has("deny") {
		t.Fatal("deny fehlt")
	}
	if !d.Remove("deny") {
		t.Fatal("Remove hat nichts gefunden")
	}
	if d.Has("deny") || d.Remove("deny") {
		t.Fatal("deny ist noch da")
	}
	if !d.Rename("roles", "gewerke") {
		t.Fatal("Rename hat nichts gefunden")
	}
	got := string(d.Bytes())
	if strings.Contains(got, `"roles"`) || !strings.Contains(got, `"gewerke"`) {
		t.Fatalf("Umbenennen hat nicht gewirkt:\n%s", got)
	}
	// Der Wert bleibt, wie er geschrieben war.
	if !strings.Contains(got, `"dev": { "commands": ["task.advance"] }`) {
		t.Fatalf("der Wert wurde umgeschrieben:\n%s", got)
	}
	if d.Rename("gibtsnicht", "egal") {
		t.Fatal("Rename meldet Erfolg für einen Eintrag, den es nicht gibt")
	}
}

// TestDocValidatePruefMitDemRichtigenLeser: §8 nennt eine nicht migrierbare
// Version "das Ende des Projekts". Ein Schritt, der eine Config hinterlässt,
// die das Programm nicht öffnet, muss vorher auffallen.
func TestDocValidatePruefMitDemRichtigenLeser(t *testing.T) {
	_, d := docFor(t, handgeschriebeneConfig)
	if !d.Remove("transitions") {
		t.Fatal("transitions fehlt")
	}
	if err := d.Validate(); err == nil {
		t.Fatal("eine Config ohne Übergänge wurde angenommen")
	}
}

// TestDocOhneDatei: ohne Config gibt es kein Projekt.
func TestDocOhneDatei(t *testing.T) {
	if _, err := LoadDoc(t.TempDir()); err == nil {
		t.Fatal("ein Verzeichnis ohne Config wurde angenommen")
	}
}

// TestDocKaputtesJSON: eine unlesbare Datei ist ein Fehler und kein leeres
// Dokument.
func TestDocKaputtesJSON(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, brand.Dir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(root), []byte("{ kaputt"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadDoc(root); err == nil {
		t.Fatal("kaputtes JSON wurde angenommen")
	}
}
