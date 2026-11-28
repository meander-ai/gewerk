package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
)

// ausFremdemBoard legt eine Karte an, wie sie aus einem anderen Werkzeug
// kommt: eigene Felder auf oberster Ebene, kein `schema`, Prosa.
func ausFremdemBoard(t *testing.T, root, name, id, state string) string {
	t.Helper()
	path := filepath.Join(root, brand.Dir, "tasks", name)
	body := "---\nid: \"" + id + "\"\ntitle: Aus fremdem Board " + id + "\nstate: " + state + "\n" +
		"# das kam aus dem alten Werkzeug\nprioritaet: hoch\nlabels:\n  - backend\n  - security\n---\n\n" +
		"## Beschreibung\n\nDieser Text steht nirgends sonst.\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestEinFremdesBoardKommtDurch ist der Weg, den ein Projekt mit Karten aus
// einem anderen Werkzeug geht. Jedes der vier Kommandos beseitigt genau einen
// Grund, und vorher kommt keines von ihnen weiter.
func TestEinFremdesBoardKommtDurch(t *testing.T) {
	root := project(t)
	path := ausFremdemBoard(t, root, "210-auth.md", "210", "review")

	// Vorher: alle drei stehen an derselben Stelle.
	for _, argv := range [][]string{{"migrate"}, {"reconcile"}} {
		c, _, errOut := run(t, root, argv...)
		if c == 0 {
			t.Fatalf("%v endete mit 0, obwohl die Karte nicht lädt", argv)
		}
		if !strings.Contains(errOut, "unbekannte Systemfelder") {
			t.Fatalf("%v nennt den Grund nicht:\n%s", argv, errOut)
		}
	}

	// 1. Die Fremdfelder ziehen unter `meta:`.
	c, out, _ := run(t, root, "task", "import")
	if c != 0 {
		t.Fatalf("der trockene Lauf endete mit %d:\n%s", c, out)
	}
	if !strings.Contains(out, "prioritaet, labels") {
		t.Fatalf("der Plan nennt die Felder nicht:\n%s", out)
	}
	if c, _, e := run(t, root, "task", "import", "--write"); c != 0 {
		t.Fatalf("task import --write: %s", e)
	}

	// 2. Jetzt greift die Schemaversion.
	if c, _, e := run(t, root, "migrate", "--write"); c != 0 {
		t.Fatalf("migrate --write: %s", e)
	}
	// 3. Und die Karte kommt ins Log, in ihre Spalte.
	if c, _, e := run(t, root, "task", "adopt", "--write"); c != 0 {
		t.Fatalf("task adopt --write: %s", e)
	}
	// 4. Danach ist es still.
	if c, _, e := run(t, root, "reconcile"); c != 0 {
		t.Fatalf("reconcile: %s", e)
	}

	// Die Prosa ist da, die Felder gehören weiter dem Nutzer, und die Karte
	// steht in ihrer Spalte.
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Dieser Text steht nirgends sonst.",
		"  # das kam aus dem alten Werkzeug\n  prioritaet: hoch",
		"    - backend",
		"schema: 1",
	} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("%q fehlt in der Datei:\n%s", want, raw)
		}
	}
	c, out, _ = run(t, root, "board", "show")
	if c != 0 || !strings.Contains(out, "review (1)") {
		t.Fatalf("board show = %d:\n%s", c, out)
	}
	// Und von hier an gilt der Prozess.
	if c, _, e := run(t, root, "task", "advance", "210"); c != 0 {
		t.Fatalf("eine übernommene Karte lässt sich nicht bewegen: %s", e)
	}
}

// TestImportEnvelopeUndExitcode: mit --write hält eine Datei, die auch danach
// nicht lädt, den Exitcode oben — ohne --write nicht.
func TestImportEnvelopeUndExitcode(t *testing.T) {
	root := project(t)
	// Ein Name, den `meta:` schon führt: welcher Wert gilt, kann nur der
	// Autor sagen.
	path := filepath.Join(root, brand.Dir, "tasks", "211-doppelt.md")
	src := "---\nid: \"211\"\nstate: ready\nticket: NEU-1\nmeta:\n  ticket: ALT-9\n---\nText\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	if c, out, _ := run(t, root, "task", "import"); c != 0 {
		t.Fatalf("der trockene Lauf endete mit %d:\n%s", c, out)
	}
	c, out, _ := run(t, root, "--json", "task", "import", "--write")
	if c == 0 {
		t.Fatal("exit = 0, obwohl eine Datei nicht durchkam")
	}
	var env Envelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("stdout ist kein Envelope: %v\n%s", err, out)
	}
	if env.Error == nil || env.Error.Code != engine.CodeSchemaInvalid {
		t.Fatalf("Error = %+v", env.Error)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != src {
		t.Fatalf("die Datei wurde angefasst:\n%s", got)
	}
}

// TestImportNichtFuerAgenten: welche Felder dem Nutzer gehören, entscheidet
// der Nutzer.
func TestImportNichtFuerAgenten(t *testing.T) {
	root := project(t)
	_, out, _ := run(t, root, "--help")
	if !strings.Contains(out, "task import") {
		t.Fatalf("task import fehlt in der Hilfe:\n%s", out)
	}
	if strings.Contains(out, "* task import") {
		t.Fatal("task import ist für Agenten sichtbar")
	}
	ausFremdemBoard(t, root, "212-auth.md", "212", "ready")
	c, _, errOut := run(t, root, "--actor", "dev", "task", "import", "--write")
	if c == 0 {
		t.Fatal("eine Rolle durfte die Felder verschieben")
	}
	if !strings.Contains(errOut, engine.CodeCommandDenied) {
		t.Fatalf("stderr = %s", errOut)
	}
}

// TestEinFremdesBoardMitEigenenDateinamen ist der vollständige Weg: Karten aus
// einem anderen Werkzeug tragen fremde Felder *und* fremde Dateinamen. Fünf
// Kommandos, jedes beseitigt genau einen Grund (ADR 0023).
func TestEinFremdesBoardMitEigenenDateinamen(t *testing.T) {
	root := project(t)
	tasks := filepath.Join(root, brand.Dir, "tasks")
	// Eigener Dateiname, eigene Felder, keine Schemaversion.
	src := "---\nid: \"210\"\ntitle: OAuth Refresh\nstate: review\nprioritaet: hoch\n---\n\n" +
		"## Beschreibung\n\nDieser Text steht nirgends sonst.\n"
	if err := os.WriteFile(filepath.Join(tasks, "auth-refresh.md"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	// `task adopt` nennt beide Gründe, einen nach dem anderen.
	c, out, _ := run(t, root, "task", "adopt")
	if c != 0 {
		t.Fatalf("exit = %d:\n%s", c, out)
	}
	if !strings.Contains(out, "lädt nicht") {
		t.Fatalf("das Fremdfeld wird nicht genannt:\n%s", out)
	}

	if c, _, e := run(t, root, "task", "import", "--write"); c != 0 {
		t.Fatalf("task import: %s", e)
	}
	// Jetzt lädt die Karte, und der Dateiname ist der nächste Grund.
	c, out, _ = run(t, root, "task", "adopt")
	if c != 0 || !strings.Contains(out, "task rename") {
		t.Fatalf("adopt nennt den Weg nicht (%d):\n%s", c, out)
	}

	c, out, _ = run(t, root, "task", "rename")
	if c != 0 {
		t.Fatalf("der trockene Lauf endete mit %d:\n%s", c, out)
	}
	if !strings.Contains(out, "auth-refresh.md") || !strings.Contains(out, "210-oauth-refresh.md") {
		t.Fatalf("der Plan nennt den Umzug nicht:\n%s", out)
	}
	if c, _, e := run(t, root, "task", "rename", "--write"); c != 0 {
		t.Fatalf("task rename --write: %s", e)
	}
	for _, argv := range [][]string{{"migrate", "--write"}, {"task", "adopt", "--write"}, {"reconcile"}} {
		if c, _, e := run(t, root, argv...); c != 0 {
			t.Fatalf("%v: %s", argv, e)
		}
	}

	// Die Karte steht in ihrer Spalte, unter ihrem neuen Namen, mit ihrer
	// Prosa — und ein Zug zieht das Frontmatter jetzt nach.
	raw, err := os.ReadFile(filepath.Join(tasks, "210-oauth-refresh.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Dieser Text steht nirgends sonst.", "  prioritaet: hoch", "schema: 1"} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("%q fehlt:\n%s", want, raw)
		}
	}
	if c, _, e := run(t, root, "task", "advance", "210"); c != 0 {
		t.Fatalf("task advance: %s", e)
	}
	c, out, _ = run(t, root, "task", "show", "210")
	if c != 0 || !strings.Contains(out, "done") {
		t.Fatalf("task show (%d):\n%s", c, out)
	}
	if strings.Contains(out, "ABWEICHUNG") {
		t.Fatalf("nach dem Zug weicht das Frontmatter ab:\n%s", out)
	}
}

// TestRenameNichtFuerAgenten: wie die Dateien eines Projekts heißen,
// entscheidet der Mensch.
func TestRenameNichtFuerAgenten(t *testing.T) {
	root := project(t)
	_, out, _ := run(t, root, "--help")
	if !strings.Contains(out, "task rename") {
		t.Fatalf("task rename fehlt in der Hilfe:\n%s", out)
	}
	if strings.Contains(out, "* task rename") {
		t.Fatal("task rename ist für Agenten sichtbar")
	}
	c, _, errOut := run(t, root, "--actor", "dev", "task", "rename", "--write")
	if c == 0 {
		t.Fatal("eine Rolle durfte umbenennen")
	}
	if !strings.Contains(errOut, engine.CodeCommandDenied) {
		t.Fatalf("stderr = %s", errOut)
	}
}
