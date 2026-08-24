package ocel

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/easyt1ger/gewerk/internal/event"
)

func sub(id string) []event.Rel {
	return []event.Rel{{Object: event.TaskObj(id), Qualifier: "subject"}}
}

func sample() []event.Event {
	return []event.Event{
		{ID: "e1", Type: event.TypeTaskCreated, Time: "2026-08-01T10:00:00.000Z",
			Attrs: map[string]any{"title": "OAuth", "state": "backlog"}, Rel: sub("104")},
		{ID: "e2", Type: event.TypeTaskMoved, Time: "2026-08-01T11:00:00.000Z",
			Attrs: map[string]any{"from": "backlog", "to": "ready"}, Rel: sub("104")},
		{ID: "e3", Type: event.TypeTaskMoved, Time: "2026-08-01T12:00:00.000Z",
			Attrs: map[string]any{"from": "ready", "to": "doing", "assign": "dev"},
			Rel:   append(sub("104"), event.Rel{Object: event.RoleObj("dev"), Qualifier: "assigned_to"})},
		{ID: "e4", Type: event.TypeLLMRequest, Time: "2026-08-01T12:30:00.000Z",
			Attrs: map[string]any{"model": "m", "input": 1000, "cache_read": 5},
			Rel: []event.Rel{
				{Object: event.RunObj("r1"), Qualifier: "emitted_by"},
				{Object: event.TaskObj("104"), Qualifier: "charged_to"},
				{Object: event.RoleObj("dev"), Qualifier: "acting_as"},
			}},
	}
}

func objectOf(t *testing.T, log *Log, id string) Object {
	t.Helper()
	for _, o := range log.Objects {
		if o.ID == id {
			return o
		}
	}
	t.Fatalf("kein Objekt %q", id)
	return Object{}
}

// TestSpaltenGeschichte ist der Grund, warum §4.4 die Board-Spalte als
// zeitveränderliches Attribut modelliert: "Nur so ist auswertbar, welche
// Spalte war beim Request aktiv." Im Export muss das erhalten bleiben.
func TestSpaltenGeschichte(t *testing.T) {
	log := Project(sample())
	task := objectOf(t, log, "task-104")

	var states []string
	for _, a := range task.Attributes {
		if a.Name == "state" {
			states = append(states, a.Time+"="+a.Value.(string))
		}
	}
	want := []string{
		Epoch + "=backlog",
		"2026-08-01T11:00:00.000Z=ready",
		"2026-08-01T12:00:00.000Z=doing",
	}
	if strings.Join(states, " ") != strings.Join(want, " ") {
		t.Fatalf("Geschichte = %v\n  erwartet   %v", states, want)
	}
	// Der Anfangswert trägt den Epochenstempel, wie die Spezifikation es
	// für "initial values" vorschreibt.
	if task.Attributes[0].Time != Epoch {
		t.Fatalf("Anfangswert bei %q statt der Epoche", task.Attributes[0].Time)
	}
}

func TestObjekttypenAusDemPraefix(t *testing.T) {
	log := Project(sample())
	got := map[string]bool{}
	for _, o := range log.Objects {
		got[o.Type] = true
	}
	for _, want := range []string{"task", "role", "run"} {
		if !got[want] {
			t.Errorf("Objekttyp %q fehlt", want)
		}
	}
}

// TestBeziehungenBehaltenIhrenQualifier: §4.4 nennt Qualifier
// bedeutungstragend ("charged_to vs. subject löst später Divergenz auf").
// Gingen sie im Export verloren, wäre er wertlos.
func TestBeziehungenBehaltenIhrenQualifier(t *testing.T) {
	log := Project(sample())
	var e4 Event
	for _, e := range log.Events {
		if e.ID == "e4" {
			e4 = e
		}
	}
	got := map[string]string{}
	for _, r := range e4.Relationships {
		got[r.Qualifier] = r.ObjectID
	}
	for q, want := range map[string]string{
		"emitted_by": "run-r1", "charged_to": "task-104", "acting_as": "role-dev",
	} {
		if got[q] != want {
			t.Errorf("%s = %q, erwartet %q", q, got[q], want)
		}
	}
}

// TestTypenWerdenAusDenWertenErschlossen: die Spezifikation lässt string,
// time, integer, float und boolean zu.
func TestTypenWerdenAusDenWertenErschlossen(t *testing.T) {
	log := Project(sample())
	var llm Type
	for _, tt := range log.EventTypes {
		if tt.Name == event.TypeLLMRequest {
			llm = tt
		}
	}
	kinds := map[string]string{}
	for _, a := range llm.Attributes {
		kinds[a.Name] = a.Type
	}
	if kinds["input"] != TypeInteger {
		t.Errorf("input = %q", kinds["input"])
	}
	if kinds["model"] != TypeString {
		t.Errorf("model = %q", kinds["model"])
	}
}

// TestGemischterTypWirdVerbreitert: trägt ein Attribut mal eine Zahl und mal
// eine Zeichenkette, muss der Typ beides fassen — sonst ginge ein Wert
// verloren.
func TestGemischterTypWirdVerbreitert(t *testing.T) {
	log := Project([]event.Event{
		{ID: "a", Type: "x", Time: "2026-08-01T10:00:00.000Z", Attrs: map[string]any{"v": 1}},
		{ID: "b", Type: "x", Time: "2026-08-01T10:00:01.000Z", Attrs: map[string]any{"v": "zwei"}},
		{ID: "c", Type: "y", Time: "2026-08-01T10:00:02.000Z", Attrs: map[string]any{"n": 1}},
		{ID: "d", Type: "y", Time: "2026-08-01T10:00:03.000Z", Attrs: map[string]any{"n": 1.5}},
	})
	kind := func(typ, attr string) string {
		for _, tt := range log.EventTypes {
			if tt.Name != typ {
				continue
			}
			for _, a := range tt.Attributes {
				if a.Name == attr {
					return a.Type
				}
			}
		}
		return ""
	}
	if got := kind("x", "v"); got != TypeString {
		t.Errorf("int+string = %q, erwartet string", got)
	}
	if got := kind("y", "n"); got != TypeFloat {
		t.Errorf("int+float = %q, erwartet float", got)
	}
}

// TestNichtSkalareWerdenNichtVerloren: die Beweisliste eines Gates ist keine
// Zahl und keine Zeichenkette.
func TestNichtSkalareWerdenNichtVerloren(t *testing.T) {
	log := Project([]event.Event{
		{ID: "a", Type: event.TypeGateEvaluated, Time: "2026-08-01T10:00:00.000Z",
			Attrs: map[string]any{"gate": "tests", "evidence": []any{"zeile eins", "zeile zwei"}}},
	})
	for _, a := range log.Events[0].Attributes {
		if a.Name != "evidence" {
			continue
		}
		s, ok := a.Value.(string)
		if !ok || !strings.Contains(s, "zeile eins") {
			t.Fatalf("evidence = %#v", a.Value)
		}
		return
	}
	t.Fatal("evidence fehlt im Export")
}

func TestOhneZeitstempelWirdGezaehlt(t *testing.T) {
	log := Project([]event.Event{
		{ID: "a", Type: "x", Time: "krumm"},
		{ID: "b", Type: "x", Time: "2026-08-01T10:00:00.000Z"},
	})
	if log.Skipped != 1 {
		t.Fatalf("Skipped = %d", log.Skipped)
	}
	if len(log.Events) != 1 {
		t.Fatalf("%d Ereignisse", len(log.Events))
	}
}

// TestReinUndWiederholbar: gleiche Ereignisse, gleicher Export.
func TestReinUndWiederholbar(t *testing.T) {
	evs := sample()
	first, err := json.Marshal(Project(evs))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 30; i++ {
		again, err := json.Marshal(Project(evs))
		if err != nil {
			t.Fatal(err)
		}
		if string(again) != string(first) {
			t.Fatalf("Durchlauf %d weicht ab", i)
		}
	}
}
