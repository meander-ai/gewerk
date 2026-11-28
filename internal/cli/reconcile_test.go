package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/task"
)

// handeditState ändert den `state` im Frontmatter, wie es ein Mensch im Editor
// täte.
func handeditState(t *testing.T, root, id, state string) {
	t.Helper()
	tk, err := task.Find(filepath.Join(root, brand.Dir, "tasks"), id)
	if err != nil {
		t.Fatal(err)
	}
	front, body, err := task.LoadFront(tk.Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := front.Set("state", state); err != nil {
		t.Fatal(err)
	}
	if err := task.WriteFront(tk.Path, front, body); err != nil {
		t.Fatal(err)
	}
}

// TestReconcileExitcodeAlsGate ist der Einsatz aus §6, Punkt 3: `pre-commit`
// als Netz darunter. Ohne --write wird nur geprüft, und die Antwort ist ein
// Exitcode.
func TestReconcileExitcodeAlsGate(t *testing.T) {
	root := project(t)

	if c, _, e := run(t, root, "reconcile"); c != 0 {
		t.Fatalf("ein Projekt ohne Abweichung endete mit %d: %s", c, e)
	}
	handeditState(t, root, "104", "done")

	c, _, errOut := run(t, root, "reconcile")
	if c == 0 {
		t.Fatal("eine Hand-Änderung endete mit Exitcode 0 — als Gate wäre das wertlos")
	}
	if !strings.Contains(errOut, engine.CodeDrift) {
		t.Fatalf("stderr nennt den Code nicht:\n%s", errOut)
	}
	if !strings.Contains(errOut, "--write") {
		t.Fatalf("die Meldung sagt nicht, was zu tun ist:\n%s", errOut)
	}
}

// TestReconcileEnvelope: auch der Befund kommt im Envelope aus §5.2, und die
// Befunde stehen einzeln darin.
func TestReconcileEnvelope(t *testing.T) {
	root := project(t)
	handeditState(t, root, "104", "done")

	c, out, _ := run(t, root, "--json", "reconcile")
	if c == 0 {
		t.Fatal("Exitcode 0 trotz Abweichung")
	}
	var env Envelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("stdout ist kein Envelope: %v\n%s", err, out)
	}
	if env.OK || env.Error == nil || env.Error.Code != engine.CodeDrift {
		t.Fatalf("Envelope = %+v", env)
	}
	if len(env.Error.Reasons) != 1 || !strings.Contains(env.Error.Reasons[0], "104") {
		t.Fatalf("Reasons = %v", env.Error.Reasons)
	}
}

// TestReconcileSchreibtAufZuruf: mit --write ist der Befund aufgelöst, und
// der zweite Lauf ist still — sonst zählte die Kennzahl aus §6 die Läufe.
func TestReconcileSchreibtAufZuruf(t *testing.T) {
	root := project(t)
	handeditState(t, root, "104", "done")

	c, out, errOut := run(t, root, "--json", "reconcile", "--write")
	if c != 0 {
		t.Fatalf("--write endete mit %d: %s\n%s", c, errOut, out)
	}
	var env Envelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("stdout ist kein Envelope: %v\n%s", err, out)
	}
	if !env.OK {
		t.Fatalf("Envelope = %+v", env)
	}
	if c, _, e := run(t, root, "reconcile"); c != 0 {
		t.Fatalf("zweiter Lauf endete mit %d: %s", c, e)
	}

	// Die Kennzahl aus §6 wird in `stats` gezählt.
	c, out, _ = run(t, root, "--json", "stats")
	if c != 0 {
		t.Fatalf("stats endete mit %d", c)
	}
	if !strings.Contains(out, `"drift": 1`) {
		t.Fatalf("stats zählt die Abweichung nicht:\n%s", out)
	}
}

// TestReconcileInDerHilfe: das Kommando entsteht aus der Registry, also steht
// es ohne Zutun in der Hilfe — und nicht in der Agentenfläche (§5.2).
func TestReconcileInDerHilfe(t *testing.T) {
	_, out, _ := run(t, project(t), "--help")
	if !strings.Contains(out, "reconcile") {
		t.Fatalf("reconcile fehlt in der Hilfe:\n%s", out)
	}
	if strings.Contains(out, "* reconcile") {
		t.Fatal("reconcile ist für Agenten sichtbar")
	}
}
