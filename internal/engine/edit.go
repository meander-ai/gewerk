package engine

// Die Prosa einer Aufgabe ändern.
//
// Was hier geschrieben wird, ist Prompt: der `taskSections`-Layer holt genau
// diese Abschnitte in den Kontext (§4.7). Eine Aufgabe anzulegen und ihre
// Beschreibung dann in einem Editor zu suchen, ist derselbe Umweg wie bei der
// Rollenbeschreibung — und §4.8 sagt ausdrücklich, dass die Datei
// abschnittsweise wächst. Wachsen muss sie irgendwo können.
//
// Der Zustand bleibt dabei unberührt. Prosa zu ändern ist kein Übergang, und
// der `state` im Frontmatter ist ohnehin nur ein Cache (Invariante 2): ihn
// beim Schreiben stillschweigend nachzuziehen hieße, eine Abweichung zu
// verstecken, statt sie zu melden.

import (
	"fmt"
	"strings"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/task"
)

// TaskEdit ist das Ergebnis von `task edit`.
type TaskEdit struct {
	Task  string `json:"task"`
	Title string `json:"title"`
	Path  string `json:"path"`
	// Changed nennt, was geändert wurde: "title" oder der Abschnittsname.
	Changed []string `json:"changed"`
	// Sections ist die Prosa nach der Änderung.
	Sections []task.Section `json:"sections"`
	// Drift meldet, dass das Frontmatter vom Log abwich. Geschrieben wird
	// trotzdem — die Prosa hat mit dem Zustand nichts zu tun —, aber
	// verschweigen lässt sich das nicht.
	Drift string `json:"drift,omitempty"`
}

// EditTask ändert Titel oder einen Abschnitt einer Aufgabe.
//
// setSection unterscheidet "kein Abschnitt genannt" von "Abschnitt auf leer
// setzen". Ohne die Unterscheidung ließe sich ein Abschnitt nie leeren.
func (p *Project) EditTask(id, title, section, text, assignee string, setTitle, setSection, setAssignee bool) (*TaskEdit, error) {
	if !setTitle && !setSection && !setAssignee {
		return nil, &Error{
			Code:    CodeNothingToDo,
			Message: "weder Titel, Abschnitt noch assignee angegeben",
			Hint:    fmt.Sprintf("`%s task edit %s --section Beschreibung --text ...` oder `--assignee <rolle>`", brand.Name, id),
		}
	}
	board, err := p.Board()
	if err != nil {
		return nil, err
	}
	cur, ok := board.Task(id)
	if !ok {
		return nil, errf(CodeNoSuchTask,
			fmt.Sprintf("`%s task create %s` legt sie an", brand.Name, id),
			"task %s ist im Event-Log unbekannt", id)
	}
	t, err := task.Find(p.TasksDir(), id)
	if err != nil {
		return nil, &Error{
			Code:    CodeNoSuchTask,
			Message: err.Error(),
			Hint:    "die Prosa steht in der Task-Datei; ohne sie gibt es nichts zu ändern",
		}
	}

	res := &TaskEdit{Task: id}
	if setTitle {
		title = strings.TrimSpace(title)
		if title == "" {
			return nil, &Error{
				Code:    CodeNoSuchTask,
				Message: "der Titel darf nicht leer sein",
				Hint:    "eine Aufgabe ohne Titel ist auf keinem Board wiederzuerkennen",
			}
		}
		t.Title = title
		res.Changed = append(res.Changed, "title")
	}
	if setAssignee {
		// Der assignee ist eine Rolle — eine undefinierte würde `run` ohne
		// Rollenangabe später laut scheitern lassen und `problems` melden.
		// Lieber hier ablehnen; leer entfernt den assignee.
		assignee = strings.TrimSpace(assignee)
		if assignee != "" {
			if _, ok := p.Config.Roles[assignee]; !ok {
				return nil, &Error{
					Code:    CodeNoSuchRole,
					Message: fmt.Sprintf("rolle %q ist nicht definiert", assignee),
					Hint:    "bekannt: " + strings.Join(p.Config.RoleNames(), ", ") + " — leerer Wert entfernt den assignee",
				}
			}
		}
		t.Assignee = assignee
		res.Changed = append(res.Changed, "assignee")
	}
	if setSection {
		name := strings.TrimSpace(section)
		if name == "" {
			return nil, &Error{
				Code:    CodeNothingToDo,
				Message: "kein Abschnittsname angegeben",
				Hint:    "etwa `--section Beschreibung`",
			}
		}
		if strings.ContainsAny(name, "\n#") {
			return nil, &Error{
				Code:    CodeNothingToDo,
				Message: fmt.Sprintf("der Abschnittsname %q enthält eine Raute oder einen Zeilenumbruch", name),
				Hint:    "der Name steht hinter `## ` in einer Zeile",
			}
		}
		t.SetSection(name, text)
		res.Changed = append(res.Changed, name)
	}

	if t.State != cur.State {
		res.Drift = fmt.Sprintf("frontmatter steht auf %q, das Log auf %q — die Prosa wird trotzdem geschrieben",
			t.State, cur.State)
	}
	if err := t.Save(); err != nil {
		return nil, err
	}
	res.Title, res.Path, res.Sections = t.Title, t.Path, task.Sections(t.Body)
	return res, nil
}
