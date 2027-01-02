package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/projection"
	"github.com/meander-ai/gewerk/internal/registry"
	renderpkg "github.com/meander-ai/gewerk/internal/render"
)

// Fixtures für Storybook: benannte Anwendungen der geteilten Partials aus
// components.html, chrome.html, kontext.html, kontextshell.html,
// sprints.html, sprintcards.html, sprintheader.html, boardtask.html,
// boardrecovery.html, mobilecards.html und mobileboard.html mit
// deterministischen Daten.
// Produktion und Generator rendern dasselbe Template; ein Go-Test
// (fixtures_test.go) meldet, wenn die committed Dateien unter
// storybook/src/generated veraltet sind.

// fixture ist eine benannte Partial-Anwendung mit festen Daten.
type fixture struct {
	name      string
	component string
	partial   string
	data      any
}

// sprintListeBeispielEintraege ist die gemeinsam genutzte Beispielliste der
// Sprint-Liste: Die Fixtures (sprintListeZeile) und der Paritätstest
// (TestSprintListeFixturesErscheinenInProduktion) speisen dieselben Daten,
// damit das Fixture-Markup bytegleich in der gerenderten Liste erscheint.
// Die States decken die Statusreihenfolge von sprintListEintrag.Badge() ab:
// laufend, offen, fertig, geschlossen und die kaputte Sprint-Datei.
func sprintListeBeispielEintraege() []sprintListEintrag {
	return []sprintListEintrag{
		{Name: "oauth-refresh", Running: true, Done: 2, Tasks: 5, Cost: 1.25, CostKnown: true, Currency: "USD"},
		{Name: "api-retry", Open: true, Done: 0, Tasks: 3},
		{Name: "mail-templates", Done: 4, Tasks: 4, Cost: 2.5, CostKnown: true, Currency: "USD"},
		{Name: "alter-sprint", Closed: true, Done: 4, Tasks: 4, Cost: 2.5, CostKnown: true, Currency: "USD"},
		{Name: "kaputt", Error: "invalid character 'k' looking for beginning of value"},
	}
}

// mobileBeispielDaten baut die Daten der mobilen Sprint-Startkarte für
// Fixtures und Paritätstest aus denselben Abbildungsfunktionen wie die
// Produktion (mobileSprintStatus in sprints.go). Das Szenario ist ein
// beendeter Sprint s1 mit Kostenlimit: Budget 5 EUR voll ausgegeben, eine
// fertige und eine wartende Aufgabe, eine freie Aufgabe 3 und zwei Probleme.
// Fixtures und Test speisen dieselben Daten, damit das Karten-Markup
// bytegleich in der gerenderten Detailseite erscheint.
func mobileBeispielDaten() sprintDetailData {
	view := &registry.SprintView{Name: "s1", Open: true, Finished: "2026-08-25T10:00:00Z",
		Reason: "kostenlimit", Retries: 3, Parallel: 1,
		Budget: 5, BudgetSet: true, Cost: 5, CostKnown: true, Currency: "EUR"}
	rows := []sprintTaskRow{
		{SprintTaskView: registry.SprintTaskView{Task: "1", Title: "Login-Formular",
			State: "done", Status: "fertig", Runs: 1, Cost: 5, CostKnown: true},
			Mode: "running", Currency: "EUR"},
		{SprintTaskView: registry.SprintTaskView{Task: "2", Title: "Mail-Templates",
			State: "review", Status: "wartet", Runs: 1},
			Mode: "running", Currency: "EUR"},
	}
	status, tone, meta := mobileSprintStatus(view, 2)
	d := sprintDetailData{View: view, Rows: rows, Free: []freeTask{
		{ID: "3", Title: "Freie Aufgabe", State: "backlog"}},
		Done: 1, Runs: 2, Progress: 50,
		MobileBadge: statusBadge{Tone: tone, Label: status}, MobileMeta: meta,
		ProblemCount: 2, ProblemCountKnown: true}
	d.Mobile = "start"
	return d
}

// mobileBoardBeispielDaten baut die Daten des mobilen Boards für Fixtures
// und Paritätstest aus denselben Abbildungsfunktionen wie die Produktion.
// Das Szenario spiegelt TestMobileBoardSpaltenUndAktionen (mobile_test.go):
// Aufgaben 109/107/108/104/105 mit Zügen über ready/design/doing/review/done
// in der Standard-Konfiguration des Testprojekts
// (scaffold/templates/config.json). Die Züge je Aufgabe entstehen über
// denselben Config.AllowedNext wie im Handler, der NextID-Vorschlag über den
// produktiven Helfer nextID. Fixtures und Test speisen dieselben Daten,
// damit das Markup bytegleich in der gerenderten Seite erscheint.
func mobileBoardBeispielDaten() boardData {
	cfg := &config.Config{
		Board: config.Board{States: []string{"backlog", "ready", "design", "doing", "review", "done"},
			Start: "backlog", End: "done"},
		Transitions: []config.Transition{
			{From: "backlog", To: "ready"},
			{From: "ready", To: "design"},
			{From: "ready", To: "doing"},
			{From: "design", To: "doing"},
			{From: "doing", To: "review"},
			{From: "review", To: "doing"},
			{From: "review", To: "done", RequireHuman: true},
		},
	}
	task := func(id, title string) *projection.Task { return &projection.Task{ID: id, Title: title} }
	cols := []registry.Column{
		{State: "backlog", Tasks: []*projection.Task{task("109", "Freie Aufgabe")}},
		{State: "ready"},
		{State: "design"},
		{State: "doing"},
		{State: "review", Tasks: []*projection.Task{task("107", "Mail-Templates"), task("108", "Rate-Limit")}},
		{State: "done", Tasks: []*projection.Task{task("104", "Login-Formular"), task("105", "Passwort vergessen")}},
	}
	d := boardData{Columns: cols, Moves: map[string][]string{},
		Start: cfg.Board.Start, End: cfg.Board.End, States: cfg.Board.States}
	d.Brand = brand.Name
	d.Nav = "board"
	d.Mobile = "board"
	d.Pilot = true
	for _, c := range cols {
		for _, t := range c.Tasks {
			d.Moves[t.ID] = cfg.AllowedNext(c.State)
		}
	}
	d.NextID = nextID(cols, nil)
	return d
}

// boardRecoveryBeispielDaten baut die Daten der Recovery-Warnkarte
// (boardStranded in boardrecovery.html) für Fixtures und Paritätstest. Das
// Szenario spiegelt TestGestrandeteStehenAufDerSeite (ui_test.go): Aufgabe 1
// „Test“ steht in der Spalte doing, die die Config nach dem von-Hand-
// Entfernen nicht mehr kennt — die Warnkarte mit zurückholen/abräumen-
// Knöpfen erscheint auf /board. Fixtures und Test speisen dieselben Daten,
// damit das Markup bytegleich in der gerenderten Seite erscheint.
func boardRecoveryBeispielDaten() boardData {
	task := func(id, title string) *projection.Task { return &projection.Task{ID: id, Title: title} }
	cols := []registry.Column{
		{State: "backlog"}, {State: "ready"}, {State: "review"}, {State: "done"},
	}
	d := boardData{Columns: cols, Moves: map[string][]string{},
		Start: "backlog", End: "done",
		States:   []string{"backlog", "ready", "review", "done"},
		Stranded: []engine.StrandedColumn{{State: "doing", Tasks: []*projection.Task{task("1", "Test")}}},
	}
	d.Brand = brand.Name
	d.Nav = "board"
	d.Pilot = true
	d.NextID = nextID(cols, d.Stranded)
	return d
}

// mobileBoardBeispielSpalte liefert die Beispielspalte zum State; ein
// unbekannter State heißt leere Spalte (wie in der Produktion).
func mobileBoardBeispielSpalte(d boardData, state string) registry.Column {
	for _, c := range d.Columns {
		if c.State == state {
			return c
		}
	}
	return registry.Column{State: state}
}

// mobileBoardBeispielTask liefert die Beispielaufgabe zur Kennung.
func mobileBoardBeispielTask(d boardData, id string) *projection.Task {
	for _, c := range d.Columns {
		for _, t := range c.Tasks {
			if t.ID == id {
				return t
			}
		}
	}
	return nil
}

// kontextShellBeispielDaten baut die Daten der Kontext-Shell (Header,
// Controls, Tabs) für Fixtures und Paritätstest. Die Werte spiegeln das
// Kontext-Testprojekt aus kontext_test.go (Aufgabe 104 „OAuth Refresh“,
// Rolle dev, Spalte backlog — der Startzustand der Testkonfiguration —,
// Format messages); die URLs entstehen über denselben Helfer wie in der
// Produktion (kontextURL). Fixtures und Paritätstest speisen dieselben
// Daten, damit das Shell-Markup bytegleich in der gerenderten
// Produktivseite erscheint.
func kontextShellBeispielDaten() aufgabenData {
	return aufgabenData{
		ID: "104", Title: "OAuth Refresh", State: "backlog",
		Role: "dev", Format: registry.FormatMessages,
		Roles: []string{"dev"},
	}
}

// kontextStatesMarkdown, kontextStatesReport und kontextStatesRollenFehler
// spiegeln die Registry-Ausgabe des Kontext-Testprojekts aus kontext_test.go
// (Aufgabe 104 „OAuth Refresh“, Rolle dev, Spalte backlog): die Markdown-
// Serialisierung der Block-Ansicht, der Explain-Bericht und die Meldung bei
// unbekannter Rolle. Alle drei enthalten bewusst keine absoluten Pfade,
// damit die Fixtures deterministisch bleiben; der Paritätstest beweist die
// Byte-Gleichheit mit den echten Handler-Seiten.
const kontextStatesMarkdown = "# Rolle: dev\n\n## Wissensbasis\n\n### docs/conventions/api.md\n\n# API-Konventionen\n\nOAuth Refresh für alle Endpunkte.\n\n## Aufgabe\n\n### Beschreibung\n\nOAuth Refresh mit Token-Rotation umsetzen.\n\n## Auftrag\n\nAufgabe 104 — OAuth Refresh\n"

const kontextStatesReport = "board      —\ngewerk     keins für diese Spalte zuständig\nspalte     backlog: —\nrolle      dev: gewährt docs\naufgabe    —\n\ndocs/conventions/api.md   ok  layer.kb -> role.dev -> scope.docs   ~14 tok\ndocs/intern/geheim.md     --  deny: role.dev\n\n                          ~34 tok gerendert, davon ~20 tok im cachefähigen Präfix\n"

const kontextStatesRollenFehler = "rolle \"gibtsnicht\" ist nicht definiert"

// kontextStatesBeispielDaten baut die Daten der extrahierten Kontext-Zustands-
// und Inhaltsblöcke (kontextstates.html) für Fixtures und Paritätstest. Die
// Werte spiegeln das Kontext-Testprojekt (Aufgabe 104 „OAuth Refresh“, Rolle
// dev, Spalte backlog, Format messages mit KB-Vorschlägen im Create-Modus);
// die URLs entstehen über denselben Helfer wie in der Produktion (kontextURL).
// Fixtures und Paritätstest speisen dieselben Daten, damit das Block-Markup
// bytegleich in der gerenderten Produktivseite erscheint.
func kontextStatesBeispielDaten() aufgabenData {
	d := kontextShellBeispielDaten()
	d.Tab = "kontext"
	d.Task = true
	d.View = &registry.ContextView{Task: "104", Role: "dev", State: "backlog",
		Markdown: kontextStatesMarkdown, Tokens: 34, StableTokens: 20}
	d.Tokens, d.StableTokens = 44, 23
	d.MessageCount, d.BlockCount = 4, 2
	d.Report = kontextStatesReport
	d.Messages = kontextMessageViews([]renderpkg.Message{
		{Role: renderpkg.RoleSystem, Kind: renderpkg.KindRole, Stable: true, Content: "Rolle: dev"},
		{Role: renderpkg.RoleSystem, Kind: "kb", Stable: true, Title: "docs/conventions/api.md",
			Content: "# API-Konventionen\n\nOAuth Refresh für alle Endpunkte."},
		{Role: renderpkg.RoleUser, Kind: "taskSections", Title: "Beschreibung",
			Content: "OAuth Refresh mit Token-Rotation umsetzen."},
		{Role: renderpkg.RoleUser, Kind: renderpkg.KindAuftrag, Content: "Aufgabe 104 — OAuth Refresh"},
	})
	d.KB = &registry.KBSuggestView{Task: "104", Role: "dev", State: "backlog",
		Suggestions: []registry.KBSuggestion{
			{Path: "docs/glossary/refresh-token.md", Score: 12,
				Reason: "begriffe: refresh (pfad), token (pfad), oauth (text), rotation (text)"},
			{Path: "docs/adr/0009-anbieterkosten.md", Score: 5,
				Reason: "begriffe: oauth (text), refresh (text), token (text)"},
		},
		AlreadyInContext: []registry.KBSuggestion{
			{Path: "docs/conventions/api.md", Reason: "begriffe: oauth (text), refresh (text)", ContextVia: "kb"},
		},
		TakeOver: &registry.KBTakeOver{Mode: "create"},
	}
	d.TakeoverMode, d.Takeover = kontextTakeoverView(d.KB)
	return d
}

// sprintBeispielZeile baut eine Sprintzeile der Hüllen-Beispieldaten mit
// denselben Abbildungsfunktionen wie die Produktion (statusTone,
// statusSymbole, statusBadge in sprints.go); Mode und Currency entsprechen
// dem Zweig, den die Detailansicht rendert.
func sprintBeispielZeile(mode, currency string, v registry.SprintTaskView) sprintTaskRow {
	tone := statusTone(v.Status)
	return sprintTaskRow{SprintTaskView: v, Symbol: statusSymbole[v.Status],
		Tone: tone, Badge: statusBadge{Tone: tone, Label: v.Status},
		Mode: mode, Currency: currency}
}

// sprintPlanningBeispielDaten baut die Daten der Planungs-Karte
// (sprintPlanningCard) für Fixtures und Paritätstest. Das Szenario spiegelt
// das Planungs-Setup der Bestands-Tests (ui_test.go): Sprint „s1“ ohne
// gespeicherte Werte (Versuche/Parallel aus den Projekt-Defaults), Aufgaben
// 1 „Erste“ und 2 „Zweite“ im Sprint, Aufgabe 3 „Frei“ als freie Aufgabe.
// Die Kosten sind über die Standard-Preistabelle des Testprojekts bekannt
// (0 USD); das Namensfeld entsteht wie in sprintDetail.
func sprintPlanningBeispielDaten() sprintDetailData {
	view := &registry.SprintView{Name: "s1", Open: true,
		Retries: config.DefaultRetries, Parallel: config.DefaultParallel,
		CostKnown: true, Currency: "USD"}
	d := sprintDetailData{
		View: view,
		Rows: []sprintTaskRow{
			sprintBeispielZeile("planning", "USD", registry.SprintTaskView{
				Task: "1", Title: "Erste", State: "backlog", Status: "bereit",
				Retries: config.DefaultRetries, CostKnown: true}),
			sprintBeispielZeile("planning", "USD", registry.SprintTaskView{
				Task: "2", Title: "Zweite", State: "backlog", Status: "bereit",
				Retries: config.DefaultRetries, CostKnown: true}),
		},
		Free: []freeTask{{ID: "3", Title: "Frei", State: "backlog"}},
		SprintNameFeld: feldDaten{ID: "sprint-name", Label: "Name", Value: "s1",
			Help: "Kennung der Sprint-Datei; das Umbenennen bleibt der CLI vorbehalten.", Readonly: true},
	}
	d.Pilot = true
	return d
}

// sprintRunningBeispielDaten baut die Daten der Lauf-Karte
// (sprintRunningCard) und der Metriken mit bekannten Kosten
// (sprintMetrics) für Fixtures und Paritätstest. Das Szenario spiegelt einen
// laufenden Sprint „s1“ über die Zustands-Sperre (sprintLock, kein
// sprint_started-Ereignis — der Badge trägt daher „läuft“ ohne Zeitangabe)
// mit den Aufgaben 1 „Erste“ und 2 „Zweite“; ein abgeschlossener Lauf an
// Aufgabe 1 kostet über die Preistabelle 1,25 USD (Muster
// mobileBudgetServer in mobile_test.go). Alle Zeilen stehen in backlog und
// sind „bereit“.
func sprintRunningBeispielDaten() sprintDetailData {
	view := &registry.SprintView{Name: "s1", Open: true, Running: true,
		Retries: config.DefaultRetries, Parallel: config.DefaultParallel,
		Cost: 1.25, CostKnown: true, Currency: "USD"}
	d := sprintDetailData{
		View: view,
		Rows: []sprintTaskRow{
			sprintBeispielZeile("running", "USD", registry.SprintTaskView{
				Task: "1", Title: "Erste", State: "backlog", Status: "bereit",
				Retries: config.DefaultRetries, Runs: 1, Cost: 1.25, CostKnown: true}),
			sprintBeispielZeile("running", "USD", registry.SprintTaskView{
				Task: "2", Title: "Zweite", State: "backlog", Status: "bereit",
				Retries: config.DefaultRetries, CostKnown: true}),
		},
		Done: 0, Runs: 1, Progress: 0,
		// Wie sprintDetail ohne Started-Ereignis: „läuft“ ohne Zeitangabe.
		RunningBadge: statusBadge{Tone: "info", Class: "running-state", Label: "läuft"},
	}
	d.Pilot = true
	return d
}

// sprintBudgetBeispielDaten baut die Daten der Budget-Karte mit
// Kostenlimit-Hinweis (sprintBudgetCard) für Fixtures und Paritätstest. Das
// Szenario spiegelt das Budget-Setup des Sprintzeilen-Paritätstests
// (TestSprintTaskFixturesErscheinenInProduktion): Sprint „s1“ mit Budget
// 5 USD, Aufgabe 2 „Zweite“ im Sprint, sprint_started und sprint_finished
// mit Grund „kostenlimit“. Die Kosten sind über die Standard-Preistabelle
// bekannt (0 USD); der BudgetBadge entsteht wie in sprintDetail.
func sprintBudgetBeispielDaten() sprintDetailData {
	view := &registry.SprintView{Name: "s1", Open: true,
		Finished: "2026-08-25T10:00:00Z", Reason: "kostenlimit",
		Retries: config.DefaultRetries, Parallel: config.DefaultParallel,
		Budget: 5, BudgetSet: true, CostKnown: true, Currency: "USD"}
	d := sprintDetailData{
		View: view,
		Rows: []sprintTaskRow{
			sprintBeispielZeile("running", "USD", registry.SprintTaskView{
				Task: "2", Title: "Zweite", State: "backlog", Status: "bereit",
				Retries: config.DefaultRetries, CostKnown: true}),
		},
		Done: 0, Runs: 0, Progress: 0,
		BudgetBadge: statusBadge{Tone: "danger", Class: "budget-status", Label: "Kostenlimit"},
	}
	d.Pilot = true
	d.Kostenlimit = true
	return d
}

// sprintMetrikenUnbekanntBeispielDaten ist der ausdrücklich benannte
// Beispielstate „fehlende Preistabelle“ der Metriken (sprintMetrics): Die
// Registry meldet bei fehlender oder kaputter pricing.json CostKnown=false
// und eine leere Währung (sprintstart.go: „Die View bleibt lesbar, die
// Kosten bleiben unbekannt“). Alle übrigen Werte entsprechen dem
// Lauf-Beispiel.
func sprintMetrikenUnbekanntBeispielDaten() sprintDetailData {
	d := sprintRunningBeispielDaten()
	d.View.Cost = 0
	d.View.CostKnown = false
	d.View.Currency = ""
	return d
}

// sprintStartBeispielDaten baut die Daten des Startseiten-Leerzustands
// (sprintStartHeader, sprintStartEmpty) für Fixtures und Paritätstest. Das
// Szenario spiegelt startHint mit leerer Sprintliste: Pilot-Scope an, Hinweis
// „Noch kein Sprint angelegt.“ — derselbe Text, den TestPilotLeerzustandUndScope
// auf / erwartet.
func sprintStartBeispielDaten() sprintStartData {
	d := sprintStartData{Hinweis: "Noch kein Sprint angelegt."}
	d.Brand = brand.Name
	d.Nav = "sprint"
	d.Pilot = true
	return d
}

// fixtures liste alle Fixtures. Die Reihenfolge ist fest; die Ausgabe sortiert
// zusätzlich nach Namen, damit das JSON deterministisch bleibt.
func fixtures() []fixture {
	var out []fixture
	knopf := func(name, variante, label string, disabled, loading bool) fixture {
		return fixture{name: name, component: "button", partial: "dsButton",
			data: buttonDaten{Type: "button", Variant: variante, Label: label,
				Disabled: disabled, Loading: loading}}
	}
	for _, v := range []struct{ variante, label string }{
		{"primary", "Sprint starten"},
		{"secondary", "Sprint planen"},
		{"danger", "Sprint schließen"},
	} {
		out = append(out,
			knopf("button-"+v.variante, v.variante, v.label, false, false),
			knopf("button-"+v.variante+"-disabled", v.variante, v.label, true, false),
			knopf("button-"+v.variante+"-loading", v.variante, v.label, false, true),
		)
	}
	// Der produktive Anlegen-Knopf des Boards (board.html) mit denselben
	// Daten wie in der Produktion; sein Markup erscheint bytegleich auf /board.
	out = append(out, fixture{name: "button-secondary-submit", component: "button",
		partial: "dsButton",
		data:    buttonDaten{Type: "submit", Variant: "secondary", Label: "Anlegen"}})

	feld := func(name string, d feldDaten) fixture {
		return fixture{name: name, component: "field", partial: "dsField", data: d}
	}
	beispiel := func(id string) feldDaten {
		return feldDaten{ID: id, Label: "Sprint-Kennung", Value: "oauth-refresh",
			Help: "Eindeutige Kennung der Sprint-Datei."}
	}
	out = append(out,
		feld("field-default", beispiel("ds-field-default")),
		feld("field-focus", beispiel("ds-field-focus")),
		feld("field-error", feldDaten{ID: "ds-field-error", Label: "Sprint-Kennung",
			Value: "oauth-refresh", Help: "Diese Kennung wird bereits verwendet.", State: "error"}),
		feld("field-disabled", feldDaten{ID: "ds-field-disabled", Label: "Sprint-Kennung",
			Value: "oauth-refresh", Help: "Dieses Feld ist derzeit nicht verfügbar.", State: "disabled"}),
		// Das produktive Readonly-Feld der Sprint-Planung (sprints.html) mit
		// Beispieldaten; bei einem Sprint "oauth-refresh" erscheint sein
		// Markup bytegleich auf der Seite.
		feld("field-readonly", feldDaten{ID: "sprint-name", Label: "Name", Value: "oauth-refresh",
			Help: "Kennung der Sprint-Datei; das Umbenennen bleibt der CLI vorbehalten.", Readonly: true}),
	)
	// Playground und Light/Dark-Matrix brauchen eigene HTML-IDs, damit die
	// Docs-Seite mit allen Stories zugleich keine doppelten IDs zeigt.
	for _, state := range []string{"default", "error", "disabled", "readonly"} {
		d := beispiel("ds-field-playground-" + state)
		switch state {
		case "error":
			d.State, d.Help = "error", "Diese Kennung wird bereits verwendet."
		case "disabled":
			d.State, d.Help = "disabled", "Dieses Feld ist derzeit nicht verfügbar."
		case "readonly":
			d.Readonly, d.Help = true, "Kennung der Sprint-Datei; das Umbenennen bleibt der CLI vorbehalten."
		}
		out = append(out, feld("field-playground-"+state, d))
	}
	for _, theme := range []string{"light", "dark"} {
		for _, state := range []string{"default", "error", "disabled"} {
			d := beispiel("ds-field-" + theme + "-" + state)
			switch state {
			case "error":
				d.State, d.Help = "error", "Diese Kennung wird bereits verwendet."
			case "disabled":
				d.State, d.Help = "disabled", "Dieses Feld ist derzeit nicht verfügbar."
			}
			out = append(out, feld("field-"+theme+"-"+state, d))
		}
	}

	// Status-Fixtures tragen den produktiven Statustext; der Ton kommt aus
	// derselben Abbildung wie in der Produktion (statusTone).
	status := func(name, text string) fixture {
		return fixture{name: name, component: "status", partial: "dsStatus",
			data: statusBadge{Tone: statusTone(text), Label: text}}
	}
	out = append(out,
		status("status-bereit", "bereit"),
		status("status-laeuft", "läuft"),
		status("status-fertig", "fertig"),
		status("status-wartet", "wartet"),
		status("status-wartet-auf-mensch", "wartet auf Mensch"),
		status("status-zurueckgestellt", "zurückgestellt"),
	)
	// Kostenlimit wird produktiv nicht über statusTone, sondern über
	// mobileSprintStatus abgeleitet (Coverage #16); das Fixture nutzt
	// denselben Pfad wie die mobile Startkarte.
	kostenlimit, ton, _ := mobileSprintStatus(&registry.SprintView{Finished: "zeit", Reason: "kostenlimit"}, 1)
	out = append(out, fixture{name: "status-kostenlimit", component: "status",
		partial: "dsStatus", data: statusBadge{Tone: ton, Label: kostenlimit}})

	// Sprintzeilen-Fixtures aus dem gemeinsamen Partial sprintTask
	// (sprints.html). Fachlicher Kanon ist registry.SprintTaskView; Mode ist
	// die explizite darstellerische Variante "planning" beziehungsweise
	// "running" (Lauf und Budget). „bereit“ ist nur der Fallback für eine
	// unveränderte Aufgabe — es gibt keinen globalen produktiven Sprint-
	// Initialstate; die übrigen States sind Registry-basierte visuelle
	// States und als solche benannt. Die Katalog-Fixtures tragen die Tasks
	// 1–12, die Light-Matrix-Fixtures die Tasks 13–24 mit sonst gleichen
	// Daten, damit Matrizen und Docs-Seite keine doppelten IDs zeigen (wie
	// bei den Feld- und KB-Matrix-Fixtures). Die Tasks 1–4 spiegeln das
	// Setup des Byte-Paritätstests TestSprintTaskFixturesErscheinenInProduktion;
	// das Wartet-Paar zeigt mit unbekannten Kosten die zweite Hälfte der
	// dokumentierten Kosten-Modusvariante („Kosten unbekannt“ gegen „—“).
	zeile := func(name, mode string, v registry.SprintTaskView) fixture {
		tone := statusTone(v.Status)
		return fixture{name: name, component: "sprintzeile", partial: "sprintTask",
			data: sprintTaskRow{SprintTaskView: v, Symbol: statusSymbole[v.Status],
				Tone: tone, Badge: statusBadge{Tone: tone, Label: v.Status},
				Mode: mode, Currency: "USD"}}
	}
	type zeilenDaten struct {
		task, title, state, status string
		attempts, runs             int
		cost                       float64
		known                      bool
	}
	sprintZeilen := []struct {
		name    string
		planung zeilenDaten
		lauf    zeilenDaten
	}{
		{"bereit",
			zeilenDaten{"1", "Erste", "backlog", "bereit", 0, 0, 0, true},
			zeilenDaten{"2", "Zweite", "backlog", "bereit", 0, 0, 0, true}},
		{"laeuft",
			zeilenDaten{"5", "Login-Formular", "doing", "läuft", 0, 1, 1.25, true},
			zeilenDaten{"6", "Passwort vergessen", "doing", "läuft", 0, 2, 1.25, true}},
		{"fertig",
			zeilenDaten{"7", "Mail-Templates", "done", "fertig", 0, 3, 2.5, true},
			zeilenDaten{"8", "Rate-Limit", "done", "fertig", 0, 1, 2.5, true}},
		{"zurueckgestellt",
			zeilenDaten{"3", "Dritte", "backlog", "zurückgestellt", 1, 0, 0, true},
			zeilenDaten{"4", "Vierte", "backlog", "zurückgestellt", 1, 0, 0, true}},
		{"wartet",
			zeilenDaten{"9", "OAuth Refresh", "review", "wartet", 1, 1, 0, false},
			zeilenDaten{"10", "Token-Rotation", "review", "wartet", 1, 2, 0, false}},
		{"wartet-auf-mensch",
			zeilenDaten{"11", "Freigabe Texte", "review", "wartet auf Mensch", 0, 1, 0.25, true},
			zeilenDaten{"12", "Freigabe Design", "review", "wartet auf Mensch", 0, 1, 0.25, true}},
	}
	for _, s := range sprintZeilen {
		for _, variante := range []struct {
			suffix, mode string
			d            zeilenDaten
		}{
			{"planung", "planning", s.planung},
			{"lauf", "running", s.lauf},
		} {
			d := variante.d
			v := registry.SprintTaskView{Task: d.task, Title: d.title, State: d.state,
				Status: d.status, Attempts: d.attempts, Retries: config.DefaultRetries,
				Runs: d.runs, Cost: d.cost, CostKnown: d.known}
			name := "sprint-zeile-" + s.name + "-" + variante.suffix
			out = append(out, zeile(name, variante.mode, v))
			// Light-Matrix-Variante: gleiches Fachdatum, eigene Task-ID.
			n, err := strconv.Atoi(d.task)
			if err != nil {
				panic("Fixture-Task ist nicht numerisch: " + d.task)
			}
			light := v
			light.Task = strconv.Itoa(n + 12)
			out = append(out, zeile(name+"-light", variante.mode, light))
		}
	}

	// Sprint-Listen-Zeilen aus dem Partial sprintListeZeile (sprints.html).
	// Die Daten kommen aus sprintListeBeispielEintraege; der Badge je Zeile
	// entsteht wie in der Produktion über sprintListEintrag.Badge().
	for _, e := range sprintListeBeispielEintraege() {
		state := "offen"
		switch {
		case e.Error != "":
			state = "kaputt"
		case e.Closed:
			state = "geschlossen"
		case e.Running:
			state = "laeuft"
		case !e.Open:
			state = "fertig"
		}
		out = append(out, fixture{name: "sprint-liste-zeile-" + state,
			component: "sprint-liste", partial: "sprintListeZeile", data: e})
	}

	// Board-Aufgabenkarten aus dem Partial boardTask (boardtask.html). Die
	// Backlog-Karte spiegelt das Setup des Paritätstests
	// TestBoardTaskFixturesErscheinenInProduktion (Aufgabe 1 „Erste“ in backlog
	// mit Zug ready und Weiter-Knopf); die End-Karte zeigt den Endzustand ohne
	// Weiter-Knopf, die Fanout-Karte die Perspektiven-Zeile. Alle drei
	// erscheinen bei gleichen Daten bytegleich auf der echten Seite /board —
	// die Fanout-Karte in einem echten Registry-Szenario mit Quorum-Gate
	// (Coverage B5, derselbe Test).
	out = append(out,
		fixture{name: "board-task-backlog", component: "board", partial: "boardTask",
			data: boardTaskDaten{Task: &projection.Task{ID: "1", Title: "Erste"},
				State: "backlog", Brand: brand.Name, Moves: []string{"ready"}, End: "done"}},
		fixture{name: "board-task-end", component: "board", partial: "boardTask",
			data: boardTaskDaten{Task: &projection.Task{ID: "1", Title: "Erste"},
				State: "done", Brand: brand.Name, End: "done"}},
		fixture{name: "board-task-fanout", component: "board", partial: "boardTask",
			data: boardTaskDaten{Task: &projection.Task{ID: "3", Title: "Dritte"},
				State: "review", Brand: brand.Name, Moves: []string{"doing", "done"},
				Fanout: &registry.FanoutView{Have: 1, Total: 2, Open: []string{"security"}}, End: "done"}},
	)

	// Recovery-Warnkarte aus dem Partial boardStranded (boardrecovery.html,
	// Coverage B6). Die Beispieldaten (boardRecoveryBeispielDaten) spiegeln
	// das Szenario aus TestGestrandeteStehenAufDerSeite: Aufgabe 1 „Test“ in
	// der Spalte doing, die die Config nicht mehr kennt. Der Paritätstest
	// TestBoardRecoveryFixtureErscheintInProduktion prüft die Bytegleichheit
	// auf Template- und Handler-Ebene; die gepinnten Haken (recoverState/
	// removeState, mobile.css-Klassen .stranded .col/.task) bleiben
	// unangetastet.
	out = append(out,
		fixture{name: "board-stranded", component: "board", partial: "boardStranded",
			data: boardRecoveryBeispielDaten()},
	)

	// Mobiles Board aus den Partialen in mobileboard.html. Alle Fixtures
	// speisen die geteilten Beispieldaten (mobileBoardBeispielDaten), die
	// das Szenario aus TestMobileBoardSpaltenUndAktionen spiegeln; Karten
	// und Spalten entstehen über dieselben Helfer wie in der Produktion
	// (boardTaskData, mobileBoardColumnData), der NextID-Vorschlag über
	// nextID. Der Paritätstest TestMobileBoardFixturesErscheinenInProduktion
	// prüft die Bytegleichheit auf Template- und Handler-Ebene. Die
	// Fanout-Zeile der mobilen Karte trägt weiter kein eigenes Fixture
	// (Desktop-Real-Seiten-Parität seit dem B5-Slice über
	// TestBoardTaskFixturesErscheinenInProduktion belegt); sie bleibt im
	// Partial erhalten.
	beispielBoard := mobileBoardBeispielDaten()
	mobilKarte := func(name, id, state string) fixture {
		return fixture{name: name, component: "mobile-board", partial: "mobileBoardTask",
			data: boardTaskData(mobileBoardBeispielTask(beispielBoard, id), state,
				beispielBoard.Brand, beispielBoard.Moves, beispielBoard.Fanout, beispielBoard.End)}
	}
	mobilSpalte := func(name, state string) fixture {
		col := mobileBoardBeispielSpalte(beispielBoard, state)
		return fixture{name: name, component: "mobile-board", partial: "mobileBoardColumn",
			data: mobileBoardColumnData(col, state, beispielBoard)}
	}
	out = append(out,
		fixture{name: "mobile-board-anlegeformular", component: "mobile-board",
			partial: "mobileBoardNewTask", data: beispielBoard},
		mobilKarte("mobile-board-karte-backlog", "109", "backlog"),
		mobilKarte("mobile-board-karte-review", "107", "review"),
		mobilKarte("mobile-board-karte-done", "104", "done"),
		mobilSpalte("mobile-board-spalte-backlog", "backlog"),
		mobilSpalte("mobile-board-spalte-leer", "ready"),
		mobilSpalte("mobile-board-spalte-review", "review"),
		mobilSpalte("mobile-board-spalte-done", "done"),
		fixture{name: "mobile-board-gesamt", component: "mobile-board",
			partial: "mobileBoard", data: beispielBoard},
	)

	// Mobile Startkarten aus den Partialen in mobilecards.html. Alle vier
	// Karten speisen dieselben Beispieldaten (mobileBeispielDaten); die
	// Sprint-Karte zeigt damit den Kostenlimit-Zustand mit Budget-anpassen-Link.
	beispielMobil := mobileBeispielDaten()
	out = append(out,
		fixture{name: "mobile-sprint-card-kostenlimit", component: "mobile-start", partial: "mobileSprintCard", data: beispielMobil},
		fixture{name: "mobile-add-card", component: "mobile-start", partial: "mobileAddCard", data: beispielMobil},
		fixture{name: "mobile-values-card", component: "mobile-start", partial: "mobileValuesCard", data: beispielMobil},
		fixture{name: "mobile-problems-link", component: "mobile-start", partial: "mobileProblemsLink", data: beispielMobil},
	)

	// Sprint-Detail-Hüllen aus den Partialen in sprintcards.html
	// (sprintRunningCard, sprintBudgetCard, sprintPlanningCard und der
	// gemeinsame Metrik-Block sprintMetrics). Jede Hülle speist ihre
	// eigenen Beispieldaten, die das jeweilige Handler-Szenario spiegeln
	// (siehe die Funktionen oben); der Paritätstest
	// TestSprintKartenFixturesErscheinenInProduktion prüft die Bytegleichheit
	// auf Template- und Handler-Ebene. Die Metriken gibt es mit bekannten
	// Kosten (Lauf-Beispiel) und als ausdrücklich benannten Beispielstate
	// „fehlende Preistabelle“ mit unbekannten Kosten.
	beispielLauf := sprintRunningBeispielDaten()
	out = append(out,
		fixture{name: "sprint-running-card", component: "sprint-detail", partial: "sprintRunningCard", data: beispielLauf},
		fixture{name: "sprint-budget-card", component: "sprint-detail", partial: "sprintBudgetCard", data: sprintBudgetBeispielDaten()},
		fixture{name: "sprint-planning-card", component: "sprint-detail", partial: "sprintPlanningCard", data: sprintPlanningBeispielDaten()},
		fixture{name: "sprint-metriken-kosten-bekannt", component: "sprint-detail", partial: "sprintMetrics", data: beispielLauf},
		fixture{name: "sprint-metriken-kosten-unbekannt", component: "sprint-detail", partial: "sprintMetrics", data: sprintMetrikenUnbekanntBeispielDaten()},
	)

	// Sprint-Header und Leer-Zustand aus den Partialen in sprintheader.html
	// (sprintStartHeader, sprintStartEmpty, sprintListeHeader,
	// sprintRunningHeader, sprintBudgetHeader, sprintPlanningHeader). Die
	// Startseiten-Fixtures speisen sprintStartBeispielDaten (Leer-Zustand
	// wie in TestPilotLeerzustandUndScope), der Listen-Kopf ist statisch;
	// die Detail-Header speisen dieselben Beispieldaten wie die Karten
	// (sprintRunningBeispielDaten/sprintBudgetBeispielDaten/
	// sprintPlanningBeispielDaten). Der Paritätstest
	// TestSprintHeaderFixturesErscheinenInProduktion prüft die Bytegleichheit
	// auf Template- und Handler-Ebene. Die Lauf- und Budget-Header tragen
	// die produktive ID "sprint-live-status", der Leer-Zustand die ID
	// "empty-title" — deshalb gibt es für sie bewusst keine kombinierende
	// Matrix- oder LightDark-Story (doppelte IDs wären ein Gate-Befund,
	// Präzedenz mobile Navigation); nur die ID-freien Header (Start,
	// Liste, Planung) haben eine LightDark-Story.
	out = append(out,
		fixture{name: "sprint-start-header", component: "sprint-start", partial: "sprintStartHeader", data: sprintStartBeispielDaten()},
		fixture{name: "sprint-start-empty", component: "sprint-start", partial: "sprintStartEmpty", data: sprintStartBeispielDaten()},
		fixture{name: "sprint-liste-header", component: "sprint-start", partial: "sprintListeHeader", data: sprintListData{chrome: chrome{Brand: brand.Name, Nav: "sprint", Pilot: true}}},
		fixture{name: "sprint-running-header", component: "sprint-start", partial: "sprintRunningHeader", data: sprintRunningBeispielDaten()},
		fixture{name: "sprint-budget-header", component: "sprint-start", partial: "sprintBudgetHeader", data: sprintBudgetBeispielDaten()},
		fixture{name: "sprint-planning-header", component: "sprint-start", partial: "sprintPlanningHeader", data: sprintPlanningBeispielDaten()},
	)

	// Chrome-Fixtures: mobiler Kopf und mobile Navigation rendern aus den
	// geteilten Chrome-Partials in chrome.html. Die Daten tragen nur die
	// Felder, die die Partials lesen; die Produktion übergibt die Seitendaten
	// selbst. Im Kontext ist produktiv „Aufgaben“ aktiv, nicht Board.
	kopf := func(name string, d mobileChromeDaten) fixture {
		return fixture{name: name, component: "mobile-kopf", partial: "mobileKopf", data: d}
	}
	navigation := func(name string, d mobileChromeDaten) fixture {
		return fixture{name: name, component: "mobile-navigation", partial: "mobileNavigation", data: d}
	}
	out = append(out,
		kopf("mobile-kopf-kontext", mobileChromeDaten{Brand: brand.Name, Nav: "aufgaben", Kontext: true}),
		kopf("mobile-kopf-board", mobileChromeDaten{Brand: brand.Name, Nav: "board"}),
		navigation("navigation-sprint", mobileChromeDaten{Nav: "sprint"}),
		navigation("navigation-board", mobileChromeDaten{Nav: "board"}),
		navigation("navigation-aufgaben", mobileChromeDaten{Nav: "aufgaben"}),
		navigation("navigation-aufgaben-probleme", mobileChromeDaten{Nav: "aufgaben", ProblemCount: 2, ProblemCountKnown: true}),
	)

	// Shell-Fixtures aus den Partialen in kontextshell.html (ctxShellHeader,
	// ctxControls, ctxTabs). Alle Varianten speisen dieselben Beispieldaten
	// (kontextShellBeispielDaten); die Zustände decken die dokumentierten
	// Shell-Fälle ab: mit und ohne Roles, Explain an/aus, der Desktop-
	// Zustand (verstecktes Feld und Desktop-Link über kontextURL) und die
	// Tabs mit aktivem Kontext. Die Header-Fixtures enthalten das
	// Controls-Formular über den Roles-Guard wie in der Produktion.
	shell := kontextShellBeispielDaten()
	ohneRollen := shell
	ohneRollen.Roles = nil
	ohneRollen.Role = ""
	explain := shell
	explain.Explain = true
	explain.Format = registry.FormatMarkdown
	desktop := shell
	desktop.Desktop = true
	out = append(out,
		fixture{name: "kontext-shell-header", component: "kontext-shell", partial: "ctxShellHeader", data: shell},
		fixture{name: "kontext-shell-header-ohne-rollen", component: "kontext-shell", partial: "ctxShellHeader", data: ohneRollen},
		fixture{name: "kontext-shell-controls", component: "kontext-shell", partial: "ctxControls", data: shell},
		fixture{name: "kontext-shell-controls-explain", component: "kontext-shell", partial: "ctxControls", data: explain},
		fixture{name: "kontext-shell-controls-desktop", component: "kontext-shell", partial: "ctxControls", data: desktop},
		fixture{name: "kontext-shell-tabs", component: "kontext-shell", partial: "ctxTabs", data: shell},
	)

	// Message-Fixtures durchlaufen dieselbe Präsentationsabbildung wie die
	// Produktion (kontextMessageViews); die Eingangsnachrichten spiegeln die
	// Registry-Ausgabe des Kontext-Testprojekts (Aufgabe 104, Rolle dev).
	messages := kontextMessageViews([]renderpkg.Message{
		{Role: renderpkg.RoleSystem, Kind: renderpkg.KindRole, Stable: true, Content: "Rolle: dev"},
		{Role: renderpkg.RoleSystem, Kind: "kb", Stable: true, Title: "docs/conventions/api.md",
			Content: "# API-Konventionen\n\nOAuth Refresh für alle Endpunkte."},
		{Role: renderpkg.RoleUser, Kind: "taskSections", Title: "Beschreibung",
			Content: "OAuth Refresh mit Token-Rotation umsetzen."},
		{Role: renderpkg.RoleUser, Kind: renderpkg.KindAuftrag, Content: "Aufgabe 104 — OAuth Refresh"},
	})
	messageFixture := func(name string, m kontextMessage) fixture {
		return fixture{name: name, component: "message", partial: "ctxMessage", data: m}
	}
	out = append(out,
		messageFixture("message-rolle", messages[0]),
		messageFixture("message-system", messages[1]),
		messageFixture("message-user", messages[2]),
		messageFixture("message-auftrag", messages[3]),
	)

	// Summary-Fixtures mit den Kennzahlen desselben Testprojekts; das Partial
	// rendert wie in der Produktion immer ctx-mobile und den Footer, Desktop
	// und Mobil unterscheiden sich nur über den Scope data-mobile.
	out = append(out,
		fixture{name: "summary-messages", component: "summary", partial: "ctxSummary",
			data: ctxSummaryDaten{Format: registry.FormatMessages, Tokens: 44, StableTokens: 23, MessageCount: 4, BlockCount: 2}},
		fixture{name: "summary-markdown", component: "summary", partial: "ctxSummary",
			data: ctxSummaryDaten{Format: registry.FormatMarkdown, Tokens: 34, StableTokens: 20, BlockCount: 2}},
	)

	// Der produktive Retry-Link des Kontext- und KB-Fehlers als Partial
	// ctxErrorActions; die URL erhält den View-State wie in der Produktion.
	out = append(out, fixture{name: "error-actions", component: "error", partial: "ctxErrorActions",
		data: kontextURL(aufgabenData{ID: "104", Role: "dev", Format: registry.FormatMessages, Desktop: true}, false)})

	// Der Reload-/Navigationsindikator aus dem Partial ctxLoading; er startet
	// produktiv versteckt und wird vor normaler Browsernavigation eingeblendet.
	out = append(out, fixture{name: "loading", component: "loading", partial: "ctxLoading", data: nil})

	// KB-Karten aus den geteilten Partialen. kb-vorschlag und kb-already
	// spiegeln die Registry-Ausgabe des Kontext-Testprojekts und erscheinen
	// bei gleichen Daten bytegleich auf der produktiven Seite. Das
	// Selected-Fixture ist ein ausdrücklich benannter Beispielstate nach der
	// Interaktion; das Sonderzeichen-Fixture prüft den data-yaml-Übernahmeswert.
	out = append(out,
		fixture{name: "kb-vorschlag", component: "kb", partial: "ctxKBSuggestion",
			data: kbCardDaten{Path: "docs/glossary/refresh-token.md", Score: 12,
				Reason: "begriffe: refresh (pfad), token (pfad), oauth (text), rotation (text)", InputID: "ctx-kb-0"}},
		// Zweiter ungecheckter Vorschlag für Prototyp-Hüllen mit mehreren
		// Karten: derselbe fachliche Vorschlag wie im Selected-Beispiel
		// (gleiche InputID), aber im produktiven Initialzustand —
		// ungecheckt, nicht selected —, damit Hülle und disabled Button
		// „Vorschau vorbereiten (0)“ zusammenpassen. Selected bleibt
		// allein dem ausdrücklich benannten SelectedBeispiel vorbehalten.
		fixture{name: "kb-vorschlag-zweit", component: "kb", partial: "ctxKBSuggestion",
			data: kbCardDaten{Path: "docs/adr/0009-anbieterkosten.md", Score: 5,
				Reason: "begriffe: oauth (text), refresh (text), token (text)", InputID: "ctx-kb-1"}},
		fixture{name: "kb-vorschlag-selected-beispiel", component: "kb", partial: "ctxKBSuggestion",
			data: kbCardDaten{Path: "docs/adr/0009-anbieterkosten.md", Score: 5,
				Reason: "begriffe: oauth (text), refresh (text), token (text)", InputID: "ctx-kb-1", Selected: true}},
		fixture{name: "kb-vorschlag-sonderzeichen", component: "kb", partial: "ctxKBSuggestion",
			data: kbCardDaten{Path: `docs/foo # bar: "zitiert".md`, Score: 3,
				Reason: "Beispielpfad mit YAML-Sonderzeichen", InputID: "ctx-kb-sonderzeichen"}},
		// Matrix-Fixtures tragen eigene HTML-IDs, damit die Light/Dark-Matrix
		// und die Docs-Seite keine doppelten IDs zeigen (wie bei den Feld-
		// Fixtures); Markup und Daten entsprechen sonst kb-vorschlag.
		fixture{name: "kb-vorschlag-matrix-light", component: "kb", partial: "ctxKBSuggestion",
			data: kbCardDaten{Path: "docs/glossary/refresh-token.md", Score: 12,
				Reason: "begriffe: refresh (pfad), token (pfad), oauth (text), rotation (text)", InputID: "ctx-kb-matrix-light"}},
		fixture{name: "kb-vorschlag-matrix-dark", component: "kb", partial: "ctxKBSuggestion",
			data: kbCardDaten{Path: "docs/glossary/refresh-token.md", Score: 12,
				Reason: "begriffe: refresh (pfad), token (pfad), oauth (text), rotation (text)", InputID: "ctx-kb-matrix-dark"}},
		fixture{name: "kb-already", component: "kb", partial: "ctxKBAlready",
			data: kbCardDaten{Path: "docs/conventions/api.md",
				Reason: "begriffe: oauth (text), refresh (text)", ContextVia: "kb"}},
	)

	// Takeover-Fixtures über den produktiven Pfad (kontextTakeoverView). Die
	// Initial-Fixtures starten leer wie die Produktion; die Beispiel-Fixtures
	// zeigen den gefüllten visuellen Zustand mit den tatsächlichen
	// Registry-Suggestions des Testprojekts.
	takeover := func(name, mode string, entries []string) fixture {
		view := &registry.KBSuggestView{TakeOver: &registry.KBTakeOver{Mode: mode, Entries: entries}}
		_, data := kontextTakeoverView(view)
		if len(entries) > 0 {
			// Der produktive Initialzustand ignoriert Entries bewusst; nur die
			// ausdrücklich benannten Beispiel-Fixtures füllen den Code.
			data.Code = kontextTakeoverCode(mode == "append", entries)
		}
		return fixture{name: name, component: "takeover", partial: "ctxTakeover", data: data}
	}
	beispielPfade := []string{"docs/glossary/refresh-token.md", "docs/adr/0009-anbieterkosten.md"}
	out = append(out,
		takeover("takeover-create-initial", "create", nil),
		takeover("takeover-append-initial", "append", nil),
		takeover("takeover-create-beispiel", "create", beispielPfade),
		takeover("takeover-append-beispiel", "append", beispielPfade),
	)

	// Zustands- und Inhaltsblöcke aus den Partialen in kontextstates.html
	// (Paket D1). Die Daten spiegen das Kontext-Testprojekt 104/dev/backlog
	// (kontextStatesBeispielDaten und die Konstanten daneben); die Retry-URLs
	// entstehen über kontextURL wie in der Produktion. Ausdrücklich benannte
	// Beispielstates, die die Produktion im Testprojekt nicht ohne Weiteres
	// erzeugt: state-no-role (Projekt ohne Rollen in der Config), kb-error
	// (KB-Fehler) und takeover-none-note (fehlender Registry-Modus) — ihre
	// Parität steht auf Template-Ebene im Paritätstest.
	states := kontextStatesBeispielDaten()
	rollenFehler := aufgabenData{ID: "104", Role: "gibtsnicht", Format: registry.FormatMessages}
	rollenFehler.Err = kontextStatesRollenFehler
	out = append(out,
		fixture{name: "state-no-role", component: "kontext-state", partial: "ctxStateNoRole", data: nil},
		fixture{name: "state-error", component: "kontext-state", partial: "ctxStateError", data: rollenFehler},
		fixture{name: "explain-report", component: "kontext-inhalt", partial: "ctxExplainReport",
			data: aufgabenData{Report: kontextStatesReport}},
		fixture{name: "list-heading-messages", component: "kontext-inhalt", partial: "ctxListHeading",
			data: states.CtxMessageListHeading()},
		fixture{name: "list-heading-blocks", component: "kontext-inhalt", partial: "ctxListHeading",
			data: states.CtxBlockListHeading()},
		fixture{name: "markdown-block", component: "kontext-inhalt", partial: "ctxMarkdownBlock",
			data: kontextStatesMarkdown},
		fixture{name: "tokens-footnote-messages", component: "kontext-inhalt", partial: "ctxTokensFootnote",
			data: aufgabenData{View: &registry.ContextView{State: "backlog"}, Tokens: 44, StableTokens: 23}},
		fixture{name: "tokens-footnote-markdown", component: "kontext-inhalt", partial: "ctxTokensFootnote",
			data: aufgabenData{View: &registry.ContextView{State: "backlog"}, Tokens: 34, StableTokens: 20}},
		fixture{name: "exchange-footnote", component: "kontext-inhalt", partial: "ctxExchangeFootnote", data: nil},
		fixture{name: "kb-error", component: "kb", partial: "ctxKbError",
			data: aufgabenData{ID: "104", Role: "dev", Format: registry.FormatMessages, KBError: "kaputt"}},
		fixture{name: "kb-empty", component: "kb", partial: "ctxKbEmpty", data: nil},
		fixture{name: "takeover-mode-note-create", component: "takeover", partial: "ctxTakeoverModeNote", data: "create"},
		fixture{name: "takeover-mode-note-append", component: "takeover", partial: "ctxTakeoverModeNote", data: "append"},
		fixture{name: "takeover-readonly-note", component: "takeover", partial: "ctxTakeoverReadonlyNote", data: nil},
		fixture{name: "takeover-none-note", component: "takeover", partial: "ctxTakeoverNoneNote", data: nil},
	)
	return out
}

// gerendertesFixture ist ein Fixture mit seinem gerenderten Markup.
type gerendertesFixture struct {
	name      string
	component string
	partial   string
	html      string
	data      any
}

// renderFixture rendert ein Fixture über dasselbe Partial wie die Produktion.
func renderFixture(t *template.Template, f fixture) (string, error) {
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, f.partial, f.data); err != nil {
		return "", fmt.Errorf("fixture %s: %w", f.name, err)
	}
	return buf.String(), nil
}

// fixtureTemplates parst alle geteilten Partials, die der Generator rendert:
// Basiskomponenten (components.html), Chrome (chrome.html), Kontext
// (kontext.html), Kontext-Shell (kontextshell.html) und Kontext-Zustände
// (kontextstates.html), Sprint-Seiten (sprints.html), Sprint-Detail-Hüllen
// (sprintcards.html) und Sprint-Header (sprintheader.html) sowie die
// Board-Aufgabenkarte (boardtask.html), die Recovery-Warnkarte
// (boardrecovery.html), die mobilen Startkarten (mobilecards.html) und das
// mobile Board (mobileboard.html). Produktion und Generator verwenden
// dieselben Definitionen. Die board.html selbst bleibt draußen: ihr define
// "stil" kollidierte mit dem von sprints.html (html/template duldet keine
// mehrfachen Definitionen), und kein Fixture rendert die Seitenwurzel.
// mobileboard.html, boardrecovery.html, sprintheader.html und
// kontextstates.html tragen kein define "stil" und dank der Trim-Marker
// keinen Root-Text, darum sind sie hier sicher dabei.
func fixtureTemplates() *template.Template {
	return template.Must(template.New("fixtures").Funcs(funcs).
		Parse(chromeHTML + componentsHTML + kontextHTML + kontextshellHTML + kontextstatesHTML + sprintsHTML + boardTaskHTML + mobilecardsHTML + sprintcardsHTML + sprintheaderHTML + mobileBoardHTML + boardRecoveryHTML))
}

// renderFixtures rendert alle Fixtures mit den geteilten Partials.
func renderFixtures() ([]gerendertesFixture, error) {
	t := fixtureTemplates()
	var out []gerendertesFixture
	for _, f := range fixtures() {
		html, err := renderFixture(t, f)
		if err != nil {
			return nil, err
		}
		out = append(out, gerendertesFixture{name: f.name, component: f.component,
			partial: f.partial, html: html, data: f.data})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out, nil
}

// fixtureJSONEintrag ist ein Fixture im Austauschformat für Storybook.
type fixtureJSONEintrag struct {
	Component string `json:"component"`
	Partial   string `json:"partial"`
	HTML      string `json:"html"`
	Data      any    `json:"data"`
}

// fixturesDokument baut das deterministische JSON-Dokument. encoding/json
// sortiert die Map-Schlüssel; Einrückung und Escape-Verhalten stehen fest.
func fixturesDokument(gerendert []gerendertesFixture) ([]byte, error) {
	eintraege := make(map[string]fixtureJSONEintrag, len(gerendert))
	for _, f := range gerendert {
		eintraege[f.name] = fixtureJSONEintrag{
			Component: f.component, Partial: f.partial, HTML: f.html, Data: f.data}
	}
	dok := struct {
		Hinweis  string                        `json:"hinweis"`
		Fixtures map[string]fixtureJSONEintrag `json:"fixtures"`
	}{
		Hinweis:  "Generiert von cmd/fixtures (go run ./cmd/fixtures) aus internal/ui/components.html, chrome.html, kontext.html, kontextshell.html, kontextstates.html, sprints.html, sprintcards.html, sprintheader.html, boardtask.html, boardrecovery.html, mobilecards.html und mobileboard.html. Nicht von Hand ändern; der Go-Test meldet veraltete Dateien.",
		Fixtures: eintraege,
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(dok); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// WriteFixtures schreibt alle Fixtures als je eine HTML-Datei plus
// fixtures.json nach dir und räumt verwaiste HTML-Dateien desselben
// Generators ab. Der Node-Container braucht dafür kein Go; die Dateien
// werden committed.
func WriteFixtures(dir string) error {
	gerendert, err := renderFixtures()
	if err != nil {
		return err
	}
	dok, err := fixturesDokument(gerendert)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	namen := make(map[string]bool, len(gerendert))
	for _, f := range gerendert {
		namen[f.name] = true
		if err := os.WriteFile(filepath.Join(dir, f.name+".html"), []byte(f.html), 0o644); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "fixtures.json"), dok, 0o644); err != nil {
		return err
	}
	einträge, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range einträge {
		name := strings.TrimSuffix(e.Name(), ".html")
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".html") || namen[name] {
			continue
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}
