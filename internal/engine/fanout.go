package engine

// Fanout-Koordination (§4.9): eine Spalte mit mehreren Perspektiven hat
// Teilzustände, nicht drei Spalten. Die Koordinationsmechanik ist die
// Datei-Existenz der Perspektive-Artefakte — es wird nachgesehen, nicht
// gesperrt.

import (
	"os"
	"path/filepath"
	"strings"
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

// WorkingRole nennt die erste Rolle (in RoleNames-Reihenfolge), die in der
// Spalte handelt und dort für diese Aufgabe noch Arbeit hat. Eine Perspektive
// im Fanout, die geliefert hat, hat keine mehr.
func WorkingRole(p *Project, id, state string) (string, bool) {
	cfg := p.Config
	for _, r := range cfg.RoleNames() {
		if cfg.RoleActsIn(state, r) && !Delivered(p, id, state, r) {
			return r, true
		}
	}
	return "", false
}
