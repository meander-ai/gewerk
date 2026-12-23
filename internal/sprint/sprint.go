// Package sprint liest und schreibt Sprint-Dateien: `.gewerk/sprints/<name>.json`.
//
// Ein Sprint ist eine geordnete Liste von Aufgaben mit eigenen Grenzen. Die
// Datei ist von Hand lesbar und git-diffbar; was im Lauf geschieht, steht im
// Event-Log, nicht hier.
package sprint

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/config"
)

// Sprint ist der Inhalt einer Sprint-Datei.
type Sprint struct {
	Name     string   `json:"name"`  // = Dateiname ohne .json
	Tasks    []string `json:"tasks"` // geordnet; die Reihenfolge ist die Abarbeitungsreihenfolge
	Retries  *int     `json:"retries,omitempty"`
	Budget   *float64 `json:"budget,omitempty"`
	Parallel *int     `json:"parallel,omitempty"`
	Start    string   `json:"start,omitempty"` // Datum, nur Anzeige
	End      string   `json:"end,omitempty"`   // Datum, nur Anzeige
	Note     string   `json:"note,omitempty"`
	Closed   bool     `json:"closed,omitempty"`
}

// ErrName meldet einen Namen, der kein Dateiname sein darf.
var ErrName = errors.New("ungültiger Sprint-Name")

var nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// Dir ist das Verzeichnis der Sprint-Dateien.
func Dir(root string) string { return filepath.Join(root, brand.Dir, "sprints") }

// Path ist der Pfad der Sprint-Datei. Der Name wird geprüft, damit er nie aus
// dem Verzeichnis herausführt.
func Path(root, name string) (string, error) { return withSuffix(root, name, ".json") }

// LockPath ist die Sperrdatei der Schleife eines Sprints.
func LockPath(root, name string) (string, error) { return withSuffix(root, name, ".lock") }

// StopPath ist die Datei, mit der ein Mensch die Schleife bittet aufzuhören.
func StopPath(root, name string) (string, error) { return withSuffix(root, name, ".stop") }

// LogPath ist das Protokoll der Schleife.
func LogPath(root, name string) (string, error) { return withSuffix(root, name, ".log") }

func withSuffix(root, name, suffix string) (string, error) {
	if !nameRE.MatchString(name) {
		return "", fmt.Errorf("%w %q: erlaubt sind a-z, 0-9 und -, höchstens 64 Zeichen, nicht mit - beginnend", ErrName, name)
	}
	return filepath.Join(Dir(root), name+suffix), nil
}

// Load liest einen Sprint und prüft ihn. Fehlt die Datei, ist der Fehler
// os.ErrNotExist (errors.Is).
func Load(root, name string) (*Sprint, error) {
	p, err := Path(root, name)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var s Sprint
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	if s.Name != name {
		return nil, fmt.Errorf("%s: name %q passt nicht zum Dateinamen", p, s.Name)
	}
	if dup := duplicate(s.Tasks); dup != "" {
		return nil, fmt.Errorf("%s: Aufgabe %q steht doppelt in der Liste", p, dup)
	}
	if err := s.Check(); err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	return &s, nil
}

// duplicate liefert die erste Aufgabe, die in der Liste doppelt steht, oder
// "". Die Reihenfolge ist die Abarbeitungsreihenfolge — ein Duplikat würde sie
// mehrdeutig machen.
func duplicate(list []string) string {
	seen := make(map[string]bool, len(list))
	for _, id := range list {
		if seen[id] {
			return id
		}
		seen[id] = true
	}
	return ""
}

// Check prüft die Werte.
func (s *Sprint) Check() error {
	return config.CheckSprintValues(s.Retries, s.Parallel, s.Budget)
}

// Save schreibt die Datei stabil formatiert: erst in eine temporäre Datei im
// selben Verzeichnis, dann umbenannt — die Datei steht nie halb auf der Platte.
func (s *Sprint) Save(root string) error {
	p, err := Path(root, s.Name)
	if err != nil {
		return err
	}
	if err := s.Check(); err != nil {
		return err
	}
	// Die Liste muss so ladbar sein, wie sie geschrieben wird: Load lehnt
	// Duplikate ab, also tut es Save gleich.
	if dup := duplicate(s.Tasks); dup != "" {
		return fmt.Errorf("Aufgabe %q steht doppelt in der Liste", dup)
	}
	if s.Tasks == nil {
		s.Tasks = []string{}
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), s.Name+".*.tmp")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(raw)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), p); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// ListEntry ist ein Eintrag aus dem Sprint-Verzeichnis: entweder ein geladener
// Sprint oder der Grund, warum die Datei nicht lesbar ist.
type ListEntry struct {
	Name   string
	Sprint *Sprint
	Err    error
}

// ListEntries liefert alle Einträge des Sprint-Verzeichnisses nach Name
// sortiert. Eine kaputte Datei blockiert die übrigen Einträge nicht; ihr Fehler
// steht in Err. Ohne Verzeichnis ist die Liste leer.
func ListEntries(root string) ([]ListEntry, error) {
	es, err := os.ReadDir(Dir(root))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []ListEntry
	for _, e := range es {
		name, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || e.IsDir() || !nameRE.MatchString(name) {
			continue
		}
		s, lerr := Load(root, name)
		out = append(out, ListEntry{Name: name, Sprint: s, Err: lerr})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// List liefert alle Sprints nach Name sortiert. Ohne Verzeichnis ist die
// Liste leer. Eine kaputte Datei lässt die Liste scheitern — wer die Einträge
// tolerant brauchen will, nimmt ListEntries.
func List(root string) ([]*Sprint, error) {
	entries, err := ListEntries(root)
	if err != nil {
		return nil, err
	}
	var out []*Sprint
	for _, e := range entries {
		if e.Err != nil {
			return nil, e.Err
		}
		out = append(out, e.Sprint)
	}
	return out, nil
}
