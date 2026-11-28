package engine

import (
	"fmt"
	"sort"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/projection"
	"github.com/meander-ai/gewerk/internal/task"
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
	// Cached sagt, dass die Zeile `state` in der Datei ergänzt wurde, weil
	// sie fehlte. Die einzige Änderung, die dieses Kommando an einer Datei
	// vornimmt — ohne sie stünde die Karte sofort als Abweichung da.
	Cached bool `json:"cached,omitempty"`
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
	files, broken := p.taskFiles()
	// Eine Datei mit doppelter Kennung wird nicht aufgenommen. `taskFiles`
	// behält die erste von beiden — eine zu wählen wäre genau die
	// Entscheidung, die laut ADR 0019 kein Kommando treffen kann.
	doppelt := map[string]bool{}
	for _, f := range broken {
		if f.Kind == DriftAmbiguous {
			doppelt[f.Task] = true
		}
	}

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
		if doppelt[id] {
			return nil, &Error{
				Code:    CodeTaskExists,
				Message: fmt.Sprintf("zu task %s tragen zwei Dateien dieselbe Kennung", id),
				Hint:    "welche gilt, kann nur der Autor sagen — eine der beiden muss weg oder eine andere Kennung tragen",
			}
		}
		ids = []string{id}
	} else {
		for fid := range files {
			if _, inLog := board.Task(fid); inLog || doppelt[fid] {
				continue
			}
			ids = append(ids, fid)
		}
		sort.Slice(ids, func(i, j int) bool { return projection.LessID(ids[i], ids[j]) })
	}

	rep := &AdoptReport{Written: write}
	for _, fid := range ids {
		c := p.candidate(files[fid])
		if c.Refused == "" && write {
			if err := p.adopt(&c, files[fid]); err != nil {
				return nil, err
			}
		}
		rep.Candidates = append(rep.Candidates, c)
	}
	// Dateien, die sich nicht lesen lassen, gehören in denselben Bericht.
	//
	// Ohne sie meldete das Kommando "keine Datei, die im Log fehlt" und endete
	// mit 0, während hundert Karten unlesbar im Verzeichnis liegen — das ist
	// die Antwort, die am teuersten falsch ist. Beim Aufnehmen eines fremden
	// Boards ist ein unbekanntes Feld im Frontmatter der Normalfall, nicht
	// die Ausnahme (Invariante 1 lässt es nur unter `meta:` zu).
	if id == "" {
		for _, f := range broken {
			rep.Candidates = append(rep.Candidates, AdoptCandidate{
				Task: f.Task, Path: f.Path, Refused: brokenReason(f),
			})
		}
	}
	return rep, nil
}

// brokenReason formuliert, warum eine Datei nicht ins Log kann.
func brokenReason(f Finding) string {
	switch f.Kind {
	case DriftAmbiguous:
		return "doppelte Kennung — " + f.Detail
	default:
		return "die Datei lädt nicht: " + f.Detail
	}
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
		return c
	}
	// Der Dateiname muss die Kennung tragen.
	//
	// Das ist keine Kosmetik: die Zustandsmaschine sucht die Datei zu einer
	// Aufgabe über den Dateinamen (`task.Find`), dieses Kommando liest die
	// Kennung aus dem Frontmatter. Weichen beide voneinander ab, ist die
	// Aufgabe im Log und ihre Datei für jeden Zug unerreichbar: `task
	// advance` liefe durch, ohne das Frontmatter nachzuziehen, und jeder
	// `reconcile` danach fände eine Abweichung, die niemand verursacht hat.
	if paths := task.Paths(p.TasksDir(), t.ID); len(paths) != 1 || paths[0] != t.Path {
		c.Refused = fmt.Sprintf("der Dateiname trägt die Kennung %s nicht; so findet die Zustandsmaschine die Datei nicht (erwartet: %s-<slug>.md)",
			t.ID, t.ID)
	}
	return c
}

// adopt schreibt das Ereignis und bringt den Frontmatter-Cache in Deckung.
//
// Angefasst wird höchstens die Zeile `state`, und nur wenn sie fehlt oder
// etwas anderes sagt als das gerade geschriebene Ereignis. Ohne das stünde
// eine Karte ohne `state` ab dem ersten Augenblick als Abweichung da, und ein
// Import von hundert Karten zählte als hundertmal "am Prozess vorbei" (§6).
// Die Prosa und der `meta:`-Block bleiben unberührt (Invariante 1).
func (p *Project) adopt(c *AdoptCandidate, t *task.Task) error {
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
	if t.State == c.State {
		return nil
	}
	front, body, err := task.LoadFront(t.Path)
	if err != nil {
		return err
	}
	if err := front.Set("state", c.State); err != nil {
		return err
	}
	if err := task.WriteFront(t.Path, front, body); err != nil {
		return err
	}
	c.Cached = true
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
