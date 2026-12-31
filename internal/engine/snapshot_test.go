package engine

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/meander-ai/gewerk/internal/projection"
	// Alias wie in engine.go: Der Importname snapshot kollidiert mit der
	// paketweiten Test-Hilfsfunktion snapshot() in reconcile_test.go.
	boardcache "github.com/meander-ai/gewerk/internal/snapshot"
)

// mustBoardJSON serialisiert die projizierten Aufgaben zum Vergleich.
func mustBoardJSON(t *testing.T, p *Project) string {
	t.Helper()
	b, err := p.Board()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(b.Tasks())
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// TestBoardLesenpfadMitSnapshot ist die Engine-Sicht auf ADR 0031: Board()
// liefert mit Snapshot exakt denselben Zustand wie ohne, und der
// Schreibpfad (Move mit Read-Check-Write unter der Zustandssperre) arbeitet
// mit vorhandenem Snapshot weiter korrekt.
func TestBoardLesenpfadMitSnapshot(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("104", "OAuth Refresh", Human()); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Create("105", "Zweite Aufgabe", Human()); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Move("104", "ready", "", Human()); err != nil {
		t.Fatal(err)
	}

	without := mustBoardJSON(t, p)

	// Snapshot bauen; das Rohlog bleibt dabei unangetastet.
	rep, err := boardcache.Compact(p.Root, p.Events, true)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Written {
		t.Fatal("Compact hätte schreiben müssen")
	}

	with := mustBoardJSON(t, p)
	if with != without {
		t.Fatalf("Board mit Snapshot weicht ab:\n ohne: %s\n mit:  %s", without, with)
	}

	// Der Schreibpfad liest unter der Zustandssperre über denselben
	// Lesepfad — ein Move nach dem Snapshot muss sitzen.
	if _, err := p.Move("104", "design", "", Human()); err != nil {
		t.Fatal(err)
	}
	if got := mustState(t, p, "104"); got != "design" {
		t.Fatalf("nach Move mit Snapshot: %q, erwartet design", got)
	}
	// Und das Ergebnis entspricht weiter der vollen Projektion.
	evs, err := p.Events.All()
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(projection.Project(evs).Tasks())
	if err != nil {
		t.Fatal(err)
	}
	if got := mustBoardJSON(t, p); got != string(want) {
		t.Fatalf("Board nach Move weicht von voller Projektion ab:\n got: %s\nwant: %s", got, want)
	}
}

// TestBoardFallbackBeiKaputtemSnapshot: ein unbrauchbarer Snapshot ist für
// die Engine unsichtbar — Board() fällt auf die volle Projektion zurück.
func TestBoardFallbackBeiKaputtemSnapshot(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("104", "OAuth Refresh", Human()); err != nil {
		t.Fatal(err)
	}
	without := mustBoardJSON(t, p)

	if _, err := boardcache.Compact(p.Root, p.Events, true); err != nil {
		t.Fatal(err)
	}
	path := p.Dir("events", boardcache.DirName, boardcache.FileName)
	if err := os.WriteFile(path, []byte("{kaputt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := mustBoardJSON(t, p); got != without {
		t.Fatalf("Board mit kaputtem Snapshot weicht ab:\n ohne: %s\n mit:  %s", without, got)
	}
	// Auch der Schreibpfad läuft mit kaputtem Snapshot weiter.
	if _, err := p.Move("104", "ready", "", Human()); err != nil {
		t.Fatal(err)
	}
	if got := mustState(t, p, "104"); got != "ready" {
		t.Fatalf("nach Move mit kaputtem Snapshot: %q, erwartet ready", got)
	}
}
