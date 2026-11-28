package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/easyt1ger/gewerk/internal/brand"
)

const reconcileCfg = `{"version":1,"board":{"states":["backlog","doing","review","done"]},
  "transitions":[{"from":"backlog","to":"doing"},
    {"from":"doing","to":"review","gates":[{"name":"nie","run":"false"}]},
    {"from":"review","to":"done"}]}`

func reconcileProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, root)
	if c, _, e := run(t, root, "init"); c != 0 {
		t.Fatalf("init: %s", e)
	}
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(reconcileCfg), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// handEdit setzt `state:` im Frontmatter von Hand.
func handEdit(t *testing.T, root, id, to string) string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(root, brand.Dir, "tasks", id+"-*.md"))
	if len(files) != 1 {
		t.Fatalf("Datei zu %s: %v", id, files)
	}
	raw, _ := os.ReadFile(files[0])
	lines := strings.Split(string(raw), "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "state:") {
			lines[i] = "state: " + to
		}
	}
	if err := os.WriteFile(files[0], []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	return files[0]
}

func logText(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	files, _ := filepath.Glob(filepath.Join(root, brand.Dir, "events", "*.jsonl"))
	for _, f := range files {
		raw, _ := os.ReadFile(f)
		b.Write(raw)
	}
	return b.String()
}

// TestReconcileSaugtAuf: ein Handedit entlang einer offenen Kante wird zum
// Zug — erst nach --write, mit source manual_edit.
func TestReconcileSaugtAuf(t *testing.T) {
	root := reconcileProject(t)
	run(t, root, "task", "create", "1", "Probe")
	handEdit(t, root, "1", "doing")

	_, out, _ := run(t, root, "reconcile")
	if !strings.Contains(out, "würde ziehen") {
		t.Fatalf("Vorschau:\n%s", out)
	}
	if judgeState(t, root) != "backlog" {
		t.Fatal("ohne --write gezogen")
	}

	if c, out, e := run(t, root, "reconcile", "--write"); c != 0 || !strings.Contains(out, "aufgesogen") {
		t.Fatalf("reconcile --write: %s %s", out, e)
	}
	if got := judgeState(t, root); got != "doing" {
		t.Fatalf("Zustand = %q", got)
	}
	log := logText(t, root)
	if !strings.Contains(log, `"drift_detected"`) || !strings.Contains(log, `"source":"manual_edit","to":"doing"`) {
		t.Errorf("Abweichung oder Zug ohne manual_edit im Log:\n%s", log)
	}

	_, out, _ = run(t, root, "reconcile")
	if !strings.Contains(out, "stimmen überein") {
		t.Errorf("danach nicht im Einklang:\n%s", out)
	}
}

// TestReconcileSetztZurueck: ohne Kante oder gegen ein Gate gilt das Log, und
// das Frontmatter folgt ihm wieder. Die Abweichung zählt trotzdem.
func TestReconcileSetztZurueck(t *testing.T) {
	root := reconcileProject(t)
	run(t, root, "task", "create", "1", "Ohne Kante")
	run(t, root, "task", "create", "2", "Gegen Gate")
	run(t, root, "task", "move", "2", "doing")
	f1 := handEdit(t, root, "1", "done")
	f2 := handEdit(t, root, "2", "review")

	c, out, e := run(t, root, "reconcile", "--write")
	if c != 0 {
		t.Fatalf("reconcile: %s", e)
	}
	if strings.Count(out, "zurückgesetzt") != 2 {
		t.Errorf("erwartet zwei Rücksetzungen:\n%s", out)
	}
	if !strings.Contains(out, `kein Übergang von "backlog" nach "done"`) || !strings.Contains(out, "nie") {
		t.Errorf("Gründe fehlen:\n%s", out)
	}
	for f, want := range map[string]string{f1: "state: backlog", f2: "state: doing"} {
		raw, _ := os.ReadFile(f)
		if !strings.Contains(string(raw), want) {
			t.Errorf("%s nicht zurückgesetzt:\n%s", filepath.Base(f), raw)
		}
	}
	if n := strings.Count(logText(t, root), `"drift_detected"`); n != 2 {
		t.Errorf("%d Abweichungen im Log, erwartet 2", n)
	}
}

// TestReconcileLegtAn: eine Aufgabe, die nur als Datei existiert, wird ins
// Log übernommen.
func TestReconcileLegtAn(t *testing.T) {
	root := reconcileProject(t)
	dir := filepath.Join(root, brand.Dir, "tasks")
	os.MkdirAll(dir, 0o755)
	body := "---\nid: \"9\"\ntitle: Von Hand\nstate: backlog\nschema: 1\n---\n\n## Beschreibung\n\nx\n"
	if err := os.WriteFile(filepath.Join(dir, "9-von-hand.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if c, out, e := run(t, root, "reconcile", "--write"); c != 0 || !strings.Contains(out, "angelegt") {
		t.Fatalf("reconcile: %s %s", out, e)
	}
	if c, _, e := run(t, root, "task", "show", "9"); c != 0 {
		t.Fatalf("die Aufgabe ist nicht im Log: %s", e)
	}
}

// TestReconcileCheck: für den pre-commit-Hook aus §6, Punkt 3.
func TestReconcileCheck(t *testing.T) {
	root := reconcileProject(t)
	run(t, root, "task", "create", "1", "Probe")
	if c, _, e := run(t, root, "reconcile", "--check"); c != 0 {
		t.Fatalf("im Einklang, trotzdem Fehler: %s", e)
	}
	handEdit(t, root, "1", "doing")
	c, _, errb := run(t, root, "reconcile", "--check")
	if c == 0 || !strings.Contains(errb, "DRIFT") {
		t.Fatalf("Abweichung nicht gemeldet: %s", errb)
	}
	if judgeState(t, root) != "backlog" {
		t.Error("--check hat gezogen")
	}
}
