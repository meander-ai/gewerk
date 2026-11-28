package registry

import (
	"fmt"
	"strings"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
)

// doAdopt nimmt vorhandene Dateien ins Log auf. Trocken, bis `--write` kommt.
//
// Dass trocken der Standard ist, hat hier einen eigenen Grund: das Log ist
// append-only. Ein Ereignis, das einmal drinsteht, bleibt drin — es gibt kein
// Zurücknehmen, nur ein Danebenschreiben. Wer 104 Karten aufnimmt, soll vorher
// sehen, mit welcher Spalte jede ankommt.
func doAdopt(c *Ctx, a Args) (any, error) {
	rep, err := c.Project.Adopt(a.Str("task"), a.Flag("write"))
	if err != nil {
		return nil, err
	}
	// Der trockene Lauf antwortet immer mit dem Bericht, auch wenn eine Datei
	// darin nicht aufnehmbar ist. Sonst verdeckte eine einzelne Karte mit
	// einer unbekannten Spalte den Plan für die anderen hundert — und der
	// Plan ist genau das, wonach gefragt wurde.
	if !a.Flag("write") || rep.Refused() == 0 {
		return rep, nil
	}
	return nil, refusedError(rep)
}

// refusedError meldet nach einem Lauf mit --write, was liegen geblieben ist.
//
// Anders als bei `reconcile` und `migrate` ist der trockene Lauf hier *kein*
// Befund: "würde aufnehmen" ist die Antwort auf die Frage und kein Zustand,
// der jemanden aufhalten soll. Dieses Kommando ist kein Gate.
//
// Genannt werden alle Dateien, auch die aufgenommenen: wer erfährt, dass drei
// Karten liegen blieben, muss im selben Atemzug erfahren, dass hundert jetzt
// im Log stehen.
func refusedError(rep *engine.AdoptReport) *engine.Error {
	var reasons []string
	for _, c := range rep.Candidates {
		if c.Refused != "" {
			reasons = append(reasons, fmt.Sprintf("%-6s %s — %s", c.Task, c.Path, c.Refused))
			continue
		}
		reasons = append(reasons, fmt.Sprintf("%-6s %s — aufgenommen in %s", c.Task, c.Path, c.State))
	}
	e := &engine.Error{
		Code: engine.CodeNoSuchState,
		Message: fmt.Sprintf("%s nicht aufnehmen",
			zahlwort(rep.Refused(), "eine Datei lässt sich", "%d Dateien lassen sich")),
		Reasons: reasons,
		Hint: fmt.Sprintf("`%s board add <spalte>` holt die Spalte ins Board, oder der `state` in der Datei muss eine bekannte nennen",
			brand.Name),
	}
	if rep.Adopted() > 0 {
		e.Message = fmt.Sprintf("%s aufgenommen, %s nicht",
			zahlwort(rep.Adopted(), "eine Datei", "%d Dateien"),
			zahlwort(rep.Refused(), "eine", "%d"))
	}
	return e
}

// adoptHuman rendert den Bericht.
func adoptHuman(v any) string {
	rep := v.(*engine.AdoptReport)
	var b strings.Builder
	if len(rep.Candidates) == 0 {
		b.WriteString("Keine Datei, die im Log fehlt.\n")
		return b.String()
	}
	for _, c := range rep.Candidates {
		mark := "  "
		if c.Refused != "" {
			// Wie bei `pricing learn` der WIDERSPRUCH: was nicht geht, steht
			// in derselben Liste und nicht in einer Fußnote.
			mark = "! "
		}
		fmt.Fprintf(&b, "%s%-6s %-12s %s\n", mark, c.Task, c.State, c.Title)
		fmt.Fprintf(&b, "         %s\n", c.Path)
		if c.Refused != "" {
			fmt.Fprintf(&b, "         %s\n", c.Refused)
		}
		if c.Event != "" {
			fmt.Fprintf(&b, "         ereignis %s  (actor: human, source: manual_edit)\n", c.Event)
		}
	}
	if !rep.Written {
		fmt.Fprintf(&b, "\n%s im Log, nichts geschrieben. Mit --write aufnehmen.\n",
			zahlwort(len(rep.Candidates), "eine Datei fehlt", "%d Dateien fehlen"))
		if rep.Refused() > 0 {
			fmt.Fprintf(&b, "%s so nicht durch.\n",
				zahlwort(rep.Refused(), "Die eine Zeile mit ! käme", "Die %d Zeilen mit ! kämen"))
		}
		b.WriteString("Die Spalte kommt aus der Datei; durch ein Gate ist dabei keine gegangen.\n")
		return b.String()
	}
	fmt.Fprintf(&b, "\n%s aufgenommen. Die Dateien selbst sind unberührt.\n",
		zahlwort(rep.Adopted(), "eine Datei", "%d Dateien"))
	return b.String()
}
