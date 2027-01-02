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

// TestCodeWorkspaceNutztVerknuepftenCode prüft die andere Richtung der
// Verknüpfung (ADR 0036): Gates und Runner sollen über dem Code des
// verknüpften Repos urteilen, nicht über dem Zustandsverzeichnis.
func TestCodeWorkspaceNutztVerknuepftenCode(t *testing.T) {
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
	t.Setenv("GEWERK_WORKSPACE", "")
	if got := p.codeWorkspace(); got != code {
		t.Fatalf("codeWorkspace = %q, erwartet verknüpften code %q", got, code)
	}
	// Die Umgebung eines isolierten Laufs behält ihren Vorrang (ADR 0013).
	t.Setenv("GEWERK_WORKSPACE", entry.Root)
	if got := p.codeWorkspace(); got != entry.Root {
		t.Fatalf("codeWorkspace mit umgebung = %q, erwartet %q", got, entry.Root)
	}
}

// TestCodeWorkspaceOhneVerknuepfungBleibtBeiWurzel: Ein zentrales Projekt
// ohne Code-Verknüpfung verliert nichts — es urteilt über sich selbst wie
// ein Repo-Projekt über seine Wurzel.
func TestCodeWorkspaceOhneVerknuepfungBleibtBeiWurzel(t *testing.T) {
	root := zentralAktiv(t, "demo")
	p, err := Open(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GEWERK_WORKSPACE", "")
	if got := p.codeWorkspace(); got != root {
		t.Fatalf("codeWorkspace = %q, erwartet wurzel %q", got, root)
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

// TestFindRootErkenntZentraleAblageNichtAlsProjekt ist der Regressionstest
// zum Bug nach v0.27.0: Die zentrale Ablage heißt .gewerk und lag damit im
// Suchmuster der Projektsuche. Ein Home-Verzeichnis mit Ablage, aber ohne
// .gewerk/config.json direkt darunter, darf nicht als Projekt erkannt
// werden — sonst suchten Migrationen ~/.gewerk/config.json.
func TestFindRootErkenntZentraleAblageNichtAlsProjekt(t *testing.T) {
	home := t.TempDir()
	// Die Ablage liegt wie in echt unter home/.gewerk und enthält ein
	// aktives zentrales Projekt.
	t.Setenv(brand.EnvHome, filepath.Join(home, brand.Dir))
	entry, err := workspace.Create("demo", "", func() time.Time {
		return time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(brand.EnvRoot, "")

	// Von home aus gesucht darf nicht home selbst herauskommen, sondern
	// über den Fallback das aktive zentrale Projekt.
	got, err := FindRoot(home)
	if err != nil {
		t.Fatal(err)
	}
	if got == home {
		t.Fatalf("home wurde als projekt erkannt (bug): %q", got)
	}
	if got != entry.Root {
		t.Fatalf("FindRoot = %q, erwartet zentrales projekt %q", got, entry.Root)
	}

	// Ohne aktives Projekt bleibt es beim ehrlichen NOT_INITIALIZED statt
	// eines Phantom-Projekts im Home.
	t.Setenv(brand.EnvHome, t.TempDir())
	if _, err := FindRoot(home); code(t, err) != CodeNotInitialized {
		t.Fatalf("ohne aktives projekt: fehler = %v, erwartet %s", err, CodeNotInitialized)
	}
}
