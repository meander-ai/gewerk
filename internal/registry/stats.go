package registry

import (
	"fmt"
	"strings"
	"time"

	"github.com/meander-ai/gewerk/internal/pricing"
	"github.com/meander-ai/gewerk/internal/stats"
)

func doStats(c *Ctx, a Args) (any, error) {
	evs, err := c.Project.Events.All()
	if err != nil {
		return nil, err
	}
	table, err := pricing.Load(c.Project.Root)
	if err != nil {
		return nil, err
	}
	rep := stats.Compute(evs, c.Project.Config, table)
	return &rep, nil
}

func statsHuman(val any) string {
	r := val.(*stats.Report)
	var b strings.Builder

	b.WriteString("SPALTEN\n")
	fmt.Fprintf(&b, "  %-12s %7s %6s %12s %12s  %s\n",
		"", "BETRETEN", "OFFEN", "MEDIAN", "LÄNGSTE", "LÄNGSTE AUFGABE")
	for _, col := range r.Columns {
		fmt.Fprintf(&b, "  %-12s %7d %6d %12s %12s  %s\n",
			col.State, col.Entered, col.Open,
			dur(col.MedianDwell), dur(col.MaxDwell), col.LongestTask)
	}

	if len(r.Gates) > 0 {
		b.WriteString("\nGATES\n")
		for _, g := range r.Gates {
			fmt.Fprintf(&b, "  %-20s %d Läufe, %d abgelehnt (%.0f %%)\n",
				g.Name, g.Runs, g.Rejected, g.Rate*100)
			if g.LastCause != "" {
				fmt.Fprintf(&b, "  %-20s zuletzt: %s\n", "", short(g.LastCause, 70))
			}
		}
	}

	b.WriteString("\nVERBRAUCH\n")
	if len(r.Cost) == 0 {
		b.WriteString("  keine Nutzungsereignisse im Log\n")
	} else {
		fmt.Fprintf(&b, "  %-12s %-12s %6s %10s %10s %10s %12s\n",
			"ROLLE", "SPALTE", "AUFRUFE", "EIN", "AUS", "CACHE-LESEN", "GELD")
		for _, c := range r.Cost {
			gemessen := "—"
			if c.Money != nil {
				gemessen = fmt.Sprintf("%.4f", *c.Money)
			} else if len(c.Missing) > 0 {
				gemessen = "Satz fehlt"
			}
			fmt.Fprintf(&b, "  %-12s %-12s %6d %10d %10d %10d %12s\n",
				orDash(c.Role), orDash(c.State), c.Calls,
				c.Tokens.Input, c.Tokens.Output, c.Tokens.CacheRead, gemessen)
			if len(c.Missing) > 0 {
				fmt.Fprintf(&b, "  %-25s fehlende Sätze: %s\n", "", strings.Join(c.Missing, ", "))
			}
			if c.ProviderMoney != nil {
				fmt.Fprintf(&b, "  %-25s Anbieter meldet: %.4f (Gegenprobe, nicht verbindlich)\n",
					"", *c.ProviderMoney)
			} else if len(c.ProviderCurrencies) > 0 {
				fmt.Fprintf(&b, "  %-25s keine Gegenprobe: Beträge in %s\n",
					"", strings.Join(c.ProviderCurrencies, ", "))
			}
		}
	}

	b.WriteString("\nPROZESS\n")
	fmt.Fprintf(&b, "  Nacharbeit       %d Rückwärtsschritte", r.Rework)
	if len(r.ReworkTasks) > 0 {
		fmt.Fprintf(&b, " (%s)", strings.Join(r.ReworkTasks, ", "))
	}
	b.WriteByte('\n')
	fmt.Fprintf(&b, "  Am Prozess vorbei %d Abweichungen zwischen Frontmatter und Log\n", r.Drift)
	if r.Adopted > 0 {
		fmt.Fprintf(&b, "  Mitgebracht      %d Aufgaben als vorhandene Datei aufgenommen;\n", r.Adopted)
		fmt.Fprintf(&b, "                   ihre Verweildauer zählt erst ab dem Aufnehmen\n")
	}
	fmt.Fprintf(&b, "  Läufe            %d, davon %d gescheitert\n", r.Runs, r.RunsFailed)

	if r.Divergent > 0 || r.Unpriced > 0 {
		b.WriteString("\nHINWEISE\n")
		if r.Divergent > 0 {
			fmt.Fprintf(&b, "  %d Aufrufe haben mehr als eine Aufgabe berührt.\n", r.Divergent)
			for _, line := range wrap(stats.SplitRule, 74) {
				fmt.Fprintf(&b, "  %s\n", line)
			}
		}
		if r.Unpriced > 0 {
			fmt.Fprintf(&b, "  %d Aufrufe nennen ein Modell, das nicht in der Preistabelle steht.\n", r.Unpriced)
		}
	}
	return b.String()
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func dur(seconds float64) string {
	if seconds <= 0 {
		return "—"
	}
	d := time.Duration(seconds * float64(time.Second))
	switch {
	case d < time.Minute:
		return d.Round(time.Second).String()
	case d < time.Hour:
		return d.Round(time.Minute).String()
	default:
		return d.Round(time.Hour).String()
	}
}

func short(s string, n int) string {
	if len([]rune(s)) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}

// wrap bricht einen Absatz auf n Zeichen um.
func wrap(s string, n int) []string {
	var out []string
	line := ""
	for _, w := range strings.Fields(s) {
		if line != "" && len([]rune(line))+1+len([]rune(w)) > n {
			out = append(out, line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += w
	}
	if line != "" {
		out = append(out, line)
	}
	return out
}
