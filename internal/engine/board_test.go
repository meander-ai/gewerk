package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/task"
)

// strand versetzt ein Projekt in den Zustand, um den es hier geht: eine
// Aufgabe steht in einer Spalte, die aus der Config von Hand entfernt wurde.
//
// Das ist kein konstruierter Sonderfall, sondern der Weg, auf dem der Schaden
// heute entsteht — `.gewerk/config.json` ist eine Datei, die man im Editor
// öffnet.
func strand(t *testing.T, p *Project) *Project {
	t.Helper()
	if _, err := p.Create("1", "Test", Human()); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Move("1", "ready", "", Human()); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Move("1", "doing", "", Human()); err != nil {
		t.Fatal(err)
	}
	write(t, p.Root, `{
	  "board": {"states": ["backlog", "ready", "review", "done"]},
	  "transitions": [
	    {"from": "backlog", "to": "ready"},
	    {"from": "ready", "to": "review"},
	    {"from": "review", "to": "done"}
	  ]
	}`)
	return reopen(t, p)
}

func write(t *testing.T, root, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func reopen(t *testing.T, p *Project) *Project {
	t.Helper()
	next, err := Open(p.Root, p.now)
	if err != nil {
		t.Fatal(err)
	}
	return next
}

// TestGestrandetWirdGemeldetStattVerschluckt ist der Kern von Teil 2: eine
// Aufgabe in einer verschwundenen Spalte verschwand bisher lautlos vom Board
// und ließ sich nicht mehr bewegen — mit einer Fehlermeldung, die auf den Zug
// zeigte statt auf die Config.
func TestGestrandetWirdGemeldetStattVerschluckt(t *testing.T) {
	p := strand(t, setup(t, ""))

	board, err := p.Board()
	if err != nil {
		t.Fatal(err)
	}
	cols := Stranded(board, p.Config)
	if len(cols) != 1 || cols[0].State != "doing" || len(cols[0].Tasks) != 1 {
		t.Fatalf("Stranded = %+v", cols)
	}

	_, err = p.Move("1", "review", "", Human())
	if err == nil {
		t.Fatal("der Zug war erlaubt")
	}
	if got := code(t, err); got != CodeTaskStranded {
		t.Fatalf("code = %s, erwartet %s", got, CodeTaskStranded)
	}
	if !strings.Contains(err.(*Error).Hint, "board add doing") {
		t.Errorf("die Handlungsanweisung nennt den Weg zurück nicht: %q", err.(*Error).Hint)
	}
}

// TestSpalteZurueckholen: die Aufgaben kommen mit.
func TestSpalteZurueckholen(t *testing.T) {
	p := strand(t, setup(t, ""))

	res, err := p.AddState("doing", "ready", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Recovered) != 1 || res.Recovered[0] != "1" {
		t.Fatalf("recovered = %v", res.Recovered)
	}
	if mustState(t, p, "1") != "doing" {
		t.Fatal("die Aufgabe steht nicht mehr in doing")
	}
	// Und der Zug, der eben noch abgelehnt wurde, geht jetzt.
	p = reopen(t, p)
	if _, err := p.Move("1", "review", "", Human()); err != nil {
		t.Fatalf("Move: %v", err)
	}
}

// TestSpalteAbraeumen ist der andere Weg: die Spalte soll wirklich weg, die
// Aufgaben ziehen um. Der Zug geht durchs Log, nicht am Log vorbei — sonst
// wäre Invariante 2 an genau der Stelle durchbrochen, an der sie zählt.
func TestSpalteAbraeumen(t *testing.T) {
	p := strand(t, setup(t, ""))

	if _, err := p.RemoveState("doing", "", Human()); err == nil {
		t.Fatal("ohne --to durchgelassen")
	} else if got := code(t, err); got != CodeStateNotEmpty {
		t.Fatalf("code = %s, erwartet %s", got, CodeStateNotEmpty)
	}

	res, err := p.RemoveState("doing", "ready", Human())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 1 || res.Moved[0].To != "ready" {
		t.Fatalf("moved = %+v", res.Moved)
	}
	// Die Config stand gar nicht zur Debatte — die Spalte war dort schon weg.
	if res.Path != "" {
		t.Errorf("die Config wurde geschrieben, obwohl sich an ihr nichts änderte")
	}
	if mustState(t, p, "1") != "ready" {
		t.Fatal("die Aufgabe ist nicht umgezogen")
	}

	p = reopen(t, p)
	board, err := p.Board()
	if err != nil {
		t.Fatal(err)
	}
	if cols := Stranded(board, p.Config); len(cols) != 0 {
		t.Fatalf("immer noch gestrandet: %+v", cols)
	}
	// Der Frontmatter-Cache zieht nach.
	f, err := task.Find(p.TasksDir(), "1")
	if err != nil {
		t.Fatal(err)
	}
	if f.State != "ready" {
		t.Fatalf("frontmatter = %q", f.State)
	}
}

// TestEntfernenNimmtAufgabenMit prüft den Normalfall: die Spalte steht in der
// Config, es stehen Aufgaben darin, beides wird in einem Zug erledigt.
func TestEntfernenNimmtAufgabenMit(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("1", "Test", Human()); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Move("1", "ready", "", Human()); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Move("1", "design", "", Human()); err != nil {
		t.Fatal(err)
	}

	if _, err := p.RemoveState("design", "gibtsnicht", Human()); err == nil {
		t.Fatal("ein unbekanntes Ziel wurde angenommen")
	} else if got := code(t, err); got != CodeNoSuchState {
		t.Fatalf("code = %s", got)
	}

	res, err := p.RemoveState("design", "doing", Human())
	if err != nil {
		t.Fatal(err)
	}
	if res.Path == "" {
		t.Error("die Config wurde nicht geschrieben")
	}
	if mustState(t, p, "1") != "doing" {
		t.Fatal("die Aufgabe ist nicht umgezogen")
	}

	p = reopen(t, p)
	if p.Config.HasState("design") {
		t.Fatal("die Spalte steht noch in der Config")
	}
	// Die Brücke muss da sein, sonst wäre ready eine Sackgasse geworden —
	// aber das hätte schon die Prüfung abgefangen.
	if _, ok := p.Config.Transition("ready", "doing"); !ok {
		t.Fatal("keine Kante ready -> doing")
	}
}

// TestNichtsZuTun: ein Name, den weder die Config noch das Log kennt, ist ein
// Tippfehler und kein stiller Erfolg.
func TestNichtsZuTun(t *testing.T) {
	p := setup(t, "")
	_, err := p.RemoveState("gibtsnicht", "", Human())
	if err == nil {
		t.Fatal("kein Fehler")
	}
	if got := code(t, err); got != CodeNoSuchState {
		t.Fatalf("code = %s", got)
	}
}

// TestAbgelehntesEntfernenBewegtNichts hält die Reihenfolge fest, in der
// geschrieben wird: erst prüfen, dann Aufgaben bewegen, zuletzt die Config.
// Wird die Änderung abgelehnt, darf sich keine Aufgabe bewegt haben.
func TestAbgelehntesEntfernenBewegtNichts(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("1", "Test", Human()); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(config.Path(p.Root))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := p.RemoveState("backlog", "ready", Human()); err == nil {
		t.Fatal("der Startzustand wurde entfernt")
	}
	if mustState(t, p, "1") != "backlog" {
		t.Fatal("die Aufgabe hat sich bewegt, obwohl die Änderung abgelehnt wurde")
	}
	after, err := os.ReadFile(config.Path(p.Root))
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatal("die Config wurde geschrieben, obwohl die Änderung abgelehnt wurde")
	}
}

// TestEinfuegenSchreibtEineLadbareConfig: was geschrieben wird, muss das
// nächste `Open` überstehen — sonst hätte das Kommando das Projekt zerlegt.
func TestEinfuegenSchreibtEineLadbareConfig(t *testing.T) {
	p := setup(t, "")
	res, err := p.AddState("deploy", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(res.States, ","); got != "backlog,ready,design,doing,review,deploy,done" {
		t.Fatalf("states = %s", got)
	}
	p = reopen(t, p)
	if !p.Config.HasState("deploy") {
		t.Fatal("deploy fehlt nach dem Neuladen")
	}
	tr, ok := p.Config.Transition("deploy", "done")
	if !ok || !tr.RequireHuman {
		t.Fatal("requireHuman bewacht den Eintritt in done nicht mehr")
	}
}

// TestZugAusSpaltenaenderungTraegtEigeneQuelle: der Umzug beim Abräumen ist
// kein Übergang über eine Kante. Er muss im Log als das erkennbar sein, was er
// ist, sonst zählt die Auswertung ihn als Durchlaufzeit.
func TestZugAusSpaltenaenderungTraegtEigeneQuelle(t *testing.T) {
	p := strand(t, setup(t, ""))
	if _, err := p.RemoveState("doing", "ready", Human()); err != nil {
		t.Fatal(err)
	}
	evs, err := p.Events.All()
	if err != nil {
		t.Fatal(err)
	}
	last := evs[len(evs)-1]
	if last.Attrs["source"] != event.SourceBoardEdit {
		t.Fatalf("source = %v, erwartet %s", last.Attrs["source"], event.SourceBoardEdit)
	}
	if last.Attrs["from"] != "doing" || last.Attrs["to"] != "ready" {
		t.Fatalf("attrs = %v", last.Attrs)
	}
}

// TestRelocateVerwirftVeraltetenResident sichert den Read-Check-Write in
// relocate: der Resident-Stand kam aus RemoveState vor der Sperre; ein
// paralleler Zug darf die Aufgabe bereits aus der Spalte heraus bewegt haben.
// relocate muss dann scheitern, statt ein veraltetes task_moved zu schreiben.
func TestRelocateVerwirftVeraltetenResident(t *testing.T) {
	p := setup(t, `{
      "version": 1,
      "board": {"states": ["backlog", "doing", "done"]},
      "transitions": [
        {"from": "backlog", "to": "doing"},
        {"from": "doing", "to": "done"}
      ]}`)
	if _, err := p.Create("1", "Race", Human()); err != nil {
		t.Fatal(err)
	}
	board, err := p.Board()
	if err != nil {
		t.Fatal(err)
	}
	t1, ok := board.Task("1")
	if !ok {
		t.Fatal("task 1 fehlt")
	}
	// Ein paralleler Zug bewegt die Aufgabe zwischen Resident-Suche und
	// relocate.
	if _, err := p.Move("1", "doing", "", Human()); err != nil {
		t.Fatal(err)
	}
	if err := p.relocate(t1, "backlog", "done", Human()); err == nil {
		t.Fatal("relocate mit veraltetem Zustand wurde zugelassen")
	} else if c := code(t, err); c != CodeStateChanged {
		t.Fatalf("Code = %s, erwartet %s", c, CodeStateChanged)
	}
	// Das Log darf nur den einen echten Zug tragen.
	if n := len(events(t, p, event.TypeTaskMoved)); n != 1 {
		t.Fatalf("%d task_moved-Events, erwartet 1", n)
	}
}
