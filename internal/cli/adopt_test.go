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

// mitgebracht legt eine Karte an, wie ein Projekt sie mitbringt: Prosa,
// eigener `meta:`-Block, kein `schema`, und die Spalte, in der sie steht.
func mitgebracht(t *testing.T, root, name, id, state string) string {
	t.Helper()
	path := filepath.Join(root, brand.Dir, "tasks", name)
	body := "---\nid: \"" + id + "\"\ntitle: Mitgebracht " + id + "\nstate: " + state + "\nmeta:\n" +
		"  ticket: INT-77\n  # kommt aus dem alten Board\n  autor: christian\n---\n\n" +
		"## Beschreibung\n\nDieser Text steht nirgends sonst.\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestCreateUeberschreibtKeineDatei: der Weg, auf dem Prosa verloren ging.
func TestCreateUeberschreibtKeineDatei(t *testing.T) {
	root := project(t)
	path := mitgebracht(t, root, "210-mitgebracht.md", "210", "review")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	c, _, errOut := run(t, root, "task", "create", "210", "Neuer Titel")
	if c == 0 {
		t.Fatal("eine vorhandene Datei wurde überschrieben")
	}
	if !strings.Contains(errOut, engine.CodeTaskExists) || !strings.Contains(errOut, "adopt") {
		t.Fatalf("stderr = %s", errOut)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("die Datei wurde angefasst:\n%s", after)
	}
}

// TestEinMitgebrachtesBoard ist der Weg eines Projekts, das sein Board als
// Dateien mitbringt: nachführen, aufnehmen, und danach ist es still.
func TestEinMitgebrachtesBoard(t *testing.T) {
	root := project(t)
	mitgebracht(t, root, "210-mitgebracht.md", "210", "review")
	mitgebracht(t, root, "211-mitgebracht.md", "211", "doing")

	// 1. Die Dateien tragen keine Schemaversion.
	if c, _, _ := run(t, root, "migrate"); c == 0 {
		t.Fatal("migrate fand nichts an Dateien ohne `schema`")
	}
	if c, _, e := run(t, root, "migrate", "--write"); c != 0 {
		t.Fatalf("migrate --write: %s", e)
	}

	// 2. Im Log stehen sie noch nicht — `reconcile` sagt es und nennt den Weg.
	c, _, errOut := run(t, root, "reconcile")
	if c == 0 {
		t.Fatal("reconcile sah die mitgebrachten Karten nicht")
	}
	if !strings.Contains(errOut, "task adopt") {
		t.Fatalf("reconcile nennt den Weg nicht:\n%s", errOut)
	}

	// 3. Trocken ansehen: das Log ist append-only, hier wird nichts geraten.
	c, out, _ := run(t, root, "task", "adopt")
	if c != 0 {
		t.Fatalf("der trockene Lauf endete mit %d:\n%s", c, out)
	}
	if !strings.Contains(out, "review") || !strings.Contains(out, "doing") {
		t.Fatalf("der Plan nennt die Spalten nicht:\n%s", out)
	}

	// 4. Aufnehmen.
	c, out, errOut = run(t, root, "--json", "task", "adopt", "--write")
	if c != 0 {
		t.Fatalf("exit = %d: %s", c, errOut)
	}
	var env Envelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("stdout ist kein Envelope: %v\n%s", err, out)
	}
	if !env.OK {
		t.Fatalf("Envelope = %+v", env)
	}

	// 5. Die Karten stehen auf dem Board, in ihren Spalten.
	c, out, _ = run(t, root, "board", "show")
	if c != 0 {
		t.Fatalf("board show = %d", c)
	}
	for _, want := range []string{"review (1)", "doing (1)"} {
		if !strings.Contains(out, want) {
			t.Fatalf("%q fehlt im Board:\n%s", want, out)
		}
	}
	// 6. Und nichts weicht mehr ab.
	if c, _, e := run(t, root, "reconcile"); c != 0 {
		t.Fatalf("reconcile nach dem Aufnehmen: %s", e)
	}
	// 7. Die Prosa ist noch da.
	raw, err := os.ReadFile(filepath.Join(root, brand.Dir, "tasks", "210-mitgebracht.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "Dieser Text steht nirgends sonst.") ||
		!strings.Contains(string(raw), "  # kommt aus dem alten Board\n") {
		t.Fatalf("Datei = %s", raw)
	}
	// 8. Von hier an gilt der Prozess: ein Zug läuft über eine Kante.
	if c, _, e := run(t, root, "task", "advance", "210"); c != 0 {
		t.Fatalf("eine aufgenommene Karte lässt sich nicht bewegen: %s", e)
	}
}

// TestAdoptUnbekannteSpalte: mit --write hält der Exitcode den Rest auf, und
// die Meldung nennt beides — was ankam und was nicht.
func TestAdoptUnbekannteSpalte(t *testing.T) {
	root := project(t)
	mitgebracht(t, root, "210-mitgebracht.md", "210", "review")
	mitgebracht(t, root, "211-mitgebracht.md", "211", "gibtsnicht")

	// Trocken ist das kein Fehler: der Plan ist die Antwort auf die Frage.
	c, out, _ := run(t, root, "task", "adopt")
	if c != 0 {
		t.Fatalf("der trockene Lauf endete mit %d:\n%s", c, out)
	}
	if !strings.Contains(out, "! 211") || !strings.Contains(out, "210") {
		t.Fatalf("der Plan verdeckt eine der beiden Karten:\n%s", out)
	}

	c, out, _ = run(t, root, "--json", "task", "adopt", "--write")
	if c == 0 {
		t.Fatal("exit = 0, obwohl eine Karte liegen blieb")
	}
	var env Envelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("stdout ist kein Envelope: %v\n%s", err, out)
	}
	if env.Error == nil || env.Error.Code != engine.CodeNoSuchState {
		t.Fatalf("Error = %+v", env.Error)
	}
	if len(env.Error.Reasons) != 2 {
		t.Fatalf("die Meldung nennt nicht beide Karten: %v", env.Error.Reasons)
	}
	// Die gute ist trotzdem angekommen.
	if c, _, e := run(t, root, "task", "show", "210"); c != 0 {
		t.Fatalf("210 steht nicht im Log: %s", e)
	}
}

// TestAdoptNichtFuerAgenten: eine Karte in jeder Spalte erfinden zu können
// hieße, hinter jedes Gate greifen zu können.
func TestAdoptNichtFuerAgenten(t *testing.T) {
	root := project(t)
	_, out, _ := run(t, root, "--help")
	if !strings.Contains(out, "task adopt") {
		t.Fatalf("task adopt fehlt in der Hilfe:\n%s", out)
	}
	if strings.Contains(out, "* task adopt") {
		t.Fatal("task adopt ist für Agenten sichtbar")
	}
	mitgebracht(t, root, "210-mitgebracht.md", "210", "review")
	c, _, errOut := run(t, root, "--actor", "dev", "task", "adopt", "--write")
	if c == 0 {
		t.Fatal("eine Rolle durfte aufnehmen")
	}
	if !strings.Contains(errOut, engine.CodeCommandDenied) {
		t.Fatalf("stderr = %s", errOut)
	}
}

// TestAdoptOhneKandidaten: ein Projekt ohne mitgebrachte Dateien ist still.
func TestAdoptOhneKandidaten(t *testing.T) {
	root := project(t)
	c, out, _ := run(t, root, "task", "adopt")
	if c != 0 {
		t.Fatalf("exit = %d", c)
	}
	if !strings.Contains(out, "Keine Datei") {
		t.Fatalf("Ausgabe = %s", out)
	}
}
