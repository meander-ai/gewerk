package stats

import (
	"math"
	"testing"

	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/pricing"
)

func board() *config.Config {
	return &config.Config{
		Board: config.Board{States: []string{"backlog", "ready", "doing", "review", "done"}},
		Transitions: []config.Transition{
			{From: "backlog", To: "ready"}, {From: "ready", To: "doing"},
			{From: "doing", To: "review"}, {From: "review", To: "doing"},
			{From: "review", To: "done"},
		},
	}
}

func sub(id string) []event.Rel {
	return []event.Rel{{Object: event.TaskObj(id), Qualifier: "subject"}}
}

func created(id, state, at string) event.Event {
	return event.Event{Type: event.TypeTaskCreated, Time: at,
		Attrs: map[string]any{"state": state}, Rel: sub(id)}
}

func moved(id, from, to, at string) event.Event {
	return event.Event{Type: event.TypeTaskMoved, Time: at,
		Attrs: map[string]any{"from": from, "to": to}, Rel: sub(id)}
}

func runStarted(run, task, state, at string) event.Event {
	return event.Event{Type: event.TypeRunStarted, Time: at,
		Attrs: map[string]any{"state": state},
		Rel: []event.Rel{
			{Object: event.RunObj(run), Qualifier: "subject"},
			{Object: event.TaskObj(task), Qualifier: "works_on"},
		}}
}

func llm(run, role string, tasks []string, attrs map[string]any, at string) event.Event {
	rel := []event.Rel{
		{Object: event.RunObj(run), Qualifier: "emitted_by"},
		{Object: event.RoleObj(role), Qualifier: "acting_as"},
	}
	for _, tk := range tasks {
		rel = append(rel, event.Rel{Object: event.TaskObj(tk), Qualifier: "charged_to"})
	}
	a := map[string]any{"model": "m"}
	for k, v := range attrs {
		a[k] = v
	}
	return event.Event{Type: event.TypeLLMRequest, Time: at, Attrs: a, Rel: rel}
}

func col(t *testing.T, r Report, state string) Column {
	t.Helper()
	for _, c := range r.Columns {
		if c.State == state {
			return c
		}
	}
	t.Fatalf("keine Spalte %q", state)
	return Column{}
}

func cost(t *testing.T, r Report, role, state string) Cost {
	t.Helper()
	for _, c := range r.Cost {
		if c.Role == role && c.State == state {
			return c
		}
	}
	t.Fatalf("kein Verbrauch für %s/%s in %+v", role, state, r.Cost)
	return Cost{}
}

func priced() *pricing.Table {
	v := func(f float64) *float64 { return &f }
	return &pricing.Table{Version: "t", Currency: "USD", Per: 1000000,
		Models: map[string]pricing.Rates{"m": {
			Input: v(5.0), Output: v(25.0), CacheRead: v(0.5), CacheWrite: v(6.25)}}}
}

// TestVerweildauer: wie lange stehen Aufgaben in einer Spalte.
func TestVerweildauer(t *testing.T) {
	r := Compute([]event.Event{
		created("1", "backlog", "2026-08-01T10:00:00Z"),
		moved("1", "backlog", "ready", "2026-08-01T10:00:10Z"),
		moved("1", "ready", "doing", "2026-08-01T11:00:10Z"),
	}, board(), nil)

	if c := col(t, r, "backlog"); c.MedianDwell != 10 {
		t.Fatalf("backlog = %v s", c.MedianDwell)
	}
	if c := col(t, r, "ready"); c.MedianDwell != 3600 || c.LongestTask != "1" {
		t.Fatalf("ready = %+v", c)
	}
	// Der laufende Aufenthalt zählt als offen, nicht als Dauer null.
	c := col(t, r, "doing")
	if c.Open != 1 || c.MedianDwell != 0 {
		t.Fatalf("doing = %+v", c)
	}
}

// TestNacharbeit zählt Rückwärtsschritte — Arbeit, die noch einmal gemacht wird.
func TestNacharbeit(t *testing.T) {
	r := Compute([]event.Event{
		created("1", "doing", "t"),
		moved("1", "doing", "review", "2026-08-01T10:00:00Z"),
		moved("1", "review", "doing", "2026-08-01T11:00:00Z"),
		moved("1", "doing", "review", "2026-08-01T12:00:00Z"),
	}, board(), nil)
	if r.Rework != 1 {
		t.Fatalf("Nacharbeit = %d, erwartet 1", r.Rework)
	}
	if len(r.ReworkTasks) != 1 || r.ReworkTasks[0] != "1" {
		t.Fatalf("betroffen = %v", r.ReworkTasks)
	}
}

func TestGates(t *testing.T) {
	mk := func(pass bool, reason string) event.Event {
		return event.Event{Type: event.TypeGateEvaluated,
			Attrs: map[string]any{"gate": "tests", "pass": pass, "reason": reason}}
	}
	r := Compute([]event.Event{mk(false, "rot"), mk(true, "ok"), mk(false, "immer noch rot")}, board(), nil)
	if len(r.Gates) != 1 {
		t.Fatalf("%d Gates", len(r.Gates))
	}
	g := r.Gates[0]
	if g.Runs != 3 || g.Rejected != 2 {
		t.Fatalf("Gate = %+v", g)
	}
	if g.LastCause != "immer noch rot" {
		t.Fatalf("letzter Grund = %q", g.LastCause)
	}
}

// TestVerbrauchNachSpalteDesLaufs ist der Kern von §4.4: "Die Board-Spalte ist
// kein Objekt, sondern ein zeitveränderliches Attribut von task. Nur so ist
// auswertbar, welche Spalte beim Request aktiv war."
//
// Nutzungsereignisse werden erst *nach* dem Lauf geschrieben, und der Agent
// hat die Aufgabe da womöglich längst weiterbewegt. Zugeordnet wird deshalb
// über den auslösenden Lauf, nicht über den Zustand zum Schreibzeitpunkt.
func TestVerbrauchNachSpalteDesLaufs(t *testing.T) {
	r := Compute([]event.Event{
		created("1", "doing", "2026-08-01T10:00:00Z"),
		runStarted("r1", "1", "doing", "2026-08-01T10:00:01Z"),
		// Der Agent bewegt die Aufgabe, *bevor* die Nutzung geschrieben wird.
		moved("1", "doing", "review", "2026-08-01T10:05:00Z"),
		llm("r1", "dev", []string{"1"}, map[string]any{"input": 1000}, "2026-08-01T10:05:01Z"),
	}, board(), nil)

	if len(r.Cost) != 1 {
		t.Fatalf("Verbrauchszeilen = %+v", r.Cost)
	}
	if r.Cost[0].State != "doing" {
		t.Fatalf("Spalte = %q — zugeordnet wurde der Zustand zum Schreibzeitpunkt, nicht der des Laufs", r.Cost[0].State)
	}
}

// TestDivergenzWirdGenanntUndNichtAufgeteilt: §4.5 verlangt, die
// Aufteilungsregel erst im Analyseschritt zu wählen. Also gehört sie in die
// Ausgabe, statt dass ein Leser sie erraten muss.
func TestDivergenzWirdGenanntUndNichtAufgeteilt(t *testing.T) {
	r := Compute([]event.Event{
		created("1", "doing", "t"), created("2", "review", "t"),
		runStarted("r1", "1", "doing", "t"),
		llm("r1", "dev", []string{"1", "2"}, map[string]any{"input": 1000}, "t"),
	}, board(), nil)

	if r.Divergent != 1 {
		t.Fatalf("Divergent = %d", r.Divergent)
	}
	if r.SplitRule == "" {
		t.Fatal("die Aufteilungsregel steht nicht in der Ausgabe")
	}
	// Beide Aufgaben gehören zum selben Lauf, also derselben Spalte —
	// volle Zurechnung, nicht geteilt.
	c := cost(t, r, "dev", "doing")
	if c.Calls != 2 || c.Tokens.Input != 2000 {
		t.Fatalf("Zurechnung = %+v (voll je berührter Aufgabe erwartet)", c)
	}
}

// TestGeldNurWennJederSatzDaIst: über eine Lücke hinwegzurechnen ergäbe eine
// Zahl, die niemand prüfen kann.
func TestGeldNurWennJederSatzDaIst(t *testing.T) {
	evs := []event.Event{
		created("1", "doing", "t"),
		runStarted("r1", "1", "doing", "t"),
		llm("r1", "dev", []string{"1"},
			map[string]any{"input": 1000000, "output": 100000, "cache_read": 2000000}, "t"),
	}

	// Vollständige Tabelle: 5.00 + 2.50 + 1.00 = 8.50
	full := Compute(evs, board(), priced())
	c := cost(t, full, "dev", "doing")
	if c.Money == nil {
		t.Fatalf("kein Betrag trotz vollständiger Tabelle: %+v", c)
	}
	if got := *c.Money; got < 8.4999 || got > 8.5001 {
		t.Fatalf("Betrag = %v, erwartet 8.50", got)
	}

	// Lückenhafte Tabelle: kein Betrag, aber die fehlende Klasse benannt.
	tab := priced()
	m := tab.Models["m"]
	m.CacheRead = nil
	tab.Models["m"] = m
	partial := Compute(evs, board(), tab)
	c = cost(t, partial, "dev", "doing")
	if c.Money != nil {
		t.Fatalf("Betrag trotz fehlendem Satz: %v", *c.Money)
	}
	if len(c.Missing) != 1 || c.Missing[0] != "cache_read" {
		t.Fatalf("fehlende Sätze = %v", c.Missing)
	}
	// Die Token bleiben in jedem Fall ausgewiesen.
	if c.Tokens.CacheRead != 2000000 {
		t.Fatalf("Token verloren: %+v", c.Tokens)
	}
}

// TestTeilmengenZaehlenNichtDoppelt: reasoning steckt in output, cache_write_1h
// in cache_write. Der Anteil mit langer Vorhaltung kostet eigens.
func TestTeilmengenZaehlenNichtDoppelt(t *testing.T) {
	tab := priced()
	v := 12.5
	m := tab.Models["m"]
	m.CacheWrite1h = &v
	tab.Models["m"] = m

	r := Compute([]event.Event{
		created("1", "doing", "t"),
		runStarted("r1", "1", "doing", "t"),
		llm("r1", "dev", []string{"1"}, map[string]any{
			// 1M output, davon 400k denkend — output allein zählt: 25.00
			"output": 1000000, "reasoning": 400000,
			// 1M cache_write, davon 200k lang: 800k*6.25 + 200k*12.5 = 5.00 + 2.50
			"cache_write": 1000000, "cache_write_1h": 200000,
		}, "t"),
	}, board(), tab)

	c := cost(t, r, "dev", "doing")
	if c.Money == nil {
		t.Fatal("kein Betrag")
	}
	if got := *c.Money; got < 32.4999 || got > 32.5001 {
		t.Fatalf("Betrag = %v, erwartet 32.50 (25.00 + 5.00 + 2.50)", got)
	}
}

func TestStaffelpreisAbPromptschwelleFuerGesamtenAufruf(t *testing.T) {
	v := func(f float64) *float64 { return &f }
	tab := &pricing.Table{
		Per: 1000000,
		Models: map[string]pricing.Rates{"m": {
			Input: v(1), Output: v(2), CacheRead: v(0.1), CacheWrite: v(0.2), CacheWrite1h: v(0.4),
		}},
		Tiers: []pricing.Tier{{
			Model: "m", AbovePrompt: 100000,
			Rates: pricing.Rates{Input: v(5), Output: v(10), CacheRead: v(0.5), CacheWrite: v(1), CacheWrite1h: v(2)},
		}},
	}

	for _, tc := range []struct {
		name  string
		input int
		want  float64
	}{
		// 50000 input + 30000 cache_read + 20000 cache_write = 100000.
		// Grundpreise: .050 + .002 + .003 + .003 + .002 = .060.
		{name: "schwelle ist exklusiv", input: 50000, want: 0.060},
		// Ein Token mehr erreicht die Staffel. Sie gilt für den ganzen Aufruf:
		// .250005 + .010 + .015 + .015 + .010 = .300005.
		{name: "staffel gilt fuer den gesamten aufruf", input: 50001, want: 0.300005},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := llm("r1", "dev", nil, map[string]any{
				"input": tc.input, "output": 1000,
				"cache_read": 30000, "cache_write": 20000, "cache_write_1h": 5000,
			}, "t")
			got, missing := EventCost(e, tab)
			if len(missing) != 0 {
				t.Fatalf("fehlende Sätze: %v", missing)
			}
			if math.Abs(got-tc.want) > 1e-9 {
				t.Fatalf("Betrag = %.9f, erwartet %.9f", got, tc.want)
			}
		})
	}
}

func TestDriftUndLaeufe(t *testing.T) {
	r := Compute([]event.Event{
		{Type: event.TypeDriftDetected, Attrs: map[string]any{"cached": "done", "actual": "ready"}},
		{Type: event.TypeRunStarted, Rel: []event.Rel{{Object: event.RunObj("a"), Qualifier: "subject"}}},
		{Type: event.TypeRunFinished, Attrs: map[string]any{"ok": false}},
		{Type: event.TypeRunStarted, Rel: []event.Rel{{Object: event.RunObj("b"), Qualifier: "subject"}}},
		{Type: event.TypeRunFinished, Attrs: map[string]any{"ok": true}},
	}, board(), nil)
	if r.Drift != 1 {
		t.Fatalf("Drift = %d", r.Drift)
	}
	if r.Runs != 2 || r.RunsFailed != 1 {
		t.Fatalf("Läufe = %d, gescheitert %d", r.Runs, r.RunsFailed)
	}
}

// TestReinUndWiederholbar: dieselben Ereignisse ergeben dasselbe Ergebnis.
func TestReinUndWiederholbar(t *testing.T) {
	evs := []event.Event{
		created("1", "doing", "2026-08-01T10:00:00Z"),
		created("2", "doing", "2026-08-01T10:00:00Z"),
		runStarted("r1", "1", "doing", "t"),
		llm("r1", "dev", []string{"1", "2"}, map[string]any{"input": 10}, "t"),
		moved("1", "doing", "review", "2026-08-01T11:00:00Z"),
	}
	want := Compute(evs, board(), priced())
	for i := 0; i < 50; i++ {
		got := Compute(evs, board(), priced())
		if len(got.Cost) != len(want.Cost) || len(got.Columns) != len(want.Columns) {
			t.Fatalf("Durchlauf %d: andere Form", i)
		}
		for j := range got.Cost {
			if got.Cost[j].Role != want.Cost[j].Role || got.Cost[j].State != want.Cost[j].State {
				t.Fatalf("Durchlauf %d: andere Reihenfolge", i)
			}
		}
	}
}

func TestUnbepreistesModellWirdGezaehlt(t *testing.T) {
	e := llm("r1", "dev", []string{"1"}, map[string]any{"input": 10}, "t")
	e.Attrs["model"] = "unbekannt"
	r := Compute([]event.Event{created("1", "doing", "t"), runStarted("r1", "1", "doing", "t"), e},
		board(), priced())
	if r.Unpriced != 1 {
		t.Fatalf("Unpriced = %d", r.Unpriced)
	}
}

// TestGemischteWaehrungKeineGegenprobe: eine Summe über zwei Währungen stünde
// neben der eigenen Rechnung und sähe aus wie eine Gegenprobe. Dort richtet
// eine falsche Zahl den größten Schaden an.
func TestGemischteWaehrungKeineGegenprobe(t *testing.T) {
	mk := func(currency string, micros int64) event.Event {
		e := llm("r1", "dev", []string{"1"}, map[string]any{
			"input": 1000, "provider_cost_total_micros": micros}, "t")
		if currency != "" {
			e.Attrs["provider_cost_currency"] = currency
		}
		return e
	}
	base := []event.Event{created("1", "doing", "t"), runStarted("r1", "1", "doing", "t")}

	// Eine Währung, die der Tabelle: Gegenprobe erscheint.
	r := Compute(append(base, mk("USD", 1000000)), board(), priced())
	c := cost(t, r, "dev", "doing")
	if c.ProviderMoney == nil || *c.ProviderMoney != 1.0 {
		t.Fatalf("Gegenprobe = %v", c.ProviderMoney)
	}

	// Zwei Währungen: keine Gegenprobe, aber der Grund wird genannt.
	r = Compute(append(base, mk("USD", 1000000), mk("EUR", 900000)), board(), priced())
	c = cost(t, r, "dev", "doing")
	if c.ProviderMoney != nil {
		t.Fatalf("Summe über zwei Währungen ausgewiesen: %v", *c.ProviderMoney)
	}
	if len(c.ProviderCurrencies) != 2 {
		t.Fatalf("Währungen = %v", c.ProviderCurrencies)
	}

	// Eine fremde Währung allein: ebenfalls keine Gegenprobe.
	r = Compute(append(base, mk("EUR", 900000)), board(), priced())
	if c := cost(t, r, "dev", "doing"); c.ProviderMoney != nil {
		t.Fatalf("fremde Währung als Gegenprobe ausgewiesen: %v", *c.ProviderMoney)
	}
}

// TestSpaltenaenderungIstKeineNacharbeit hält fest, was ADR 0015 zusagt.
//
// §6 zählt mit Nacharbeit, "wie oft wird am Prozess vorbei gearbeitet". Ein
// Umzug aus einer entfernten Spalte zeigt rückwärts, ist aber kein Rückschritt
// *im* Prozess — der Prozess selbst wurde geändert. Ohne die Unterscheidung
// erschiene jede Boardänderung als eine Reihe gescheiterter Reviews.
func TestSpaltenaenderungIstKeineNacharbeit(t *testing.T) {
	boardEdit := func(id, from, to, at string) event.Event {
		e := moved(id, from, to, at)
		e.Attrs["source"] = event.SourceBoardEdit
		return e
	}
	evs := []event.Event{
		created("1", "backlog", "2026-08-25T10:00:00Z"),
		moved("1", "backlog", "ready", "2026-08-25T10:01:00Z"),
		moved("1", "ready", "doing", "2026-08-25T10:02:00Z"),
		moved("1", "doing", "review", "2026-08-25T10:03:00Z"),
		// Ein echter Rückschritt: das Review hat abgelehnt.
		moved("1", "review", "doing", "2026-08-25T10:04:00Z"),
		// Und einer, der keiner ist: die Spalte wurde entfernt.
		boardEdit("1", "doing", "backlog", "2026-08-25T10:05:00Z"),
	}
	rep := Compute(evs, board(), nil)
	if rep.Rework != 1 {
		t.Fatalf("nacharbeit = %d, erwartet 1 — der Umzug am Board wurde mitgezählt", rep.Rework)
	}
	// Der Zug selbst zählt trotzdem: die Aufgabe steht danach wirklich in
	// backlog, und die Verweildauer darf nicht in einer Spalte hängenbleiben,
	// die es nicht mehr gibt.
	if len(rep.ReworkTasks) != 1 {
		t.Fatalf("rework_tasks = %v", rep.ReworkTasks)
	}
}

// TestAufgenommeneWerdenGezaehlt: eine Karte, die als vorhandene Datei ins Log
// gehoben wurde (`task adopt`), hat keine Geschichte vor ihrem ersten
// Ereignis. Ihre Verweildauer zählt erst ab dem Aufnehmen, und wer die Zahlen
// liest, muss wissen, wie viele davon betroffen sind (ADR 0021).
func TestAufgenommeneWerdenGezaehlt(t *testing.T) {
	evs := []event.Event{
		{Type: event.TypeTaskCreated, Time: "2026-08-23T10:00:00.000Z",
			Attrs: map[string]any{"state": "backlog", "source": event.SourceCLI},
			Rel:   []event.Rel{{Object: event.TaskObj("1"), Qualifier: "subject"}}},
		{Type: event.TypeTaskCreated, Time: "2026-08-23T10:00:01.000Z",
			Attrs: map[string]any{"state": "review", "source": event.SourceManualEdit},
			Rel:   []event.Rel{{Object: event.TaskObj("2"), Qualifier: "subject"}}},
		{Type: event.TypeTaskCreated, Time: "2026-08-23T10:00:02.000Z",
			Attrs: map[string]any{"state": "review", "source": event.SourceManualEdit},
			Rel:   []event.Rel{{Object: event.TaskObj("3"), Qualifier: "subject"}}},
	}
	r := Compute(evs, board(), nil)
	if r.Adopted != 2 {
		t.Fatalf("Adopted = %d, erwartet 2", r.Adopted)
	}
}
