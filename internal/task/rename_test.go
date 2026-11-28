package task

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const eigenerName = `---
id: "210"
title: OAuth Refresh
state: review
schema: 1
meta:
  ticket: INT-77
---

## Beschreibung

Dieser Text steht nirgends sonst.
`

// TestRenameTrockenBenenntNichtUm: gezeigt wird, was passieren würde.
func TestRenameTrockenBenenntNichtUm(t *testing.T) {
	dir := t.TempDir()
	schreibe(t, dir, "oauth.md", eigenerName)

	rep, err := Rename(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Checked != 1 || len(rep.Files) != 1 || rep.Pending() != 1 || rep.Done() != 0 {
		t.Fatalf("Bericht = %+v", rep)
	}
	f := rep.Files[0]
	if f.ID != "210" || f.To != "210-oauth-refresh.md" {
		t.Fatalf("Datei = %+v", f)
	}
	if _, err := os.Stat(filepath.Join(dir, "oauth.md")); err != nil {
		t.Fatalf("ohne --write wurde umbenannt: %v", err)
	}
}

// TestRenameMachtAuffindbar ist der Zweck: die Zustandsmaschine sucht über den
// Dateinamen, die Kennung steht im Frontmatter (ADR 0023).
func TestRenameMachtAuffindbar(t *testing.T) {
	dir := t.TempDir()
	schreibe(t, dir, "oauth.md", eigenerName)
	if _, err := Find(dir, "210"); err == nil {
		t.Fatal("die Datei war vorher schon auffindbar — der Test prüft nichts")
	}

	rep, err := Rename(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Done() != 1 || rep.Refused() != 0 {
		t.Fatalf("Bericht = %+v", rep)
	}
	tk, err := Find(dir, "210")
	if err != nil {
		t.Fatalf("auch danach nicht auffindbar: %v", err)
	}
	if filepath.Base(tk.Path) != "210-oauth-refresh.md" {
		t.Fatalf("Pfad = %s", tk.Path)
	}
	// Der Inhalt ist unberührt — umbenannt wird die Datei, nicht ihr Text.
	raw, err := os.ReadFile(tk.Path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != eigenerName {
		t.Fatalf("der Inhalt wurde angefasst:\n%s", raw)
	}
	if _, err := os.Stat(filepath.Join(dir, "oauth.md")); err == nil {
		t.Fatal("die alte Datei liegt noch da")
	}
}

// TestRenameLaesstAuffindbareInRuhe ist die tragende Regel: umbenannt wird
// nur, was unauffindbar ist. Sonst wanderten nach jedem `task edit --title`
// die Dateinamen, und jeder Verweis darauf wäre regelmäßig falsch.
func TestRenameLaesstAuffindbareInRuhe(t *testing.T) {
	dir := t.TempDir()
	// Der Slug passt nicht zum Titel — auffindbar ist die Datei trotzdem.
	schreibe(t, dir, "212-ganz-alter-slug.md",
		"---\nid: \"212\"\ntitle: Längst umbenannt\nstate: ready\nschema: 1\n---\nText\n")
	// Und eine ohne Slug.
	schreibe(t, dir, "213.md",
		"---\nid: \"213\"\ntitle: Ohne Slug\nstate: ready\nschema: 1\n---\nText\n")

	rep, err := Rename(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Files) != 0 {
		t.Fatalf("eine auffindbare Datei wurde umbenannt: %+v", rep.Files)
	}
	for _, name := range []string{"212-ganz-alter-slug.md", "213.md"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("%s fehlt: %v", name, err)
		}
	}
}

// TestRenameIstIdempotent: der zweite Lauf hat nichts zu tun.
func TestRenameIstIdempotent(t *testing.T) {
	dir := t.TempDir()
	schreibe(t, dir, "oauth.md", eigenerName)
	if _, err := Rename(dir, true); err != nil {
		t.Fatal(err)
	}
	rep, err := Rename(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Files) != 0 {
		t.Fatalf("der zweite Lauf findet noch etwas: %+v", rep.Files)
	}
}

// TestRenameLehntDoppelteKennungAb: beide Dateien wollten denselben Namen.
// Das ist kein Umzug, sondern ein Datenverlust — und welche gilt, kann nur der
// Autor sagen (ADR 0019).
func TestRenameLehntDoppelteKennungAb(t *testing.T) {
	dir := t.TempDir()
	schreibe(t, dir, "a.md", "---\nid: \"213\"\ntitle: Doppelt\nstate: ready\n---\nA\n")
	schreibe(t, dir, "b.md", "---\nid: \"213\"\ntitle: Doppelt\nstate: ready\n---\nB\n")

	rep, err := Rename(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Refused() != 2 || rep.Done() != 0 {
		t.Fatalf("Bericht = %+v", rep)
	}
	for _, f := range rep.Files {
		if !strings.Contains(f.Refused, "2 Dateien") {
			t.Fatalf("Begründung = %q", f.Refused)
		}
		if f.To != "" {
			t.Fatalf("ein Ziel wurde genannt: %+v", f)
		}
	}
	for _, name := range []string{"a.md", "b.md"} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("%s wurde angefasst: %v", name, err)
		}
		if len(raw) == 0 {
			t.Fatalf("%s ist leer", name)
		}
	}
}

// TestRenameLoestDenPlatztauscher: liegt auf dem Zielnamen eine Datei, die
// selbst falsch heißt, bekommt zuerst sie ihren Namen — danach ist das Ziel
// frei. Beide Karten sind hinterher auffindbar, und keine ist verloren.
func TestRenameLoestDenPlatztauscher(t *testing.T) {
	dir := t.TempDir()
	schreibe(t, dir, "oauth.md", eigenerName)
	schreibe(t, dir, "210-oauth-refresh.md",
		"---\nid: \"999\"\ntitle: Jemand anders\nstate: ready\nschema: 1\n---\nFremder Text\n")

	rep, err := Rename(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Done() != 2 || rep.Refused() != 0 {
		t.Fatalf("Bericht = %+v", rep)
	}
	for id, name := range map[string]string{"210": "210-oauth-refresh.md", "999": "999-jemand-anders.md"} {
		tk, err := Find(dir, id)
		if err != nil {
			t.Fatalf("%s ist nicht auffindbar: %v", id, err)
		}
		if filepath.Base(tk.Path) != name {
			t.Fatalf("%s liegt als %s", id, filepath.Base(tk.Path))
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, "999-jemand-anders.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "Fremder Text") {
		t.Fatalf("die fremde Karte hat ihren Text verloren:\n%s", raw)
	}
}

// TestRenameUeberschreibtNichts: ist der Platz von einer Datei belegt, die
// richtig heißt, bleibt alles stehen. Eine Umbenennung, die eine andere Karte
// überschreibt, wäre der Datenverlust, den ADR 0021 beseitigt hat.
func TestRenameUeberschreibtNichts(t *testing.T) {
	dir := t.TempDir()
	schreibe(t, dir, "oauth.md", eigenerName)
	// Diese Datei ist über ihre eigene Kennung auffindbar und damit kein
	// Fall für das Kommando — sie bleibt, wo sie ist.
	ziel := schreibe(t, dir, "210-oauth-refresh.md",
		"---\nid: \"210-oauth-refresh\"\ntitle: Jemand anders\nstate: ready\nschema: 1\n---\nFremder Text\n")

	rep, err := Rename(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Refused() != 1 || rep.Done() != 0 {
		t.Fatalf("Bericht = %+v", rep)
	}
	if !strings.Contains(rep.Files[0].Refused, "liegt schon da") {
		t.Fatalf("Begründung = %q", rep.Files[0].Refused)
	}
	raw, err := os.ReadFile(ziel)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "Fremder Text") {
		t.Fatalf("die fremde Datei wurde überschrieben:\n%s", raw)
	}
	if _, err := os.Stat(filepath.Join(dir, "oauth.md")); err != nil {
		t.Fatalf("die eigene Datei ist weg: %v", err)
	}
}

// TestRenameUebergehtWasKeineKarteIst: wie beim Importeur hält eine Notiz ohne
// Frontmatter den Exitcode nicht oben.
func TestRenameUebergehtWasKeineKarteIst(t *testing.T) {
	dir := t.TempDir()
	schreibe(t, dir, "notizen.md", "nur Prosa\n")
	schreibe(t, dir, "oauth.md", eigenerName)

	rep, err := Rename(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Skipped) != 1 || rep.Skipped[0] != "notizen.md" {
		t.Fatalf("Skipped = %v", rep.Skipped)
	}
	if rep.Refused() != 0 || rep.Done() != 1 {
		t.Fatalf("Bericht = %+v", rep)
	}
}

// TestRenameOhneVerzeichnis: ein Projekt ohne Aufgaben ist kein Fehler.
func TestRenameOhneVerzeichnis(t *testing.T) {
	rep, err := Rename(filepath.Join(t.TempDir(), "gibtsnicht"), true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Checked != 0 || len(rep.Files) != 0 {
		t.Fatalf("Bericht = %+v", rep)
	}
}

// TestDateinameIstEineQuelle: `Create` legt Dateien so an, `Rename` benennt so
// um, `Find` sucht so. Zwei Regeln hätten irgendwann eine Datei ergeben, die
// angelegt wird und nicht gefunden werden kann.
func TestDateinameIstEineQuelle(t *testing.T) {
	cases := []struct{ id, title, want string }{
		{"104", "OAuth Refresh", "104-oauth-refresh.md"},
		{"104", "", "104.md"},
		{"104", "104", "104.md"},
		{"104", "Ärger mit Umlauten", "104-aerger-mit-umlauten.md"},
	}
	for _, c := range cases {
		if got := FileName(c.id, c.title); got != c.want {
			t.Fatalf("FileName(%q, %q) = %q, erwartet %q", c.id, c.title, got, c.want)
		}
		dir := t.TempDir()
		schreibe(t, dir, c.want, "---\nid: \""+c.id+"\"\nstate: ready\n---\nText\n")
		if _, err := Find(dir, c.id); err != nil {
			t.Fatalf("%s ist nicht auffindbar: %v", c.want, err)
		}
	}
}
