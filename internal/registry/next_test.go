package registry

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/projection"
	"github.com/meander-ai/gewerk/internal/prompt"
)

func board(t *testing.T, evs ...event.Event) *projection.Board {
	t.Helper()
	return projection.Project(evs)
}

func created(id, state, at string) event.Event {
	return event.Event{Type: event.TypeTaskCreated, Time: at,
		Attrs: map[string]any{"state": state},
		Rel:   []event.Rel{{Object: event.TaskObj(id), Qualifier: "subject"}}}
}

func moved(id, to, at string) event.Event {
	return event.Event{Type: event.TypeTaskMoved, Time: at,
		Attrs: map[string]any{"to": to},
		Rel:   []event.Rel{{Object: event.TaskObj(id), Qualifier: "subject"}}}
}

// cfg baut ein Board, in dem dev aus `ready` und aus `doing` heraus handelt.
func cfg(t *testing.T) *config.Config {
	t.Helper()
	return &config.Config{
		Board: config.Board{States: []string{"backlog", "ready", "doing", "review"}},
		Transitions: []config.Transition{
			{From: "backlog", To: "ready"},
			{From: "ready", To: "doing", Assign: "dev"},
			{From: "ready", To: "design", Assign: "analyst"},
			{From: "doing", To: "review", Assign: "dev"},
		},
	}
}

// TestAelteste ist die Auswahlregel: die am längsten wartende Aufgabe.
func TestAelteste(t *testing.T) {
	b := board(t,
		created("300", "ready", "t1"),
		created("7", "ready", "t2"),
		created("104", "ready", "t3"),
	)
	got := pickNext(b, cfg(t), "dev")
	if got == nil || got.ID != "300" {
		t.Fatalf("gewählt = %v, erwartet 300 (wartet am längsten)", got)
	}
}

// TestGleichstandNachKennung: zwei Aufgaben können im selben Ereignisstapel in
// dieselbe Spalte gekommen sein. Ohne zweites Kriterium hinge die Antwort
// daran, in welcher Reihenfolge die Projektion sie gerade liefert.
func TestGleichstandNachKennung(t *testing.T) {
	evs := []event.Event{
		created("300", "ready", "t1"),
		created("7", "ready", "t1"),
		created("104", "ready", "t1"),
	}
	for i := 0; i < 30; i++ {
		got := pickNext(board(t, evs...), cfg(t), "dev")
		if got == nil || got.ID != "7" {
			t.Fatalf("Durchlauf %d: gewählt = %v, erwartet 7 (kleinste Kennung)", i, got)
		}
	}
}

// TestNurEigeneSpalten: eine Aufgabe gehört einer Rolle, wenn aus ihrer Spalte
// eine dieser Rolle zugewiesene Kante führt.
func TestNurEigeneSpalten(t *testing.T) {
	b := board(t,
		created("1", "backlog", "t1"), // backlog: keine assign-Kante
		created("2", "ready", "t2"),
		created("3", "review", "t3"), // aus review führt keine dev-Kante
	)
	got := pickNext(b, cfg(t), "dev")
	if got == nil || got.ID != "2" {
		t.Fatalf("gewählt = %v, erwartet 2", got)
	}
	if got := pickNext(b, cfg(t), "reviewer"); got != nil {
		t.Fatalf("für eine Rolle ohne Kanten wurde %v gewählt", got)
	}
}

// TestMehrereRollenProSpalte: aus `ready` handeln dev und analyst. Das ist
// nicht mehrdeutig, sondern Arbeit für beide.
func TestMehrereRollenProSpalte(t *testing.T) {
	c := cfg(t)
	b := board(t, created("1", "ready", "t1"))
	for _, role := range []string{"dev", "analyst"} {
		if got := pickNext(b, c, role); got == nil || got.ID != "1" {
			t.Fatalf("Rolle %q sieht die Aufgabe nicht", role)
		}
	}
	if !c.RoleActsIn("ready", "dev") || !c.RoleActsIn("ready", "analyst") {
		t.Fatal("RoleActsIn widerspricht der Auswahl")
	}
}

// TestBewegungAendertZustaendigkeit: nach dem Zug gehört die Aufgabe der
// Rolle, die aus der neuen Spalte heraus handelt.
func TestBewegungAendertZustaendigkeit(t *testing.T) {
	c := cfg(t)
	b := board(t, created("1", "ready", "t1"), moved("1", "review", "t2"))
	if got := pickNext(b, c, "dev"); got != nil {
		t.Fatalf("dev sieht in review noch %v", got)
	}
}

func TestStatesFor(t *testing.T) {
	c := cfg(t)
	if got := strings.Join(c.StatesFor("dev"), ","); got != "ready,doing" {
		t.Fatalf("StatesFor(dev) = %q", got)
	}
	if got := c.StatesFor("niemand"); len(got) != 0 {
		t.Fatalf("StatesFor(niemand) = %v", got)
	}
}

func TestNextViewKontextfeldFolgtDemFormat(t *testing.T) {
	for _, format := range []string{"", prompt.FormatMarkdown} {
		raw, err := json.Marshal(NextView{ContextFormat: format})
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		if _, ok := fields["context"]; !ok {
			t.Errorf("Markdown-Format %q verlor context: %s", format, raw)
		}
	}
	raw, err := json.Marshal(NextView{
		ContextFormat: prompt.FormatMessages,
		Messages:      []prompt.Message{{Role: prompt.RoleUser, Content: "Aufgabe", Kind: prompt.KindAuftrag}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["context"]; ok {
		t.Fatalf("Messages enthalten zusätzlich context: %s", raw)
	}
}
