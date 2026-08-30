package config

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// WithRole legt eine Rolle an oder ersetzt sie.
//
// Ersetzen und nicht zusammenführen: eine Rolle ist eine Beschreibung, keine
// Sammlung von Änderungen. Wer `commands` weglässt, meint eine Rolle ohne
// Kommandos — §4.6 nennt als Standard "eng", und eine halb übernommene
// Vorgängerfassung wäre genau die Art von Rest, den niemand mehr findet.
//
// Geprüft wird gegen die vollständige Config: eine Rolle, die auf einen Scope
// zeigt, den es nicht gibt, wird abgelehnt, statt später leere Layer zu
// rendern.
func (c *Config) WithRole(name string, spec Role) (*Config, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("kein Rollenname angegeben")
	}
	if strings.ContainsAny(name, " \t\n/\\") {
		return nil, fmt.Errorf("der Rollenname %q enthält Leerzeichen oder Schrägstriche", name)
	}
	// clone() teilt die Karten mit dem Original — für die Spaltenchirurgie
	// reicht das, hier nicht: die Rolle wird ja gerade geschrieben. Ohne
	// eigene Karte veränderte ein abgelehnter Entwurf die geladene Config.
	next := c.clone()
	next.Roles = map[string]Role{}
	for k, v := range c.Roles {
		next.Roles[k] = v
	}
	next.Roles[name] = spec
	if err := next.normalizeAndValidate(); err != nil {
		// Ohne Präfix: validateRoles nennt die Rolle bereits selbst, und
		// zweimal derselbe Name vor demselben Fehler liest sich wie ein Bug.
		return nil, err
	}
	return next, nil
}

// WithoutRole entfernt eine Rolle.
//
// Abgelehnt wird, solange eine Kante sie nennt. Eine `assign`-Angabe auf eine
// Rolle, die es nicht gibt, wäre eine stille Zuweisung ins Leere: `next` fände
// nie Arbeit, ohne dass irgendwo etwas fehlschlüge.
func (c *Config) WithoutRole(name string) (*Config, error) {
	if _, ok := c.Roles[name]; !ok {
		return nil, fmt.Errorf("%q ist keine Rolle dieses Projekts (bekannt: %s)",
			name, strings.Join(c.RoleNames(), ", "))
	}
	var used []string
	for _, t := range c.Transitions {
		if t.Assign == name {
			used = append(used, fmt.Sprintf("%s -> %s (assign)", t.From, t.To))
		}
		for _, f := range t.Fanout {
			if f == name {
				used = append(used, fmt.Sprintf("%s -> %s (fanout)", t.From, t.To))
			}
		}
	}
	if len(used) > 0 {
		return nil, fmt.Errorf("%q steht noch an %s — erst dort entfernen", name, strings.Join(used, ", "))
	}

	next := c.clone()
	next.Roles = map[string]Role{}
	for k, v := range c.Roles {
		if k != name {
			next.Roles[k] = v
		}
	}
	if len(next.Roles) == 0 {
		next.Roles = nil
	}
	if err := next.normalizeAndValidate(); err != nil {
		return nil, err
	}
	return next, nil
}

// ParseRole liest eine Rollenbeschreibung aus JSON.
//
// Dasselbe JSON, das in der Config steht (ADR 0002: der kanonische Eingang ist
// JSON). Kein eigenes Eingabeformat und keine DSL — was hier hineingeht, kann
// man aus der Datei kopieren und umgekehrt.
func ParseRole(raw string) (Role, error) {
	var r Role
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return r, nil
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return r, fmt.Errorf("rollenbeschreibung ist kein gültiges JSON: %w", err)
	}
	return r, nil
}

// BriefPath nennt die Datei, in der der Prompt-Beitrag einer Ebene steht.
//
// Der Pfad wird **nachgeschlagen, nicht übergeben**. Das ist die
// Sicherheitseigenschaft des Kommandos, das ihn schreibt: ein Aufrufer kann
// damit genau die Dateien schreiben, die in der Config als Brief stehen, und
// keine andere.
//
// Die Ebenen sind die der Kaskade (ADR 0017). Bei `board` bleibt `name` leer.
func (c *Config) BriefPath(level, name string) (string, error) {
	var p, was string
	switch level {
	case LevelBoard:
		p, was = c.Board.Brief, "das Board"
	case LevelGewerk:
		g, ok := c.Gewerke[name]
		if !ok {
			return "", fmt.Errorf("%q ist kein Gewerk dieses Projekts (bekannt: %s)",
				name, strings.Join(sortedKeys(c.Gewerke), ", "))
		}
		p, was = g.Brief, "das Gewerk "+name
	case LevelState:
		if !c.HasState(name) {
			return "", fmt.Errorf("%q ist keine Spalte dieses Boards (bekannt: %s)",
				name, strings.Join(c.Board.States, ", "))
		}
		p, was = c.States[name].Brief, "die Spalte "+name
	case LevelRole:
		r, ok := c.Roles[name]
		if !ok {
			return "", fmt.Errorf("%q ist keine Rolle dieses Projekts (bekannt: %s)",
				name, strings.Join(c.RoleNames(), ", "))
		}
		// Bei der Rolle steht der Pfad im `roleBrief`-Layer und nicht in
		// einem eigenen Feld: dort bestimmt sie zugleich, an welcher Stelle
		// des Prompts er landet.
		for _, l := range r.Layers {
			if l.Type == LayerRoleBrief {
				p = strings.TrimSpace(l.Path)
				break
			}
		}
		was = "die Rolle " + name
		if p == "" {
			return "", fmt.Errorf("%s hat keinen `roleBrief`-Layer — ohne ihn gibt es keine Beschreibung, die im Prompt landen könnte", was)
		}
	default:
		return "", fmt.Errorf("%q ist keine Ebene der Kaskade (bekannt: %s)",
			level, strings.Join(Levels()[:4], ", "))
	}
	if p == "" {
		return "", fmt.Errorf("für %s ist kein `brief` eingetragen", was)
	}
	if filepath.IsAbs(p) || strings.Contains(p, "..") {
		return "", fmt.Errorf("%s: `brief` %q muss relativ zum Projekt liegen und darf nicht hinausführen", was, p)
	}
	return filepath.FromSlash(p), nil
}
