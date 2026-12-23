package engine

// Spalten hinzufügen und entfernen.
//
// Die Config ist der Vertrag, das Log ist die Wahrheit — eine Spalte zu
// entfernen berührt beides. Wird nur die Config angefasst, bleiben Aufgaben in
// einem Zustand zurück, den das Board nicht mehr kennt: sie verschwinden aus
// `board show`, lassen sich aber auch nicht mehr bewegen, weil aus einer
// unbekannten Spalte keine Kante führt. Genau das verhindert dieses Stück
// Code — und wo es doch geschehen ist (jemand hat die Datei von Hand
// bearbeitet), macht es den Fall sichtbar statt ihn zu verschlucken.

import (
	"fmt"
	"os"
	"sort"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/projection"
	"github.com/meander-ai/gewerk/internal/projectlock"
	"github.com/meander-ai/gewerk/internal/task"
)

// BoardChange ist das Ergebnis von `board add` und `board remove`.
type BoardChange struct {
	Op     string   `json:"op"`
	State  string   `json:"state"`
	States []string `json:"states"`

	Added    []string `json:"added,omitempty"`
	Removed  []string `json:"removed,omitempty"`
	Warnings []string `json:"warnings,omitempty"`

	// Moved nennt die Aufgaben, die mitziehen mussten.
	Moved []MovedTask `json:"moved,omitempty"`
	// Recovered nennt Aufgaben, die durch die neue Spalte wieder auf dem
	// Board erscheinen — sie standen in einem Zustand, den es nicht gab.
	Recovered []string `json:"recovered,omitempty"`

	// Path ist die geschriebene Datei; leer, wenn die Config unverändert blieb.
	Path string `json:"path,omitempty"`
}

// MovedTask ist ein Zug, den die Spaltenänderung ausgelöst hat.
type MovedTask struct {
	Task string `json:"task"`
	From string `json:"from"`
	To   string `json:"to"`
}

// Stranded findet Aufgaben in Spalten, die es nicht mehr gibt.
//
// Gelesen wird aus derselben Gruppierung, aus der auch das Board entsteht:
// ByState legt für jede Config-Spalte einen Eintrag an und hängt darüber
// hinaus alles ein, was das Log kennt. Was übrig bleibt, ist gestrandet — die
// Zahl kann damit nicht von dem abweichen, was `board show` anzeigt.
func Stranded(board *projection.Board, cfg *config.Config) []StrandedColumn {
	grouped := board.ByState(cfg.Board.States)
	var out []StrandedColumn
	for state, tasks := range grouped {
		if len(tasks) == 0 || cfg.HasState(state) {
			continue
		}
		out = append(out, StrandedColumn{State: state, Tasks: tasks})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].State < out[j].State })
	return out
}

// StrandedColumn ist eine Spalte, die nur noch im Log existiert.
type StrandedColumn struct {
	State string             `json:"state"`
	Tasks []*projection.Task `json:"tasks"`
}

// AddState fügt eine Spalte ein.
func (p *Project) AddState(name, after, before string) (*BoardChange, error) {
	next, ch, err := p.Config.WithState(name, after, before)
	if err != nil {
		return nil, &Error{
			Code:    CodeConfigInvalid,
			Message: err.Error(),
			Hint:    "board.states und transitions stehen in " + config.Path(p.Root),
		}
	}
	res := &BoardChange{Op: "add", State: ch.State, States: ch.States,
		Added: ch.Added, Removed: ch.Removed, Warnings: ch.Warnings}

	// Stand die Spalte vorher nur im Log, kommen ihre Aufgaben mit ihr zurück.
	board, err := p.Board()
	if err != nil {
		return nil, err
	}
	for _, t := range board.Tasks() {
		if t.State == ch.State {
			res.Recovered = append(res.Recovered, t.ID)
		}
	}

	if err := next.Save(p.Root, "board", "transitions"); err != nil {
		return nil, err
	}
	p.Config = next
	res.Path = config.Path(p.Root)
	return res, nil
}

// RemoveState entfernt eine Spalte und räumt ihre Aufgaben ab.
//
// Zwei Fälle, ein Kommando. Steht die Spalte in der Config, wird sie
// herausgenommen und ihre Kanten überbrückt. Steht sie dort nicht mehr, aber
// Aufgaben stehen darin, ist das die Reparatur des von Hand entstandenen
// Schadens: die Config bleibt, wie sie ist, und nur die Aufgaben ziehen um.
//
// Reihenfolge: erst prüfen, ob die neue Config lädt, dann die Aufgaben
// bewegen, zuletzt schreiben. Bricht es dazwischen ab, stehen die Aufgaben
// bereits im Ziel und die Spalte ist noch da — ein erneuter Aufruf räumt das
// auf. Andersherum wären sie gestrandet, also genau in dem Zustand, den dieses
// Kommando beseitigen soll.
func (p *Project) RemoveState(name, to string, actor Actor) (*BoardChange, error) {
	board, err := p.Board()
	if err != nil {
		return nil, err
	}

	next, ch := p.Config, (*config.Change)(nil)
	inConfig := p.Config.HasState(name)
	if inConfig {
		next, ch, err = p.Config.WithoutState(name)
		if err != nil {
			return nil, &Error{
				Code:    CodeConfigInvalid,
				Message: err.Error(),
				Hint:    "board.states und transitions stehen in " + config.Path(p.Root),
			}
		}
	}

	var residents []*projection.Task
	for _, t := range board.Tasks() {
		if t.State == name {
			residents = append(residents, t)
		}
	}
	if !inConfig && len(residents) == 0 {
		return nil, &Error{
			Code:    CodeNoSuchState,
			Message: fmt.Sprintf("%q ist keine Spalte dieses Boards, und es stehen auch keine Aufgaben darin", name),
			Hint:    "board.states in " + config.Path(p.Root) + " nennt die Spalten",
		}
	}

	res := &BoardChange{Op: "remove", State: name, States: next.Board.States}
	if ch != nil {
		res.Added, res.Removed, res.Warnings = ch.Added, ch.Removed, ch.Warnings
	}

	if len(residents) > 0 {
		if to == "" {
			return nil, &Error{
				Code: CodeStateNotEmpty,
				Message: fmt.Sprintf("in %q %s (%s)",
					name, plural(len(residents)), joinIDs(residents)),
				AllowedNext: next.Board.States,
				Hint:        fmt.Sprintf("`--to <spalte>` sagt, wohin sie sollen; ohne das bliebe %q im Log zurück", name),
			}
		}
		if !next.HasState(to) {
			return nil, &Error{
				Code:        CodeNoSuchState,
				Message:     fmt.Sprintf("%q ist keine Spalte des Boards, das nach dieser Änderung bleibt", to),
				AllowedNext: next.Board.States,
				Hint:        "eines der Ziele aus allowed_next wählen",
			}
		}
		for _, t := range residents {
			if err := p.relocate(t, name, to, actor); err != nil {
				return nil, err
			}
			res.Moved = append(res.Moved, MovedTask{Task: t.ID, From: name, To: to})
		}
	}

	if inConfig {
		if err := next.Save(p.Root, "board", "transitions"); err != nil {
			return nil, err
		}
		p.Config = next
		res.Path = config.Path(p.Root)
	}
	return res, nil
}

// relocate bewegt eine Aufgabe aus einer verschwindenden Spalte.
//
// Das geht bewusst nicht durch Move(): es gibt keine Kante, über die dieser Zug
// liefe, und darum auch keine Gates, die etwas zu prüfen hätten. Was bleibt,
// ist die Invariante — erst das Ereignis, dann der Frontmatter-Cache.
func (p *Project) relocate(t *projection.Task, from, to string, actor Actor) error {
	attrs := map[string]any{
		"from": from, "to": to, "actor": actor.Name, "source": event.SourceBoardEdit,
		"note": fmt.Sprintf("Spalte %q entfernt", from),
	}
	run, runRel := currentRunMove()
	if run != "" {
		attrs["run"] = run
	}
	rel := relFor(t.ID, actor)
	rel = append(rel, runRel...)
	err := func() error {
		unlock, lockErr := projectlock.LockState(p.Root)
		if lockErr != nil {
			return lockErr
		}
		defer unlock()
		// Read-Check-Write unter der Sperre: der Resident-Stand kam aus
		// RemoveState vor der Sperre. Ein paralleler Zug oder eine parallele
		// Spaltenänderung kann die Aufgabe bereits aus `from` heraus bewegt
		// haben; ohne diese Prüfung stünde ein veraltetes task_moved im Log.
		board, boardErr := p.Board()
		if boardErr != nil {
			return boardErr
		}
		cur, ok := board.Task(t.ID)
		if !ok || cur.State != from {
			return &Error{
				Code:    CodeStateChanged,
				Message: fmt.Sprintf("task %s steht nicht mehr in %q", t.ID, from),
				Hint:    "die Spaltenänderung erneut anstoßen",
			}
		}
		_, appendErr := p.Events.Append(event.TypeTaskMoved, attrs, rel)
		return appendErr
	}()
	if err != nil {
		return err
	}
	f, err := task.Find(p.TasksDir(), t.ID)
	if err != nil {
		// Dieselbe Haltung wie in Move(): das Log gilt, die Datei ist ein
		// Cache. Ihr Fehlen darf den Zug nicht zurücknehmen.
		fmt.Fprintf(os.Stderr, "warnung: keine Task-Datei zu %s: %v\n", t.ID, err)
		return nil
	}
	f.State = to
	return f.Save()
}

// plural spart dem Leser das "1 Aufgaben".
func plural(n int) string {
	if n == 1 {
		return "steht 1 Aufgabe"
	}
	return fmt.Sprintf("stehen %d Aufgaben", n)
}

func joinIDs(ts []*projection.Task) string {
	out := ""
	for i, t := range ts {
		if i > 0 {
			out += ", "
		}
		if i == 3 && len(ts) > 4 {
			return out + fmt.Sprintf("und %d weitere", len(ts)-3)
		}
		out += t.ID
	}
	return out
}

// strandedHint ist die Handlungsanweisung, die zu einer verwaisten Spalte
// gehört. Beide Wege stehen darin, weil beide richtig sein können: die Spalte
// war ein Versehen, oder sie sollte wirklich weg.
func strandedHint(state string) string {
	return fmt.Sprintf("`%s board add %s` holt die Spalte zurück, `%s board remove %s --to <spalte>` räumt sie ab",
		brand.Name, state, brand.Name, state)
}
