package engine

// Scopes, Bundles, Runner, Router und Kanten schreiben.
//
// Der Rest der Config, den die UI bisher nicht anfassen konnte. Rollen ließen
// sich schon anlegen — aber nicht das, worauf sie zeigen, und eine Rolle ohne
// Scope sieht nichts.

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/meander-ai/gewerk/internal/config"
)

// EntryChange ist das Ergebnis von `config set` und `config remove`.
type EntryChange struct {
	Op      string `json:"op"`
	Section string `json:"section"`
	Name    string `json:"name"`
	// Names ist der Abschnitt nach der Änderung.
	Names []string `json:"names"`
	Path  string   `json:"path"`
}

// SetEntry setzt einen Eintrag in scopes, bundles, runners oder routers.
func (p *Project) SetEntry(section, name, spec string) (*EntryChange, error) {
	next, err := p.Config.WithEntry(section, name, spec)
	if err != nil {
		return nil, &Error{Code: CodeConfigInvalid, Message: err.Error(),
			Hint: "der Abschnitt steht in " + config.Path(p.Root)}
	}
	if err := next.Save(p.Root, section); err != nil {
		return nil, err
	}
	p.Config = next
	return &EntryChange{Op: "set", Section: section, Name: name,
		Names: namesIn(next, section), Path: config.Path(p.Root)}, nil
}

// RemoveEntry entfernt einen Eintrag.
func (p *Project) RemoveEntry(section, name string) (*EntryChange, error) {
	next, err := p.Config.WithoutEntry(section, name)
	if err != nil {
		return nil, &Error{Code: CodeConfigInvalid, Message: err.Error(),
			Hint: "der Abschnitt steht in " + config.Path(p.Root)}
	}
	if err := next.Save(p.Root, section); err != nil {
		return nil, err
	}
	p.Config = next
	return &EntryChange{Op: "remove", Section: section, Name: name,
		Names: namesIn(next, section), Path: config.Path(p.Root)}, nil
}

func namesIn(c *config.Config, section string) []string {
	switch section {
	case config.SectionScopes:
		return keys(c.Scopes)
	case config.SectionBundles:
		return keys(c.Bundles)
	case config.SectionRunners:
		return keys(c.Runners)
	case config.SectionRouters:
		return keys(c.Routers)
	case config.SectionStates:
		return keys(c.States)
	case config.SectionGewerke:
		return keys(c.Gewerke)
	case config.SectionToolsets:
		return keys(c.Toolsets)
	}
	return nil
}

// EdgeChange ist das Ergebnis von `transition set` und `transition remove`.
type EdgeChange struct {
	Op   string `json:"op"`
	From string `json:"from"`
	To   string `json:"to"`
	// Edges sind die Kanten nach der Änderung, als "von -> nach".
	Edges []string `json:"edges"`
	Path  string   `json:"path"`
}

// SetTransition legt eine Kante an oder ersetzt sie.
func (p *Project) SetTransition(from, to, spec string) (*EdgeChange, error) {
	var t config.Transition
	if s := strings.TrimSpace(spec); s != "" {
		dec := json.NewDecoder(strings.NewReader(s))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&t); err != nil {
			return nil, &Error{Code: CodeConfigInvalid,
				Message: "die Kantenbeschreibung ist kein gültiges JSON: " + err.Error(),
				Hint:    `etwa {"assign": "dev", "gates": [{"name": "tests", "run": "go test ./..."}]}`}
		}
	}
	next, err := p.Config.WithTransition(from, to, t)
	if err != nil {
		return nil, &Error{Code: CodeConfigInvalid, Message: err.Error(),
			Hint: "transitions stehen in " + config.Path(p.Root)}
	}
	if err := next.Save(p.Root, "transitions"); err != nil {
		return nil, err
	}
	p.Config = next
	return &EdgeChange{Op: "set", From: from, To: to,
		Edges: edgeNames(next), Path: config.Path(p.Root)}, nil
}

// RemoveTransition entfernt eine Kante.
func (p *Project) RemoveTransition(from, to string) (*EdgeChange, error) {
	next, err := p.Config.WithoutTransition(from, to)
	if err != nil {
		return nil, &Error{Code: CodeConfigInvalid, Message: err.Error(),
			Hint: "eine Spalte ganz zu entfernen geht mit `board remove`; das überbrückt ihre Kanten"}
	}
	if err := next.Save(p.Root, "transitions"); err != nil {
		return nil, err
	}
	p.Config = next
	return &EdgeChange{Op: "remove", From: from, To: to,
		Edges: edgeNames(next), Path: config.Path(p.Root)}, nil
}

func edgeNames(c *config.Config) []string {
	out := make([]string, 0, len(c.Transitions))
	for _, t := range c.Transitions {
		out = append(out, t.From+" -> "+t.To)
	}
	return out
}

func keys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// SetBoardMeta setzt, was das Board zur Kaskade beiträgt: seinen Prompt-Text
// und seinen Grant.
//
// Bewusst nicht `states`, `start` oder `end` — die gehören `board add` und
// `board remove`, weil sie mehr brauchen als Ersetzen. Ein Kommando, das
// beides könnte, könnte auch beides versehentlich.
func (p *Project) SetBoardMeta(spec string) (*EntryChange, error) {
	var meta struct {
		Brief string   `json:"brief"`
		Grant []string `json:"grant"`
	}
	if s := strings.TrimSpace(spec); s != "" {
		dec := json.NewDecoder(strings.NewReader(s))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&meta); err != nil {
			return nil, &Error{Code: CodeConfigInvalid,
				Message: "die Beschreibung ist kein gültiges JSON: " + err.Error(),
				Hint:    "nur {\"brief\": \"...\", \"grant\": [...]} — Spalten ändert `board add`"}
		}
	}
	next := *p.Config
	next.Board = p.Config.Board
	next.Board.Brief, next.Board.Grant = meta.Brief, meta.Grant
	if err := next.Revalidate(); err != nil {
		return nil, &Error{Code: CodeConfigInvalid, Message: err.Error(),
			Hint: "board.brief ist ein Pfad im Projekt, board.grant nennt Scopes"}
	}
	if err := next.Save(p.Root, "board"); err != nil {
		return nil, err
	}
	p.Config = &next
	return &EntryChange{Op: "set", Section: "board", Name: "board",
		Names: []string{next.Board.Brief}, Path: config.Path(p.Root)}, nil
}

// SetGate setzt ein Gate an einer Kante.
func (p *Project) SetGate(from, to, name, spec string) (*EdgeChange, error) {
	next, err := p.Config.WithGate(from, to, name, spec)
	if err != nil {
		return nil, &Error{Code: CodeConfigInvalid, Message: err.Error(),
			Hint: `ein Gate ist {"type": "cmd", "run": "..."} oder artifact/quorum — §4.3`}
	}
	return p.saveEdges(next, "gate", from, to)
}

// RemoveGate nimmt ein Gate von einer Kante.
func (p *Project) RemoveGate(from, to, name string) (*EdgeChange, error) {
	next, err := p.Config.WithoutGate(from, to, name)
	if err != nil {
		return nil, &Error{Code: CodeConfigInvalid, Message: err.Error(),
			Hint: "transitions stehen in " + config.Path(p.Root)}
	}
	return p.saveEdges(next, "gate", from, to)
}

// saveEdges schreibt eine geänderte Kantenliste.
func (p *Project) saveEdges(next *config.Config, op, from, to string) (*EdgeChange, error) {
	if err := next.Save(p.Root, "transitions"); err != nil {
		return nil, err
	}
	p.Config = next
	return &EdgeChange{Op: op, From: from, To: to,
		Edges: edgeNames(next), Path: config.Path(p.Root)}, nil
}
