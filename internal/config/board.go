package config

import (
	"fmt"
	"reflect"
	"strings"
)

// Change berichtet, was eine Spaltenänderung an der Config getan hat.
//
// Jede eingefügte und jede verschwundene Kante steht hier — nicht als
// Bequemlichkeit, sondern weil `board add` und `board remove` fremde Kanten
// umhängen müssen. Wer das nicht sieht, findet es später als überraschten
// Workflow wieder.
type Change struct {
	State  string   `json:"state"`
	States []string `json:"states"`
	// Added und Removed nennen Kanten als "von -> nach".
	Added   []string `json:"added,omitempty"`
	Removed []string `json:"removed,omitempty"`
	// Warnings nennt, was beim Umhängen nicht mitwandern konnte.
	Warnings []string `json:"warnings,omitempty"`
}

// WithState fügt eine Spalte ein und verdrahtet sie.
//
// Eine neue Spalte ohne Kanten wäre nach §4.2 keine gültige Config: unerreichbar
// und zugleich Sackgasse. Die Kanten mitzudenken ist deshalb nicht Komfort,
// sondern die Bedingung dafür, dass sich die Änderung überhaupt speichern lässt.
//
// Die Regel in einem Satz: **Eigenschaften wandern mit dem Ziel.** Wer eine
// Spalte vor `done` schiebt, will, dass `requireHuman` weiterhin den Eintritt
// in `done` bewacht — nicht, dass es unbemerkt eine Spalte früher greift. Gates
// und `assign` beschreiben, was beim *Ankommen* gilt; sie bleiben deshalb an
// der Kante, die ihr ursprüngliches Ziel behält.
//
// Genau eines von after und before darf gesetzt sein. Ohne Angabe wird vor dem
// Endzustand eingefügt — die Stelle, an der eine Spalte fast immer fehlt.
func (c *Config) WithState(name, after, before string) (*Config, *Change, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, nil, fmt.Errorf("kein Spaltenname angegeben")
	}
	if c.HasState(name) {
		return nil, nil, fmt.Errorf("%q ist bereits eine Spalte dieses Boards", name)
	}
	if after != "" && before != "" {
		return nil, nil, fmt.Errorf("`after` und `before` schließen einander aus")
	}
	if after == "" && before == "" {
		before = c.Board.End
	}

	next := c.clone()
	var warn []string

	if after != "" {
		if !c.HasState(after) {
			return nil, nil, unknownState(c, after)
		}
		if after == c.Board.End {
			return nil, nil, fmt.Errorf(
				"der Endzustand %q hat keine ausgehende Kante, hinter die sich einfügen ließe — `--before %s` meint vermutlich dasselbe",
				after, after)
		}
		next.Board.States = insertAt(next.Board.States, indexOf(next.Board.States, after)+1, name)
		// Alles, was bisher `after` verließ, verlässt jetzt die neue Spalte.
		// Jede dieser Kanten behält ihr Ziel und damit ihre Eigenschaften.
		out := -1
		for i := range next.Transitions {
			if next.Transitions[i].From == after {
				next.Transitions[i].From = name
				if out < 0 {
					out = i
				}
			}
		}
		// Die neue Kante kommt vor die erste umgehängte und nicht ans Ende:
		// die Reihenfolge in `transitions` ist die Leseordnung der Datei, und
		// die gehört dem Nutzer.
		next.Transitions = insertTransition(next.Transitions, out, Transition{From: after, To: name})
	} else {
		if !c.HasState(before) {
			return nil, nil, unknownState(c, before)
		}
		if before == c.Board.Start {
			return nil, nil, fmt.Errorf("vor dem Startzustand %q liegt nichts — `--after %s` meint vermutlich dasselbe",
				before, before)
		}
		next.Board.States = insertAt(next.Board.States, indexOf(next.Board.States, before), name)

		// Hier fallen mehrere Kanten auf *ein* Ziel zusammen. Tragen sie alle
		// dasselbe, kann es mit dem Ziel wandern. Tragen sie Verschiedenes,
		// gibt es keine ehrliche Zusammenfassung — dann bleibt jede
		// Eigenschaft, wo sie war, und die Meldung sagt es.
		in := incoming(next.Transitions, before)
		if len(in) == 0 {
			// Eine geladene Config kann das nicht: §4.2 verlangt, dass jede
			// Spalte außer dem Start erreichbar ist. Steht es trotzdem hier,
			// ist die Config von Hand gebaut worden.
			return nil, nil, fmt.Errorf("keine Kante führt nach %q, hinter die sich einfügen ließe", before)
		}
		bridge := Transition{From: name, To: before}
		if props, uniform := commonProps(next.Transitions, in); uniform {
			props.From, props.To = name, before
			bridge = props
			for _, i := range in {
				next.Transitions[i] = Transition{From: next.Transitions[i].From, To: name}
			}
		} else {
			for _, i := range in {
				next.Transitions[i].To = name
			}
			warn = append(warn, fmt.Sprintf(
				"die Kanten nach %q trugen Verschiedenes; ihre Gates und Zuweisungen bleiben vor %q statt vor %q",
				before, name, before))
		}
		next.Transitions = insertTransition(next.Transitions, in[len(in)-1]+1, bridge)
	}

	ch, err := next.finish(c, name)
	if err != nil {
		return nil, nil, fmt.Errorf("spalte %q einfügen: %w", name, err)
	}
	ch.Warnings = append(ch.Warnings, warn...)
	return next, ch, nil
}

// WithoutState entfernt eine Spalte und überbrückt ihre Kanten.
//
// Die Umkehrung von WithState: aus A -> s -> B wird A -> B. Ein Board, das eine
// Spalte verliert, soll nicht zerfallen; sonst wäre `board remove` nur die
// umständliche Schreibweise für einen kaputten Zustand.
//
// Was die Brücke erbt, entscheidet eine Regel in zwei Stufen: **Eigenschaften
// wandern mit dem Ziel** — die Brücke erbt von `s -> B`, wie beim Einfügen.
// Trägt diese Kante nichts und `A -> s` schon, erbt sie von dort. Ohne die
// zweite Stufe verlöre ein Board Gates und Zuweisungen an einer Stelle, an der
// niemand sie vermisst, bis sie fehlen.
func (c *Config) WithoutState(name string) (*Config, *Change, error) {
	if !c.HasState(name) {
		return nil, nil, unknownState(c, name)
	}
	if name == c.Board.Start {
		return nil, nil, fmt.Errorf("%q ist der Startzustand; §4.2 verlangt genau einen — erst `board.start` auf eine andere Spalte setzen", name)
	}
	if name == c.Board.End {
		return nil, nil, fmt.Errorf("%q ist der Endzustand; §4.2 verlangt genau einen — erst `board.end` auf eine andere Spalte setzen", name)
	}

	if _, ok := c.States[name]; ok {
		// Sonst käme die Meldung aus der allgemeinen Prüfung und lautete
		// `states: "review" ist keine Spalte aus board.states` — richtig, aber
		// sie zeigt auf das Symptom und nicht auf den Handgriff.
		return nil, nil, fmt.Errorf(
			"für %q gibt es einen `states`-Block; er beschränkt die Rechte in einer Spalte, die es dann nicht mehr gäbe — erst `config remove states %s`",
			name, name)
	}

	next := c.clone()
	next.Board.States = removeFrom(next.Board.States, name)

	var ins, outs []int
	for i, t := range next.Transitions {
		switch {
		case t.To == name:
			ins = append(ins, i)
		case t.From == name:
			outs = append(outs, i)
		}
	}

	// Jede Kombination aus Ein- und Ausgang wird zu einer Brücke, sonst ginge
	// ein Weg verloren. Sie bekommt den früheren Platz ihrer beiden
	// Elternkanten — damit steht sie dort, wo die Kante stand, aus der sie
	// hervorgeht, und die Datei behält ihre Leseordnung.
	var warn []string
	have := map[string]bool{}
	for i, t := range next.Transitions {
		if !contains(ins, i) && !contains(outs, i) {
			have[edge(t)] = true
		}
	}
	bridges := map[int][]Transition{}
	for _, oi := range outs {
		for _, ii := range ins {
			o, i := next.Transitions[oi], next.Transitions[ii]
			if i.From == o.To {
				// Eine Brücke auf sich selbst wäre die Schleife, die §4.2
				// ausschließt. Sie fällt weg, und das gehört gesagt.
				warn = append(warn, fmt.Sprintf(
					"%s -> %s -> %s fällt ersatzlos weg: eine Kante auf sich selbst ist nicht erlaubt", i.From, name, o.To))
				continue
			}
			// Die zweite Stufe: nur was leer ist, wird gefüllt.
			bridge := o
			if isPlain(o) && !isPlain(i) {
				bridge = i
				bridge.To = o.To
			} else if !isPlain(o) && !isPlain(i) {
				warn = append(warn, fmt.Sprintf(
					"%s -> %s und %s -> %s tragen beide Gates oder Zuweisungen; die Brücke %s -> %s erbt von der ausgehenden Kante",
					i.From, name, name, o.To, i.From, o.To))
			}
			bridge.From = i.From
			if have[edge(bridge)] {
				continue
			}
			have[edge(bridge)] = true
			at := min(oi, ii)
			bridges[at] = append(bridges[at], bridge)
		}
	}
	kept := make([]Transition, 0, len(next.Transitions))
	for i, t := range next.Transitions {
		kept = append(kept, bridges[i]...)
		if t.From != name && t.To != name {
			kept = append(kept, t)
		}
	}
	next.Transitions = kept

	ch, err := next.finish(c, name)
	if err != nil {
		return nil, nil, fmt.Errorf("spalte %q entfernen: %w", name, err)
	}
	ch.Warnings = append(ch.Warnings, warn...)
	return next, ch, nil
}

// finish prüft den Entwurf und stellt den Bericht zusammen.
//
// Geprüft wird, bevor irgendetwas geschrieben wird — weder Config noch
// Aufgaben dürfen sich bewegen, solange nicht feststeht, dass das Ergebnis
// überhaupt lädt.
func (next *Config) finish(prev *Config, state string) (*Change, error) {
	// Start und Ende können sich verschoben haben, wenn sie nie in der Datei
	// standen; §4.2 leitet sie dann wieder aus der Reihenfolge ab.
	if !next.startWritten {
		next.Board.Start = ""
	}
	if !next.endWritten {
		next.Board.End = ""
	}
	if err := next.normalizeAndValidate(); err != nil {
		return nil, err
	}
	ch := &Change{State: state, States: append([]string(nil), next.Board.States...)}
	was, is := edgeSet(prev.Transitions), edgeSet(next.Transitions)
	for _, t := range next.Transitions {
		if !was[edge(t)] {
			ch.Added = append(ch.Added, edge(t))
		}
	}
	for _, t := range prev.Transitions {
		if !is[edge(t)] {
			ch.Removed = append(ch.Removed, edge(t))
		}
	}
	return ch, nil
}

func unknownState(c *Config, name string) error {
	return fmt.Errorf("%q ist keine Spalte dieses Boards (bekannt: %s)", name, strings.Join(c.Board.States, ", "))
}

func edge(t Transition) string { return t.From + " -> " + t.To }

func edgeSet(ts []Transition) map[string]bool {
	out := map[string]bool{}
	for _, t := range ts {
		out[edge(t)] = true
	}
	return out
}

func incoming(ts []Transition, to string) []int {
	var out []int
	for i, t := range ts {
		if t.To == to {
			out = append(out, i)
		}
	}
	return out
}

// commonProps sagt, was alle genannten Kanten gemeinsam tragen — und ob sie
// überhaupt dasselbe tragen.
func commonProps(ts []Transition, idx []int) (Transition, bool) {
	if len(idx) == 0 {
		return Transition{}, true
	}
	first := stripEnds(ts[idx[0]])
	for _, i := range idx[1:] {
		if !reflect.DeepEqual(stripEnds(ts[i]), first) {
			return Transition{}, false
		}
	}
	return first, true
}

// stripEnds behält von einer Kante nur, was sie über ihre Endpunkte hinaus trägt.
func stripEnds(t Transition) Transition {
	t.From, t.To = "", ""
	return t
}

func isPlain(t Transition) bool { return reflect.DeepEqual(stripEnds(t), Transition{}) }

func contains(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// insertTransition setzt eine Kante an eine Stelle der Liste; at < 0 hängt an.
func insertTransition(list []Transition, at int, t Transition) []Transition {
	if at < 0 || at > len(list) {
		return append(list, t)
	}
	out := make([]Transition, 0, len(list)+1)
	out = append(out, list[:at]...)
	out = append(out, t)
	return append(out, list[at:]...)
}

func indexOf(list []string, s string) int {
	for i, v := range list {
		if v == s {
			return i
		}
	}
	return -1
}

func insertAt(list []string, at int, s string) []string {
	out := make([]string, 0, len(list)+1)
	out = append(out, list[:at]...)
	out = append(out, s)
	return append(out, list[at:]...)
}

func removeFrom(list []string, s string) []string {
	out := make([]string, 0, len(list))
	for _, v := range list {
		if v != s {
			out = append(out, v)
		}
	}
	return out
}

// clone kopiert so tief, wie die Spaltenchirurgie schreibt.
//
// Die Karten (Rollen, Scopes, Runner) werden nicht angefasst und dürfen geteilt
// bleiben; Spalten und Kanten werden umgeschrieben und brauchen eigenen
// Speicher, damit ein abgelehnter Entwurf die geladene Config nicht anrührt.
func (c *Config) clone() *Config {
	out := *c
	out.Board.States = append([]string(nil), c.Board.States...)
	out.Transitions = make([]Transition, len(c.Transitions))
	for i, t := range c.Transitions {
		t.Fanout = append([]string(nil), t.Fanout...)
		t.Gates = append([]Gate(nil), t.Gates...)
		out.Transitions[i] = t
	}
	return &out
}
