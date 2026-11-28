package cli

import (
	"encoding/json"
	"os"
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

// --move (Nachtrag zu ADR 0019): ein Handedit entlang einer offenen Kante
// wird zum Zug — durch die Gates. Wo keiner geht, gilt die Regel ohne
// --move: die Datei folgt dem Log. Gezählt wird jede Abweichung genau einmal.
func TestReconcileMove(t *testing.T) {
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, root)
	if c, _, e := run(t, root, "init"); c != 0 {
		t.Fatalf("init: %s", e)
	}
	cfg := `{"version":1,"board":{"states":["backlog","doing","review","done"]},
	  "transitions":[{"from":"backlog","to":"doing"},
	    {"from":"doing","to":"review","gates":[{"name":"nie","run":"false"}]},
	    {"from":"review","to":"done"}]}`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"1", "2", "3"} {
		if c, _, e := run(t, root, "task", "create", id, "Probe "+id); c != 0 {
			t.Fatalf("create %s: %s", id, e)
		}
	}
	run(t, root, "task", "move", "3", "doing")

	setState := func(id, to string) string {
		t.Helper()
		files, _ := filepath.Glob(filepath.Join(root, brand.Dir, "tasks", id+"-*.md"))
		raw, _ := os.ReadFile(files[0])
		lines := strings.Split(string(raw), "\n")
		for i, l := range lines {
			if strings.HasPrefix(l, "state:") {
				lines[i] = "state: " + to
			}
		}
		os.WriteFile(files[0], []byte(strings.Join(lines, "\n")), 0o644)
		return files[0]
	}
	setState("1", "doing")        // offene Kante, kein Gate
	f2 := setState("2", "done")   // keine Kante
	f3 := setState("3", "review") // Gate lehnt ab

	c, out, errb := run(t, root, "reconcile", "--move")
	if c != 0 {
		t.Fatalf("reconcile --move: %s", errb)
	}
	if !strings.Contains(out, "als Zug durch die Gates übernommen") {
		t.Errorf("kein Zug gemeldet:\n%s", out)
	}
	state := func(id string) string {
		_, o, _ := run(t, root, "--json", "task", "show", id)
		var env struct {
			Data struct{ State string } `json:"data"`
		}
		json.Unmarshal([]byte(o), &env)
		return env.Data.State
	}
	if got := state("1"); got != "doing" {
		t.Errorf("1: %q, erwartet doing (gezogen)", got)
	}
	if got := state("2"); got != "backlog" {
		t.Errorf("2: %q, erwartet backlog (keine Kante)", got)
	}
	if got := state("3"); got != "doing" {
		t.Errorf("3: %q, erwartet doing (Gate lehnt ab)", got)
	}
	for f, want := range map[string]string{f2: "state: backlog", f3: "state: doing"} {
		raw, _ := os.ReadFile(f)
		if !strings.Contains(string(raw), want) {
			t.Errorf("%s folgt nicht dem Log:\n%s", filepath.Base(f), raw)
		}
	}
	var log strings.Builder
	files, _ := filepath.Glob(filepath.Join(root, brand.Dir, "events", "*.jsonl"))
	for _, f := range files {
		raw, _ := os.ReadFile(f)
		log.Write(raw)
	}
	if n := strings.Count(log.String(), `"drift_detected"`); n != 3 {
		t.Errorf("%d Abweichungen im Log, erwartet genau 3", n)
	}
	if !strings.Contains(log.String(), `"source":"manual_edit","to":"doing"`) {
		t.Error("der Zug trägt nicht source manual_edit")
	}
	// Danach: nichts mehr offen.
	if c, _, e := run(t, root, "reconcile"); c != 0 {
		t.Errorf("nach --move noch Befunde: %s", e)
	}
}
