package registry

import (
	"fmt"
	"strings"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/migrate"
)

// doMigrate zeigt trocken und schreibt auf Zuruf — dieselbe Form wie
// `reconcile` und `pricing learn`.
//
// Das Kommando lädt das Projekt ausdrücklich *nicht* über `engine.Open`.
// Ein `NeedsProject: true` hätte es genau dann unbenutzbar gemacht, wenn es
// gebraucht wird: `config.Load` lehnt unbekannte Felder ab und würde eine
// Config älterer Form abweisen, bevor der erste Schritt sie anfassen könnte.
func doMigrate(c *Ctx, a Args) (any, error) {
	// `permit` in der CLI läuft nur für Kommandos mit NeedsProject. Deshalb
	// steht die Frage hier: wer das Schema der Dateien umschreiben darf,
	// arbeitet nicht mehr unter ihnen.
	if !c.Actor.IsHuman() {
		return nil, &engine.Error{
			Code:    engine.CodeCommandDenied,
			Message: fmt.Sprintf("%q darf %q nicht aufrufen", c.Actor.Name, "migrate"),
			Hint:    "eine Schemaänderung ist eine Entscheidung für das Projekt, nicht für einen Lauf",
		}
	}
	root, err := engine.FindRoot(c.Root)
	if err != nil {
		return nil, err
	}
	o := migrate.Default()
	o.Write = a.Flag("write")
	plan, err := migrate.Run(root, o)
	if err != nil {
		return nil, err
	}
	if plan.Open() == 0 {
		return plan, nil
	}
	return nil, migrationError(plan)
}

// migrationError macht aus dem offenen Rest eine Handlungsanweisung.
//
// Wie bei `reconcile`: der Envelope trägt Daten oder einen Fehler, und der
// offene Rest ist ein Urteil über das Projekt. Steht etwas aus, ist der
// Exitcode ungleich null — damit ist `gewerk migrate` ohne Flag die Form, die
// §8 verlangt ("ab Tag eins mitlaufen lassen").
func migrationError(plan *migrate.Plan) *engine.Error {
	var reasons []string
	for _, d := range docs(plan) {
		if d.Done {
			continue
		}
		reasons = append(reasons, fmt.Sprintf("%-28s %s", d.Path,
			fmt.Sprintf("%d -> %d: %s", d.From, d.To, strings.Join(d.Changes, ", "))))
	}
	for _, b := range plan.Blocked {
		reasons = append(reasons, fmt.Sprintf("%-28s %s", b.Path, b.Reason))
	}

	e := &engine.Error{Reasons: reasons}
	switch {
	case plan.Pending() > 0:
		e.Code = engine.CodeMigrationPending
		e.Message = fmt.Sprintf("%s auf einer älteren Schemaversion",
			zahlwort(plan.Pending(), "ein Dokument steht", "%d Dokumente stehen"))
		e.Hint = fmt.Sprintf("`%s migrate --write` führt sie nach", brand.Name)
	case plan.AllTooNew():
		// Der eine Fall, gegen den ein Update hilft.
		e.Code = engine.CodeSchemaTooNew
		e.Message = fmt.Sprintf("%s nicht migrieren",
			zahlwort(len(plan.Blocked), "ein Dokument lässt sich", "%d Dokumente lassen sich"))
		e.Hint = fmt.Sprintf("dagegen hilft kein Schritt, nur ein neueres `%s`", brand.Name)
	default:
		e.Code = engine.CodeMigrationBlocked
		e.Message = fmt.Sprintf("%s nicht migrieren",
			zahlwort(len(plan.Blocked), "ein Dokument lässt sich", "%d Dokumente lassen sich"))
		e.Hint = "die Gründe stehen oben; was sich nicht lesen lässt, gehört von Hand angesehen"
	}
	if plan.Done() > 0 {
		e.Message = fmt.Sprintf("%s nachgeführt, %s offen",
			zahlwort(plan.Done(), "ein Dokument", "%d Dokumente"),
			zahlwort(plan.Open(), "eines bleibt", "%d bleiben"))
	}
	return e
}

func docs(plan *migrate.Plan) []migrate.DocPlan {
	var out []migrate.DocPlan
	if plan.Config != nil {
		out = append(out, *plan.Config)
	}
	return append(out, plan.Tasks...)
}

// migrateHuman rendert den Plan. Gerendert wird nur der gute Fall — bleibt
// etwas offen, geht die Ausgabe über den Fehlerpfad.
func migrateHuman(v any) string {
	plan := v.(*migrate.Plan)
	var b strings.Builder
	list := docs(plan)
	if len(list) == 0 {
		fmt.Fprintf(&b, "%s geprüft, alles auf schema %d / version %d.\n",
			zahlwort(plan.Checked, "ein Dokument", "%d Dokumente"),
			plan.TaskTarget, plan.ConfigTarget)
		return b.String()
	}
	fmt.Fprintf(&b, "%d von %d Dokumenten nachgeführt:\n", plan.Done(), plan.Checked)
	for _, d := range list {
		fmt.Fprintf(&b, "  %-28s %d -> %d\n", d.Path, d.From, d.To)
		for _, ch := range d.Changes {
			fmt.Fprintf(&b, "  %-28s   %s\n", "", ch)
		}
	}
	b.WriteString("Der `meta:`-Block ist unberührt — er gehört dem Nutzer.\n")
	b.WriteString("Vor dem Einchecken ansehen: `git diff` zeigt genau die geänderten Zeilen.\n")
	return b.String()
}
