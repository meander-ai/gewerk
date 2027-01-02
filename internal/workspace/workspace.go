// Package workspace verwaltet zentrale Projekte (ADR 0036).
//
// Neben dem repo-gebundenen Modus — `.gewerk/` liegt im Repo, FindRoot sucht
// aufwärts danach — können Projekte ihren Zustand zentral unter
// ~/.gewerk/projects/<name>/ halten. Dann sind Task-Änderungen unabhängig
// vom Git-Status des zugehörigen Codes, und ein Rechner kann mehrere Boards
// parallel beherbergen.
//
// Das Paket kennt weder Tasks noch Events noch die Engine. Es beantwortet
// genau drei Fragen: wo liegt die zentrale Ablage, welche Projekte stehen in
// der Registry, und welches ist aktiv. Das Anwenden der Projektdateien
// bleibt scaffold.Init und engine.Open vorbehalten — hier entsteht kein
// zweiter Schreibpfad (§2, Invariante 3).
package workspace

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/scaffold"
)

// Entry ist ein Projekt in der Registry.
type Entry struct {
	// Root ist die Projektwurzel — das Verzeichnis, unter dem .gewerk/
	// liegt. Dieselbe Invariante wie im repo-gebundenen Modus, damit
	// engine.Open und Project.Dir unverändert funktionieren.
	Root string `json:"root"`
	// Workspace ist optional das Code-Repo, zu dem das Projekt gehört.
	// Leer heißt: kein Code verbunden; alles, was Code braucht (cmd-Gates,
	// Runner, Worktrees), ist dann nicht ausführbar, die Task-Pflege schon.
	Workspace string `json:"workspace,omitempty"`
	// Created ist der Anmeldezeitpunkt in RFC 3339.
	Created string `json:"created"`
}

// Registry ist der Inhalt von projects.json.
type Registry struct {
	Projects map[string]*Entry `json:"projekte"`
}

// Home ist das zentrale Verzeichnis: GEWERK_HOME oder ~/.gewerk.
//
// Die Überschreibung über die Umgebung ist kein Komfort, sondern die
// Voraussetzung dafür, dass Tests nie die echte Ablage des Nutzers
// berühren — derselbe Grund, aus dem es GEWERK_ROOT schon gibt.
func Home() (string, error) {
	if env := os.Getenv(brand.EnvHome); env != "" {
		return env, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("heimatverzeichnis bestimmen: %w", err)
	}
	return filepath.Join(home, brand.Dir), nil
}

// ProjectsDir ist das Verzeichnis, in dem die Projektwurzeln liegen.
func ProjectsDir(home string) string { return filepath.Join(home, "projects") }

func registryPath(home string) string { return filepath.Join(home, "projects.json") }
func activePath(home string) string   { return filepath.Join(home, "active") }

// Load liest die Registry. Eine fehlende Datei ist keine Störung, sondern
// ein leerer Workspace — so verhält sich der Standalone-Modus auf einem
// frischen Rechner wie ein nicht initialisiertes Repo zuvor.
func Load(home string) (*Registry, error) {
	raw, err := os.ReadFile(registryPath(home))
	if os.IsNotExist(err) {
		return &Registry{Projects: map[string]*Entry{}}, nil
	}
	if err != nil {
		return nil, err
	}
	reg := &Registry{}
	if err := json.Unmarshal(raw, reg); err != nil {
		return nil, fmt.Errorf("registry %s ist kein gültiges JSON: %w", registryPath(home), err)
	}
	if reg.Projects == nil {
		reg.Projects = map[string]*Entry{}
	}
	return reg, nil
}

// Save schreibt die Registry. Geschrieben wird atomar über eine temporäre
// Datei: eine halb geschriebene projects.json würde sonst beim nächsten
// Load als kaputt erscheinen und alle Projekte unverfügbar machen.
func Save(home string, reg *Registry) error {
	if err := os.MkdirAll(home, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return err
	}
	tmp := registryPath(home) + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, registryPath(home))
}

// Active nennt den Namen des aktiven Projekts. Leer heißt: keines.
func Active(home string) (string, error) {
	raw, err := os.ReadFile(activePath(home))
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(raw)), nil
}

// SetActive setzt das aktive Projekt. Der Name muss in der Registry stehen —
// ein Verweis ins Leere wäre sonst erst beim nächsten Kommando sichtbar.
func SetActive(home string, reg *Registry, name string) error {
	if _, ok := reg.Projects[name]; !ok {
		return fmt.Errorf("projekt %q ist nicht in der registry", name)
	}
	if err := os.MkdirAll(home, 0o755); err != nil {
		return err
	}
	return os.WriteFile(activePath(home), []byte(name+"\n"), 0o644)
}

// ResolveActive liefert die Projektwurzel des aktiven Projekts.
//
// Der Fehlerfall ist bewusst unspektakulär: FindRoot (engine) fragt diese
// Funktion als letzten Fallback, und ein Fehlschlagen muss dort wie bisher
// als NOT_INITIALIZED erscheinen, nicht als eigensartiger Workspace-Fehler.
func ResolveActive(home string) (string, error) {
	name, err := Active(home)
	if err != nil {
		return "", err
	}
	if name == "" {
		return "", fmt.Errorf("kein aktives projekt")
	}
	reg, err := Load(home)
	if err != nil {
		return "", err
	}
	entry, ok := reg.Projects[name]
	if !ok {
		return "", fmt.Errorf("aktives projekt %q steht nicht in der registry", name)
	}
	return entry.Root, nil
}

// validName prüft einen Projektnamen. Er wird ein Verzeichnisname unter
// projects/ und ein Schlüssel in der Registry; Pfadbestandteile wären beides
// zugleich ein Fehler und ein Sicherheitsproblem.
func validName(name string) error {
	if name == "" {
		return fmt.Errorf("ein projektname fehlt")
	}
	if name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("projektname %q ist kein zulässiger verzeichnisname", name)
	}
	return nil
}

// Create legt ein zentrales Projekt an und trägt es in die Registry ein.
//
// Die Projektdateien selbst entstehen durch scaffold.Init am neuen Root —
// derselbe Weg wie `gewerk init` im Repo, nur ohne Git drumherum. Ist noch
// kein aktives Projekt gesetzt, wird das neue aktiv: das erste Projekt auf
// einem frischen Rechner soll benutzbar sein, ohne dass ein zweiter Schritt
// nötig wäre.
func Create(name, workspacePath string, now func() time.Time) (*Entry, error) {
	if err := validName(name); err != nil {
		return nil, err
	}
	home, err := Home()
	if err != nil {
		return nil, err
	}
	reg, err := Load(home)
	if err != nil {
		return nil, err
	}
	if _, exists := reg.Projects[name]; exists {
		return nil, fmt.Errorf("projekt %q existiert bereits", name)
	}
	if now == nil {
		now = time.Now
	}
	root := filepath.Join(ProjectsDir(home), name)
	if _, err := scaffold.Init(root); err != nil {
		return nil, fmt.Errorf("projekt anlegen: %w", err)
	}
	entry := &Entry{Root: root, Created: now().UTC().Format(time.RFC3339)}
	if workspacePath != "" {
		abs, err := filepath.Abs(workspacePath)
		if err != nil {
			return nil, err
		}
		st, err := os.Stat(abs)
		if err != nil || !st.IsDir() {
			return nil, fmt.Errorf("workspace %q ist kein vorhandenes verzeichnis", workspacePath)
		}
		entry.Workspace = abs
	}
	reg.Projects[name] = entry
	if err := Save(home, reg); err != nil {
		return nil, err
	}
	if active, err := Active(home); err != nil {
		return nil, err
	} else if active == "" {
		if err := SetActive(home, reg, name); err != nil {
			return nil, err
		}
	}
	return entry, nil
}

// WorkspaceFor liefert den verknüpften Code-Pfad zu einer Projektwurzel.
//
// Die engine fragt das ab, wenn sie den Ort bestimmt, über den Gates und
// Runner urteilen (ADR 0036). Drei Fälle sind bewusst gleich behandelt:
// kein zentrales Projekt, kein Registry-Eintrag und keine Verknüpfung
// liefern allesamt "" — die engine fällt dann auf ihr bisheriges
// Verhalten zurück. Eine kaputte oder unlesbare Registry darf einen
// Gate-Lauf nicht kippen; sie bedeutet nur "keine Verknüpfung bekannt".
func WorkspaceFor(root string) string {
	home, err := Home()
	if err != nil {
		return ""
	}
	reg, err := Load(home)
	if err != nil {
		return ""
	}
	want, err := filepath.Abs(root)
	if err != nil {
		return ""
	}
	for _, e := range reg.Projects {
		got, err := filepath.Abs(e.Root)
		if err == nil && filepath.Clean(got) == filepath.Clean(want) {
			return e.Workspace
		}
	}
	return ""
}

// List liefert alle Projekte, nach Name sortiert. Die Sortierung gehört hier
// hin, nicht in jede Oberfläche: CLI und später eine UI sollen dieselbe
// Reihenfolge sehen, ohne sie je selbst herzustellen.
func List(home string) ([]string, *Registry, error) {
	reg, err := Load(home)
	if err != nil {
		return nil, nil, err
	}
	names := make([]string, 0, len(reg.Projects))
	for name := range reg.Projects {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, reg, nil
}

// SetWorkspace verknüpft oder ändert den Code-Pfad eines bestehenden
// Projekts. Derselbe Eingriff, den `project create --workspace` beim
// Anlegen vornimmt — getrennt, weil der native Dialog der Desktop-App
// (ADR 0036) ihn nachträglich auslösen können muss und die CLI ihn für
// sich allein gebrauchen kann. Wie bei Create gilt: Der Pfad muss ein
// vorhandenes Verzeichnis sein; ein Verweis ins Leere wäre erst beim
// nächsten Gate sichtbar statt jetzt.
func SetWorkspace(home, name, workspacePath string) (*Entry, error) {
	reg, err := Load(home)
	if err != nil {
		return nil, err
	}
	entry, ok := reg.Projects[name]
	if !ok {
		return nil, fmt.Errorf("projekt %q ist nicht in der registry", name)
	}
	abs, err := filepath.Abs(workspacePath)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(abs)
	if err != nil || !st.IsDir() {
		return nil, fmt.Errorf("workspace %q ist kein vorhandenes verzeichnis", workspacePath)
	}
	entry.Workspace = abs
	if err := Save(home, reg); err != nil {
		return nil, err
	}
	return entry, nil
}

// Remove streicht ein Projekt aus der Registry und räumt den active-Verweis
// ab, wenn es das aktive war. Das Verzeichnis auf der Platte bleibt
// unangetastet: Ein Kommando, das Daten löscht, wäre ein eigener Eingriff
// mit eigener Bestätigung — nicht eine Nebenwirkung von remove.
func Remove(home, name string) error {
	reg, err := Load(home)
	if err != nil {
		return err
	}
	if _, ok := reg.Projects[name]; !ok {
		return fmt.Errorf("projekt %q ist nicht in der registry", name)
	}
	delete(reg.Projects, name)
	if err := Save(home, reg); err != nil {
		return err
	}
	if active, err := Active(home); err != nil {
		return err
	} else if active == name {
		if err := os.Remove(activePath(home)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
