package registry

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/task"
)

// doImport legt fremde Frontmatter-Felder unter `meta:`.
//
// Ohne Projekt, aus demselben Grund wie `migrate`: eine Karte, die ihre Felder
// auf oberster Ebene trägt, lädt nicht — und dieses Kommando ist genau das,
// was man dann aufrufen will. Mit `NeedsProject: true` wäre es an der Config
// hängengeblieben, die bei einem halb übernommenen Projekt ebenso wenig lädt.
func doImport(c *Ctx, a Args) (any, error) {
	if !c.Actor.IsHuman() {
		return nil, &engine.Error{
			Code:    engine.CodeCommandDenied,
			Message: fmt.Sprintf("%q darf %q nicht aufrufen", c.Actor.Name, "task.import"),
			Hint:    "welche Felder dem Nutzer gehören, entscheidet der Nutzer",
		}
	}
	root, err := engine.FindRoot(c.Root)
	if err != nil {
		return nil, err
	}
	rep, err := task.Import(filepath.Join(root, brand.Dir, "tasks"), a.Flag("write"))
	if err != nil {
		return nil, err
	}
	// Wie bei `task adopt`: der trockene Lauf antwortet mit dem Bericht, auch
	// wenn eine Datei darin nicht durchkommt. Der Exitcode gehört dem Lauf,
	// der handelt.
	if !a.Flag("write") || rep.Refused() == 0 {
		return rep, nil
	}
	return nil, importError(rep)
}

// importError meldet die Dateien, die auch danach nicht laden.
//
// Wie bei `task adopt`: der trockene Lauf ist kein Befund, sondern die Antwort
// auf die gestellte Frage. Ein Exitcode ungleich null steht nur dort, wo eine
// Datei auch nach dem Umzug nicht in den Vertrag kommt — das ist dann kein
// Fremdfeld mehr, sondern ein Schaden in der Datei.
func importError(rep *task.ImportReport) *engine.Error {
	var reasons []string
	for _, f := range rep.Files {
		if f.Refused != "" {
			reasons = append(reasons, fmt.Sprintf("%-28s %s", f.Path, f.Refused))
			continue
		}
		verb := "umzuziehen"
		if f.Done {
			verb = "umgezogen"
		}
		reasons = append(reasons, fmt.Sprintf("%-28s %s %s", f.Path,
			strings.Join(f.Moved, ", "), verb))
	}
	e := &engine.Error{
		Code: engine.CodeSchemaInvalid,
		Message: fmt.Sprintf("%s nicht in den Vertrag",
			zahlwort(rep.Refused(), "eine Datei kommt", "%d Dateien kommen")),
		Reasons: reasons,
		Hint:    "diese Dateien gehören von Hand angesehen; der Grund steht jeweils dahinter",
	}
	if rep.Done() > 0 {
		e.Message = fmt.Sprintf("%s umgezogen, %s nicht in den Vertrag",
			zahlwort(rep.Done(), "eine Datei", "%d Dateien"),
			zahlwort(rep.Refused(), "eine kommt", "%d kommen"))
	}
	return e
}

// importHuman rendert den Bericht.
func importHuman(v any) string {
	rep := v.(*task.ImportReport)
	var b strings.Builder
	if len(rep.Files) == 0 {
		fmt.Fprintf(&b, "%s geprüft, kein fremdes Feld im Frontmatter.\n",
			zahlwort(rep.Checked, "eine Datei", "%d Dateien"))
		b.WriteString(skippedNote(rep))
		return b.String()
	}
	for _, f := range rep.Files {
		if f.Refused != "" {
			fmt.Fprintf(&b, "! %-28s %s\n", f.Path, f.Refused)
			continue
		}
		fmt.Fprintf(&b, "  %-28s %s\n", f.Path, strings.Join(f.Moved, ", "))
	}
	if !rep.Written {
		fmt.Fprintf(&b, "\n%s fremde Felder; nichts geschrieben. Mit --write umziehen.\n",
			zahlwort(rep.Pending(), "Eine Datei trägt", "%d Dateien tragen"))
		if rep.Refused() > 0 {
			fmt.Fprintf(&b, "%s so nicht durch.\n",
				zahlwort(rep.Refused(), "Die eine Zeile mit ! käme", "Die %d Zeilen mit ! kämen"))
		}
		b.WriteString("Verschoben wird der Wortlaut: Listen, Verschachtelung und Kommentare bleiben.\n")
		b.WriteString(skippedNote(rep))
		return b.String()
	}
	fmt.Fprintf(&b, "\n%s umgezogen. Die Felder stehen jetzt unter `meta:` und gehören weiter dem Nutzer.\n",
		zahlwort(rep.Done(), "Eine Datei", "%d Dateien"))
	fmt.Fprintf(&b, "Weiter mit `%s migrate` und `%s task adopt`.\n", brand.Name, brand.Name)
	b.WriteString(skippedNote(rep))
	return b.String()
}

// skippedNote nennt die Dateien, die keine Karte sind. Sie halten den Exitcode
// nicht oben — gemeldet werden sie trotzdem, denn stillschweigend übergehen
// ist der Fehler, der am teuersten ist.
func skippedNote(rep *task.ImportReport) string {
	if len(rep.Skipped) == 0 {
		return ""
	}
	return fmt.Sprintf("%s ohne Frontmatter übergangen (%s) — `%s reconcile` nennt sie.\n",
		zahlwort(len(rep.Skipped), "Eine Datei", "%d Dateien"),
		strings.Join(rep.Skipped, ", "), brand.Name)
}
