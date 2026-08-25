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
