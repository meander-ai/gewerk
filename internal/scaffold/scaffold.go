// Package scaffold legt ein Projekt an (`gewerk init`).
package scaffold

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/meander-ai/gewerk/internal/brand"
)

//go:embed templates/config.json
var defaultConfig []byte

//go:embed templates/config.schema.json
var configSchema []byte

//go:embed templates/schema.json
var taskSchema []byte

//go:embed templates/pricing.schema.json
var pricingSchema []byte

//go:embed templates/pricing.json
var defaultPricing []byte

//go:embed templates/runners/pi.sh
var piRunner []byte

// piPermit ist der Käfig für Pi: die Erweiterung, die vor jedem
// Werkzeugaufruf `gewerk permit` fragt (ADR 0018).
//
//go:embed templates/runners/pi-permit.ts
var piPermit []byte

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
	for _, d := range []string{"", "tasks", "events", "gates", "views", "runners"} {
		if err := os.MkdirAll(filepath.Join(base, d), 0o755); err != nil {
			return nil, fmt.Errorf("verzeichnis anlegen: %w", err)
		}
	}
	// .gitkeep und .gitignore setzen ein Git-Repo voraus: jene beschreiben
	// das Versionieren, nicht das Projekt. Zentrale Projekte ohne Repo
	// (ADR 0036) bekommen beides nicht — dort läge eine .gitignore sonst
	// wirkungslos herum und suggerierte eine Bindung, die nicht besteht.
	git := false
	if st, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		git = st.IsDir()
	}
	if git {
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
	}

	// Framework-eigene Verträge: immer aktuell schreiben.
	for _, f := range []struct {
		name string
		data []byte
	}{
		{"config.schema.json", configSchema},
		{"schema.json", taskSchema},
		{"pricing.schema.json", pricingSchema},
	} {
		path := filepath.Join(base, f.name)
		if err := os.WriteFile(path, f.data, 0o644); err != nil {
			return nil, err
		}
		res.Created = append(res.Created, rel(root, path))
	}

	// Worktrees und flüchtige Sprint-Laufdateien gehören nicht ins Repo:
	// sie sind Arbeitsverzeichnisse beziehungsweise Protokolle, keine Quelle.
	// Die Sprint-JSON selbst bleibt dagegen versioniert. Ohne Git-Repo
	// (ADR 0036) entfällt der Block mit den .gitkeep-Dateien oben zusammen.
	if git {
		for _, entry := range []string{
			".worktrees/",
			".gewerk/events/.state.lock",
			".gewerk/sprints/.loop.lock",
			".gewerk/sprints/*.lock",
			".gewerk/sprints/*.stop",
			".gewerk/sprints/*.log",
		} {
			if err := appendGitignore(root, entry); err != nil {
				return nil, err
			}
		}
	}

	// Der Adapter gehört dem Nutzer: er entscheidet Modell und Werkzeuge.
	if err := os.MkdirAll(filepath.Join(base, "runners"), 0o755); err != nil {
		return nil, err
	}
	for _, f := range Runners() {
		path := filepath.Join(base, "runners", f.Name)
		if _, err := os.Stat(path); err == nil {
			res.Skipped = append(res.Skipped, rel(root, path))
			continue
		}
		if err := os.WriteFile(path, f.Data, f.Mode); err != nil {
			return nil, err
		}
		res.Created = append(res.Created, rel(root, path))
	}

	// Nutzer-eigene Dateien: niemals überschreiben. Die Preistabelle gehört
	// dazu — wer Sätze nachgetragen hat, soll sie behalten.
	for _, f := range []struct {
		name string
		data []byte
	}{
		{"config.json", defaultConfig},
		{"pricing.json", defaultPricing},
	} {
		path := filepath.Join(base, f.name)
		if _, err := os.Stat(path); err == nil {
			res.Skipped = append(res.Skipped, rel(root, path))
			continue
		}
		if err := os.WriteFile(path, f.data, 0o644); err != nil {
			return nil, err
		}
		res.Created = append(res.Created, rel(root, path))
	}
	return res, nil
}

func rel(root, p string) string {
	if r, err := filepath.Rel(root, p); err == nil {
		return r
	}
	return p
}

// appendGitignore ergänzt einen Eintrag, ohne vorhandene zu stören.
func appendGitignore(root, entry string) error {
	path := filepath.Join(root, ".gitignore")
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.TrimSpace(line) == entry {
			return nil
		}
	}
	body := string(raw)
	if body != "" && !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	return os.WriteFile(path, []byte(body+entry+"\n"), 0o644)
}

// DefaultPricing liefert eine Kopie der ausgelieferten Preistabelle für
// `pricing update`; die eingebettete Vorlage bleibt unveränderlich.
func DefaultPricing() []byte { return append([]byte(nil), defaultPricing...) }

// PricingSchema liefert eine Kopie des framework-eigenen Preisschemas.
func PricingSchema() []byte { return append([]byte(nil), pricingSchema...) }

// RunnerFile ist eine ausgelieferte Datei unter .gewerk/runners/.
type RunnerFile struct {
	Name string
	Data []byte
	Mode os.FileMode
}

// Runners nennt die Dateien, die `init` unter .gewerk/runners/ anlegt.
//
// Eine Liste an einer Stelle: `init` legt sie an, `runners update` vergleicht
// gegen sie. Zwei Listen liefen auseinander, und dann meldete `update` eine
// Datei als aktuell, die `init` gar nicht mehr ausliefert.
func Runners() []RunnerFile {
	return []RunnerFile{
		{"pi.sh", piRunner, 0o755},
		{"pi-permit.ts", piPermit, 0o644},
	}
}
