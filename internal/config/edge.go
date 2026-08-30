package config

import (
	"fmt"
	"strings"
)

// WithTransition setzt eine Kante — mit ihren Gates, ihrer Zuweisung und
// allem, was sonst daran hängt.
//
// Sie darf auch eine anlegen. `board add` kann das nicht: es *verdrahtet* eine
// neue Spalte, indem es vorhandene Kanten umhängt, und baut damit immer eine
// Kette. Eine zweite Kante aus derselben Spalte — die Verzweigung, aus der
// `advance` seine Routing-Tabelle liest — entsteht nur hier.
//
// Ersetzend wie überall: was im JSON fehlt, fehlt danach. Eine Kante ohne
// `gates` ist eine Kante ohne Gates, kein "Gates unverändert lassen".
func (c *Config) WithTransition(from, to string, t Transition) (*Config, error) {
	from, to = strings.TrimSpace(from), strings.TrimSpace(to)
	if from == "" || to == "" {
		return nil, fmt.Errorf("eine Kante braucht `from` und `to`")
	}
	if !c.HasState(from) {
		return nil, unknownState(c, from)
	}
	if !c.HasState(to) {
		return nil, unknownState(c, to)
	}
	// Die Endpunkte stehen im Aufruf, nicht in der Beschreibung. Sonst könnte
	// eine Beschreibung eine andere Kante meinen als die, die adressiert wird.
	t.From, t.To = from, to

	next := c.clone()
	replaced := false
	for i := range next.Transitions {
		if next.Transitions[i].From == from && next.Transitions[i].To == to {
			next.Transitions[i] = t
			replaced = true
			break
		}
	}
	if !replaced {
		next.Transitions = append(next.Transitions, t)
	}
	if err := next.finishEdge(); err != nil {
		return nil, err
	}
	return next, nil
}

// WithoutTransition entfernt eine Kante.
//
// Anders als `board remove` wird hier nichts überbrückt: wer eine Kante
// wegnimmt, meint diesen Weg und nicht die Spalte. Bleibt dadurch eine Spalte
// unerreichbar oder eine Sackgasse, lehnt die Prüfung ab — §4.2 lässt beides
// nicht zu, und stillschweigend eine Ersatzkante zu ziehen hieße, die
// Entscheidung des Nutzers zu überschreiben.
func (c *Config) WithoutTransition(from, to string) (*Config, error) {
	next := c.clone()
	kept := make([]Transition, 0, len(next.Transitions))
	found := false
	for _, t := range next.Transitions {
		if t.From == from && t.To == to {
			found = true
			continue
		}
		kept = append(kept, t)
	}
	if !found {
		return nil, fmt.Errorf("es gibt keine Kante %s -> %s", from, to)
	}
	next.Transitions = kept
	if err := next.finishEdge(); err != nil {
		return nil, err
	}
	return next, nil
}

// finishEdge prüft den Entwurf, ohne Start und Ende zu materialisieren.
func (next *Config) finishEdge() error {
	if !next.startWritten {
		next.Board.Start = ""
	}
	if !next.endWritten {
		next.Board.End = ""
	}
	return next.normalizeAndValidate()
}
