package registry

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/workspace"
)

// TestAdrRootZentralesProjekt prüft die Workspace-Auflösung der ADR-Pfade:
// Zentrale Projekte (ADR 0036) haben ihre ADRs im verknüpften Workspace,
// nicht im Zustands-Root — vorher zeigten `adr list` und die ADR-Seite in
// `gewerk ui`/Desktop für zentrale Projekte leer.
func TestAdrRootZentralesProjekt(t *testing.T) {
	t.Setenv(brand.EnvHome, t.TempDir())
	code := t.TempDir()
	now := func() time.Time { return time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC) }
	entry, err := workspace.Create("demo", code, now)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(code, "docs", "adr")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	inhalt := "# ADR 0001 — Laufzeit\n\n- Status: akzeptiert\n- Datum: 2027-01-02\n\n## Kontext\n\nGo.\n"
	if err := os.WriteFile(filepath.Join(dir, "0001-runtime.md"), []byte(inhalt), 0o644); err != nil {
		t.Fatal(err)
	}

	c := &Ctx{Root: entry.Root, Actor: engine.Human(), Now: now}
	if got := adrRoot(c); got != code {
		t.Fatalf("adrRoot = %q, erwartet Workspace %q", got, code)
	}
	v, err := adrList(c, Args{})
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Documents) != 1 || v.Documents[0].ID != "0001" {
		t.Fatalf("adr.list im zentralen Projekt: %+v", v.Documents)
	}
	if _, err := adrShow(c, "0001"); err != nil {
		t.Fatalf("adr.show im zentralen Projekt: %v", err)
	}

	// GEWERK_WORKSPACE (Runner, Worktree) hat Vorrang vor der Registry.
	anders := t.TempDir()
	t.Setenv("GEWERK_WORKSPACE", anders)
	if got := adrRoot(c); got != anders {
		t.Fatalf("adrRoot mit GEWERK_WORKSPACE = %q, erwartet %q", got, anders)
	}
}

// TestAdrRootRepoBleibtWieBisher: Repo-gebundene Projekte sind nicht in der
// Registry — der übergebene Root bleibt, findDir wandert wie bisher aufwärts.
func TestAdrRootRepoBleibtWieBisher(t *testing.T) {
	t.Setenv(brand.EnvHome, t.TempDir())
	root := t.TempDir()
	c := &Ctx{Root: root}
	if got := adrRoot(c); got != root {
		t.Fatalf("adrRoot repo = %q, erwartet %q", got, root)
	}
}
