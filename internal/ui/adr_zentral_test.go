package ui

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/workspace"
)

// TestADRSeiteImZentralenProjekt: Die ADR-Seite liest die ADRs aus dem
// verknüpften Workspace. Für zentrale Projekte — die Desktop-Hülle delegiert
// an genau diesen Server — zeigte sie vorher leer, weil adr.list nur den
// Zustands-Root kannte.
func TestADRSeiteImZentralenProjekt(t *testing.T) {
	t.Setenv(brand.EnvHome, t.TempDir())
	code := t.TempDir()
	now := func() time.Time { return time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC) }
	entry, err := workspace.Create("demo", code, now)
	if err != nil {
		t.Fatal(err)
	}
	// Die ADR liegt im Workspace, nicht im Zustands-Root.
	dir := filepath.Join(code, "docs", "adr")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	inhalt := "# ADR 0001 — Laufzeit\n\n- Status: akzeptiert\n- Datum: 2027-01-02\n\n## Kontext\n\nDie Laufzeit ist Go.\n"
	if err := os.WriteFile(filepath.Join(dir, "0001-runtime.md"), []byte(inhalt), 0o644); err != nil {
		t.Fatal(err)
	}

	s := httptest.NewServer((&Server{Root: entry.Root, Now: now}).Handler())
	defer s.Close()

	list := seite(t, s, "/adr/")
	for _, want := range []string{"ADR 0001", "Laufzeit", `href="/adr/0001"`} {
		if !strings.Contains(list, want) {
			t.Errorf("ADR-Liste im zentralen Projekt kennt %q nicht:\n%s", want, list)
		}
	}
	detail := seite(t, s, "/adr/0001")
	for _, want := range []string{"Laufzeit", "Die Laufzeit ist Go."} {
		if !strings.Contains(detail, want) {
			t.Errorf("ADR-Detail im zentralen Projekt kennt %q nicht:\n%s", want, detail)
		}
	}
}
