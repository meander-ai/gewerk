package registry

import (
	"fmt"
	"strings"

	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/pricing"
)

// LearnView ist die Antwort von `pricing learn`.
type LearnView struct {
	pricing.LearnResult
	// Written zählt die übernommenen Sätze; ohne --write bleibt es null.
	Written int    `json:"written"`
	Path    string `json:"path,omitempty"`
}

func doPricingLearn(c *Ctx, a Args) (any, error) {
	evs, err := c.Project.Events.All()
	if err != nil {
		return nil, err
	}
	table, err := pricing.Load(c.Project.Root)
	if err != nil {
		return nil, err
	}
	if table == nil {
		return nil, &engine.Error{
			Code:    engine.CodeConfigInvalid,
			Message: "keine Preistabelle vorhanden",
			Hint:    "`" + "gewerk init" + "` legt .gewerk/pricing.json an",
		}
	}

	v := &LearnView{LearnResult: pricing.Learn(evs, table), Path: pricing.Path(c.Project.Root)}
	if a.Flag("write") {
		v.Written = table.Apply(v.LearnResult)
		if v.Written > 0 {
			if err := table.Save(c.Project.Root); err != nil {
				return nil, err
			}
		}
	}
	return v, nil
}

func learnHuman(val any) string {
	v := val.(*LearnView)
	var b strings.Builder

	if len(v.Proposals) == 0 {
		if v.SkippedTiers > 0 {
			fmt.Fprintf(&b, "Keine Preisvorschläge: %d Aufrufe mit Staffelpreisen übergangen; pricing learn lernt derzeit keine Staffeln.\n", v.SkippedTiers)
		} else {
			b.WriteString("Keine Nutzungsereignisse mit gemeldeten Beträgen im Log.\n")
		}
		if v.Skipped > 0 {
			fmt.Fprintf(&b, "%d Aufrufe ohne Betrag — der Adapter meldet keine Kosten.\n", v.Skipped)
		}
		return b.String()
	}

	fmt.Fprintf(&b, "Sätze aus %s je %d Token, zurückgerechnet aus den vom Anbieter\n", v.Currency, v.Per)
	b.WriteString("gemeldeten Beträgen. Vorschläge, keine Wahrheit.\n\n")
	fmt.Fprintf(&b, "%-20s %-12s %10s %10s  %s\n", "MODELL", "KLASSE", "BISHER", "BEOBACHTET", "GRUNDLAGE")

	for _, p := range v.Proposals {
		current := "—"
		if p.Current != nil {
			current = fmt.Sprintf("%.4f", *p.Current)
		}
		if p.Conflict {
			fmt.Fprintf(&b, "%-20s %-12s %10s %10s  %d Aufrufe — WIDERSPRUCH: %.4f bis %.4f\n",
				p.Model, p.Class, current, "?", p.Samples, p.SpreadLo, p.SpreadHi)
			continue
		}
		mark := " "
		if p.Differs() {
			mark = "*"
		}
		fmt.Fprintf(&b, "%-20s %-12s %10s %10.4f%s %d Aufrufe, %d Token\n",
			p.Model, p.Class, current, p.Rate, mark, p.Samples, p.Tokens)
	}

	b.WriteString("\n* weicht von der Tabelle ab\n")
	if v.Skipped > 0 {
		fmt.Fprintf(&b, "%d Aufrufe ohne gemeldeten Betrag übergangen.\n", v.Skipped)
	}
	if v.SkippedCurrency > 0 {
		fmt.Fprintf(&b, "%d Aufrufe in anderer Währung übergangen (%s); die Tabelle führt %s.\n",
			v.SkippedCurrency, strings.Join(v.OtherCurrencies, ", "), v.Currency)
	}
	if v.SkippedTiers > 0 {
		fmt.Fprintf(&b, "%d Aufrufe mit Staffelpreisen übergangen; pricing learn lernt derzeit keine Staffeln.\n", v.SkippedTiers)
	}
	if v.Written > 0 {
		fmt.Fprintf(&b, "\n%d Sätze übernommen nach %s.\n", v.Written, v.Path)
		b.WriteString("Vor dem Einchecken ansehen: die Zahlen stammen vom Anbieter, nicht von einer Rechnung.\n")
	} else {
		b.WriteString("\nNichts geschrieben. Mit --write übernehmen.\n")
	}
	b.WriteString("Ein WIDERSPRUCH bleibt immer stehen: dort haben sich die Sätze im\n" +
		"Beobachtungszeitraum geändert, und ein Mittelwert darüber wäre falscher als keine Zahl.\n")
	return b.String()
}
