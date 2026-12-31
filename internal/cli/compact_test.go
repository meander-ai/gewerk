package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// hashLog hasht alle Monatsdateien des Projekts.
func hashLog(t *testing.T, root string) map[string]string {
	t.Helper()
	dir := filepath.Join(root, ".gewerk", "events")
	out := map[string]string{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		out[e.Name()] = hex.EncodeToString(sum[:])
	}
	return out
}

// TestEventCompactCLI prüft das Kommando über die echte CLI: Dry-run ohne
// Schreibzugriff, --write mit unverändertem Rohlog, JSON-Envelope,
// Idempotenz und ein Board, das vor und nach dem Compact gleich aussieht.
func TestEventCompactCLI(t *testing.T) {
	root := project(t)
	snapPath := filepath.Join(root, ".gewerk", "events", "compact", "board.json")

	// Referenz: Board und Rohlog vor dem Compact.
	_, boardBefore, _ := run(t, root, "--json", "board", "show")
	logBefore := hashLog(t, root)

	// Dry-run: Bericht, kein Schreibzugriff.
	c, out, errOut := run(t, root, "event", "compact")
	if c != 0 {
		t.Fatalf("trockener Lauf: exit %d, stderr %s", c, errOut)
	}
	if !strings.Contains(out, "nichts geschrieben") {
		t.Fatalf("trockene Ausgabe:\n%s", out)
	}
	if !strings.Contains(out, "2026-") {
		t.Fatalf("trockene Ausgabe nennt die Monatsdatei nicht:\n%s", out)
	}
	if _, err := os.Stat(snapPath); !os.IsNotExist(err) {
		t.Fatalf("Dry-run hat die Snapshot-Datei angelegt: %v", err)
	}

	// JSON-Form desselben Laufs.
	c, out, _ = run(t, root, "--json", "event", "compact")
	if c != 0 {
		t.Fatalf("JSON-Lauf: exit %d", c)
	}
	var env Envelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("kein Envelope: %v\n%s", err, out)
	}
	if !env.OK {
		t.Fatalf("Envelope nicht ok: %+v", env.Error)
	}
	data, ok := env.Data.(map[string]any)
	if !ok {
		t.Fatalf("Daten sind kein Objekt: %T", env.Data)
	}
	if data["written"] != false || data["current"] != false {
		t.Fatalf("JSON-Daten trocken: %v", data)
	}
	if data["events"].(float64) < 1 {
		t.Fatalf("JSON-Daten ohne Events: %v", data)
	}

	// --write: genau die abgeleitete Datei, Rohlog byte-identisch.
	c, out, errOut = run(t, root, "event", "compact", "--write")
	if c != 0 {
		t.Fatalf("--write: exit %d, stderr %s", c, errOut)
	}
	if !strings.Contains(out, "geschrieben") {
		t.Fatalf("Ausgabe nach --write:\n%s", out)
	}
	if _, err := os.Stat(snapPath); err != nil {
		t.Fatalf("Snapshot fehlt nach --write: %v", err)
	}
	logAfter := hashLog(t, root)
	for name, h := range logBefore {
		if logAfter[name] != h {
			t.Fatalf("Rohdatei %s wurde durch --write verändert", name)
		}
	}
	if len(logAfter) != len(logBefore) {
		t.Fatalf("Dateien geändert: %v → %v", logBefore, logAfter)
	}

	// Idempotenz über die CLI.
	c, out, _ = run(t, root, "--json", "event", "compact", "--write")
	if c != 0 {
		t.Fatalf("idempotenter Lauf: exit %d", c)
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatal(err)
	}
	data = env.Data.(map[string]any)
	if data["written"] != false || data["current"] != true {
		t.Fatalf("idempotenter Lauf schrieb: %v", data)
	}

	// Das Board ist vor und nach dem Compact byte-gleich.
	_, boardAfter, _ := run(t, root, "--json", "board", "show")
	if boardAfter != boardBefore {
		t.Fatalf("Board veränderte sich durch den Compact:\n vor: %s\nnach: %s", boardBefore, boardAfter)
	}

	// Ein Zug nach dem Snapshot läuft über den Snapshot-Lesepfad.
	c, _, errOut = run(t, root, "task", "move", "104", "ready")
	if c != 0 {
		t.Fatalf("Move nach Snapshot: exit %d, stderr %s", c, errOut)
	}
	c, out, _ = run(t, root, "--json", "task", "show", "104")
	if c != 0 {
		t.Fatalf("show nach Move: exit %d", c)
	}
	if !strings.Contains(out, `"state": "ready"`) {
		t.Fatalf("Zustand nach Move mit Snapshot:\n%s", out)
	}
}
