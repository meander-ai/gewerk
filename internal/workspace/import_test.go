package workspace

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/scaffold"
)

// repoMitBestand baut ein Repo-Projekt mit Spuren von Arbeit: Config aus dem
// Scaffold, eine Task-Datei und eine Event-Log-Datei. Daran lässt sich
// prüfen, dass der Import den Bestand vollständig mitnimmt.
func repoMitBestand(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	if _, err := scaffold.Init(repo); err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(repo, brand.Dir)
	if err := os.WriteFile(filepath.Join(base, "tasks", "101-test.md"), []byte("---\nid: 101\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "events", "2026-01.jsonl"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo
}

func TestImportVerschiebtBestandUndSetztAktiv(t *testing.T) {
	home(t)
	repo := repoMitBestand(t)

	res, err := Import(repo, "", fest)
	if err != nil {
		t.Fatal(err)
	}
	// Name kommt aus dem Verzeichnisnamen des Repos.
	if res.Name != filepath.Base(repo) {
		t.Errorf("name = %q, erwartet %q", res.Name, filepath.Base(repo))
	}
	if res.Workspace != repo {
		t.Errorf("workspace = %q, erwartet repo %q", res.Workspace, repo)
	}
	if !res.Aktiv {
		t.Errorf("importiertes projekt ist nicht aktiv")
	}
	// Bestand ist zentral angekommen — inklusive Event-Log, nicht nur Tasks.
	for _, rel := range []string{
		"config.json",
		filepath.Join("tasks", "101-test.md"),
		filepath.Join("events", "2026-01.jsonl"),
	} {
		if _, err := os.Stat(filepath.Join(res.Root, brand.Dir, rel)); err != nil {
			t.Errorf("bestand %s fehlt zentral: %v", rel, err)
		}
	}
	// Das Repo ist entschärft: kein .gewerk mehr, dafür das Archiv.
	if _, err := os.Stat(filepath.Join(repo, brand.Dir)); !os.IsNotExist(err) {
		t.Errorf("repo hat noch .gewerk: %v", err)
	}
	if _, err := os.Stat(filepath.Join(res.Archiv, "config.json")); err != nil {
		t.Errorf("archiv unvollständig: %v", err)
	}
	// Registry und aktive Auflösung zeigen auf das neue Projekt.
	root, err := ResolveActive(homeDir(t))
	if err != nil {
		t.Fatal(err)
	}
	if root != res.Root {
		t.Errorf("ResolveActive = %q, erwartet %q", root, res.Root)
	}
	reg, err := Load(homeDir(t))
	if err != nil {
		t.Fatal(err)
	}
	if reg.Projects[res.Name].Workspace != repo {
		t.Errorf("registry-workspace = %q", reg.Projects[res.Name].Workspace)
	}
}

func TestImportLehntUnmöglicheFaelleAb(t *testing.T) {
	home(t)
	repo := repoMitBestand(t)
	if _, err := Import(repo, "", fest); err != nil {
		t.Fatal(err)
	}
	// Wiederholung desselben Repos: Name vergeben, Archiv vorhanden —
	// beides darf nicht still überschrieben werden.
	if _, err := Import(repo, "", fest); err == nil {
		t.Errorf("wiederholter import wurde zugelassen")
	}
	// Ein Verzeichnis ohne Projekt ist kein Importkandidat.
	if _, err := Import(t.TempDir(), "", fest); err == nil {
		t.Errorf("import ohne .gewerk wurde zugelassen")
	}
	// Ein vergebenes Zielverzeichnis wird nicht überschrieben.
	anders := repoMitBestand(t)
	zielName := filepath.Base(anders)
	if err := os.MkdirAll(filepath.Join(ProjectsDir(homeDir(t)), zielName), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(anders, "", fest); err == nil {
		t.Errorf("import auf existierendes ziel wurde zugelassen")
	}
}

