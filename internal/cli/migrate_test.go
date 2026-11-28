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

// ohneSchemaFeld legt eine Task-Datei an, wie sie von Hand entsteht: ohne
// `schema`, mit einem eigenen `meta:`-Block.
func ohneSchemaFeld(t *testing.T, root string) string {
	t.Helper()
	path := filepath.Join(root, brand.Dir, "tasks", "210-von-hand.md")
	body := "---\nid: \"210\"\ntitle: Von Hand\nstate: backlog\nmeta:\n" +
		"  zebra: letztes\n  # gehört dem Nutzer\n  alpha: erstes\n---\n\n## Beschreibung\n\nText.\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestMigrateStillWennAktuell: ein frisches Projekt steht auf der aktuellen
// Version. §8 verlangt, dass das Kommando ab Tag eins mitläuft — dann muss es
// an Tag eins schweigen.
func TestMigrateStillWennAktuell(t *testing.T) {
	root := project(t)
	c, out, e := run(t, root, "migrate")
	if c != 0 {
		t.Fatalf("exit = %d: %s", c, e)
	}
	if !strings.Contains(out, "schema 1") {
		t.Fatalf("die Ausgabe nennt die Version nicht:\n%s", out)
	}
}

// TestMigrateTrockenUndExitcode: ohne --write wird gezeigt, nicht geschrieben —
// und der Exitcode hält CI auf.
func TestMigrateTrockenUndExitcode(t *testing.T) {
	root := project(t)
	path := ohneSchemaFeld(t, root)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	c, out, errOut := run(t, root, "migrate")
	if c == 0 {
		t.Fatalf("eine ältere Datei endete mit Exitcode 0:\n%s", out)
	}
	if !strings.Contains(errOut, engine.CodeMigrationPending) {
		t.Fatalf("stderr nennt den Code nicht:\n%s", errOut)
	}
	if !strings.Contains(errOut, "210-von-hand.md") || !strings.Contains(errOut, "schema") {
		t.Fatalf("stderr sagt nicht, was sich ändern würde:\n%s", errOut)
	}
	if !strings.Contains(errOut, "--write") {
		t.Fatalf("stderr sagt nicht, was zu tun ist:\n%s", errOut)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("ohne --write wurde geschrieben:\n%s", after)
	}
}

// TestMigrateSchreibtAufZuruf: mit --write steht die Datei auf der aktuellen
// Version, und der `meta:`-Block ist unberührt (Invariante 1).
func TestMigrateSchreibtAufZuruf(t *testing.T) {
	root := project(t)
	path := ohneSchemaFeld(t, root)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	c, out, errOut := run(t, root, "--json", "migrate", "--write")
	if c != 0 {
		t.Fatalf("exit = %d: %s\n%s", c, errOut, out)
	}
	var env Envelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("stdout ist kein Envelope: %v\n%s", err, out)
	}
	if !env.OK {
		t.Fatalf("Envelope = %+v", env)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(string(before), "state: backlog\n", "state: backlog\nschema: 1\n", 1)
	if string(got) != want {
		t.Fatalf("mehr als die eine Zeile geändert:\n--- erwartet ---\n%s\n--- bekommen ---\n%s", want, got)
	}
	// Danach ist nichts mehr zu tun.
	if c, _, e := run(t, root, "migrate"); c != 0 {
		t.Fatalf("zweiter Lauf endete mit %d: %s", c, e)
	}
	// Und die Datei ist weiter lesbar: `reconcile` erkennt sie als Datei
	// ohne Eintrag im Log — `migrate` legt keine Aufgaben an, es führt
	// Dateien nach.
	c, _, errOut = run(t, root, "reconcile")
	if c == 0 || !strings.Contains(errOut, "210") {
		t.Fatalf("reconcile sieht die migrierte Datei nicht: %d\n%s", c, errOut)
	}
}

// TestMigrateLaeuftOhneGeladeneConfig ist der Grund für `NeedsProject: false`:
// eine Config, die der prüfende Leser ablehnt, muss migrierbar bleiben. Sonst
// wäre das Kommando genau dann unbenutzbar, wenn es gebraucht wird.
func TestMigrateLaeuftOhneGeladeneConfig(t *testing.T) {
	root := project(t)
	path := filepath.Join(root, brand.Dir, "config.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Ein Feld, das dieses Programm nicht kennt — so sieht eine Config aus,
	// deren Vertrag sich geändert hat.
	alt := strings.Replace(string(raw), "  \"version\": 1,\n", "  \"lanes\": [\"a\"],\n", 1)
	if alt == string(raw) {
		t.Fatalf("die Vorlage sieht anders aus als erwartet:\n%s", raw)
	}
	if err := os.WriteFile(path, []byte(alt), 0o644); err != nil {
		t.Fatal(err)
	}

	// Ein Kommando mit NeedsProject kommt hier nicht mehr durch.
	if c, _, _ := run(t, root, "board", "show"); c == 0 {
		t.Fatal("eine Config mit unbekanntem Feld wurde geladen")
	}
	// `migrate` kommt durch und meldet, woran es liegt.
	c, out, errOut := run(t, root, "--json", "migrate")
	if c == 0 {
		t.Fatalf("migrate endete mit 0, obwohl die Config nicht lädt:\n%s", errOut)
	}
	var env Envelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("stdout ist kein Envelope: %v\n%s", err, out)
	}
	if env.Error == nil || env.Error.Code != engine.CodeMigrationBlocked {
		t.Fatalf("Code = %+v — eine Datei, die nicht lädt, ist kein Fall für ein Update", env.Error)
	}
	if len(env.Error.Reasons) != 1 || !strings.Contains(env.Error.Reasons[0], "lanes") {
		t.Fatalf("Reasons = %v", env.Error.Reasons)
	}
	if strings.Contains(env.Error.Hint, "neueres") {
		t.Fatalf("der Hinweis schickt an die falsche Stelle: %q", env.Error.Hint)
	}
}

// TestMigrateZuNeuIstEinUpdate: der eine Fall, gegen den ein neueres Binary
// hilft, bekommt auch den Code dafür.
func TestMigrateZuNeuIstEinUpdate(t *testing.T) {
	root := project(t)
	path := filepath.Join(root, brand.Dir, "tasks", "211-zu-neu.md")
	if err := os.WriteFile(path, []byte("---\nid: \"211\"\nstate: backlog\nschema: 9\n---\nText\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, out, _ := run(t, root, "--json", "migrate")
	if c == 0 {
		t.Fatal("exit = 0")
	}
	var env Envelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatal(err)
	}
	if env.Error == nil || env.Error.Code != engine.CodeSchemaTooNew {
		t.Fatalf("Code = %+v", env.Error)
	}
}

// TestMigrateNichtFuerAgenten: `permit` in der CLI läuft nur für Kommandos mit
// NeedsProject. Die Frage muss das Kommando deshalb selbst stellen.
func TestMigrateNichtFuerAgenten(t *testing.T) {
	root := project(t)
	c, _, errOut := run(t, root, "--actor", "dev", "migrate")
	if c == 0 {
		t.Fatal("eine Rolle durfte migrate aufrufen")
	}
	if !strings.Contains(errOut, engine.CodeCommandDenied) {
		t.Fatalf("stderr = %s", errOut)
	}
}

// TestMigrateInDerHilfe: aus der Registry, also ohne Zutun in der Hilfe — und
// nicht in der Agentenfläche.
func TestMigrateInDerHilfe(t *testing.T) {
	_, out, _ := run(t, project(t), "--help")
	if !strings.Contains(out, "migrate") {
		t.Fatalf("migrate fehlt in der Hilfe:\n%s", out)
	}
	if strings.Contains(out, "* migrate") {
		t.Fatal("migrate ist für Agenten sichtbar")
	}
}
