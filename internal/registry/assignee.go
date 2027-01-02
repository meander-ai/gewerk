package registry

import (
	"fmt"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/task"
)

// defaultRole löst die Rolle für eine Aufgabe auf.
//
// Eine explizit über die CLI genannte Rolle gewinnt immer. Ohne Angabe gilt
// der `assignee` aus dem Frontmatter der Aufgabe: Dort steht der Agent, nicht
// ein Modellname — das Modell hängt an der Rolle und wird über sie aufgelöst
// (ADR 0026). So abstrahieren die Aufgaben Modellnamen durch Agenten.
//
// Liefert "" zurück, wenn weder CLI-Angabe noch assignee vorliegen; ob das
// ein Fehler ist, entscheidet der Aufrufer (missingRole).
func defaultRole(c *Ctx, id, explicit string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	tk, err := task.Find(c.Project.TasksDir(), id)
	if err != nil {
		return "", &engine.Error{Code: engine.CodeNoSuchTask, Message: err.Error(),
			Hint: fmt.Sprintf("`%s task create %s` legt sie an", brand.Name, id)}
	}
	return tk.Assignee, nil
}

// missingRole ist der Fehler, wenn weder die CLI eine Rolle nennt noch die
// Aufgabe einen assignee trägt.
func missingRole(id string) *engine.Error {
	return &engine.Error{
		Code:    engine.CodeNoSuchRole,
		Message: fmt.Sprintf("keine Rolle für Aufgabe %s: weder CLI-Angabe noch `assignee` im Frontmatter", id),
		Hint: fmt.Sprintf("explizit aufrufen (`%s run %s <rolle>`) oder `assignee: <rolle>` ins Frontmatter der Aufgabe schreiben",
			brand.Name, id),
	}
}
