package projection

import (
	"testing"

	"github.com/meander-ai/gewerk/internal/event"
)

func sub(id string) []event.Rel {
	return []event.Rel{{Object: event.TaskObj(id), Qualifier: "subject"}}
}

func TestFaltung(t *testing.T) {
	b := Project([]event.Event{
		{Type: event.TypeTaskCreated, Time: "t0", Attrs: map[string]any{"title": "OAuth", "state": "backlog"}, Rel: sub("104")},
		{Type: event.TypeTaskMoved, Time: "t1", Attrs: map[string]any{"from": "backlog", "to": "ready"}, Rel: sub("104")},
		{Type: event.TypeTaskMoved, Time: "t2", Attrs: map[string]any{"from": "ready", "to": "doing"}, Rel: sub("104")},
	})
	got, ok := b.Task("104")
	if !ok {
		t.Fatal("104 fehlt in der Projektion")
	}
	if got.State != "doing" {
		t.Fatalf("State = %q, erwartet doing", got.State)
	}
	if got.Title != "OAuth" {
		t.Fatalf("Title = %q", got.Title)
	}
	if got.Moves != 2 {
		t.Fatalf("Moves = %d, erwartet 2", got.Moves)
	}
	if got.Updated != "t2" {
		t.Fatalf("Updated = %q, erwartet t2", got.Updated)
	}
}

// TestNurSubjectZaehlt prüft §4.5: Divergenz wird beim Schreiben nicht
// aufgelöst, ein Run darf mehrere Tasks berühren. Für den Board-Zustand zählt
// deshalb ausschließlich der Qualifier `subject` — `charged_to` etwa darf den
// Zustand einer anderen Aufgabe nicht verändern.
func TestNurSubjectZaehlt(t *testing.T) {
	b := Project([]event.Event{
		{Type: event.TypeTaskCreated, Attrs: map[string]any{"state": "backlog"}, Rel: sub("104")},
		{Type: event.TypeTaskMoved, Attrs: map[string]any{"to": "done"}, Rel: []event.Rel{
			{Object: event.TaskObj("104"), Qualifier: "charged_to"},
			{Object: event.RunObj("3c1"), Qualifier: "emitted_by"},
		}},
	})
	got, _ := b.Task("104")
	if got.State != "backlog" {
		t.Fatalf("State = %q — ein Event ohne subject-Relation hat den Zustand verändert", got.State)
	}
}

// TestUnbekannteTypenWerdenUebersprungen: ein älterer Client muss ein neueres
// Log lesen können, ohne zu scheitern.
func TestUnbekannteTypenWerdenUebersprungen(t *testing.T) {
	b := Project([]event.Event{
		{Type: event.TypeTaskCreated, Attrs: map[string]any{"state": "backlog"}, Rel: sub("104")},
		{Type: "llm_request", Attrs: map[string]any{"input": 1204}, Rel: sub("104")},
		{Type: event.TypeTaskMoved, Attrs: map[string]any{"to": "ready"}, Rel: sub("104")},
	})
	got, _ := b.Task("104")
	if got.State != "ready" {
		t.Fatalf("State = %q, erwartet ready", got.State)
	}
	if got.Moves != 1 {
		t.Fatalf("Moves = %d — ein unbekannter Typ wurde mitgezählt", got.Moves)
	}
}

// TestReihenfolgeIstStabil: Go randomisiert Map-Iteration. Invariante 4 und das
// Erfolgskriterium von M2 (byte-identische Ausgabe) verlangen eine feste
// Reihenfolge überall dort, wo eine Map die Ausgabe berührt.
func TestReihenfolgeIstStabil(t *testing.T) {
	var evs []event.Event
	for _, id := range []string{"9", "104", "7", "1041", "abc", "12"} {
		evs = append(evs, event.Event{Type: event.TypeTaskCreated,
			Attrs: map[string]any{"state": "backlog"}, Rel: sub(id)})
	}
	want := []string{"7", "9", "12", "104", "1041", "abc"}
	for run := 0; run < 20; run++ {
		got := Project(evs).Tasks()
		for i := range want {
			if got[i].ID != want[i] {
				t.Fatalf("Durchlauf %d: Reihenfolge = %v, erwartet %v", run, ids(got), want)
			}
		}
	}
}

func ids(ts []*Task) []string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.ID
	}
	return out
}

func TestByState(t *testing.T) {
	b := Project([]event.Event{
		{Type: event.TypeTaskCreated, Attrs: map[string]any{"state": "backlog"}, Rel: sub("1")},
		{Type: event.TypeTaskCreated, Attrs: map[string]any{"state": "backlog"}, Rel: sub("2")},
		{Type: event.TypeTaskMoved, Attrs: map[string]any{"to": "done"}, Rel: sub("2")},
	})
	cols := b.ByState([]string{"backlog", "ready", "done"})
	if len(cols["backlog"]) != 1 || cols["backlog"][0].ID != "1" {
		t.Fatalf("backlog = %v", ids(cols["backlog"]))
	}
	if len(cols["ready"]) != 0 {
		t.Fatalf("ready darf leer sein, ist %v", ids(cols["ready"]))
	}
	if len(cols["done"]) != 1 || cols["done"][0].ID != "2" {
		t.Fatalf("done = %v", ids(cols["done"]))
	}
}

// TestApplyAufBestehendemZustand: das Falten weiterer Events auf einen
// bestehenden Zustand (Snapshot-Lesepfad) entspricht der Gesamtfaltung.
func TestApplyAufBestehendemZustand(t *testing.T) {
	a := []event.Event{
		{Type: event.TypeTaskCreated, Time: "t1", Attrs: map[string]any{"title": "A", "state": "backlog"}, Rel: sub("1")},
		{Type: event.TypeTaskMoved, Time: "t2", Attrs: map[string]any{"to": "doing"}, Rel: sub("1")},
	}
	b := []event.Event{
		{Type: event.TypeTaskMoved, Time: "t3", Attrs: map[string]any{"to": "review"}, Rel: sub("1")},
		{Type: event.TypeTaskCreated, Time: "t4", Attrs: map[string]any{"title": "B", "state": "backlog"}, Rel: sub("2")},
	}
	got := Project(a)
	got.Apply(b)
	want := Project(append(append([]event.Event{}, a...), b...))
	if len(got.Tasks()) != len(want.Tasks()) {
		t.Fatalf("Apply: %d Aufgaben, Gesamtfaltung: %d", len(got.Tasks()), len(want.Tasks()))
	}
	for i, task := range got.Tasks() {
		if *task != *want.Tasks()[i] {
			t.Fatalf("Apply Aufgabe %d = %+v, Gesamtfaltung = %+v", i, task, want.Tasks()[i])
		}
	}
}

// TestFromTasks: der serialisierte Zustand baut sich verlustfrei wieder auf;
// doppelte Kennungen sind ein Fehler.
func TestFromTasks(t *testing.T) {
	b := Project([]event.Event{
		{Type: event.TypeTaskCreated, Time: "t1", Attrs: map[string]any{"title": "A", "state": "backlog"}, Rel: sub("1")},
		{Type: event.TypeTaskMoved, Time: "t2", Attrs: map[string]any{"to": "done"}, Rel: sub("1")},
	})
	restored, err := FromTasks(b.Tasks())
	if err != nil {
		t.Fatal(err)
	}
	for i, task := range restored.Tasks() {
		if *task != *b.Tasks()[i] {
			t.Fatalf("FromTasks Aufgabe %d = %+v, Original = %+v", i, task, b.Tasks()[i])
		}
	}
	if _, err := FromTasks([]*Task{{ID: "1"}, {ID: "1"}}); err == nil {
		t.Fatal("doppelte Kennung wurde ohne Fehler akzeptiert")
	}
	if _, err := FromTasks([]*Task{{}}); err == nil {
		t.Fatal("kennunglose Aufgabe wurde ohne Fehler akzeptiert")
	}
}

// TestApplyAufNullwert: Apply ist exportiert und muss auch auf dem Nullwert
// eines Board funktionieren, statt an der nil-Map zu scheitern.
func TestApplyAufNullwert(t *testing.T) {
	var b Board
	b.Apply([]event.Event{
		{Type: event.TypeTaskCreated, Time: "t1", Attrs: map[string]any{"title": "A", "state": "backlog"}, Rel: sub("1")},
		{Type: event.TypeTaskMoved, Time: "t2", Attrs: map[string]any{"to": "done"}, Rel: sub("1")},
	})
	task, ok := b.Task("1")
	if !ok {
		t.Fatal("Apply auf Nullwert: task 1 fehlt")
	}
	if task.State != "done" || task.Moves != 1 || task.Title != "A" {
		t.Fatalf("Apply auf Nullwert: %+v", task)
	}
	if len(b.Tasks()) != 1 {
		t.Fatalf("Apply auf Nullwert: %d Aufgaben", len(b.Tasks()))
	}
}
