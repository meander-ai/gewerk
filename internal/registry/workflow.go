package registry

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/engine"
)

// WorkflowView ist die Antwort von `workflow`.
//
// Der Graph, den `advance` liest: Spalten, Kanten in ihrer Reihenfolge — denn
// die ist die Routing-Tabelle — und die Router, die vor ihr entscheiden. Bisher
// stand das nur in der Config, und dort sieht man die Reihenfolge zwar, aber
// nicht, was sie bedeutet.
type WorkflowView struct {
	States []string   `json:"states"`
	Start  string     `json:"start"`
	End    string     `json:"end"`
	Edges  []EdgeView `json:"edges"`
	// Routers je Spalte, in Spaltenfolge.
	Routers []NamedRoute `json:"routers,omitempty"`
	// Locked nennt die Spalten mit einem `states`-Block — die dritte Achse
	// aus §4.6. Sie gehört hierher, weil sie eine Eigenschaft der Spalte ist
	// und nicht der Rolle, die gerade darin arbeitet.
	Locked []StateRule `json:"locked,omitempty"`
}

// StateRule ist, was in einer Spalte gilt, unabhängig davon, wer dort arbeitet.
type StateRule struct {
	State    string   `json:"state"`
	Readonly bool     `json:"readonly,omitempty"`
	Grant    []string `json:"grant,omitempty"`
}

// EdgeView ist eine Kante mit dem, was `advance` an ihr abliest.
type EdgeView struct {
	From string `json:"from"`
	To   string `json:"to"`
	// Spec ist die Kante als JSON, ohne from und to — die Form, in der sie
	// auch gesetzt wird.
	Spec string `json:"spec"`

	Assign       string   `json:"assign,omitempty"`
	Fanout       []string `json:"fanout,omitempty"`
	RequireHuman bool     `json:"require_human,omitempty"`
	Gates        []string `json:"gates,omitempty"`

	// Backward markiert Rückwärtskanten. Sie stehen nicht in der
	// Routing-Tabelle: Nacharbeit ist eine Entscheidung, kein Standardweg
	// (ADR 0016). Ohne die Markierung suchte man den Fehler bei den Gates.
	Backward bool `json:"backward,omitempty"`
	// Order ist der Platz in der Routing-Tabelle der Ausgangsspalte, ab 1.
	// Null heißt: steht nicht darin.
	Order int `json:"order,omitempty"`
}

func showWorkflow(c *Ctx) (*WorkflowView, error) {
	cfg := c.Project.Config
	rank := map[string]int{}
	for i, s := range cfg.Board.States {
		rank[s] = i
	}
	v := &WorkflowView{States: cfg.Board.States, Start: cfg.Board.Start, End: cfg.Board.End}

	next := map[string]int{}
	for _, t := range cfg.Transitions {
		e := EdgeView{From: t.From, To: t.To, Assign: t.Assign,
			Fanout: t.Fanout, RequireHuman: t.RequireHuman}
		for _, g := range t.Gates {
			e.Gates = append(e.Gates, g.ID())
		}
		if rank[t.To] < rank[t.From] {
			e.Backward = true
		} else {
			next[t.From]++
			e.Order = next[t.From]
		}
		e.Spec = edgeSpec(t)
		v.Edges = append(v.Edges, e)
	}
	for _, s := range cfg.Board.States {
		if r, ok := cfg.Routers[s]; ok {
			v.Routers = append(v.Routers, NamedRoute{State: s, Run: r.Run, Timeout: r.Timeout})
		}
		if st, ok := cfg.States[s]; ok {
			v.Locked = append(v.Locked, StateRule{State: s, Readonly: st.Readonly, Grant: st.Grant})
		}
	}
	return v, nil
}

// edgeSpec schreibt eine Kante ohne ihre Endpunkte.
//
// Die stehen im Aufruf, nicht in der Beschreibung — sonst könnte eine
// Beschreibung eine andere Kante meinen als die, die adressiert wird.
func edgeSpec(t config.Transition) string {
	t.From, t.To = "", ""
	raw, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return "{}"
	}
	return string(raw)
}

// workflowHuman rendert den Graphen fürs Terminal.
func workflowHuman(v any) string {
	w := v.(*WorkflowView)
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", strings.Join(w.States, "  ->  "))

	for _, s := range w.States {
		var out []EdgeView
		for _, e := range w.Edges {
			if e.From == s {
				out = append(out, e)
			}
		}
		if len(out) == 0 {
			continue
		}
		fmt.Fprintf(&b, "%s\n", s)
		for _, r := range w.Routers {
			if r.State == s {
				fmt.Fprintf(&b, "  router     %s\n", r.Run)
			}
		}
		for _, l := range w.Locked {
			if l.State != s {
				continue
			}
			var teile []string
			if l.Readonly {
				teile = append(teile, "schreibgeschützt")
			}
			if len(l.Grant) > 0 {
				teile = append(teile, "sieht nur "+strings.Join(l.Grant, ", "))
			}
			fmt.Fprintf(&b, "  gilt hier  %s\n", strings.Join(teile, " · "))
		}
		for _, e := range out {
			pos := fmt.Sprintf("%d.", e.Order)
			if e.Backward {
				pos = "zurück"
			}
			fmt.Fprintf(&b, "  %-7s -> %-12s", pos, e.To)
			var teile []string
			if len(e.Gates) > 0 {
				teile = append(teile, "gates: "+strings.Join(e.Gates, ", "))
			}
			if e.Assign != "" {
				teile = append(teile, "assign: "+e.Assign)
			}
			if len(e.Fanout) > 0 {
				teile = append(teile, "fanout: "+strings.Join(e.Fanout, ", "))
			}
			if e.RequireHuman {
				teile = append(teile, "nur Menschen")
			}
			b.WriteString(strings.Join(teile, " · "))
			b.WriteByte('\n')
		}
	}
	b.WriteString("\n  Die Nummern sind die Routing-Tabelle von `advance`: die erste Kante,\n")
	b.WriteString("  deren Gates alle bestehen, gewinnt. Rückwärtskanten wählt es nie von\n")
	b.WriteString("  selbst — das entscheidet ein Router oder ein Mensch.\n")
	return b.String()
}

// entryChangeHuman rendert `config set` und `config remove`.
func entryChangeHuman(v any) string {
	c := v.(*engine.EntryChange)
	verb := "gesetzt"
	if c.Op == "remove" {
		verb = "entfernt"
	}
	return fmt.Sprintf("%s: %q %s\n  jetzt        %s\n  geschrieben  %s\n",
		c.Section, c.Name, verb, strings.Join(c.Names, ", "), c.Path)
}

// edgeChangeHuman rendert `transition set` und `transition remove`.
func edgeChangeHuman(v any) string {
	c := v.(*engine.EdgeChange)
	verb := "gesetzt"
	if c.Op == "remove" {
		verb = "entfernt"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "kante %s -> %s %s\n", c.From, c.To, verb)
	for _, e := range c.Edges {
		fmt.Fprintf(&b, "  %s\n", e)
	}
	fmt.Fprintf(&b, "  geschrieben  %s\n", c.Path)
	return b.String()
}
