package engine

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/scaffold"
	"github.com/meander-ai/gewerk/internal/task"
)

// setup legt ein Projekt an. cfg ersetzt die Standardconfig, wenn gesetzt.
func TestCurrentRunMoveNormalisiertRunID(t *testing.T) {
	t.Setenv("GEWERK_RUN", "run-abc")
	run, rel := currentRunMove()
	if run != "abc" || len(rel) != 1 || rel[0].Object != "run-abc" || rel[0].Qualifier != "run" {
		t.Fatalf("Run-Zuordnung = %q, %+v", run, rel)
	}
	t.Setenv("GEWERK_RUN", "")
	run, rel = currentRunMove()
	if run != "" || rel != nil {
		t.Fatalf("menschlicher Move hat Run-Zuordnung: %q, %+v", run, rel)
	}
}

func setup(t *testing.T, cfg string) *Project {
	t.Helper()
	root := t.TempDir()
	if _, err := scaffold.Init(root); err != nil {
		t.Fatal(err)
	}
	if cfg != "" {
		if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tick, _ := time.Parse(time.RFC3339, "2026-08-23T10:00:00Z")
	now := func() time.Time {
		cur := tick
		tick = tick.Add(time.Second)
		return cur
	}
	p, err := Open(root, now)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// mustState liest den Zustand aus der Projektion — nie aus dem Frontmatter.
func mustState(t *testing.T, p *Project, id string) string {
	t.Helper()
	b, err := p.Board()
	if err != nil {
		t.Fatal(err)
	}
	tk, ok := b.Task(id)
	if !ok {
		t.Fatalf("task %s fehlt in der Projektion", id)
	}
	return tk.State
}

func code(t *testing.T, err error) string {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("Fehler ohne Code: %v", err)
	}
	return e.Code
}

// TestM1 ist das Erfolgskriterium aus §8: "`gewerk task move` läuft durch ein
// Gate und schreibt korrekte Events."
func TestM1(t *testing.T) {
	p := setup(t, `{
      "version": 1,
      "board": {"states": ["backlog", "doing", "review", "done"]},
      "transitions": [
        {"from": "backlog", "to": "doing", "assign": "dev"},
        {"from": "doing", "to": "review", "gates": [{"name": "tests", "type": "cmd", "run": "test -f BUILD_OK"}]},
        {"from": "review", "to": "done", "requireHuman": true}
      ]}`)

	if _, err := p.Create("104", "OAuth Refresh", Human()); err != nil {
		t.Fatal(err)
	}
	if got := mustState(t, p, "104"); got != "backlog" {
		t.Fatalf("nach Create: %q, erwartet backlog", got)
	}
	if _, err := p.Move("104", "doing", "", Human()); err != nil {
		t.Fatal(err)
	}

	// Das Gate lehnt ab: die Aufgabe darf sich nicht bewegen.
	_, err := p.Move("104", "review", "", Human())
	if err == nil {
		t.Fatal("Übergang trotz fehlgeschlagenem Gate zugelassen")
	}
	if c := code(t, err); c != CodeGateFailed {
		t.Fatalf("Code = %s, erwartet %s", c, CodeGateFailed)
	}
	if got := mustState(t, p, "104"); got != "doing" {
		t.Fatalf("nach abgelehntem Gate: %q, erwartet doing", got)
	}

	// Bedingung erfüllen, erneut versuchen.
	if err := os.WriteFile(filepath.Join(p.Root, "BUILD_OK"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := p.Move("104", "review", "tests grün", Human())
	if err != nil {
		t.Fatalf("Übergang trotz bestandenem Gate abgelehnt: %v", err)
	}
	if len(res.Gates) != 1 || !res.Gates[0].Pass || res.Gates[0].Gate != "tests" {
		t.Fatalf("Gate-Ergebnis = %+v", res.Gates)
	}

	// Das Log muss beide Gate-Urteile und jeden Übergang tragen.
	evs, err := p.Events.All()
	if err != nil {
		t.Fatal(err)
	}
	var moved, gates int
	for _, e := range evs {
		switch e.Type {
		case "task_moved":
			moved++
		case "gate_evaluated":
			gates++
		}
	}
	if moved != 2 {
		t.Fatalf("%d task_moved-Events, erwartet 2", moved)
	}
	if gates != 2 {
		t.Fatalf("%d gate_evaluated-Events, erwartet 2 (ein abgelehntes, ein bestandenes)", gates)
	}

	// Die Notiz muss im Log stehen, nicht nur in der Ausgabe.
	last := evs[len(evs)-1]
	if last.Attrs["note"] != "tests grün" {
		t.Fatalf("Notiz fehlt im Log: %v", last.Attrs)
	}
	if last.Attrs["source"] != "cli" || last.Attrs["actor"] != "human" {
		t.Fatalf("Herkunft fehlt im Log: %v", last.Attrs)
	}

	// §4.1: requireHuman.
	if _, err := p.Move("104", "done", "", Actor{Name: "dev", Role: "dev"}); code(t, err) != CodeRequiresHuman {
		t.Fatalf("Agent durfte einen Übergang mit requireHuman auslösen: %v", err)
	}
	if _, err := p.Move("104", "done", "", Human()); err != nil {
		t.Fatalf("Mensch wurde abgewiesen: %v", err)
	}
	if got := mustState(t, p, "104"); got != "done" {
		t.Fatalf("Endzustand = %q", got)
	}
}

// TestLogSchlaegtFrontmatter ist der Kern von §2, Invariante 2. Ein von Hand
// gefälschter `state` im Frontmatter darf die Maschine nicht täuschen.
func TestLogSchlaegtFrontmatter(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("7", "Drift", Human()); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Move("7", "ready", "", Human()); err != nil {
		t.Fatal(err)
	}

	tk, err := task.Find(p.TasksDir(), "7")
	if err != nil {
		t.Fatal(err)
	}
	tk.State = "done" // Handedit
	if err := tk.Save(); err != nil {
		t.Fatal(err)
	}

	// Aus "done" gäbe es keinen Übergang; aus dem echten Zustand "ready"
	// schon. Gelingt der Zug, hat die Projektion entschieden.
	res, err := p.Move("7", "doing", "", Human())
	if err != nil {
		t.Fatalf("Frontmatter hat die Entscheidung bestimmt: %v", err)
	}
	if res.From != "ready" {
		t.Fatalf("From = %q, erwartet ready", res.From)
	}
	// §6: die Abweichung wird gemeldet, nicht verschluckt.
	if !strings.Contains(res.Drift, "done") || !strings.Contains(res.Drift, "ready") {
		t.Fatalf("Abweichung nicht gemeldet: %q", res.Drift)
	}
	// Der Cache folgt dem Log.
	again, err := task.Find(p.TasksDir(), "7")
	if err != nil {
		t.Fatal(err)
	}
	if again.State != "doing" {
		t.Fatalf("Frontmatter-Cache = %q, erwartet doing", again.State)
	}
}

func TestAbgelehnteUebergaenge(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("1", "T", Human()); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, id, to, want string
	}{
		{"unbekannte aufgabe", "999", "ready", CodeNoSuchTask},
		{"unbekannte spalte", "1", "irgendwo", CodeNoSuchState},
		{"nicht erlaubte kante", "1", "done", CodeNoSuchTransition},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := p.Move(tc.id, tc.to, "", Human())
			if err == nil {
				t.Fatal("wurde zugelassen")
			}
			if c := code(t, err); c != tc.want {
				t.Fatalf("Code = %s, erwartet %s", c, tc.want)
			}
		})
	}
}

// TestAllowedNextImFehler prüft §5.2: "Fehler mit Handlungsanweisung". Ein
// Agent, der gegen eine Wand läuft, muss aus der Antwort erkennen, was geht.
func TestAllowedNextImFehler(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("1", "T", Human()); err != nil {
		t.Fatal(err)
	}
	_, err := p.Move("1", "done", "", Human())
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("Fehler ohne Struktur: %v", err)
	}
	if len(e.AllowedNext) == 0 {
		t.Fatal("allowed_next ist leer")
	}
	if e.AllowedNext[0] != "ready" {
		t.Fatalf("allowed_next = %v, erwartet [ready]", e.AllowedNext)
	}
}

// TestKaputtesGate: ein Gate, das nicht starten kann, ist etwas anderes als
// ein Gate, das ablehnt (§4.3).
func TestKaputtesGate(t *testing.T) {
	p := setup(t, `{
      "version": 1,
      "board": {"states": ["a", "b"]},
      "transitions": [{"from": "a", "to": "b", "gates": [
        {"name": "urteil", "type": "cmd", "run": "exit 1"}
      ]}]}`)
	if _, err := p.Create("1", "T", Human()); err != nil {
		t.Fatal(err)
	}
	// `exit 1` ist ein Urteil, kein Defekt.
	if _, err := p.Move("1", "b", "", Human()); code(t, err) != CodeGateFailed {
		t.Fatalf("Code = %v, erwartet %s", err, CodeGateFailed)
	}
}

// TestGateSiehtDenKontext prüft die Eingabe aus §4.3.
func TestGateSiehtDenKontext(t *testing.T) {
	p := setup(t, `{
      "version": 1,
      "board": {"states": ["a", "b"]},
      "transitions": [{"from": "a", "to": "b", "gates": [
        {"name": "spion", "type": "cmd", "run": "cat > eingabe.json; test \"$GEWERK_TASK\" = 42"}
      ]}]}`)
	if _, err := p.Create("42", "Spion", Human()); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Move("42", "b", "", Human()); err != nil {
		t.Fatalf("Gate sah GEWERK_TASK nicht: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(p.Root, "eingabe.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"from"`, `"to"`, `"workspace"`, `"event_log_tail"`, `"42"`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("Gate-Eingabe ohne %s:\n%s", want, raw)
		}
	}
}

func TestCreateZweimal(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("1", "T", Human()); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Create("1", "T", Human()); code(t, err) != CodeTaskExists {
		t.Fatalf("doppeltes Anlegen wurde zugelassen: %v", err)
	}
}

func TestFindRootFindetNichts(t *testing.T) {
	t.Setenv(brand.EnvRoot, "")
	// Seit ADR 0036 fragt FindRoot als letzten Fallback die zentrale Ablage.
	// Der Test muss sie deshalb auf ein leeres Verzeichnis zeigen lassen —
	// sonst hing sein Ausgang davon ab, ob auf der Maschine zufällig ein
	// aktives zentrales Projekt existiert.
	t.Setenv(brand.EnvHome, t.TempDir())
	if _, err := FindRoot(t.TempDir()); code(t, err) != CodeNotInitialized {
		t.Fatalf("Fehler = %v, erwartet %s", err, CodeNotInitialized)
	}
}

// TestGateFehlerNenntNichtSeinEigenesZiel: ein abgelehntes Gate darf das
// gerade verweigerte Ziel nicht als möglich ausweisen. Ein Agent, der
// allowed_next glaubt, versuchte sonst denselben Zug erneut und liefe im
// Kreis — §5.2 verlangt eine Handlungsanweisung, keine Schleife.
func TestGateFehlerNenntNichtSeinEigenesZiel(t *testing.T) {
	p := setup(t, `{
      "version": 1,
      "board": {"states": ["a", "c", "b"]},
      "transitions": [
        {"from": "a", "to": "b", "gates": [{"name": "nie", "type": "cmd", "run": "false"}]},
        {"from": "a", "to": "c"},
        {"from": "c", "to": "b"}
      ]}`)
	if _, err := p.Create("1", "T", Human()); err != nil {
		t.Fatal(err)
	}
	_, err := p.Move("1", "b", "", Human())
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeGateFailed {
		t.Fatalf("Fehler = %v", err)
	}
	for _, s := range e.AllowedNext {
		if s == "b" {
			t.Fatalf("allowed_next = %v enthält das gerade abgelehnte Ziel", e.AllowedNext)
		}
	}
	// Was sonst möglich ist, muss aber weiterhin drinstehen.
	if len(e.AllowedNext) != 1 || e.AllowedNext[0] != "c" {
		t.Fatalf("allowed_next = %v, erwartet [c]", e.AllowedNext)
	}
}

// TestGateFehlerOhneAusweg: gibt es keinen anderen Weg, bleibt das Feld leer
// statt eine irreführende Liste zu tragen.
func TestGateFehlerOhneAusweg(t *testing.T) {
	p := setup(t, `{
      "version": 1,
      "board": {"states": ["a", "b"]},
      "transitions": [{"from": "a", "to": "b", "gates": [{"name": "nie", "type": "cmd", "run": "false"}]}]}`)
	if _, err := p.Create("1", "T", Human()); err != nil {
		t.Fatal(err)
	}
	_, err := p.Move("1", "b", "", Human())
	var e *Error
	if !errors.As(err, &e) {
		t.Fatal(err)
	}
	if len(e.AllowedNext) != 0 {
		t.Fatalf("allowed_next = %v, erwartet leer", e.AllowedNext)
	}
	if e.Hint == "" {
		t.Fatal("ohne allowed_next muss wenigstens der Hint tragen")
	}
}

// TestCommitValidiertZustandUnterSperre sichert den Read-Check-Write in
// commit: prepare las den Zustand vor den Gates; ein paralleler Zug darf ihn
// zwischenzeitlich verändert haben. Das commit mit veralteter Vorbereitung
// muss scheitern, statt ein zweites task_moved von derselben Spalte zu
// schreiben.
func TestCommitValidiertZustandUnterSperre(t *testing.T) {
	p := setup(t, `{
      "version": 1,
      "board": {"states": ["backlog", "doing", "done"]},
      "transitions": [
        {"from": "backlog", "to": "doing", "assign": "dev"},
        {"from": "doing", "to": "done"}
      ]}`)
	if _, err := p.Create("1", "Race", Human()); err != nil {
		t.Fatal(err)
	}
	// prepare liest den Zustand backlog.
	s, err := p.prepare("1", Human())
	if err != nil {
		t.Fatal(err)
	}
	// Ein paralleler Zug bewegt die Aufgabe zwischen prepare und commit.
	if _, err := p.Move("1", "doing", "", Human()); err != nil {
		t.Fatal(err)
	}
	tr, ok := p.Config.Transition("backlog", "doing")
	if !ok {
		t.Fatal("Kante backlog->doing fehlt")
	}
	_, err = p.commit(s, tr, "", Human(), nil, nil)
	if err == nil {
		t.Fatal("commit mit veraltetem Zustand wurde zugelassen")
	}
	if c := code(t, err); c != CodeStateChanged {
		t.Fatalf("Code = %s, erwartet %s", c, CodeStateChanged)
	}
	// Das Log darf nur den einen echten Zug tragen.
	evs, err := p.Events.All()
	if err != nil {
		t.Fatal(err)
	}
	moved := 0
	for _, e := range evs {
		if e.Type == event.TypeTaskMoved {
			moved++
		}
	}
	if moved != 1 {
		t.Fatalf("%d task_moved-Events, erwartet 1", moved)
	}
}
