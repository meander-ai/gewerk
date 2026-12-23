package task

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTask(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "104-oauth.md")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLaden(t *testing.T) {
	p := writeTask(t, `---
id: 104
title: OAuth Refresh
state: doing
schema: 1
kb:
  - auth/oauth
meta:
  epic: billing
---

## Beschreibung

Text.
`)
	tk, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	// `id: 104` ist YAML-seitig eine Zahl; die ID bleibt trotzdem eine
	// Zeichenkette, damit auch nicht-numerische Kennungen möglich sind.
	if tk.ID != "104" {
		t.Fatalf("ID = %q, erwartet \"104\"", tk.ID)
	}
	if tk.State != "doing" || tk.Title != "OAuth Refresh" {
		t.Fatalf("Frontmatter falsch gelesen: %+v", tk)
	}
	if len(tk.KB) != 1 || tk.KB[0] != "auth/oauth" {
		t.Fatalf("KB = %v", tk.KB)
	}
	if tk.Meta["epic"] != "billing" {
		t.Fatalf("Meta = %v", tk.Meta)
	}
	if !strings.Contains(tk.Body, "## Beschreibung") {
		t.Fatalf("Body = %q", tk.Body)
	}
}

// TestFremdesSystemfeldWirdAbgelehnt setzt §2, Invariante 1 durch: das
// Frontmatter-Schema gehört dem Framework, Nutzerdaten gehören unter `meta`.
// Ein stillschweigend ignoriertes Feld wäre die schlechtere Antwort — der
// Nutzer glaubte dann, es hätte eine Wirkung.
func TestFremdesSystemfeldWirdAbgelehnt(t *testing.T) {
	_, err := Load(writeTask(t, "---\nid: 104\nstate: doing\nschema: 1\npriority: hoch\n---\n"))
	if err == nil {
		t.Fatal("unbekanntes Systemfeld wurde angenommen")
	}
	if !strings.Contains(err.Error(), "priority") || !strings.Contains(err.Error(), "meta") {
		t.Fatalf("Fehler nennt weder Feld noch Ausweg: %v", err)
	}
}

// TestRundlaufErhaeltNutzerdaten: das Framework reicht `meta` und die Prosa
// unverändert durch (§6: "Prosa gehört der Datei").
func TestRundlaufErhaeltNutzerdaten(t *testing.T) {
	body := `---
id: 104
title: OAuth
state: backlog
schema: 1
meta:
  epic: billing
  sprints:
    - 41
    - 42
---

## Beschreibung

Absatz mit  doppeltem  Abstand und *Markdown*.

## Umsetzungsnotiz

- Punkt
`
	p := writeTask(t, body)
	tk, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	wantBody := tk.Body
	tk.State = "ready"
	if err := tk.Save(); err != nil {
		t.Fatal(err)
	}
	again, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if again.Body != wantBody {
		t.Fatalf("Body verändert:\n--- vorher ---\n%q\n--- nachher ---\n%q", wantBody, again.Body)
	}
	if again.Meta["epic"] != "billing" {
		t.Fatalf("meta.epic verloren: %v", again.Meta)
	}
	sprints, ok := again.Meta["sprints"].([]any)
	if !ok || len(sprints) != 2 {
		t.Fatalf("meta.sprints verloren: %#v", again.Meta["sprints"])
	}
	if again.State != "ready" {
		t.Fatalf("State = %q, erwartet ready", again.State)
	}
}

func TestKaputtesFrontmatter(t *testing.T) {
	cases := map[string]string{
		"ohne frontmatter":  "# Nur Text\n",
		"nicht geschlossen": "---\nid: 104\nstate: doing\n",
		"ohne id":           "---\nstate: doing\nschema: 1\n---\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(writeTask(t, body)); err == nil {
				t.Fatal("wurde ohne Fehler gelesen")
			}
		})
	}
}

func TestSlug(t *testing.T) {
	cases := map[string]string{
		"OAuth Refresh":      "oauth-refresh",
		"Größe & Maß prüfen": "groesse-mass-pruefen",
		"  Trim  ":           "trim",
		"104":                "104",
	}
	for in, want := range cases {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, erwartet %q", in, got, want)
		}
	}
}

func TestFind(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"104-oauth-refresh.md", "7-drift.md", "1041-anderes.md"} {
		id := strings.SplitN(n, "-", 2)[0]
		if err := os.WriteFile(filepath.Join(dir, n),
			[]byte("---\nid: "+id+"\nstate: backlog\nschema: 1\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Der Präfix 104 darf 1041 nicht mitgreifen.
	tk, err := Find(dir, "104")
	if err != nil {
		t.Fatal(err)
	}
	if tk.ID != "104" {
		t.Fatalf("ID = %q", tk.ID)
	}
	if _, err := Find(dir, "999"); err == nil {
		t.Fatal("unbekannte ID wurde gefunden")
	}
}

func TestAufgabeKenntModellUndRetries(t *testing.T) {
	tk, err := Load(writeTask(t, "---\nid: 1\nstate: doing\nschema: 1\nmodel: m-aufgabe\nretries: 2\n---\n"))
	if err != nil {
		t.Fatal(err)
	}
	if tk.Model != "m-aufgabe" || tk.Retries == nil || *tk.Retries != 2 || tk.Schema != 1 {
		t.Fatalf("%+v", tk)
	}
	if err := tk.Save(); err != nil {
		t.Fatal(err)
	}
	back, err := Load(tk.Path)
	if err != nil || back.Model != "m-aufgabe" || *back.Retries != 2 {
		t.Fatal(back, err)
	}
	o, err := Load(writeTask(t, "---\nid: 2\nstate: doing\nschema: 1\n---\n"))
	if err != nil || o.Model != "" || o.Retries != nil || o.Schema != 1 {
		t.Fatal(o, err)
	}
	if _, err := Load(writeTask(t, "---\nid: 3\nstate: doing\nschema: 1\nretries: 0\n---\n")); err == nil ||
		!strings.Contains(err.Error(), "retries muss mindestens 1 sein") {
		t.Fatal(err)
	}
}
