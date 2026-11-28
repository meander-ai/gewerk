package registry

import (
	"fmt"
	"os"
	"strings"

	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/task"
)

// Die Erlaubnisfrage als Kommando.
//
// Sie steht hier und nicht als eigenes Programm, weil §5.1 keine zweite
// Oberfläche duldet: dasselbe Kommando bedient CLI und HTTP-Route, und die
// Pi-Erweiterung ruft dieselbe Fläche wie ein Mensch, der nachsehen will,
// warum ein Agent nicht durfte.

// permitAsk baut die Frage aus Flags und Umgebung.
//
// Die Umgebung ist der Normalfall, nicht der Notnagel: der Runner exportiert
// GEWERK_ROLE, GEWERK_STATE und GEWERK_TASK, der Pi-Prozess erbt sie, und die
// Erweiterung muss nichts wissen außer dem Werkzeugnamen. Flags überschreiben —
// für Menschen, die eine Lage nachstellen wollen.
func permitAsk(c *Ctx, a Args) (engine.Ask, error) {
	ask := engine.Ask{
		Tool:  a.Str("tool"),
		Arg:   a.Str("arg"),
		Path:  a.Str("path"),
		Role:  oder(a.Str("role"), os.Getenv("GEWERK_ROLE")),
		State: oder(a.Str("state"), os.Getenv("GEWERK_STATE")),
		Task:  oder(a.Str("task"), os.Getenv("GEWERK_TASK")),
		// Ohne GEWERK_WORKSPACE ist die Basis die Wurzel — das ist der Fall
		// ohne Isolation, und dort sind beide dasselbe.
		Workspace: os.Getenv("GEWERK_WORKSPACE"),
		// Der Runner setzt den Pfad absolut (runner.firstArtifact).
		Artifact: os.Getenv("GEWERK_ARTIFACT"),
	}
	if ask.Task == "" {
		return ask, nil
	}
	tk, err := task.Find(c.Project.TasksDir(), ask.Task)
	if err != nil {
		// Genannt, aber nicht auffindbar. Die Aufgabe ist eine verengende
		// Ebene; sie zu überspringen machte die Antwort *weiter* als sie sein
		// darf — und eine Ablehnung ist der einzige Ausgang, der nicht
		// versehentlich etwas erlaubt.
		return ask, &engine.Error{
			Code:    engine.CodeNoSuchTask,
			Message: err.Error(),
			Hint:    fmt.Sprintf("GEWERK_TASK nennt %q; ohne die Datei ist nicht zu sagen, was die Aufgabe einengt", ask.Task),
		}
	}
	ask.TaskTools, ask.TaskGrant = tk.Tools, tk.Grant
	return ask, nil
}

func askPermit(c *Ctx, a Args) (any, error) {
	ask, err := permitAsk(c, a)
	if err != nil {
		return nil, err
	}
	v, err := c.Project.Permit(ask)
	if err != nil {
		return nil, err
	}
	if v.OK {
		return v, nil
	}
	// Erst protokollieren, dann melden: der Fehlerpfad verlässt das Programm.
	c.Project.LogDenied(v, os.Getenv("GEWERK_RUN"))
	return nil, &engine.Error{
		Code:    engine.CodeToolDenied,
		Message: fmt.Sprintf("%q darf %s hier nicht benutzen", v.Role, werkzeugMit(v)),
		Reasons: v.Reasons,
	}
}

// werkzeugMit nennt das Werkzeug samt dem, worauf es zeigte.
func werkzeugMit(v *engine.Verdict) string {
	switch {
	case v.Arg != "":
		return fmt.Sprintf("`%s %s`", v.Tool, v.Arg)
	case v.Path != "":
		return fmt.Sprintf("`%s` auf %s", v.Tool, v.Path)
	case v.Tool == "":
		return "ein ungenanntes Werkzeug"
	}
	return "`" + v.Tool + "`"
}

func permitHuman(val any) string {
	v := val.(*engine.Verdict)
	return fmt.Sprintf("erlaubt: %s · rolle %s · spalte %s\n", werkzeugMit(v), v.Role, v.State)
}

func oder(wert, ersatz string) string {
	if strings.TrimSpace(wert) != "" {
		return wert
	}
	return ersatz
}
