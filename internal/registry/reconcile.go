package registry

import (
	"fmt"
	"strings"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
)

// doReconcile prüft ohne Zutun und schreibt nur auf Zuruf.
//
// Der Normalfall ist die Prüfung, und sie antwortet mit einem Exitcode: so
// hängt man das Kommando in `pre-commit` und in CI. Dieselbe Form hat
// `pricing learn` — es rechnet und übernimmt erst mit `--write`.
//
// Bleiben Befunde stehen, ist die Antwort ein Fehler und kein Bericht. Das ist
// der Unterschied zwischen "ich habe nachgesehen" und "es ist in Ordnung":
// ein Gate, das bei Befund mit 0 endet, ist kein Gate.
func doReconcile(c *Ctx, a Args) (any, error) {
	var rep *engine.ReconcileReport
	var err error
	if a.Flag("move") {
		rep, err = c.Project.ReconcileMove()
	} else {
		rep, err = c.Project.Reconcile(a.Flag("write"))
	}
	if err != nil {
		return nil, err
	}
	if rep.Open() == 0 {
		return rep, nil
	}
	return nil, driftError(rep)
}

// driftError macht aus den offenen Befunden eine Handlungsanweisung (§5.2).
//
// Die Befunde stehen in `Reasons` und nicht in `Data`: der Envelope trägt
// entweder Daten oder einen Fehler, und `Reasons` ist die vorhandene Form für
// "was alles im Weg steht". Eine Zeile je Aufgabe, in derselben Reihenfolge
// wie der Bericht.
func driftError(rep *engine.ReconcileReport) *engine.Error {
	var reasons []string
	fixable := 0
	for _, f := range rep.Findings {
		if f.Fixed {
			continue
		}
		if f.Fixable() {
			fixable++
		}
		reasons = append(reasons, findingLine(f))
	}
	e := &engine.Error{
		Code: engine.CodeDrift,
		Message: fmt.Sprintf("%d von %s %s nicht mit dem Log überein",
			rep.Open(), zahlwort(rep.Checked, "einer Aufgabe", "%d Aufgaben"),
			zahlwort(rep.Open(), "stimmt", "stimmen")),
		Reasons: reasons,
	}
	switch {
	case fixable > 0 && !rep.Written:
		e.Hint = fmt.Sprintf("`%s reconcile --write` schreibt die Abweichung ins Log und zieht die Dateien nach", brand.Name)
	case fixable > 0:
		e.Hint = "die Dateien ließen sich nicht schreiben"
	default:
		e.Hint = "das Log ist die Wahrheit, die Prosa gehört der Datei — die Zeilen oben sagen, was jeweils fehlt"
	}
	if rep.Fixed() > 0 {
		e.Message = fmt.Sprintf("%s aufgesogen, %s offen",
			zahlwort(rep.Fixed(), "eine Abweichung", "%d Abweichungen"),
			zahlwort(rep.Open(), "ein Befund bleibt", "%d Befunde bleiben"))
	}
	return e
}

// zahlwort setzt die Mehrzahl nur dort, wo es mehr als eines ist. "1 Aufgaben
// geprüft" liest sich wie ein Fehler im Programm, und ein Bericht, dem man
// Nachlässigkeit ansieht, wird weniger gelesen.
//
// Die Mehrzahlform darf die Zahl enthalten ("%d Aufgaben") oder nicht
// ("stimmen"). Ohne diese Unterscheidung schrieb die Verbform ein
// "%!(EXTRA int=2)" mitten in die Meldung — also genau die Nachlässigkeit, die
// dieser Helfer vermeiden soll.
func zahlwort(n int, eins, viele string) string {
	if n == 1 {
		return eins
	}
	if !strings.Contains(viele, "%") {
		return viele
	}
	return fmt.Sprintf(viele, n)
}

// findingLine ist ein Befund in einer Zeile.
func findingLine(f engine.Finding) string {
	switch f.Kind {
	case engine.DriftCache:
		s := fmt.Sprintf("%-6s frontmatter %q, log %q", f.Task, f.Cached, f.Actual)
		if f.Moved {
			return s + " — als Zug durch die Gates übernommen"
		}
		if f.Fixed && f.Detail != "" {
			// --move ohne Zug: der Grund, warum die Datei dem Log folgt.
			return s + " — nachgezogen (" + f.Detail + ")"
		}
		if f.Fixed {
			return s + " — nachgezogen"
		}
		return s + " — von Hand geändert"
	case engine.DriftMissingFile:
		return fmt.Sprintf("%-6s steht in %q, hat aber keine Datei", f.Task, f.Actual)
	case engine.DriftUntracked:
		return fmt.Sprintf("%-6s %s — im Log unbekannt; `%s task adopt %s` nimmt sie auf",
			f.Task, f.Path, brand.Name, f.Task)
	case engine.DriftUnreadable:
		return fmt.Sprintf("%-6s %s lädt nicht: %s", f.Task, f.Path, f.Detail)
	case engine.DriftAmbiguous:
		return fmt.Sprintf("%-6s %s — %s", f.Task, f.Path, f.Detail)
	}
	return fmt.Sprintf("%-6s %s", f.Task, f.Kind)
}

// reconcileHuman rendert den Bericht. Er wird nur im guten Fall gerendert —
// bleibt etwas offen, geht die Ausgabe über den Fehlerpfad.
func reconcileHuman(v any) string {
	rep := v.(*engine.ReconcileReport)
	var b strings.Builder
	if len(rep.Findings) == 0 {
		fmt.Fprintf(&b, "%s geprüft, keine Abweichung.\n",
			zahlwort(rep.Checked, "eine Aufgabe", "%d Aufgaben"))
		return b.String()
	}
	fmt.Fprintf(&b, "%s geprüft, %s aufgesogen:\n",
		zahlwort(rep.Checked, "eine Aufgabe", "%d Aufgaben"),
		zahlwort(rep.Fixed(), "eine Abweichung", "%d Abweichungen"))
	for _, f := range rep.Findings {
		fmt.Fprintf(&b, "  %s\n", findingLine(f))
		if f.Event != "" {
			fmt.Fprintf(&b, "         ereignis %s  (actor: human, source: manual_edit)\n", f.Event)
		}
	}
	moved := 0
	for _, f := range rep.Findings {
		if f.Moved {
			moved++
		}
	}
	if moved > 0 {
		fmt.Fprintf(&b, "%s durch die Gates ins Log übernommen; sonst gilt das Log.\n",
			zahlwort(moved, "Ein Handedit", "%d Handedits"))
	} else {
		b.WriteString("Das Log gilt; die Dateien stehen jetzt darauf.\n")
	}
	return b.String()
}
