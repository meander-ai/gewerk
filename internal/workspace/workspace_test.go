package workspace

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
)

// home isoliert die zentrale Ablage je Test. Ohne diese Naht würde Create
// in die echte Ablage des Nutzers schreiben — genau das, was GEWERK_HOME
// verhindern soll.
func home(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(brand.EnvHome, dir)
	return dir
}

var fest = func() time.Time { return time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC) }

func TestCreateLegtProjektAnUndMachtErstesAktiv(t *testing.T) {
	h := home(t)
	entry, err := Create("demo", "", fest)
	if err != nil {
		t.Fatal(err)
	}
	// Die Projektwurzel trägt ein vollständiges .gewerk/ — dieselbe
	// Invariante wie im Repo-Modus, damit engine.Open unverändert lädt.
	for _, p := range []string{"config.json", "tasks", "events", "gates"} {
		if _, err := os.Stat(filepath.Join(entry.Root, brand.Dir, p)); err != nil {
			t.Errorf("%s fehlt: %v", p, err)
		}
	}
	if entry.Root != filepath.Join(h, "projects", "demo") {
		t.Errorf("root = %q", entry.Root)
	}
	if entry.Created != "2026-01-02T10:00:00Z" {
		t.Errorf("created = %q", entry.Created)
	}
	active, err := Active(h)
	if err != nil {
		t.Fatal(err)
	}
	if active != "demo" {
		t.Fatalf("aktiv = %q, erwartet demo", active)
	}
	// Ein zentrales Projekt ist kein Repo: keine Git-Artefakte (ADR 0036).
	if _, err := os.Stat(filepath.Join(entry.Root, ".gitignore")); !os.IsNotExist(err) {
		t.Errorf(".gitignore wurde angelegt: %v", err)
	}
}

func TestZweitesProjektWirdNichtStummAktiv(t *testing.T) {
	h := home(t)
	if _, err := Create("eins", "", fest); err != nil {
		t.Fatal(err)
	}
	if _, err := Create("zwei", "", fest); err != nil {
		t.Fatal(err)
	}
	// Nur das erste Projekt wird automatisch aktiv. Ein weiteres Create
	// dürfte nicht still den Kontext wechseln, auf dem gerade gearbeitet
	// wird — der Wechsel ist ein eigener, sichtbarer Befehl (project.use).
	active, _ := Active(h)
	if active != "eins" {
		t.Fatalf("aktiv = %q, erwartet eins", active)
	}
}

func TestCreateMitWorkspace(t *testing.T) {
	home(t)
	code := t.TempDir()
	entry, err := Create("mit-code", code, fest)
	if err != nil {
		t.Fatal(err)
	}
	if entry.Workspace != code {
		t.Fatalf("workspace = %q, erwartet %q", entry.Workspace, code)
	}
}

func TestCreateLehntUngueltigeNamenAb(t *testing.T) {
	home(t)
	for _, name := range []string{"", ".", "..", "a/b", `a\b`} {
		if _, err := Create(name, "", fest); err == nil {
			t.Errorf("name %q wurde angenommen", name)
		}
	}
}

func TestCreateLehntDoppeltAb(t *testing.T) {
	home(t)
	if _, err := Create("demo", "", fest); err != nil {
		t.Fatal(err)
	}
	if _, err := Create("demo", "", fest); err == nil {
		t.Fatal("doppeltes Anlegen wurde zugelassen")
	}
}

func TestUseUndResolveActive(t *testing.T) {
	h := home(t)
	if _, err := Create("eins", "", fest); err != nil {
		t.Fatal(err)
	}
	zwei, err := Create("zwei", "", fest)
	if err != nil {
		t.Fatal(err)
	}
	reg, err := Load(h)
	if err != nil {
		t.Fatal(err)
	}
	if err := SetActive(h, reg, "zwei"); err != nil {
		t.Fatal(err)
	}
	root, err := ResolveActive(h)
	if err != nil {
		t.Fatal(err)
	}
	if root != zwei.Root {
		t.Fatalf("ResolveActive = %q, erwartet %q", root, zwei.Root)
	}
	// Ein Verweis ins Leere wird schon beim Setzen abgewiesen, nicht erst
	// beim nächsten Kommando.
	if err := SetActive(h, reg, "gibt-es-nicht"); err == nil {
		t.Fatal("SetActive auf unbekanntes Projekt wurde zugelassen")
	}
}

func TestRemoveRaemtRegistryUndActiveAbDateienBleiben(t *testing.T) {
	h := home(t)
	entry, err := Create("demo", "", fest)
	if err != nil {
		t.Fatal(err)
	}
	if err := Remove(h, "demo"); err != nil {
		t.Fatal(err)
	}
	reg, err := Load(h)
	if err != nil {
		t.Fatal(err)
	}
	if len(reg.Projects) != 0 {
		t.Fatalf("registry enthält noch %v", reg.Projects)
	}
	if active, _ := Active(h); active != "" {
		t.Fatalf("active zeigt noch auf %q", active)
	}
	// Der bewussteste Teil der Entscheidung: remove löscht keine Daten.
	if _, err := os.Stat(filepath.Join(entry.Root, brand.Dir, "config.json")); err != nil {
		t.Fatalf("projektdateien wurden mitentfernt: %v", err)
	}
	if err := Remove(h, "demo"); err == nil {
		t.Fatal("zweites remove wurde zugelassen")
	}
}

func TestResolveActiveOhneAblageIstFehler(t *testing.T) {
	home(t)
	if _, err := ResolveActive(homeDir(t)); err == nil {
		t.Fatal("ResolveActive ohne jedes Projekt wurde zugelassen")
	}
}

// homeDir liest die isolierte Ablage zurück, ohne eine neue zu setzen.
func homeDir(t *testing.T) string {
	t.Helper()
	h, err := Home()
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// TestWorkspaceForLoestVerknuepftenCodeAuf prüft die Naht, über die die
// engine den Code-Ort zentraler Projekte bestimmt (ADR 0036).
func TestWorkspaceForLoestVerknuepftenCodeAuf(t *testing.T) {
	home(t)
	code := t.TempDir()
	entry, err := Create("mit-code", code, fest)
	if err != nil {
		t.Fatal(err)
	}
	if got := WorkspaceFor(entry.Root); got != code {
		t.Fatalf("WorkspaceFor = %q, erwartet %q", got, code)
	}
	// Ohne Verknüpfung, ohne Eintrag, ohne Ablage: allesamt "" — die
	// engine fällt darauf auf ihr bisheriges Verhalten zurück.
	ohne, err := Create("ohne-code", "", fest)
	if err != nil {
		t.Fatal(err)
	}
	if got := WorkspaceFor(ohne.Root); got != "" {
		t.Fatalf("WorkspaceFor ohne verknüpfung = %q", got)
	}
	if got := WorkspaceFor(t.TempDir()); got != "" {
		t.Fatalf("WorkspaceFor fuer fremdes verzeichnis = %q", got)
	}
}

func TestListSortiertNachNamen(t *testing.T) {
	h := home(t)
	for _, name := range []string{"zeta", "alpha", "mitte"} {
		if _, err := Create(name, "", fest); err != nil {
			t.Fatal(err)
		}
	}
	names, _, err := List(h)
	if err != nil {
		t.Fatal(err)
	}
	got := ""
	for _, n := range names {
		got += n + ","
	}
	if got != "alpha,mitte,zeta," {
		t.Fatalf("reihenfolge = %q", got)
	}
}
