package config

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// ToolAccess ist das aufgelöste Werkzeugrecht für eine Rolle in einer Spalte.
//
// Nicht bloß eine Menge von Namen: `Von` und `Eng` tragen mit, welche Ebene ein
// Werkzeug zuließ und welche es wegschnitt. Die Begründung muss aus der
// Auflösung fallen — nachträglich rekonstruieren ließe sie sich nicht, denn
// eine Schnittmenge vergisst, wer sie kleiner gemacht hat.
type ToolAccess struct {
	// Names sind die Werkzeuge, die bleiben.
	Names []string
	// Bash sind die Terme erlaubter Kommandozeilen, einer je Ebene, die etwas
	// gesagt hat.
	Bash [][]string
	// Von nennt je erlaubtem Werkzeug die Ebene, über die es hereinkam.
	Von map[string]string
	// Eng nennt je weggeschnittenem Werkzeug die Ebene, die es wegschnitt.
	Eng map[string]string
}

// Has sagt, ob ein Werkzeug erlaubt ist.
func (t ToolAccess) Has(name string) bool {
	for _, n := range t.Names {
		if n == name {
			return true
		}
	}
	return false
}

// Tools löst die Werkzeuge für die ganze Kaskade auf.
//
// **Nur die Rolle gewährt; Board, Gewerk, Spalte und Aufgabe verengen nur** —
// dieselbe Regel wie bei den Pfaden (ADR 0017), und für einen Käfig erst recht:
// eine Rolle ohne `tools` hat keine Werkzeuge, und eine Ebene, die schweigt,
// nimmt nichts weg.
//
// Die Ebenenreihenfolge ist Leseordnung, nicht Vorrang. Eine Schnittmenge ist
// kommutativ (§2, Invariante 5).
func (c *Config) Tools(subject Subject) (ToolAccess, error) {
	role, ok := c.Roles[subject.Role]
	if !ok {
		return ToolAccess{}, fmt.Errorf("rolle %q ist nicht definiert", subject.Role)
	}
	out := ToolAccess{Von: map[string]string{}, Eng: map[string]string{}}

	// Die Rolle als einzige gewährende Ebene.
	erlaubt, bash, err := c.expandToolsets(role.Tools, LevelRole+"."+subject.Role)
	if err != nil {
		return ToolAccess{}, err
	}
	for n := range erlaubt {
		out.Von[n] = LevelRole + " (" + subject.Role + ")"
	}
	// Anders als bei den verengenden Ebenen wird der Term der Rolle auch dann
	// angehängt, wenn er leer ist: ein Term ohne Muster trifft nichts. Nennt
	// die Rolle keine Kommandozeile, ist keine erlaubt — dasselbe Mittel wie
	// scope.Empty(), und derselbe Grund. Ohne das erbte eine Rolle ohne
	// `tools` die Muster der verengenden Ebenen.
	out.Bash = append(out.Bash, bash)

	// verengen schneidet eine Ebene ein, sofern sie etwas sagt.
	verengen := func(namen []string, ebene, wer string) error {
		if len(namen) == 0 {
			return nil
		}
		nur, b, err := c.expandToolsets(namen, ebene)
		if err != nil {
			return err
		}
		for n := range erlaubt {
			if !nur[n] {
				delete(erlaubt, n)
				delete(out.Von, n)
				out.Eng[n] = ebene
				if wer != "" {
					out.Eng[n] = ebene + " " + strconv.Quote(wer)
				}
			}
		}
		if len(b) > 0 {
			out.Bash = append(out.Bash, b)
		}
		return nil
	}

	if err := verengen(c.Board.Tools, LevelBoard, ""); err != nil {
		return ToolAccess{}, err
	}
	for _, g := range c.GewerkeFor(subject.Role, subject.State) {
		if err := verengen(c.Gewerke[g].Tools, LevelGewerk, g); err != nil {
			return ToolAccess{}, err
		}
	}
	if st, ok := c.States[subject.State]; ok {
		if err := verengen(st.Tools, LevelState, subject.State); err != nil {
			return ToolAccess{}, err
		}
	}
	if err := verengen(subject.TaskTools, LevelTask, ""); err != nil {
		return ToolAccess{}, err
	}

	for n := range erlaubt {
		out.Names = append(out.Names, n)
	}
	sort.Strings(out.Names)
	return out, nil
}

// expandToolsets löst Toolset-Namen zu Werkzeugen und Kommandomustern auf.
func (c *Config) expandToolsets(namen []string, wo string) (map[string]bool, []string, error) {
	tools := map[string]bool{}
	var bash []string
	for _, n := range namen {
		ts, ok := c.Toolsets[n]
		if !ok {
			return nil, nil, fmt.Errorf("%s: %q ist kein Toolset (bekannt: %s)",
				wo, n, strings.Join(sortedKeys(c.Toolsets), ", "))
		}
		for _, t := range ts.Tools {
			tools[t] = true
		}
		bash = append(bash, ts.Bash...)
	}
	return tools, bash, nil
}

// validateToolsets prüft die Werkzeugmengen und jede Ebene, die sie nennt.
func (c *Config) validateToolsets() error {
	for _, name := range sortedKeys(c.Toolsets) {
		ts := c.Toolsets[name]
		if len(ts.Tools) == 0 && len(ts.Bash) == 0 {
			return fmt.Errorf("toolset %q ist leer", name)
		}
		for _, m := range ts.Bash {
			if strings.TrimSpace(m) == "" {
				return fmt.Errorf("toolset %q: leeres Kommandomuster", name)
			}
			felder := strings.Fields(m)
			for i, tok := range felder {
				if tok == "*" && i != len(felder)-1 {
					return fmt.Errorf("toolset %q: `*` darf nur als letztes Token stehen (%q)", name, m)
				}
			}
			if zeichen, ok := BashClean(strings.ReplaceAll(m, "*", "")); !ok {
				return fmt.Errorf("toolset %q: das Muster %q enthält %s — ein Muster, das die Prüfung selbst nicht bestünde, kann nie treffen",
					name, m, zeichen)
			}
		}
	}

	nennt := func(namen []string, wo string) error {
		for _, n := range namen {
			if _, ok := c.Toolsets[n]; !ok {
				return fmt.Errorf("%s: %q ist kein Toolset (bekannt: %s)",
					wo, n, strings.Join(sortedKeys(c.Toolsets), ", "))
			}
		}
		return nil
	}
	if err := nennt(c.Board.Tools, "board.tools"); err != nil {
		return err
	}
	for _, g := range sortedKeys(c.Gewerke) {
		if err := nennt(c.Gewerke[g].Tools, "gewerk "+g); err != nil {
			return err
		}
	}
	for _, s := range sortedKeys(c.States) {
		if err := nennt(c.States[s].Tools, "states."+s); err != nil {
			return err
		}
	}
	for _, r := range c.RoleNames() {
		if err := nennt(c.Roles[r].Tools, "rolle "+r); err != nil {
			return err
		}
	}
	return nil
}
