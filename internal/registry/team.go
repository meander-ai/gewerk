package registry

import (
	"fmt"
	"sort"
	"strings"

	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/engine"
)

// TeamView ist die Antwort von `team`.
//
// Sie beantwortet die Frage, die man vor jedem Lauf stellt und heute nur durch
// Lesen der Config beantworten konnte: wer ist da, was darf er, womit läuft er,
// und wo kommt er überhaupt zum Zug.
type TeamView struct {
	Roles []RoleView `json:"roles"`
	// Deny ist die projektweite Sperrliste. Sie steht hier, weil sie jede
	// Rolle betrifft und §4.6 sie ausdrücklich über alles stellt — eine
	// Rollenansicht ohne sie zeigte zu viel Recht.
	Deny    []string     `json:"deny,omitempty"`
	Runners []NamedRun   `json:"runners,omitempty"`
	Routers []NamedRoute `json:"routers,omitempty"`
}

// NamedRun ist ein Runner mit seinem Namen.
type NamedRun struct {
	Name    string `json:"name"`
	Run     string `json:"run"`
	Timeout string `json:"timeout,omitempty"`
	// UsedBy nennt die Rollen, die ihn benutzen. Ein Runner, den niemand
	// benutzt, ist fast immer ein Tippfehler im Rollennamen.
	UsedBy []string `json:"used_by,omitempty"`
}

// NamedRoute ist ein Router mit der Spalte, an der er hängt.
type NamedRoute struct {
	State   string `json:"state"`
	Run     string `json:"run"`
	Timeout string `json:"timeout,omitempty"`
}

// RoleView ist eine Rolle, wie ein Mensch sie ansehen will.
type RoleView struct {
	Name      string `json:"name"`
	Runner    string `json:"runner,omitempty"`
	Isolation string `json:"isolation,omitempty"`

	// Commands ist die Werkzeugoberfläche (§4.6). Leer heißt: die Rolle darf
	// kein Kommando aufrufen.
	Commands []string `json:"commands,omitempty"`
	// Layers sind die Bausteine des Prompts, in Reihenfolge — die Reihenfolge
	// ist zugleich das cachefähige Präfix.
	Layers []string    `json:"layers,omitempty"`
	Grants []GrantView `json:"grants,omitempty"`
	Deny   []string    `json:"deny,omitempty"`

	// ActsIn nennt die Spalten, aus denen eine dieser Rolle zugewiesene Kante
	// führt — dort holt `next` ihr Arbeit.
	ActsIn []string `json:"acts_in,omitempty"`
	// AssignedOn und FanoutOn nennen die Kanten, an denen sie steht.
	AssignedOn []string `json:"assigned_on,omitempty"`
	FanoutOn   []string `json:"fanout_on,omitempty"`
}

// GrantView ist ein gewährter Scope, aufgelöst bis zu den Mustern.
//
// Die Namen allein sagen zu wenig: `grant: ["frontend"]` ist erst dann eine
// Auskunft, wenn danebensteht, welche Pfade das sind.
type GrantView struct {
	Name string `json:"name"`
	// Via nennt das Bundle, über das der Scope kam; leer bei direkter Gewährung.
	Via   string   `json:"via,omitempty"`
	Read  []string `json:"read,omitempty"`
	Write []string `json:"write,omitempty"`
}

func showTeam(c *Ctx) (*TeamView, error) {
	cfg := c.Project.Config
	v := &TeamView{Deny: cfg.Deny}

	used := map[string][]string{}
	for _, name := range cfg.RoleNames() {
		r := cfg.Roles[name]
		rv := RoleView{
			Name: name, Runner: r.Runner,
			Commands: r.Commands, Deny: r.Deny,
			Grants: grantsOf(cfg, r.Grant),
		}
		if r.Runner != "" {
			used[r.Runner] = append(used[r.Runner], name)
		}
		if iso := r.Isolation; iso != nil {
			res := iso.Resolved()
			rv.Isolation = fmt.Sprintf("%s %s (zweig %s)", res.Type, res.Path, res.Branch)
		}
		for _, l := range r.Layers {
			rv.Layers = append(rv.Layers, layerLabel(l))
		}
		for _, t := range cfg.Transitions {
			edge := t.From + " -> " + t.To
			if t.Assign == name {
				rv.AssignedOn = append(rv.AssignedOn, edge)
			}
			for _, f := range t.Fanout {
				if f == name {
					rv.FanoutOn = append(rv.FanoutOn, edge)
				}
			}
		}
		for _, st := range cfg.Board.States {
			if cfg.RoleActsIn(st, name) {
				rv.ActsIn = append(rv.ActsIn, st)
			}
		}
		v.Roles = append(v.Roles, rv)
	}

	runners := make([]string, 0, len(cfg.Runners))
	for name := range cfg.Runners {
		runners = append(runners, name)
	}
	// Go randomisiert die Iteration über Maps; die Ausgabe soll stabil sein.
	sort.Strings(runners)
	for _, name := range runners {
		r := cfg.Runners[name]
		v.Runners = append(v.Runners, NamedRun{
			Name: name, Run: r.Run, Timeout: r.Timeout, UsedBy: used[name]})
	}
	// Router in Spaltenfolge, nicht alphabetisch: so liest man sie auch auf
	// dem Board.
	for _, st := range cfg.Board.States {
		if r, ok := cfg.Routers[st]; ok {
			v.Routers = append(v.Routers, NamedRoute{State: st, Run: r.Run, Timeout: r.Timeout})
		}
	}
	return v, nil
}

// grantsOf löst `grant` bis zu den Mustern auf — Bundles eingeschlossen.
func grantsOf(cfg *config.Config, grant []string) []GrantView {
	var out []GrantView
	add := func(name, via string) {
		s, ok := cfg.Scopes[name]
		if !ok {
			return
		}
		out = append(out, GrantView{Name: name, Via: via, Read: s.Read, Write: s.Write})
	}
	for _, g := range grant {
		if members, ok := cfg.Bundles[g]; ok {
			for _, m := range members {
				add(m, g)
			}
			continue
		}
		add(g, "")
	}
	return out
}

// layerLabel beschreibt einen Layer in einer Zeile.
func layerLabel(l config.LayerSpec) string {
	switch l.Type {
	case config.LayerKB:
		return l.Type + ": " + strings.Join(l.Paths, ", ")
	case config.LayerRoleBrief:
		return l.Type + ": " + l.Path
	case config.LayerTaskSections:
		return l.Type + ": " + strings.Join(l.Sections, ", ")
	}
	return l.Type
}

// teamHuman rendert die Mannschaft für das Terminal.
func teamHuman(v any) string {
	t := v.(*TeamView)
	var b strings.Builder
	if len(t.Roles) == 0 {
		b.WriteString("keine Rollen definiert — `roles` in der Config\n")
	}
	for _, r := range t.Roles {
		fmt.Fprintf(&b, "%s\n", r.Name)
		line := func(label string, vals ...string) {
			var keep []string
			for _, v := range vals {
				if v != "" {
					keep = append(keep, v)
				}
			}
			if len(keep) > 0 {
				fmt.Fprintf(&b, "  %-12s %s\n", label, strings.Join(keep, ", "))
			}
		}
		line("runner", r.Runner)
		line("isolation", r.Isolation)
		line("kommandos", r.Commands...)
		line("wirkt in", r.ActsIn...)
		line("zugewiesen", r.AssignedOn...)
		line("fanout", r.FanoutOn...)
		for _, g := range r.Grants {
			via := ""
			if g.Via != "" {
				via = " (über " + g.Via + ")"
			}
			fmt.Fprintf(&b, "  %-12s %s%s\n", "scope", g.Name, via)
			line("  lesen", g.Read...)
			line("  schreiben", g.Write...)
		}
		line("deny", r.Deny...)
		for _, l := range r.Layers {
			fmt.Fprintf(&b, "  %-12s %s\n", "layer", l)
		}
		b.WriteByte('\n')
	}
	for _, rn := range t.Runners {
		fmt.Fprintf(&b, "runner %-10s %s", rn.Name, rn.Run)
		if len(rn.UsedBy) == 0 {
			b.WriteString("   (von niemandem benutzt)")
		}
		b.WriteByte('\n')
	}
	for _, rt := range t.Routers {
		fmt.Fprintf(&b, "router %-10s %s\n", rt.State, rt.Run)
	}
	if len(t.Deny) > 0 {
		fmt.Fprintf(&b, "\ndeny (projektweit, überstimmt alles)\n  %s\n", strings.Join(t.Deny, "\n  "))
	}
	return b.String()
}

// roleSpecOf liest die Rollenbeschreibung aus dem Argument.
func roleSpecOf(a Args) (config.Role, error) {
	return config.ParseRole(a.Str("spec"))
}

// roleChangeHuman rendert `role set` und `role remove`.
func roleChangeHuman(v any) string {
	c := v.(*engine.RoleChange)
	var b strings.Builder
	verb := "gesetzt"
	if c.Op == "remove" {
		verb = "entfernt"
	}
	fmt.Fprintf(&b, "rolle %q %s\n", c.Role, verb)
	fmt.Fprintf(&b, "  team         %s\n", strings.Join(c.Roles, ", "))
	if c.Brief != "" {
		fmt.Fprintf(&b, "  beschreibung %s", c.Brief)
		if c.BriefMissing {
			b.WriteString("   (fehlt noch — der Layer rendert bis dahin nichts)")
		}
		b.WriteByte('\n')
	}
	fmt.Fprintf(&b, "  geschrieben  %s\n", c.Path)
	return b.String()
}

// briefHuman rendert die Rollenbeschreibung.
func briefHuman(v any) string {
	br := v.(*engine.Brief)
	if !br.Exists {
		return fmt.Sprintf("%s existiert noch nicht — bis dahin rendert der roleBrief-Layer nichts\n", br.Path)
	}
	var b strings.Builder
	if len(br.Blind) > 0 {
		// Der häufigste Fehler beim Einrichten: die Datei ist da und trotzdem
		// unsichtbar. Sonst findet man das nur über --explain.
		fmt.Fprintf(&b, "ACHTUNG: %s liegt außerhalb der Scopes von %s — dort landet der Text nicht im Prompt\n\n",
			br.Path, strings.Join(br.Blind, ", "))
	}
	b.WriteString(br.Text)
	return b.String()
}
