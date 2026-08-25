package worktree

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// repo legt ein Git-Repository mit einem Commit an.
func repo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.email", "t@t"},
		{"config", "user.name", "t"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Skipf("git nicht verfügbar: %v\n%s", err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("alt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-qm", "erst"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return root
}

func TestAnlegenUndWiederverwenden(t *testing.T) {
	root := repo(t)
	spec := Spec{Root: root, Path: ".worktrees/42", Branch: "task/42", Base: "main"}

	first, err := Ensure(spec)
	if err != nil {
		t.Fatal(err)
	}
	if !first.Created {
		t.Fatal("Worktree nicht angelegt")
	}
	if _, err := os.Stat(filepath.Join(first.Path, "a.txt")); err != nil {
		t.Fatalf("der Worktree trägt den Inhalt nicht: %v", err)
	}

	// Arbeit darin muss einen zweiten Lauf überstehen: sie wegzuwerfen wäre
	// das Gegenteil von Isolation.
	if err := os.WriteFile(filepath.Join(first.Path, "a.txt"), []byte("arbeit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	second, err := Ensure(spec)
	if err != nil {
		t.Fatal(err)
	}
	if second.Created {
		t.Fatal("vorhandener Worktree wurde ersetzt")
	}
	raw, err := os.ReadFile(filepath.Join(second.Path, "a.txt"))
	if err != nil || strings.TrimSpace(string(raw)) != "arbeit" {
		t.Fatalf("die Arbeit im Worktree ging verloren: %q", raw)
	}
}

// TestWurzelBleibtUnberuehrt: das ist der Zweck der Übung.
func TestWurzelBleibtUnberuehrt(t *testing.T) {
	root := repo(t)
	res, err := Ensure(Spec{Root: root, Path: ".worktrees/1", Branch: "task/1", Base: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(res.Path, "a.txt"), []byte("neu\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(raw)) != "alt" {
		t.Fatalf("die Wurzel wurde mitverändert: %q", raw)
	}
}

// TestOhneRepositoryKeineIsolation: eine klare Meldung statt eines
// undurchsichtigen Git-Fehlers.
func TestOhneRepositoryKeineIsolation(t *testing.T) {
	_, err := Ensure(Spec{Root: t.TempDir(), Path: ".worktrees/1", Branch: "task/1"})
	if err == nil {
		t.Fatal("Worktree ohne Repository angelegt")
	}
	if !strings.Contains(err.Error(), "Git-Repository") {
		t.Fatalf("Fehler = %v", err)
	}
}

func TestExpand(t *testing.T) {
	if got := Expand("task/${id}", "104"); got != "task/104" {
		t.Fatalf("Expand = %q", got)
	}
	if got := Expand("ohne", "104"); got != "ohne" {
		t.Fatalf("Expand = %q", got)
	}
}
