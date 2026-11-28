package migrate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/scaffold"
	"github.com/meander-ai/gewerk/internal/task"
)

// projekt legt ein Projekt an, wie `gewerk init` es anlegt.
func projekt(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if _, err := scaffold.Init(root); err != nil {
		t.Fatal(err)
	}
	return root
}

func tasksDir(root string) string { return filepath.Join(root, brand.Dir, "tasks") }

// handgemacht legt eine Task-Datei ohne `schema` an — so sieht eine Datei aus,
// die nie durch die Hand des Frameworks ging.
func handgemacht(t *testing.T, root, name, body string) string {
	t.Helper()
	if err := os.MkdirAll(tasksDir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(tasksDir(root), name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

const ohneSchema = `---
id: "104"
title: OAuth Refresh
state: backlog
meta:
  zebra: letztes
  # gehört dem Nutzer
  alpha: erstes
---

## Beschreibung

Der Token läuft ab.
`

// TestFrischesProjektHatNichtsZuTun: `gewerk init` legt die aktuelle Version
// an. Ein Kommando, das darauf etwas zu tun fände, hätte die Version falsch
// gelesen.
func TestFrischesProjektHatNichtsZuTun(t *testing.T) {
	root := projekt(t)
	handgemacht(t, root, "7-aktuell.md", "---\nid: \"7\"\nstate: backlog\nschema: 1\n---\nText\n")

	plan, err := Run(root, Default())
	if err != nil {
		t.Fatal(err)
	}
	if plan.Open() != 0 || plan.Config != nil || len(plan.Tasks) != 0 {
		t.Fatalf("Plan = %+v", plan)
	}
	if plan.Checked != 2 {
		t.Fatalf("geprüft = %d, erwartet 2 (Config und eine Aufgabe)", plan.Checked)
	}
}

// TestTrockenZeigtUndSchreibtNicht ist die Zusage aus §8, erster Teil: zeigen,
// was sich ändern würde.
func TestTrockenZeigtUndSchreibtNicht(t *testing.T) {
	root := projekt(t)
	path := handgemacht(t, root, "104-oauth.md", ohneSchema)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	plan, err := Run(root, Default())
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Tasks) != 1 {
		t.Fatalf("Aufgaben im Plan = %+v", plan.Tasks)
	}
	d := plan.Tasks[0]
	if d.From != 0 || d.To != 1 || d.Done {
		t.Fatalf("Plan = %+v", d)
	}
	if d.ID != "104" {
		t.Fatalf("ID = %q", d.ID)
	}
	if len(d.Changes) == 0 || !strings.Contains(d.Changes[0], "schema") {
		t.Fatalf("Änderungen = %v", d.Changes)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("ohne --write wurde geschrieben:\n%s", after)
	}
}

// TestSchreibenLaesstMetaInRuhe ist die zweite Zusage: der `meta:`-Block
// gehört dem Nutzer (§2, Invariante 1) und wird unverändert durchgereicht.
func TestSchreibenLaesstMetaInRuhe(t *testing.T) {
	root := projekt(t)
	path := handgemacht(t, root, "104-oauth.md", ohneSchema)

	o := Default()
	o.Write = true
	plan, err := Run(root, o)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Done() != 1 || plan.Open() != 0 {
		t.Fatalf("Plan = %+v", plan)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(ohneSchema, "state: backlog\n", "state: backlog\nschema: 1\n", 1)
	if string(got) != want {
		t.Fatalf("mehr als die eine Zeile geändert:\n--- erwartet ---\n%s\n--- bekommen ---\n%s", want, got)
	}
	// Die Datei muss weiter durch den regulären Leser gehen.
	tk, err := task.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if tk.Schema != 1 || tk.Meta["alpha"] != "erstes" {
		t.Fatalf("geladen = %+v", tk)
	}
}

// TestZweiterLaufIstStill: jedes Dokument trägt seine eigene Version. Ein Lauf,
// der auf halber Strecke abbricht, lässt die übrigen Dateien auf der alten
// Version stehen — und der nächste nimmt genau die übrigen.
func TestZweiterLaufIstStill(t *testing.T) {
	root := projekt(t)
	handgemacht(t, root, "104-oauth.md", ohneSchema)
	handgemacht(t, root, "7-schon-da.md", "---\nid: \"7\"\nstate: backlog\nschema: 1\n---\nText\n")

	o := Default()
	o.Write = true
	plan, err := Run(root, o)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Tasks) != 1 || plan.Tasks[0].ID != "104" {
		t.Fatalf("der zweite Lauf hätte die aktuelle Datei angefasst: %+v", plan.Tasks)
	}
	plan, err = Run(root, Default())
	if err != nil {
		t.Fatal(err)
	}
	if plan.Open() != 0 || len(plan.Tasks) != 0 {
		t.Fatalf("zweiter Lauf findet noch etwas: %+v", plan)
	}
}

// TestConfigOhneVersion: dieselbe Lücke in der Config. Geschrieben wird der
// eine Eintrag, an seinem Platz — alles andere bleibt Zeile für Zeile stehen
// (dieselbe Zusage wie ADR 0015).
func TestConfigOhneVersion(t *testing.T) {
	root := projekt(t)
	path := config.Path(root)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ohne := strings.Replace(string(raw), "  \"version\": 1,\n", "", 1)
	if ohne == string(raw) {
		t.Fatalf("die Vorlage sieht anders aus als erwartet:\n%s", raw)
	}
	if err := os.WriteFile(path, []byte(ohne), 0o644); err != nil {
		t.Fatal(err)
	}

	o := Default()
	o.Write = true
	plan, err := Run(root, o)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Config == nil || plan.Config.From != 0 || plan.Config.To != 1 || !plan.Config.Done {
		t.Fatalf("Config im Plan = %+v, blocked = %+v", plan.Config, plan.Blocked)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(raw) {
		t.Fatalf("die Config kam nicht in ihrer Schreibweise zurück:\n%s", got)
	}
	// Und sie lädt weiter durch den prüfenden Leser.
	if _, err := config.Load(root); err != nil {
		t.Fatal(err)
	}
}

// TestDasLogWirdNichtAngefasst: das Log ist append-only (Invariante 2). Eine
// Formatänderung dort ist Sache der Leser.
func TestDasLogWirdNichtAngefasst(t *testing.T) {
	root := projekt(t)
	handgemacht(t, root, "104-oauth.md", ohneSchema)
	events := filepath.Join(root, brand.Dir, "events")
	if err := os.MkdirAll(events, 0o755); err != nil {
		t.Fatal(err)
	}
	line := `{"id":"e-1","type":"task_created","time":"2026-08-23T10:00:00.000Z"}` + "\n"
	if err := os.WriteFile(filepath.Join(events, "2026-08.jsonl"), []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}

	o := Default()
	o.Write = true
	if _, err := Run(root, o); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(events, "2026-08.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != line {
		t.Fatalf("das Log wurde angefasst:\n%s", got)
	}
}

// --- Der Weg von N auf N+1 ------------------------------------------------
//
// Es gibt heute genau eine Schemaversion. Dass das Kommando den Weg von N auf
// N+1 trägt, lässt sich deshalb nur mit eingesetzten Schritten prüfen — und
// geprüft werden muss er, bevor er gebraucht wird (§8: eine nicht migrierbare
// Version wäre "das Ende des Projekts").

// zweiSchritte sind 0 -> 1 -> 2 für Task-Dateien: erst das Feld ergänzen, dann
// eines umbenennen.
//
// Die Config bleibt bei 1, und das ist keine Bequemlichkeit: `Doc.Validate`
// prüft mit dem Leser dieses Programms, und der lehnt eine Config ab, deren
// Version neuer ist als er selbst. Das Ziel einer Migration ist deshalb immer
// die Version des laufenden Binaries — `Default()` setzt genau sie. Ein Ziel
// darüber hinaus wird gemeldet, nicht geschrieben (TestZielJenseitsDesBinaries).
func zweiSchritte() Options {
	o := Options{TaskTarget: 2, ConfigTarget: config.Version}
	o.TaskSteps = []TaskStep{
		{From: 0, To: 1, Apply: taskSchemaFeldErgaenzen},
		{From: 1, To: 2, Apply: func(f *task.Front) ([]string, error) {
			if !f.Rename("kb", "grant") {
				return nil, nil
			}
			return []string{"`kb` heißt jetzt `grant`"}, nil
		}},
	}
	o.ConfigSteps = []ConfigStep{
		{From: 0, To: 1, Apply: configVersionFeldErgaenzen},
		{From: 1, To: 2, Apply: func(d *config.Doc) ([]string, error) {
			if !d.Remove("deny") {
				return nil, nil
			}
			return []string{"`deny` entfernt"}, nil
		}},
	}
	return o
}

// TestKetteUeberZweiVersionen: eine Datei auf 0 läuft durch beide Schritte und
// landet auf 2 — und der `meta:`-Block ist weiter unberührt.
func TestKetteUeberZweiVersionen(t *testing.T) {
	root := projekt(t)
	src := strings.Replace(ohneSchema, "state: backlog\n",
		"state: backlog\nkb:\n  - docs/auth.md\n", 1)
	path := handgemacht(t, root, "104-oauth.md", src)

	o := zweiSchritte()
	o.Write = true
	plan, err := Run(root, o)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Tasks) != 1 {
		t.Fatalf("Plan = %+v", plan)
	}
	d := plan.Tasks[0]
	if d.From != 0 || d.To != 2 || len(d.Changes) != 2 {
		t.Fatalf("Plan = %+v", d)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "grant:\n  - docs/auth.md") {
		t.Fatalf("der Umbenennungsschritt hat nicht gewirkt:\n%s", got)
	}
	if !strings.Contains(string(got), "schema: 2") {
		t.Fatalf("die Version steht nicht auf 2:\n%s", got)
	}
	if !strings.Contains(string(got), "  zebra: letztes\n  # gehört dem Nutzer\n  alpha: erstes") {
		t.Fatalf("der meta-Block wurde umsortiert:\n%s", got)
	}
}

// TestEinzelschritt: eine Datei, die schon auf 1 steht, läuft nur den zweiten
// Schritt. Der erste gehört nicht nachgeholt.
func TestEinzelschritt(t *testing.T) {
	root := projekt(t)
	path := handgemacht(t, root, "104-oauth.md",
		"---\nid: \"104\"\nstate: backlog\nkb:\n  - docs/auth.md\nschema: 1\n---\nText\n")

	o := zweiSchritte()
	o.Write = true
	plan, err := Run(root, o)
	if err != nil {
		t.Fatal(err)
	}
	d := plan.Tasks[0]
	if d.From != 1 || d.To != 2 || len(d.Changes) != 1 {
		t.Fatalf("Plan = %+v", d)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "grant:") || !strings.Contains(string(got), "schema: 2") {
		t.Fatalf("Datei = %s", got)
	}
}

// TestZielJenseitsDesBinaries: ein Schritt darf nicht auf eine Version führen,
// die dieses Programm nicht lesen kann. Geprüft wird mit demselben Leser, der
// die Datei später laden muss — und die Datei bleibt stehen.
func TestZielJenseitsDesBinaries(t *testing.T) {
	root := projekt(t)
	path := config.Path(root)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	o := Options{TaskTarget: task.SchemaVersion, ConfigTarget: config.Version + 1, Write: true}
	o.ConfigSteps = []ConfigStep{{From: config.Version, To: config.Version + 1,
		Apply: func(d *config.Doc) ([]string, error) { return []string{"nichts"}, nil }}}
	plan, err := Run(root, o)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Blocked) != 1 || !strings.Contains(plan.Blocked[0].Reason, "lädt nicht") {
		t.Fatalf("Blocked = %+v", plan.Blocked)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(raw) {
		t.Fatalf("die Config wurde geschrieben, obwohl sie nicht mehr lädt:\n%s", got)
	}
}

// TestSchrittketteIstEineKette prüft die Wegfindung für sich: jeder Schritt
// führt um genau eine Version weiter, eine Lücke heißt "kein Weg". Beide
// Dokumentarten benutzen dieselbe Regel.
func TestSchrittketteIstEineKette(t *testing.T) {
	steps := []TaskStep{
		{From: 1, To: 2}, {From: 0, To: 1}, {From: 2, To: 3},
		{From: 1, To: 3}, // ein Sprung: wird nie gewählt
	}
	if got := taskPath(steps, 0, 3); len(got) != 3 {
		t.Fatalf("0 -> 3 braucht drei Schritte, bekommen: %+v", got)
	}
	if got := taskPath(steps, 2, 3); len(got) != 1 || got[0].From != 2 {
		t.Fatalf("2 -> 3 = %+v", got)
	}
	if got := taskPath(steps, 3, 3); got != nil {
		t.Fatalf("3 -> 3 = %+v, erwartet nichts zu tun", got)
	}
	if got := taskPath(steps, 0, 5); got != nil {
		t.Fatalf("eine Lücke ergab einen Weg: %+v", got)
	}

	cfg := []ConfigStep{{From: 0, To: 1}, {From: 1, To: 2}}
	if got := configPath(cfg, 0, 2); len(got) != 2 {
		t.Fatalf("config 0 -> 2 = %+v", got)
	}
	if got := configPath(cfg, 0, 3); got != nil {
		t.Fatalf("config: eine Lücke ergab einen Weg: %+v", got)
	}
}

// TestZuNeuWirdGemeldet: eine Datei, die neuer ist als dieses Programm. Dagegen
// hilft kein Schritt — und stillschweigend daran vorbeizugehen hieße, sie als
// aktuell zu behandeln.
func TestZuNeuWirdGemeldet(t *testing.T) {
	root := projekt(t)
	handgemacht(t, root, "104-oauth.md", "---\nid: \"104\"\nstate: backlog\nschema: 9\n---\nText\n")

	plan, err := Run(root, Default())
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Blocked) != 1 || !strings.Contains(plan.Blocked[0].Reason, "neuer") {
		t.Fatalf("Blocked = %+v", plan.Blocked)
	}
	if plan.Blocked[0].Kind != BlockedTooNew || !plan.AllTooNew() {
		t.Fatalf("der eine Fall, gegen den ein Update hilft, ist nicht als solcher erkannt: %+v", plan.Blocked)
	}
	if plan.Open() == 0 {
		t.Fatal("ein zu neues Dokument hält den Exitcode nicht oben")
	}
}

// TestLueckeInDenSchritten: fehlt ein Schritt, wird das gemeldet und nicht
// übersprungen. Ein Schritt, der zwei Versionen überspringt, hat eine
// dazwischen nicht bedacht.
func TestLueckeInDenSchritten(t *testing.T) {
	root := projekt(t)
	handgemacht(t, root, "104-oauth.md", "---\nid: \"104\"\nstate: backlog\nschema: 1\n---\nText\n")

	o := Default()
	o.TaskTarget = 3 // Schritte gibt es nur bis 1
	plan, err := Run(root, o)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Blocked) != 1 || !strings.Contains(plan.Blocked[0].Reason, "kein Schritt") {
		t.Fatalf("Blocked = %+v", plan.Blocked)
	}
	// Gegen eine Lücke in den Schritten hilft kein neueres Binary.
	if plan.Blocked[0].Kind != BlockedNoPath || plan.AllTooNew() {
		t.Fatalf("Kind = %q", plan.Blocked[0].Kind)
	}
}

// TestKaputtesFrontmatterBlockiertNurSichSelbst: eine unlesbare Datei darf den
// Rest des Verzeichnisses nicht verdecken.
func TestKaputtesFrontmatterBlockiertNurSichSelbst(t *testing.T) {
	root := projekt(t)
	handgemacht(t, root, "9-kaputt.md", "kein frontmatter\n")
	handgemacht(t, root, "104-oauth.md", ohneSchema)

	plan, err := Run(root, Default())
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Blocked) != 1 || len(plan.Tasks) != 1 {
		t.Fatalf("Plan = %+v / blocked %+v", plan.Tasks, plan.Blocked)
	}
	if plan.Blocked[0].Kind != BlockedUnreadable || plan.AllTooNew() {
		t.Fatalf("Kind = %q — eine kaputte Datei ist kein Fall für ein Update", plan.Blocked[0].Kind)
	}
}

// TestSchrittDerKaputtMacht: Invariante 1 gilt auch für das Ergebnis eines
// Schrittes. Ein erfundenes Systemfeld fällt auf, bevor geschrieben wird.
func TestSchrittDerKaputtMacht(t *testing.T) {
	root := projekt(t)
	path := handgemacht(t, root, "104-oauth.md", ohneSchema)

	o := Default()
	o.TaskTarget = 1
	o.Write = true
	o.TaskSteps = []TaskStep{{From: 0, To: 1, Apply: func(f *task.Front) ([]string, error) {
		if err := f.Set("prioritaet", "hoch"); err != nil {
			return nil, err
		}
		return []string{"`prioritaet` ergänzt"}, nil
	}}}
	plan, err := Run(root, o)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Blocked) != 1 || !strings.Contains(plan.Blocked[0].Reason, "lädt nicht") {
		t.Fatalf("Blocked = %+v", plan.Blocked)
	}
	if plan.Blocked[0].Kind != BlockedInvalidResult {
		t.Fatalf("Kind = %q", plan.Blocked[0].Kind)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != ohneSchema {
		t.Fatalf("eine Datei wurde geschrieben, obwohl das Ergebnis nicht lädt:\n%s", got)
	}
}

// TestOhneTasksVerzeichnis: ein Projekt ohne Aufgaben ist kein Fehler.
func TestOhneTasksVerzeichnis(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, brand.Dir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config.Path(root), []byte(`{
  "version": 1,
  "board": {"states": ["backlog", "done"]},
  "transitions": [{"from": "backlog", "to": "done"}]
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := Run(root, Default())
	if err != nil {
		t.Fatal(err)
	}
	if plan.Open() != 0 || plan.Checked != 1 {
		t.Fatalf("Plan = %+v", plan)
	}
}

// TestOhneConfig: ohne Config gibt es kein Projekt, und das sagt das Kommando.
func TestOhneConfig(t *testing.T) {
	if _, err := Run(t.TempDir(), Default()); err == nil {
		t.Fatal("ein Verzeichnis ohne Config wurde angenommen")
	}
}
