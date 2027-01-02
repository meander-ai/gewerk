// Package projection berechnet den Board-Zustand aus dem Event-Log.
//
// HANDOVER.md §2, Invariante 2: der Board-Zustand ist eine Projektion über dem
// Log; der `state` im Frontmatter ist nur ein Cache.
//
// Das ist der Grund, warum dieses Paket existiert und nicht erst später
// dazukommt: Wer Zustandsübergänge prüft, indem er das Frontmatter liest, hat
// eine Zustandsmaschine mit Prüfprotokoll gebaut — nicht ein System, in dem das
// Log die Wahrheit ist. `task move` liest den Ist-Zustand ausschließlich hier.
package projection

import (
	"fmt"
	"sort"

	"github.com/meander-ai/gewerk/internal/event"
)

// Version ist die Semantikversion dieser Projektion. Sie steht in jedem
// Board-Snapshot (internal/snapshot, ADR 0031): ändert sich die Faltung
// unten, wird die Version erhöht, und Snapshots älterer Semantik fallen auf
// die volle Rohlog-Projektion zurück, statt still falsche Zustände zu
// liefern.
const Version = 1

// Task ist der projizierte Zustand einer Aufgabe.
type Task struct {
	ID      string `json:"id"`
	Title   string `json:"title,omitempty"`
	State   string `json:"state"`
	Updated string `json:"updated"`
	// Moves zählt die Übergänge; erste brauchbare Prozesskennzahl und
	// nützlich, um Zyklen im Board sichtbar zu machen.
	Moves int `json:"moves"`
	// Assignee ist die Default-Rolle aus dem Frontmatter (ADR 0038) — wie
	// der Titel Datei-Wissen, kein Log-Zustand; showBoard reicht ihn nach.
	Assignee string `json:"assignee,omitempty"`
}

// Board ist der projizierte Gesamtzustand.
type Board struct {
	tasks map[string]*Task
}

// Project faltet das Log zum Board. Reine Funktion: gleiche Events, gleiches
// Ergebnis. Unbekannte Event-Typen werden übersprungen, damit ein älterer
// Client ein neueres Log lesen kann, ohne zu scheitern.
func Project(events []event.Event) *Board {
	b := &Board{tasks: map[string]*Task{}}
	b.Apply(events)
	return b
}

// Apply faltet weitere Events auf einen bestehenden Board-Zustand. Der
// Snapshot-Lesepfad (ADR 0031) baut damit auf dem serialisierten Zustand
// auf, statt den gelesenen Präfix erneut zu falten; die Faltungsregeln
// selbst stehen genau einmal hier. Apply funktioniert auch auf dem Nullwert
// eines Board.
func (b *Board) Apply(events []event.Event) {
	if b.tasks == nil {
		b.tasks = map[string]*Task{}
	}
	for _, ev := range events {
		id := subjectTask(ev)
		if id == "" {
			continue
		}
		switch ev.Type {
		case event.TypeTaskCreated:
			t := b.ensure(id)
			t.Title = attrString(ev, "title")
			t.State = attrString(ev, "state")
			t.Updated = ev.Time
		case event.TypeTaskMoved:
			t := b.ensure(id)
			t.State = attrString(ev, "to")
			t.Updated = ev.Time
			t.Moves++
		}
	}
}

// FromTasks baut einen Board-Zustand aus serialisierten Aufgaben wieder auf,
// wie sie ein Snapshot ablegt. Doppelte oder kennungslose Einträge sind ein
// Fehler: ein solcher Snapshot wird vom Leser verworfen, statt still
// akzeptiert zu werden.
func FromTasks(tasks []*Task) (*Board, error) {
	b := &Board{tasks: map[string]*Task{}}
	for _, t := range tasks {
		if t == nil || t.ID == "" {
			return nil, fmt.Errorf("aufgabe ohne kennung im snapshot")
		}
		if _, ok := b.tasks[t.ID]; ok {
			return nil, fmt.Errorf("task %s ist im snapshot doppelt", t.ID)
		}
		cp := *t
		b.tasks[t.ID] = &cp
	}
	return b, nil
}

func (b *Board) ensure(id string) *Task {
	if t, ok := b.tasks[id]; ok {
		return t
	}
	t := &Task{ID: id}
	b.tasks[id] = t
	return t
}

// Task liefert den projizierten Zustand einer Aufgabe.
func (b *Board) Task(id string) (*Task, bool) {
	t, ok := b.tasks[id]
	return t, ok
}

// Drop entfernt eine Aufgabe aus der Sicht.
//
// Gebraucht beim Suchen der nächsten Aufgabe: eine Perspektive, die schon
// geliefert hat, soll übersprungen werden, ohne dass die Auswahlregel davon
// wissen muss.
func (b *Board) Drop(id string) { delete(b.tasks, id) }

// Tasks liefert alle Aufgaben, nach ID sortiert.
//
// Die Sortierung ist nicht kosmetisch: Go randomisiert die Iteration über
// Maps, und Invariante 4 sowie das Erfolgskriterium von M2 (byte-identische
// Ausgabe) verlangen eine feste Reihenfolge überall dort, wo eine Map die
// Ausgabe berührt.
func (b *Board) Tasks() []*Task {
	out := make([]*Task, 0, len(b.tasks))
	for _, t := range b.tasks {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return lessID(out[i].ID, out[j].ID) })
	return out
}

// ByState gruppiert die Aufgaben. Die Spaltenreihenfolge gibt der Aufrufer
// vor (die Config), nicht die Map.
func (b *Board) ByState(states []string) map[string][]*Task {
	out := map[string][]*Task{}
	for _, s := range states {
		out[s] = nil
	}
	for _, t := range b.Tasks() {
		out[t.State] = append(out[t.State], t)
	}
	return out
}

// subjectTask findet das Task-Objekt, um das es in diesem Event geht.
//
// §4.5 warnt ausdrücklich davor, Divergenz beim Schreiben aufzulösen: ein Run
// darf mehrere Tasks berühren. Für die Board-Projektion zählt darum nur die
// Relation mit dem Qualifier `subject`, nicht etwa `charged_to`.
func subjectTask(ev event.Event) string {
	for _, r := range ev.Rel {
		if r.Qualifier == "subject" && len(r.Object) > 5 && r.Object[:5] == "task-" {
			return r.Object[5:]
		}
	}
	return ""
}

func attrString(ev event.Event, key string) string {
	if ev.Attrs == nil {
		return ""
	}
	if v, ok := ev.Attrs[key].(string); ok {
		return v
	}
	return ""
}

// LessID ist die Ordnung, in der Aufgaben überall aufgezählt werden.
//
// Exportiert, weil nicht jede Liste von Aufgaben aus der Projektion kommt:
// `reconcile` zählt auch Dateien auf, die im Log nicht stehen, und zwei
// Ordnungen in einem Bericht wären eine Ordnung zu viel.
func LessID(a, b string) bool { return lessID(a, b) }

// lessID sortiert IDs numerisch, wo sie mit einer Zahl beginnen ("104" vor
// "1041", aber auch "9" vor "104"), sonst lexikografisch.
func lessID(a, b string) bool {
	na, oka := leadingNum(a)
	nb, okb := leadingNum(b)
	if oka && okb && na != nb {
		return na < nb
	}
	return a < b
}

func leadingNum(s string) (int, bool) {
	n, i := 0, 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		n = n*10 + int(s[i]-'0')
		i++
	}
	return n, i > 0
}
