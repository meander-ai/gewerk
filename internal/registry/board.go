package registry

import (
	"fmt"
	"strings"

	"github.com/easyt1ger/gewerk/internal/brand"
	"github.com/easyt1ger/gewerk/internal/engine"
)

// boardChangeHuman rendert das Ergebnis von `board add` und `board remove`.
//
// Ausführlicher als die übrigen Ausgaben, und zwar mit Absicht: das Kommando
// schreibt eine Datei, die dem Nutzer gehört, und hängt dabei Kanten um, nach
// denen er nicht gefragt hat. Wer das erst beim nächsten `task move` bemerkt,
// hat die Änderung nicht mehr im Kopf.
func boardChangeHuman(v any) string {
	c := v.(*engine.BoardChange)
	var b strings.Builder

	verb := "hinzugefügt"
	if c.Op == "remove" {
		verb = "entfernt"
	}
	fmt.Fprintf(&b, "spalte %q %s\n", c.State, verb)
	fmt.Fprintf(&b, "  board        %s\n", strings.Join(c.States, "  ->  "))
	for _, e := range c.Removed {
		fmt.Fprintf(&b, "  kante weg    %s\n", e)
	}
	for _, e := range c.Added {
		fmt.Fprintf(&b, "  kante neu    %s\n", e)
	}
	for _, m := range c.Moved {
		fmt.Fprintf(&b, "  bewegt       %s  %s -> %s\n", m.Task, m.From, m.To)
	}
	if len(c.Recovered) > 0 {
		fmt.Fprintf(&b, "  zurück       %s (standen in einer Spalte, die es nicht gab)\n",
			strings.Join(c.Recovered, ", "))
	}
	for _, w := range c.Warnings {
		fmt.Fprintf(&b, "  hinweis      %s\n", w)
	}
	if c.Path != "" {
		fmt.Fprintf(&b, "  geschrieben  %s\n", c.Path)
	}
	return b.String()
}

// strandedHuman rendert den Block, den `board show` anhängt, wenn Aufgaben in
// Spalten stehen, die die Config nicht mehr kennt.
//
// Er steht unter dem Board und nicht als weitere Spalte darin: das Board zeigt
// den Vertrag, und diese Aufgaben stehen außerhalb davon. Sie stillschweigend
// mitzuzeichnen hieße zu behaupten, es sei alles in Ordnung.
func strandedHuman(cols []engine.StrandedColumn) string {
	if len(cols) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\ngestrandet — nicht mehr in board.states:\n")
	for _, col := range cols {
		fmt.Fprintf(&b, "%s (%d)\n", col.State, len(col.Tasks))
		for _, t := range col.Tasks {
			fmt.Fprintf(&b, "  %-6s %s\n", t.ID, t.Title)
		}
		fmt.Fprintf(&b, "  `%s board add %s` holt die Spalte zurück\n", brand.Name, col.State)
		fmt.Fprintf(&b, "  `%s board remove %s --to <spalte>` räumt sie ab\n", brand.Name, col.State)
	}
	return b.String()
}

// moveHuman rendert einen ausgeführten Zug — für `task move` wie für
// `task advance`.
//
// Bei `advance` steht mehr da, und zwar notwendig: der Aufrufer hat kein Ziel
// genannt und muss erfahren, wie es zustande kam. Eine Zeile "104 doing ->
// review" allein ließe ihn raten, ob ein Router entschieden hat oder ob eine
// Kante vorher zublieb.
func moveHuman(v any) string {
	r := v.(*engine.MoveResult)
	var b strings.Builder
	if rt := r.Route; rt != nil {
		for _, s := range rt.Skipped {
			fmt.Fprintf(&b, "  zu       %-12s abgelehnt von gate %q: %s\n", s.To, s.Gate, s.Reason)
		}
		if rt.By == "router" {
			fmt.Fprintf(&b, "  router   %-12s wählt %s", rt.Router, r.To)
			if rt.Reason != "" {
				fmt.Fprintf(&b, " — %s", rt.Reason)
			}
			b.WriteByte('\n')
		}
	}
	for _, g := range r.Gates {
		fmt.Fprintf(&b, "  gate %-20s bestanden\n", g.Gate)
	}
	fmt.Fprintf(&b, "%s  %s -> %s  (%s)\n", r.Task, r.From, r.To, r.Event)
	if r.Route != nil && r.Route.By == "kanten-reihenfolge" {
		fmt.Fprintf(&b, "  gewählt über die Kantenreihenfolge in transitions\n")
	}
	if r.Drift != "" {
		fmt.Fprintf(&b, "  hinweis: %s\n", r.Drift)
	}
	return b.String()
}
