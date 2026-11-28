package registry

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/task"
)

// doRename gibt Dateien den Namen, unter dem die Zustandsmaschine sie findet.
//
// Ohne Projekt wie `task import` und `migrate`: eine Karte, deren Datei
// unauffindbar ist, soll nicht daran scheitern, dass die Config nicht lädt.
func doRename(c *Ctx, a Args) (any, error) {
	if !c.Actor.IsHuman() {
		return nil, &engine.Error{
			Code:    engine.CodeCommandDenied,
			Message: fmt.Sprintf("%q darf %q nicht aufrufen", c.Actor.Name, "task.rename"),
			Hint:    "wie die Dateien eines Projekts heißen, entscheidet der Mensch",
		}
	}
	root, err := engine.FindRoot(c.Root)
	if err != nil {
		return nil, err
	}
	rep, err := task.Rename(filepath.Join(root, brand.Dir, "tasks"), a.Flag("write"))
	if err != nil {
		return nil, err
	}
	// Wie bei `task import` und `task adopt`: der trockene Lauf antwortet mit
	// dem Bericht, der Exitcode gehört dem Lauf, der handelt.
	if !a.Flag("write") || rep.Refused() == 0 {
		return rep, nil
	}
	return nil, renameError(rep)
}

// renameError meldet, was nicht umbenannt werden konnte.
func renameError(rep *task.RenameReport) *engine.Error {
	var reasons []string
	for _, f := range rep.Files {
		if f.Refused != "" {
			reasons = append(reasons, fmt.Sprintf("%-28s %s", f.Path, f.Refused))
			continue
		}
		reasons = append(reasons, fmt.Sprintf("%-28s heißt jetzt %s", f.Path, f.To))
	}
	e := &engine.Error{
		Code: engine.CodeTaskExists,
		Message: fmt.Sprintf("%s nicht umbenennen",
			zahlwort(rep.Refused(), "eine Datei lässt sich", "%d Dateien lassen sich")),
		Reasons: reasons,
		Hint:    "hier entscheidet der Autor: eine der Dateien muss weg oder eine andere Kennung tragen",
	}
	if rep.Done() > 0 {
		e.Message = fmt.Sprintf("%s umbenannt, %s nicht",
			zahlwort(rep.Done(), "eine Datei", "%d Dateien"),
			zahlwort(rep.Refused(), "eine", "%d"))
	}
	return e
}

// renameHuman rendert den Bericht.
func renameHuman(v any) string {
	rep := v.(*task.RenameReport)
	var b strings.Builder
	if len(rep.Files) == 0 {
		fmt.Fprintf(&b, "%s geprüft, jede ist über ihre Kennung zu finden.\n",
			zahlwort(rep.Checked, "eine Datei", "%d Dateien"))
		b.WriteString(renameSkipped(rep))
		return b.String()
	}
	for _, f := range rep.Files {
		if f.Refused != "" {
			fmt.Fprintf(&b, "! %-28s %s\n", f.Path, f.Refused)
			continue
		}
		fmt.Fprintf(&b, "  %-28s ->  %s\n", f.Path, f.To)
	}
	if !rep.Written {
		fmt.Fprintf(&b, "\n%s die Zustandsmaschine nicht; nichts umbenannt. Mit --write umbenennen.\n",
			zahlwort(rep.Pending(), "Eine Datei findet", "%d Dateien findet"))
		if rep.Refused() > 0 {
			fmt.Fprintf(&b, "%s so nicht durch.\n",
				zahlwort(rep.Refused(), "Die eine Zeile mit ! käme", "Die %d Zeilen mit ! kämen"))
		}
		b.WriteString(renameSkipped(rep))
		return b.String()
	}
	fmt.Fprintf(&b, "\n%s umbenannt. Der Inhalt ist unberührt — git erkennt den Umzug am Inhalt.\n",
		zahlwort(rep.Done(), "Eine Datei", "%d Dateien"))
	b.WriteString(renameSkipped(rep))
	return b.String()
}

func renameSkipped(rep *task.RenameReport) string {
	if len(rep.Skipped) == 0 {
		return ""
	}
	return fmt.Sprintf("%s ohne lesbares Frontmatter übergangen (%s) — `%s reconcile` nennt sie.\n",
		zahlwort(len(rep.Skipped), "Eine Datei", "%d Dateien"),
		strings.Join(rep.Skipped, ", "), brand.Name)
}
