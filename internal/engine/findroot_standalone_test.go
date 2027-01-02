package engine

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/scaffold"
	"github.com/meander-ai/gewerk/internal/workspace"
)

// Die Reihenfolge aus ADR 0036 ist das Produkt dieser drei Tests:
// GEWERK_ROOT schlägt alles, das Repo-Projekt schlägt das zentrale, und
// erst wenn beides fehlt, antwortet das aktive zentrale Projekt.

func zentralAktiv(t *testing.T, name string) string {
	t.Helper()
	t.Setenv(brand.EnvHome, t.TempDir())
	entry, err := workspace.Create(name, "", func() time.Time {
		return time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	})
	if err != nil {
		t.Fatal(err)
	}
	return entry.Root
}

func TestFindRootFaelltAufZentralesProjektZurueck(t *testing.T) {
	root := zentralAktiv(t, "demo")
	t.Setenv(brand.EnvRoot, "")
	// Ein neutrales Verzeichnis ohne jedes .gewerk/ aufwärts.
	got, err := FindRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got != root {
		t.Fatalf("FindRoot = %q, erwartet zentrales Projekt %q", got, root)
	}
}

func TestFindRootRepoSchlaegtZentralesProjekt(t *testing.T) {
	zentralAktiv(t, "demo")
	t.Setenv(brand.EnvRoot, "")
	// Ein Repo-Projekt im Suchpfad gewinnt — wer im Repo steht, soll dort
	// bleiben, auch wenn anderswo ein aktives zentrales Projekt existiert.
	repo := t.TempDir()
	if _, err := scaffold.Init(repo); err != nil {
		t.Fatal(err)
	}
	got, err := FindRoot(repo)
	if err != nil {
		t.Fatal(err)
	}
	if got != repo {
		t.Fatalf("FindRoot = %q, erwartet Repo %q", got, repo)
	}
}

func TestFindRootEnvSchlaegtZentralesProjekt(t *testing.T) {
	zentralAktiv(t, "demo")
	woanders := t.TempDir()
	t.Setenv(brand.EnvRoot, woanders)
	got, err := FindRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got != woanders {
		t.Fatalf("FindRoot = %q, erwartet GEWERK_ROOT %q", got, woanders)
	}
}

// TestFindRootZentralesProjektIstLadbar prüft den ganzen Pfad, nicht nur
// die Wurzel: Was ResolveActive liefert, muss engine.Open ohne weitere
// Anpassung laden können — die Root-Invariante aus ADR 0036.
func TestFindRootZentralesProjektIstLadbar(t *testing.T) {
	root := zentralAktiv(t, "demo")
	t.Setenv(brand.EnvRoot, "")
	found, err := FindRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p, err := Open(found, nil)
	if err != nil {
		t.Fatalf("zentrales Projekt lädt nicht: %v", err)
	}
	if p.Root != root {
		t.Fatalf("Root = %q, erwartet %q", p.Root, root)
	}
	if _, err := os.Stat(filepath.Join(p.TasksDir())); err != nil {
		t.Fatalf("TasksDir unbrauchbar: %v", err)
	}
}
