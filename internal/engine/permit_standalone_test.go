package engine

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/scaffold"
	"github.com/meander-ai/gewerk/internal/workspace"
)

// TestPermitWorkspaceNutztRegistryVerknuepfung prüft die Basis des Käfigs
// für zentrale Projekte (ADR 0036): Ohne GEWERK_WORKSPACE muss ein
// Code-Pfad gegen den verknüpften Workspace relativiert werden, nicht
// gegen den Zustands-Root — sonst läge jeder Code-Pfad "draußen" und die
// Scope-Muster griffen ins Leere.
func TestPermitWorkspaceNutztRegistryVerknuepfung(t *testing.T) {
	t.Setenv(brand.EnvHome, t.TempDir())
	code := t.TempDir()
	entry, err := workspace.Create("demo", code, func() time.Time {
		return time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := Open(entry.Root, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Ohne Umgebungsangabe kommt die Basis aus der Registry.
	if got := p.permitWorkspace(Ask{}); got != code {
		t.Fatalf("permitWorkspace = %q, erwartet verknüpften code %q", got, code)
	}
	// Und genau diese Basis macht den Code-Pfad relativierbar.
	pfad := filepath.Join(code, "src", "x.ts")
	if rel := relOf(p.Root, p.permitWorkspace(Ask{}), pfad); rel != "src/x.ts" {
		t.Fatalf("relOf = %q, erwartet src/x.ts", rel)
	}

	// Die Umgebung behält den Vorrang: Was der Runner setzt, wird nicht
	// von der Registry überschrieben.
	anders := t.TempDir()
	if got := p.permitWorkspace(Ask{Workspace: anders}); got != anders {
		t.Fatalf("permitWorkspace mit angabe = %q, erwartet %q", got, anders)
	}
}

// TestPermitWorkspaceOhneVerknuepfungBleibtWieBisher: Centrale Projekte
// ohne Code und Repo-Projekte stehen nicht oder ohne Workspace in der
// Registry — dann bleibt es beim bisherigen Verhalten (leere Basis, relOf
// fällt auf den Root zurück). Der Käfig wird dadurch nirgends weiter.
func TestPermitWorkspaceOhneVerknuepfungBleibtWieBisher(t *testing.T) {
	t.Setenv(brand.EnvHome, t.TempDir())

	zentral, err := workspace.Create("ohne-code", "", func() time.Time {
		return time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	})
	if err != nil {
		t.Fatal(err)
	}
	pZentral, err := Open(zentral.Root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := pZentral.permitWorkspace(Ask{}); got != "" {
		t.Fatalf("zentral ohne code: permitWorkspace = %q, erwartet leer", got)
	}

	repo := t.TempDir()
	if _, err := scaffold.Init(repo); err != nil {
		t.Fatal(err)
	}
	pRepo, err := Open(repo, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := pRepo.permitWorkspace(Ask{}); got != "" {
		t.Fatalf("repo: permitWorkspace = %q, erwartet leer", got)
	}
}
