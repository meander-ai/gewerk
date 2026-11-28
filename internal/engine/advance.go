package engine

// `task advance` — die Aufgabe ist getan, wohin jetzt?
//
// §4.2 sagt: "Wer Verzweigung braucht, schreibt ein Gate, das die Entscheidung
// trifft." Bis hierher war das nur zur Hälfte eingelöst. `task move` verlangt
// vom Aufrufer ein Ziel; die Gates an der genannten Kante konnten es nur
// verhindern, nicht auswählen. Wer entschied, war der Agent — die Gates legten
// Veto ein.
//
// Advance dreht das um. Der Aufrufer sagt nur, dass er fertig ist. Über das
// Ziel entscheiden zwei Instanzen, in dieser Reihenfolge:
//
//  1. Der Router der Spalte, wenn es einen gibt (ADR 0016). Er sieht die
//     Aufgabe und die zur Wahl stehenden Spalten und nennt eine.
//  2. Sonst die Reihenfolge der Kanten in `transitions`: die erste, deren
//     Gates alle bestehen. Eine Routing-Tabelle, erste passende Zeile gewinnt,
//     die Kante ohne Gates ist der Auffang und steht zuletzt.
//
// Beides zusammen, nicht als Alternative: der Router entscheidet *ob* und
// *wohin*, die Gates der gewählten Kante bleiben ihr Türsteher.
//
// Die Tabelle enthält nur *vorwärts* führende Kanten. Eine Rückwärtskante ist
// Nacharbeit, und Nacharbeit ist eine Entscheidung, kein Standardweg — sonst
// schöbe `advance` eine Aufgabe aus `review` zurück nach `doing`, bloß weil
// diese Kante in der Datei weiter oben steht. Ein Router darf sie trotzdem
// nennen; das ist dann genau die Entscheidung, die es braucht.

import (
	"fmt"
	"strings"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/gate"
)

// RouteInfo sagt, wie das Ziel zustande kam.
//
// Ohne diese Auskunft wäre `advance` eine Blackbox: die Aufgabe ist woanders,
// und warum dort, ließe sich nur durch Nachbauen der Kantenreihenfolge im Kopf
// beantworten. Was verworfen wurde, steht deshalb mit dabei.
type RouteInfo struct {
	// By ist "router" oder "kanten-reihenfolge".
	By     string `json:"by"`
	Router string `json:"router,omitempty"`
	Reason string `json:"reason,omitempty"`
	// Skipped nennt die Kanten, die vorher nicht durchließen.
	Skipped []SkippedEdge `json:"skipped,omitempty"`
}

// SkippedEdge ist eine Kante, die beim Durchprobieren ausschied.
type SkippedEdge struct {
	To     string `json:"to"`
	Gate   string `json:"gate,omitempty"`
	Reason string `json:"reason"`
}

// Advance bewegt eine Aufgabe, ohne dass der Aufrufer das Ziel nennt.
func (p *Project) Advance(id, note string, actor Actor) (*MoveResult, error) {
	s, err := p.prepare(id, actor)
	if err != nil {
		return nil, err
	}
	cur := s.cur.State

	// Die Reihenfolge in der Datei ist die Routing-Tabelle, und sie gehört dem
	// Nutzer — deshalb Deklarationsreihenfolge und nicht Spaltenfolge. Der
	// Rang dient nur dazu, Rückwärtskanten aus der Tabelle herauszuhalten.
	rank := map[string]int{}
	for i, st := range p.Config.Board.States {
		rank[st] = i
	}

	// `open` ist alles, was ein Router wählen darf; `cands` ist die
	// Routing-Tabelle, die ohne Router durchprobiert wird.
	var open, cands []*config.Transition
	var human, backward int
	for i := range p.Config.Transitions {
		t := &p.Config.Transitions[i]
		if t.From != cur {
			continue
		}
		if t.RequireHuman && !actor.IsHuman() {
			// §4.1: ein Mensch muss diesen Übergang auslösen. Für einen
			// Agenten steht diese Kante schlicht nicht zur Wahl.
			human++
			continue
		}
		open = append(open, t)
		if rank[t.To] < rank[cur] {
			backward++
			continue
		}
		cands = append(cands, t)
	}
	if len(open) == 0 {
		return nil, p.noCandidates(cur, human, actor)
	}

	info := &RouteInfo{By: "kanten-reihenfolge"}

	// (1) Der Router, wenn es einen gibt.
	if r, ok := p.Config.Routers[cur]; ok {
		rr, err := gate.Route(cur, r, gate.RouteRequest{
			Request: s.req,
			// Der Router sieht *alle* offenen Kanten, auch die rückwärts
			// führenden: "zurück an die Arbeit" ist genau eine der
			// Entscheidungen, für die es ihn gibt.
			AllowedNext: targetsOf(open),
		})
		if err != nil {
			p.logGate(id, "router:"+cur, cur, "", false, "router defekt: "+err.Error(), nil, actor)
			return nil, &Error{Code: CodeGateBroken, Message: err.Error(), Gate: "router:" + cur,
				Hint: "der Router selbst ist fehlerhaft, nicht die Aufgabe"}
		}
		p.logGate(id, "router:"+cur, cur, rr.Next, rr.Pass, rr.Reason, rr.Evidence, actor)
		if !rr.Pass {
			// Der Router sagt: die Arbeit ist noch nicht so weit, diese
			// Spalte zu verlassen. Das ist ein Urteil wie jedes Gate-Urteil.
			return nil, &Error{
				Code:    CodeGateFailed,
				Message: fmt.Sprintf("der Router von %q hält die Aufgabe zurück: %s", cur, rr.Reason),
				Gate:    "router:" + cur,
				Hint:    "Ursache beheben und erneut versuchen; die Aufgabe bleibt in " + cur,
			}
		}
		if rr.Next != "" {
			pick := pickTarget(open, rr.Next)
			if pick == nil {
				// Ein Ziel, das nicht zur Wahl stand. Das ist ein Defekt des
				// Routers und kein Urteil — er hat `allowed_next` bekommen.
				return nil, &Error{
					Code: CodeGateBroken,
					Message: fmt.Sprintf("der Router von %q nennt %q, aber dorthin führt von hier keine Kante",
						cur, rr.Next),
					Gate:        "router:" + cur,
					AllowedNext: targetsOf(open),
					Hint:        "`next` muss eine der Spalten aus `allowed_next` sein",
				}
			}
			// Der Router hat entschieden; die Gates der Kante bleiben trotzdem
			// ihr Türsteher. Fallen sie durch, wird nicht weitergesucht — eine
			// getroffene Entscheidung stillschweigend zu übergehen wäre
			// schlimmer als sie zu melden.
			cands = []*config.Transition{pick}
			info.By, info.Router, info.Reason = "router", cur, rr.Reason
		} else if rr.Reason != "" {
			info.Router, info.Reason = cur, rr.Reason
		}
	}

	// (2) Die erste Kante, deren Gates alle bestehen.
	for _, tr := range cands {
		passed, rejected, broken := p.tryGates(s, tr, actor)
		if broken != nil {
			return nil, &Error{Code: CodeGateBroken, Message: broken.Error(),
				Hint: "das Gate selbst ist fehlerhaft, nicht die Aufgabe"}
		}
		if rejected != nil {
			info.Skipped = append(info.Skipped, SkippedEdge{
				To: tr.To, Gate: rejected.Gate, Reason: rejected.Reason})
			if info.By == "router" {
				return nil, &Error{
					Code: CodeGateFailed,
					Message: fmt.Sprintf("der Router von %q wählte %q, aber gate %q hält dort auf: %s",
						cur, tr.To, rejected.Gate, rejected.Reason),
					Gate: rejected.Gate,
					Hint: "Ursache beheben und erneut versuchen; die Aufgabe bleibt in " + cur,
				}
			}
			continue
		}
		return p.commit(s, tr, note, actor, passed, info)
	}

	if len(cands) == 0 {
		// Der Grund ist wichtiger als die Tatsache. Wurde die einzige
		// Vorwärtskante ausgesiebt, weil sie Menschen vorbehalten ist, hilft
		// "keine vorwärts gerichtete Kante" niemandem — es klänge nach einem
		// Fehler im Board statt nach dem Ende der Agentenzuständigkeit.
		if human > 0 {
			return nil, &Error{
				Code:    CodeRequiresHuman,
				Message: fmt.Sprintf("aus %q führt vorwärts nur ein Übergang, den ein Mensch auslösen muss", cur),
				Hint:    fmt.Sprintf("ein Mensch bewegt sie mit `%s task advance` oder `%s task move`", brand.Name, brand.Name),
			}
		}
		return nil, &Error{
			Code: CodeNoRoute,
			Message: fmt.Sprintf("aus %q führt keine vorwärts gerichtete Kante; die %d vorhandene(n) führen zurück",
				cur, backward),
			AllowedNext: targetsOf(open),
			Hint: fmt.Sprintf("Nacharbeit ist eine Entscheidung: ein Router nennt das Ziel, oder ein Mensch nimmt `%s task move`",
				brand.Name),
		}
	}
	return nil, p.noRoute(cur, info, human, backward)
}

// noCandidates erklärt, warum es aus dieser Spalte gerade nirgendwohin geht.
func (p *Project) noCandidates(cur string, human int, actor Actor) *Error {
	if cur == p.Config.Board.End {
		return &Error{
			Code:    CodeNothingToDo,
			Message: fmt.Sprintf("%q ist der Endzustand; von dort führt keine Kante weiter", cur),
			Hint:    "die Aufgabe ist fertig",
		}
	}
	if human > 0 {
		return &Error{
			Code: CodeRequiresHuman,
			Message: fmt.Sprintf("aus %q führen nur Übergänge, die ein Mensch auslösen muss (%d)",
				cur, human),
			Hint: fmt.Sprintf("ein Mensch bewegt sie mit `%s task move`", brand.Name),
		}
	}
	return &Error{
		Code:    CodeNoRoute,
		Message: fmt.Sprintf("aus %q führt keine Kante", cur),
		Hint:    "transitions in " + config.Path(p.Root),
	}
}

// noRoute berichtet, dass jede Kante zugeblieben ist — mit dem Grund je Kante.
//
// Die Gründe einzeln zu nennen ist der ganze Zweck: "kein Weg" allein ließe
// den Aufrufer raten, ob er etwas reparieren kann oder ob das Board klemmt.
func (p *Project) noRoute(cur string, info *RouteInfo, human, backward int) *Error {
	var b strings.Builder
	fmt.Fprintf(&b, "aus %q ist zur Zeit keine Kante offen", cur)
	for _, s := range info.Skipped {
		fmt.Fprintf(&b, "\n  -> %s: gate %q — %s", s.To, s.Gate, s.Reason)
	}
	if human > 0 {
		fmt.Fprintf(&b, "\n  (%d weitere Kanten sind Menschen vorbehalten)", human)
	}
	if backward > 0 {
		fmt.Fprintf(&b, "\n  (%d Kanten führen zurück; Nacharbeit wählt `advance` nicht von selbst)", backward)
	}
	return &Error{
		Code:    CodeNoRoute,
		Message: b.String(),
		Hint:    "die Aufgabe bleibt in " + cur + "; Ursachen beheben und erneut versuchen",
	}
}

func targetsOf(ts []*config.Transition) []string {
	out := make([]string, 0, len(ts))
	for _, t := range ts {
		out = append(out, t.To)
	}
	return out
}

func pickTarget(ts []*config.Transition, to string) *config.Transition {
	for _, t := range ts {
		if t.To == to {
			return t
		}
	}
	return nil
}
