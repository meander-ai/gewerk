// Package scaffold legt ein Projekt an (`gewerk init`).
package scaffold

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"

	"github.com/easyt1ger/gewerk/internal/brand"
)

//go:embed templates/config.json
var defaultConfig []byte

//go:embed templates/config.schema.json
var configSchema []byte

//go:embed templates/schema.json
var taskSchema []byte

// Result berichtet, was init getan hat.
type Result struct {
	Root    string   `json:"root"`
	Created []string `json:"created"`
	Skipped []string `json:"skipped"`
}

// Init legt `.gewerk/` unterhalb von root an.
//
// Vorhandene Dateien werden nicht überschrieben — init muss auf einem schon
// eingerichteten Projekt gefahrlos wiederholbar sein. Die Schema-Dateien sind
// davon ausgenommen: sie gehören dem Framework (§2, Invariante 1) und werden
// aktualisiert, damit ein neueres Programm nicht gegen ein altes Schema
// validiert wird.
func Init(root string) (*Result, error) {
	res := &Result{Root: root}
	base := filepath.Join(root, brand.Dir)

	// §3: das Verzeichnislayout im Zielprojekt.
	for _, d := range []string{"", "tasks", "events", "gates", "views"} {
		if err := os.MkdirAll(filepath.Join(base, d), 0o755); err != nil {
			return nil, fmt.Errorf("verzeichnis anlegen: %w", err)
		}
	}
	// Leere Verzeichnisse überleben Git nicht; ohne sie wäre ein frisch
	// geklontes Projekt unvollständig eingerichtet.
	for _, d := range []string{"tasks", "events", "gates", "views"} {
		keep := filepath.Join(base, d, ".gitkeep")
		if _, err := os.Stat(keep); os.IsNotExist(err) {
			if err := os.WriteFile(keep, nil, 0o644); err != nil {
				return nil, err
			}
		}
	}

	// Framework-eigene Verträge: immer aktuell schreiben.
	for _, f := range []struct {
		name string
		data []byte
	}{
		{"config.schema.json", configSchema},
		{"schema.json", taskSchema},
	} {
		path := filepath.Join(base, f.name)
		if err := os.WriteFile(path, f.data, 0o644); err != nil {
			return nil, err
		}
		res.Created = append(res.Created, rel(root, path))
	}

	// Nutzer-eigene Datei: niemals überschreiben.
	cfgPath := filepath.Join(base, "config.json")
	if _, err := os.Stat(cfgPath); err == nil {
		res.Skipped = append(res.Skipped, rel(root, cfgPath))
	} else {
		if err := os.WriteFile(cfgPath, defaultConfig, 0o644); err != nil {
			return nil, err
		}
		res.Created = append(res.Created, rel(root, cfgPath))
	}
	return res, nil
}

func rel(root, p string) string {
	if r, err := filepath.Rel(root, p); err == nil {
		return r
	}
	return p
}
