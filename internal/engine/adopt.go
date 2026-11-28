package engine

import (
	"fmt"
	"sort"

	"github.com/easyt1ger/gewerk/internal/brand"
	"github.com/easyt1ger/gewerk/internal/event"
	"github.com/easyt1ger/gewerk/internal/projection"
	"github.com/easyt1ger/gewerk/internal/task"
)

// AdoptCandidate ist eine Datei, die im Log noch nicht steht.
type AdoptCandidate struct {
	Task  string `json:"task"`
	Title string `json:"title,omitempty"`
	// State ist die Spalte, in der die Datei die Aufgabe sieht. Ohne Angabe
	// im Frontmatter: der Startzustand.
	State string `json:"state"`
	Path  string `json:"path"`
	// Event ist gesetzt, wenn aufgenommen wurde.
	Event string `json:"event,omitempty"`
	// Refused sagt, warum es nicht geht.
	Refused string `json:"refused,omitempty"`
}

// AdoptReport ist die Antwort von `task adopt`.
type AdoptReport struct {
	Candidates []AdoptCandidate `json:"candidates"`
	Written    bool             `json:"written"`
}

// Adopted zählt die aufgenommenen Dateien.
func (r *AdoptReport) Adopted() int {
	n := 0
	for _, c := range r.Candidates {
		if c.Event != "" {
			n++
		}
	}
	return n
}

// Refused zählt die abgelehnten.
func (r *AdoptReport) Refused() int {
	n := 0
	for _, c := range r.Candidates {
		if c.Refused != "" {
			n++
		}
	}
	return n
}

// Adopt nimmt vorhandene Task-Dateien ins Log auf, ohne sie anzufassen.
//
// Das ist die Lücke, die ADR 0019 offen ließ und ADR 0021 schließt: eine Datei
// ohne Eintrag im Log war nicht benutzbar. `task create` legt eine *neue*
// Aufgabe an und schriebe die Datei neu — für ein Projekt, das sein Board als
// Dateien mitbringt, hieße das, die Prosa aller Karten zu verlieren.
//
// Geschrieben wird genau ein Ereignis je Datei: `task_created` mit
// `source: manual_edit`. Kein neuer Ereignistyp — die Aufgabe ist wirklich
// entstanden, und dass sie neben dem Prozess entstand, sagt `source`. Die
// Datei selbst wird nicht berührt; sie ist schon, was sie sein soll.
//
// Ohne `id` werden alle Dateien aufgenommen, die im Log fehlen. Das ist der
// Normalfall: wer ein Board mitbringt, bringt es ganz mit.
func (p *Project) Adopt(id string, write bool) (*AdoptReport, error) {
	board, err := p.Board()
	if err != nil {
		return nil, err
	}
	files, _ := p.taskFiles()

	var ids []string
	if id != "" {
		if _, inLog := board.Task(id); inLog {
			return nil, &Error{
				Code:    CodeTaskExists,
				Message: fmt.Sprintf("task %s steht schon im Log", id),
				Hint:    fmt.Sprintf("`%s task show %s` zeigt sie", brand.Name, id),
			}
		}
		if _, ok := files[id]; !ok {
			return nil, p.noFile(id)
		}
		ids = []string{id}
	} else {
		for fid := range files {
			if _, inLog := board.Task(fid); !inLog {
				ids = append(ids, fid)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return projection.LessID(ids[i], ids[j]) })
	}

	rep := &AdoptReport{Written: write}
	for _, fid := range ids {
		c := p.candidate(files[fid])
		if c.Refused == "" && write {
			if err := p.adopt(&c); err != nil {
				return nil, err
			}
		}
		rep.Candidates = append(rep.Candidates, c)
	}
	return rep, nil
}

// candidate liest aus der Datei, was ins Log geschrieben würde.
func (p *Project) candidate(t *task.Task) AdoptCandidate {
	c := AdoptCandidate{Task: t.ID, Title: t.Title, State: t.State,
		Path: relPath(p.Root, t.Path)}
	if c.Title == "" {
		c.Title = t.ID
	}
	// Eine Datei ohne `state` sagt nichts über ihre Spalte; dann gilt der
	// Anfang. Das ist die einzige Stelle, an der dieses Kommando etwas
	// annimmt, und die harmloseste Annahme, die es gibt.
	if c.State == "" {
		c.State = p.Config.Board.Start
	}
	// Eine Spalte, die das Board nicht kennt, wird nicht aufgenommen. Die
	// Aufgabe stünde sonst vom ersten Ereignis an gestrandet da — und dieses
	// Kommando soll ein Board herüberholen, nicht einen Schaden anlegen.
	if !p.Config.HasState(c.State) {
		c.Refused = fmt.Sprintf("die Datei steht auf %q, und diese Spalte gibt es im Board nicht", c.State)
	}
	return c
}

// adopt schreibt das Ereignis. Die Datei bleibt unberührt.
func (p *Project) adopt(c *AdoptCandidate) error {
	// `actor: human` wie bei `reconcile` (§6): eine Datei, die neben dem
	// Prozess entstanden ist, hat ein Mensch geschrieben. Und `source` sagt
	// genau das — die Auswertung muss unterscheiden können, was im Prozess
	// und was am Prozess geschehen ist (siehe event.SourceManualEdit).
	ev, err := p.Events.Append(event.TypeTaskCreated, map[string]any{
		"title": c.Title, "state": c.State,
		"actor": Human().Name, "source": event.SourceManualEdit,
	}, relFor(c.Task, Human()))
	if err != nil {
		return err
	}
	c.Event = ev.ID
	return nil
}

// noFile erklärt, dass es zu dieser Kennung keine lesbare Datei gibt.
func (p *Project) noFile(id string) *Error {
	if paths := task.Paths(p.TasksDir(), id); len(paths) > 0 {
		return &Error{
			Code:    CodeNoSuchTask,
			Message: fmt.Sprintf("die Datei zu task %s lädt nicht: %s", id, relPath(p.Root, paths[0])),
			Hint:    "das Frontmatter muss lesbar sein, bevor die Aufgabe ins Log kann",
		}
	}
	return &Error{
		Code:    CodeNoSuchTask,
		Message: fmt.Sprintf("zu task %s liegt keine Datei im tasks-Verzeichnis", id),
		Hint:    fmt.Sprintf("`%s task create %s <titel>` legt eine neue an", brand.Name, id),
	}
}
