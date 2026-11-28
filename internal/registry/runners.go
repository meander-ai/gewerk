package registry

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/scaffold"
)

// `runners update` — die ausgelieferten Runner-Dateien nachziehen.
//
// `init` überschreibt pi.sh nie: Modell, Denktiefe und Werkzeugwahl gehören
// dem Nutzer. Damit bekam ein bestehendes Projekt aber auch den Käfig nicht
// (ADR 0018) — das neue pi.sh, das pi-permit.ts lädt, kam nur bei neuen
// Projekten an. Dieses Kommando zeigt den Unterschied und übernimmt ihn erst
// mit --write; die alte Fassung bleibt als <name>.alt daneben liegen, damit
// eigene Anpassungen nicht verloren gehen, sondern zurückgetragen werden
// können.

// RunnerStand ist der Zustand einer ausgelieferten Datei im Projekt.
type RunnerStand struct {
	Path string `json:"path"`
	// Status ist "aktuell", "fehlt" oder "abweichend".
	Status string `json:"status"`
	Diff   string `json:"diff,omitempty"`
	// Written sagt, ob --write die Datei geschrieben hat; Backup nennt die
	// alte Fassung, falls es eine gab.
	Written bool   `json:"written,omitempty"`
	Backup  string `json:"backup,omitempty"`
}

// RunnersView ist die Antwort von `runners update`.
type RunnersView struct {
	Files []RunnerStand `json:"files"`
	Write bool          `json:"write"`
	// Hinweise betreffen die Config, die dieses Kommando nicht anfasst.
	Hinweise []string `json:"hinweise,omitempty"`
}

func doRunnersUpdate(c *Ctx, a Args) (any, error) {
	write := a.Flag("write")
	dir := filepath.Join(c.Project.Root, brand.Dir, "runners")
	v := &RunnersView{Write: write}

	for _, f := range scaffold.Runners() {
		path := filepath.Join(dir, f.Name)
		rel := filepath.ToSlash(filepath.Join(brand.Dir, "runners", f.Name))
		st := RunnerStand{Path: rel}

		alt, err := os.ReadFile(path)
		switch {
		case os.IsNotExist(err):
			st.Status = "fehlt"
		case err != nil:
			return nil, err
		case bytes.Equal(alt, f.Data):
			st.Status = "aktuell"
		default:
			st.Status = "abweichend"
			st.Diff = scaffold.Diff(string(alt), string(f.Data), rel+" (im Projekt)", rel+" (ausgeliefert)")
		}

		if write && st.Status != "aktuell" {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, err
			}
			if st.Status == "abweichend" {
				st.Backup = rel + ".alt"
				if err := os.WriteFile(path+".alt", alt, 0o644); err != nil {
					return nil, err
				}
			}
			if err := os.WriteFile(path, f.Data, f.Mode); err != nil {
				return nil, err
			}
			// WriteFile setzt den Modus nur beim Anlegen.
			if err := os.Chmod(path, f.Mode); err != nil {
				return nil, err
			}
			st.Written = true
		}
		v.Files = append(v.Files, st)
	}

	// Der neue Adapter sperrt jede Rolle ohne `tools`. Das zu verschweigen
	// hieße, dass der erste Lauf nach dem Update an nichts mehr darf und
	// niemand weiß, warum.
	var ohne []string
	for _, n := range c.Project.Config.RoleNames() {
		if len(c.Project.Config.Roles[n].Tools) == 0 {
			ohne = append(ohne, n)
		}
	}
	if len(ohne) > 0 {
		v.Hinweise = append(v.Hinweise, fmt.Sprintf(
			"ohne `tools`: %s — unter dem Käfig dürfen diese Rollen nichts. "+
				"Toolsets anlegen und den Rollen geben (ADR 0018); `gewerk init` "+
				"in einem leeren Verzeichnis zeigt eine Vorlage in .gewerk/config.json",
			strings.Join(ohne, ", ")))
	}
	return v, nil
}

func runnersHuman(val any) string {
	v := val.(*RunnersView)
	var b strings.Builder
	offen := 0
	for _, f := range v.Files {
		switch {
		case f.Written && f.Backup != "":
			fmt.Fprintf(&b, "aktualisiert  %s   (alte Fassung: %s)\n", f.Path, f.Backup)
		case f.Written:
			fmt.Fprintf(&b, "angelegt      %s\n", f.Path)
		default:
			fmt.Fprintf(&b, "%-13s %s\n", f.Status, f.Path)
			if f.Status != "aktuell" {
				offen++
			}
		}
	}
	for _, f := range v.Files {
		if f.Diff != "" && !f.Written {
			b.WriteString("\n" + f.Diff)
		}
	}
	if offen > 0 {
		b.WriteString("\n`gewerk runners update --write` übernimmt die ausgelieferte Fassung;\n" +
			"eine abweichende bleibt als <name>.alt liegen.\n")
	}
	for _, h := range v.Hinweise {
		b.WriteString("\nhinweis: " + h + "\n")
	}
	return b.String()
}
