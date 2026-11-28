package engine

// Rollen anlegen, ändern, entfernen — und die Rollenbeschreibung schreiben.
//
// Das Team stand bisher nur in `.gewerk/config.json`. Es dort zu lassen wäre
// vertretbar; was nicht vertretbar ist, ist der zweite Teil: die
// Rollenbeschreibung, die den halben Prompt ausmacht, liegt in einer freien
// Datei, und ohne einen Weg dorthin ist jede Oberfläche darüber eine
// Halbheit — man sieht, welche Datei gemeint ist, und kommt nicht hin.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/meander-ai/gewerk/internal/config"
)

// RoleChange ist das Ergebnis von `role set` und `role remove`.
type RoleChange struct {
	Op   string `json:"op"`
	Role string `json:"role"`
	// Roles ist die Mannschaft nach der Änderung.
	Roles []string `json:"roles"`
	Path  string   `json:"path"`
	// Brief nennt die Datei der Rollenbeschreibung, falls die Rolle einen
	// `roleBrief`-Layer hat — und ob sie schon existiert.
	Brief        string `json:"brief,omitempty"`
	BriefMissing bool   `json:"brief_missing,omitempty"`
}

// SetRole legt eine Rolle an oder ersetzt sie.
func (p *Project) SetRole(name string, spec config.Role) (*RoleChange, error) {
	next, err := p.Config.WithRole(name, spec)
	if err != nil {
		return nil, &Error{
			Code:    CodeConfigInvalid,
			Message: err.Error(),
			Hint:    "roles, scopes und runners stehen in " + config.Path(p.Root),
		}
	}
	if err := next.Save(p.Root, "roles"); err != nil {
		return nil, err
	}
	p.Config = next

	res := &RoleChange{Op: "set", Role: name, Roles: next.RoleNames(), Path: config.Path(p.Root)}
	if brief, err := next.BriefPath(config.LevelRole, name); err == nil {
		res.Brief = filepath.ToSlash(brief)
		if _, err := os.Stat(filepath.Join(p.Root, brief)); os.IsNotExist(err) {
			// Kein Fehler: der Layer darf auf eine Datei zeigen, die noch zu
			// schreiben ist. Aber ungesagt bliebe es ein leerer Block im
			// Prompt, den niemand sucht.
			res.BriefMissing = true
		}
	}
	return res, nil
}

// RemoveRole entfernt eine Rolle.
//
// Die Rollenbeschreibung bleibt liegen. Sie gehört dem Nutzer, kann von
// mehreren Rollen gelesen werden und ist mit einem Handgriff wieder
// eingehängt; sie ungefragt zu löschen wäre die teurere Annahme.
func (p *Project) RemoveRole(name string) (*RoleChange, error) {
	next, err := p.Config.WithoutRole(name)
	if err != nil {
		return nil, &Error{
			Code:    CodeConfigInvalid,
			Message: err.Error(),
			Hint:    "roles und transitions stehen in " + config.Path(p.Root),
		}
	}
	if err := next.Save(p.Root, "roles"); err != nil {
		return nil, err
	}
	p.Config = next
	return &RoleChange{Op: "remove", Role: name, Roles: next.RoleNames(), Path: config.Path(p.Root)}, nil
}

// Brief ist der Prompt-Beitrag einer Ebene der Kaskade.
type Brief struct {
	Level string `json:"level"`
	Name  string `json:"name,omitempty"`
	Path  string `json:"path"`
	Text  string `json:"text"`
	// Exists sagt, ob die Datei da ist. Fehlt sie, rendert der Layer einen
	// leeren Block, und das ist im Prompt nicht von "nichts zu sagen" zu
	// unterscheiden.
	Exists bool `json:"exists"`
	// Blind nennt die Rollen, für die diese Datei außerhalb jedes Scopes
	// liegt. Sie ist dann da und trotzdem unsichtbar — der häufigste Fehler
	// beim Einrichten, und einer, den man sonst nur über `context --explain`
	// findet.
	Blind []string `json:"blind,omitempty"`
}

// ReadBrief liest den Prompt-Beitrag einer Ebene.
func (p *Project) ReadBrief(level, name string) (*Brief, error) {
	rel, err := p.Config.BriefPath(level, name)
	if err != nil {
		return nil, &Error{Code: CodeNoSuchRole, Message: err.Error(),
			Hint: "`brief` eintragen, dann steht die Datei fest"}
	}
	slash := filepath.ToSlash(rel)
	b := &Brief{Level: level, Name: name, Path: slash}
	// Geprüft wird gegen jede Rolle, die den Text sehen soll — bei Board,
	// Gewerk und Spalte sind das mehrere, und eine einzige blinde Rolle ist
	// schon ein Loch im Prompt.
	for _, r := range p.betroffeneRollen(level, name) {
		if !p.Config.RoleRead(r).Contains(slash) {
			b.Blind = append(b.Blind, r)
		}
	}
	raw, err := os.ReadFile(filepath.Join(p.Root, rel))
	if err == nil {
		b.Text, b.Exists = string(raw), true
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return b, nil
}

// betroffeneRollen nennt die Rollen, in deren Prompt dieser Text landen soll.
func (p *Project) betroffeneRollen(level, name string) []string {
	switch level {
	case config.LevelRole:
		return []string{name}
	case config.LevelGewerk:
		return p.Config.Gewerke[name].Roles
	case config.LevelState:
		var out []string
		for _, g := range p.Config.GewerkeIn(name) {
			out = append(out, p.Config.Gewerke[g].Roles...)
		}
		return out
	}
	return p.Config.RoleNames()
}

// WriteBrief schreibt den Prompt-Beitrag einer Ebene.
//
// Der Pfad kommt aus der Config, nicht vom Aufrufer — das ist die Grenze
// dieses Kommandos.
func (p *Project) WriteBrief(level, name, text string) (*Brief, error) {
	rel, err := p.Config.BriefPath(level, name)
	if err != nil {
		return nil, &Error{Code: CodeNoSuchRole, Message: err.Error(),
			Hint: "`brief` eintragen, dann steht die Datei fest"}
	}
	full := filepath.Join(p.Root, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return nil, err
	}
	// Eine Rollenbeschreibung ohne Zeilenumbruch am Ende ist eine Datei, die
	// jedes Werkzeug danach anfasst.
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	tmp := full + ".tmp"
	if err := os.WriteFile(tmp, []byte(text), 0o644); err != nil {
		return nil, fmt.Errorf("rollenbeschreibung schreiben: %w", err)
	}
	if err := os.Rename(tmp, full); err != nil {
		os.Remove(tmp)
		return nil, fmt.Errorf("rollenbeschreibung schreiben: %w", err)
	}
	return p.ReadBrief(level, name)
}
