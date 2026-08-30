package config

import (
	"encoding/json"
	"fmt"
	"strings"
)

// WithGate setzt ein Gate an einer Kante.
//
// Adressiert wird über den Namen, und der kommt aus dem Aufruf — nicht aus der
// Beschreibung. Sonst änderte sich die Identität eines Gates, sobald jemand
// sein `run` bearbeitet: bei einem `cmd`-Gate ohne Namen leitet sich die
// Kennung aus der Kommandozeile ab, und aus einer Änderung würde ein zweites
// Gate.
func (c *Config) WithGate(from, to, name, spec string) (*Config, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("kein Gate-Name angegeben")
	}
	var g Gate
	raw := strings.TrimSpace(spec)
	if raw == "" {
		return nil, fmt.Errorf("keine Beschreibung angegeben")
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&g); err != nil {
		return nil, fmt.Errorf("die Gate-Beschreibung ist kein gültiges JSON: %w", err)
	}
	g.Name = name

	next := c.clone()
	tr := findEdge(next, from, to)
	if tr == nil {
		return nil, fmt.Errorf("es gibt keine Kante %s -> %s", from, to)
	}
	ersetzt := false
	for i := range tr.Gates {
		if tr.Gates[i].Name == name {
			tr.Gates[i] = g
			ersetzt = true
			break
		}
	}
	if !ersetzt {
		tr.Gates = append(tr.Gates, g)
	}
	if err := next.finishEdge(); err != nil {
		return nil, err
	}
	return next, nil
}

// WithoutGate nimmt ein Gate von einer Kante.
func (c *Config) WithoutGate(from, to, name string) (*Config, error) {
	next := c.clone()
	tr := findEdge(next, from, to)
	if tr == nil {
		return nil, fmt.Errorf("es gibt keine Kante %s -> %s", from, to)
	}
	kept := make([]Gate, 0, len(tr.Gates))
	found := false
	for _, g := range tr.Gates {
		if g.ID() == name {
			found = true
			continue
		}
		kept = append(kept, g)
	}
	if !found {
		var da []string
		for _, g := range tr.Gates {
			da = append(da, g.ID())
		}
		if len(da) == 0 {
			return nil, fmt.Errorf("an %s -> %s hängt kein Gate", from, to)
		}
		return nil, fmt.Errorf("an %s -> %s gibt es kein Gate %q (da sind: %s)",
			from, to, name, strings.Join(da, ", "))
	}
	tr.Gates = kept
	if len(tr.Gates) == 0 {
		tr.Gates = nil
	}
	if err := next.finishEdge(); err != nil {
		return nil, err
	}
	return next, nil
}

func findEdge(c *Config, from, to string) *Transition {
	for i := range c.Transitions {
		if c.Transitions[i].From == from && c.Transitions[i].To == to {
			return &c.Transitions[i]
		}
	}
	return nil
}
