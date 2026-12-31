package registry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/scaffold"
	"github.com/meander-ai/gewerk/internal/snapshot"
)

// compactCtx legt ein Projekt mit einer Aufgabe an.
func compactCtx(t *testing.T) *Ctx {
	t.Helper()
	root := t.TempDir()
	if _, err := scaffold.Init(root); err != nil {
		t.Fatal(err)
	}
	p, err := engine.Open(root, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Create("1", "Probe", engine.Human()); err != nil {
		t.Fatal(err)
	}
	return &Ctx{Root: root, Project: p, Actor: engine.Human(), Now: time.Now}
}

// TestEventCompactKommando prüft die Registrierung: Wartungskommando für
// Menschen, mit Projekt, trocken ohne --write.
func TestEventCompactKommando(t *testing.T) {
	cmd, ok := Lookup("event.compact")
	if !ok {
		t.Fatal("event.compact ist nicht registriert")
	}
	if !cmd.NeedsProject {
		t.Fatal("event.compact braucht ein Projekt")
	}
	if cmd.AgentVisible {
		t.Fatal("event.compact darf Agenten nicht angeboten werden")
	}
	if cmd.CLIOnly {
		t.Fatal("event.compact ist wie die anderen Wartungskommandos nicht CLIOnly")
	}
	var writeFlag bool
	for _, a := range cmd.Args {
		if a.Name == "write" && a.Type == TypeFlag {
			writeFlag = true
		}
	}
	if !writeFlag {
		t.Fatal("event.compact hat kein --write-Flag")
	}
	if got := cmd.Usage(); got != "gewerk event compact [--write]" {
		t.Fatalf("Usage = %q", got)
	}
}

// TestEventCompactAblauf prüft Effekt und Human-Ausgabe: trocken schreibt
// nichts, --write schreibt genau den Snapshot, ein weiterer Lauf ist
// idempotent.
func TestEventCompactAblauf(t *testing.T) {
	c := compactCtx(t)
	cmd, _ := Lookup("event.compact")
	snapPath := filepath.Join(c.Root, ".gewerk", "events", snapshot.DirName, snapshot.FileName)

	// Trocken: Bericht, kein Schreibzugriff.
	v, err := cmd.Effect(c, Args{})
	if err != nil {
		t.Fatal(err)
	}
	rep := v.(*snapshot.Report)
	if rep.Written || rep.Events != 1 || rep.Tasks != 1 {
		t.Fatalf("trockener Bericht: %+v", rep)
	}
	if _, err := os.Stat(snapPath); !os.IsNotExist(err) {
		t.Fatalf("trockener Lauf hat geschrieben: %v", err)
	}
	if out := cmd.Human(v); !strings.Contains(out, "nichts geschrieben") {
		t.Fatalf("Human-Ausgabe trocken:\n%s", out)
	}

	// --write: genau die abgeleitete Datei.
	v, err = cmd.Effect(c, Args{"write": "true"})
	if err != nil {
		t.Fatal(err)
	}
	rep = v.(*snapshot.Report)
	if !rep.Written {
		t.Fatalf("--write hat nicht geschrieben: %+v", rep)
	}
	if _, err := os.Stat(snapPath); err != nil {
		t.Fatalf("Snapshot fehlt: %v", err)
	}
	if out := cmd.Human(v); !strings.Contains(out, "geschrieben") {
		t.Fatalf("Human-Ausgabe nach --write:\n%s", out)
	}

	// Idempotent: unveränderter Cursor schreibt nichts.
	v, err = cmd.Effect(c, Args{"write": "true"})
	if err != nil {
		t.Fatal(err)
	}
	rep = v.(*snapshot.Report)
	if rep.Written || !rep.Current {
		t.Fatalf("idempotenter Lauf: %+v", rep)
	}
	if out := cmd.Human(v); !strings.Contains(out, "bereits aktuell") {
		t.Fatalf("Human-Ausgabe idempotent:\n%s", out)
	}
}
