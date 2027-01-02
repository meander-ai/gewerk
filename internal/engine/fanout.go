package engine

// Fanout-Koordination (§4.9): eine Spalte mit mehreren Perspektiven hat
// Teilzustände, nicht drei Spalten. Die Koordinationsmechanik ist die
// Datei-Existenz der Perspektive-Artefakte — es wird nachgesehen, nicht
// gesperrt.

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/meander-ai/gewerk/internal/task"
)

// Delivered sagt, ob eine Perspektive für diese Aufgabe schon geliefert hat.
//
// §4.9: "Datei-Existenz ist der Koordinationsmechanismus, keine Sperren
// nötig." Genau darauf beruht das hier — es wird nachgesehen, nicht gesperrt.
func Delivered(p *Project, id, state, role string) bool {
	tr, ok := p.Config.FanoutRole(state, role)
	if !ok {
		return false
	}
	g, ok := tr.QuorumGate()
	if !ok {
		return false
	}
	dir := ArtifactDir(p.TasksDir(), id)
	raw, err := os.ReadFile(filepath.Join(dir, g.ArtifactFor(role)))
	return err == nil && strings.TrimSpace(string(raw)) != ""
}

// WorkingRole nennt die Rolle, die in der Spalte für diese Aufgabe arbeitet.
// Der `assignee` aus dem Frontmatter ist der Default — die Schleife nennt
// keine Rolle explizit, also gilt er, solange die Rolle definiert ist, in der
// Spalte wirkt und dort noch nicht geliefert hat. Ohne brauchbaren assignee
// bleibt es bei der ersten wirkenden Rolle (RoleNames-Reihenfolge); eine
// Perspektive im Fanout, die geliefert hat, hat keine Arbeit mehr.
func WorkingRole(p *Project, id, state string) (string, bool) {
	cfg := p.Config
	if tk, err := task.Find(p.TasksDir(), id); err == nil && tk.Assignee != "" {
		if _, ok := cfg.Roles[tk.Assignee]; ok &&
			cfg.RoleActsIn(state, tk.Assignee) && !Delivered(p, id, state, tk.Assignee) {
			return tk.Assignee, true
		}
	}
	for _, r := range cfg.RoleNames() {
		if cfg.RoleActsIn(state, r) && !Delivered(p, id, state, r) {
			return r, true
		}
	}
	return "", false
}
