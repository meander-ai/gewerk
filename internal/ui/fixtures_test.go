package ui

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/event"
)

// generatedDir ist das committed Fixture-Verzeichnis relativ zum Paket.
var generatedDir = filepath.Join("..", "..", "storybook", "src", "generated")

// TestGenerierteFixturesSindAktuell vergleicht die committed Dateien unter
// storybook/src/generated mit einem frischen Render. Schlägt er fehl, sind
// Templates oder Fixture-Daten geändert worden, ohne neu zu generieren.
func TestGenerierteFixturesSindAktuell(t *testing.T) {
	t.Parallel()
	gerendert, err := renderFixtures()
	if err != nil {
		t.Fatal(err)
	}
	wunsch, err := fixturesDokument(gerendert)
	if err != nil {
		t.Fatal(err)
	}
	hinweis := "mit `go run ./cmd/fixtures` im Repo-Root neu erzeugen und committen"
	ist, err := os.ReadFile(filepath.Join(generatedDir, "fixtures.json"))
	if err != nil {
		t.Fatalf("fixtures.json fehlt — %s: %v", hinweis, err)
	}
	if !bytes.Equal(ist, wunsch) {
		t.Errorf("storybook/src/generated/fixtures.json ist veraltet — %s", hinweis)
	}
	namen := make(map[string]bool, len(gerendert))
	for _, f := range gerendert {
		namen[f.name] = true
		ist, err := os.ReadFile(filepath.Join(generatedDir, f.name+".html"))
		if err != nil {
			t.Errorf("Fixture %s fehlt — %s", f.name, hinweis)
			continue
		}
		if string(ist) != f.html {
			t.Errorf("Fixture %s ist veraltet — %s", f.name, hinweis)
		}
	}
	einträge, err := os.ReadDir(generatedDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range einträge {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".html") {
			continue
		}
		if name := strings.TrimSuffix(e.Name(), ".html"); !namen[name] {
			t.Errorf("verwaiste Fixture-Datei %s — %s", e.Name(), hinweis)
		}
	}
}

func TestFixtureNamenSindEindeutig(t *testing.T) {
	t.Parallel()
	gesehen := map[string]bool{}
	for _, f := range fixtures() {
		if gesehen[f.name] {
			t.Errorf("Fixture-Name doppelt: %s", f.name)
		}
		gesehen[f.name] = true
		switch f.partial {
		case "dsButton", "dsField", "dsStatus",
			"mobileKopf", "mobileNavigation",
			"ctxMessage", "ctxTakeover", "ctxTakeoverControls", "ctxErrorActions", "ctxSummary",
			"ctxKBSuggestion", "ctxKBAlready", "ctxLoading",
			"ctxEmpty", "ctxError",
			"ctxControls", "ctxTabs",
			"sprintTask":
		default:
			t.Errorf("Fixture %s nutzt unbekanntes Partial %q", f.name, f.partial)
		}
	}
}

// fixtureHTML rendert ein Fixture zum Vergleich mit produktiven Seiten.
func fixtureHTML(t *testing.T, name string) string {
	t.Helper()
	tmpl := fixtureTemplates()
	for _, f := range fixtures() {
		if f.name == name {
			html, err := renderFixture(tmpl, f)
			if err != nil {
				t.Fatal(err)
			}
			return html
		}
	}
	t.Fatalf("Fixture %s unbekannt", name)
	return ""
}

// TestFixtureMarkupErscheintInProduktion beweist die Parität in die andere
// Richtung: Die produktiven Seiten rendern dieselben Partials, und bei
// gleichen Daten erscheint das Fixture-Markup bytegleich in der Seite.
func TestFixtureMarkupErscheintInProduktion(t *testing.T) {
	// Kein t.Parallel: server(t) setzt Umgebungsvariablen.
	s, _ := server(t)

	// Button: der Anlegen-Knopf des Boards nutzt dsButton mit denselben
	// Daten wie das Fixture.
	if want := fixtureHTML(t, "button-secondary-submit"); !strings.Contains(seite(t, s, "/board"), want) {
		t.Errorf("Board enthält das Button-Fixture nicht: %s", want)
	}

	// Feld: die Sprint-Planung nutzt dsField; bei einem Sprint namens
	// "oauth-refresh" entsprechen die produktiven Daten dem Fixture.
	if code, env := post(t, s, Route("sprint.create"), map[string]any{"name": "oauth-refresh"}); code != http.StatusOK {
		t.Fatalf("sprint.create: %+v", env.Error)
	}
	planung := seite(t, s, "/sprint/oauth-refresh")
	if want := fixtureHTML(t, "field-readonly"); !strings.Contains(planung, want) {
		t.Errorf("Sprint-Planung enthält das Feld-Fixture nicht: %s", want)
	}

	// Status: eine bereite Aufgabe in der Planungsliste trägt das Fixture.
	for _, call := range []struct {
		route string
		body  map[string]any
	}{
		{Route("task.create"), map[string]any{"task": "1", "title": "Erste"}},
		{Route("sprint.add"), map[string]any{"name": "oauth-refresh", "task": "1"}},
	} {
		if code, env := post(t, s, call.route, call.body); code != http.StatusOK {
			t.Fatalf("%s: %+v", call.route, env.Error)
		}
	}
	planung = seite(t, s, "/sprint/oauth-refresh")
	if want := fixtureHTML(t, "status-bereit"); !strings.Contains(planung, want) {
		t.Errorf("Planungszeile enthält das Status-Fixture nicht: %s", want)
	}
}

// TestKostenlimitFixtureErscheintAufMobilerStartkarte prüft den
// Kostenlimit-Pfad: Ton und Text kommen produktiv aus mobileSprintStatus,
// nicht aus statusTone (Coverage #16).
func TestKostenlimitFixtureErscheintAufMobilerStartkarte(t *testing.T) {
	s, _ := mobileBudgetServer(t)
	if want := fixtureHTML(t, "status-kostenlimit"); !strings.Contains(seite(t, s, "/"), want) {
		t.Errorf("Mobile Startkarte enthält das Kostenlimit-Fixture nicht: %s", want)
	}
}

// TestKontextFixturesErscheinenInProduktion prüft die Byte-Parität der
// Kontext-/Chrome-Fixtures gegen die produktiven Seiten desselben
// Testprojekts: Die Fixture-Daten spiegeln die Registry-Ausgabe, und bei
// gleichen Daten muss das Partial-Markup bytegleich in der Seite erscheinen.
func TestKontextFixturesErscheinenInProduktion(t *testing.T) {
	// Kein t.Parallel: server(t) setzt Umgebungsvariablen.
	s, _ := kontextFixtureServer(t, false)
	messages := seite(t, s, "/aufgabe/104?tab=kontext&role=dev&format=messages")
	for _, name := range []string{
		"message-rolle", "message-system", "message-user", "message-auftrag",
		"summary-messages", "kb-vorschlag", "kb-already",
		"takeover-create-initial", "mobile-kopf-kontext", "navigation-aufgaben",
		"loading",
	} {
		if want := fixtureHTML(t, name); !strings.Contains(messages, want) {
			t.Errorf("Messages-Seite enthält Fixture %s nicht bytegleich", name)
		}
	}
	markdown := seite(t, s, "/aufgabe/104?tab=kontext&role=dev&format=markdown")
	if want := fixtureHTML(t, "summary-markdown"); !strings.Contains(markdown, want) {
		t.Error("Markdown-Seite enthält summary-markdown nicht bytegleich")
	}
	if want := fixtureHTML(t, "navigation-sprint"); !strings.Contains(seite(t, s, "/sprint"), want) {
		t.Error("Sprint-Liste enthält navigation-sprint nicht bytegleich")
	}
	// Das Board zeigt produktiv die Problemezahl; das Kopffixture ist davon
	// unabhängig und muss trotzdem bytegleich erscheinen.
	board := seite(t, s, "/board")
	if want := fixtureHTML(t, "mobile-kopf-board"); !strings.Contains(board, want) {
		t.Error("Board enthält mobile-kopf-board nicht bytegleich")
	}
}

// TestTakeoverControlsFixturesErscheinenInProduktion prüft die Byte-Parität
// der vollständigen Takeover-Bedienelemente (Partial ctxTakeoverControls) auf
// realen produktiven Seiten mit echten Create-/Append-Daten: disabled Button,
// verstecktes Panel mit Zurück-Knopf, ctxTakeover im Grid, Modus-Hinweis und
// Fußzeile müssen bytegleich aus dem Fixture in der Seite erscheinen.
func TestTakeoverControlsFixturesErscheinenInProduktion(t *testing.T) {
	// Kein t.Parallel: server(t) setzt Umgebungsvariablen.
	s, _ := kontextFixtureServer(t, false)
	for _, pfad := range []string{
		"/aufgabe/104?tab=kontext&role=dev&format=messages",
		"/aufgabe/104?tab=kontext&role=dev&format=markdown",
	} {
		page := seite(t, s, pfad)
		if want := fixtureHTML(t, "takeover-controls-create-initial"); !strings.Contains(page, want) {
			t.Errorf("%s enthält das Create-Controls-Fixture nicht bytegleich", pfad)
		}
		if got := strings.Count(page, `data-action="takeover"`); got != 1 {
			t.Errorf("%s: Takeover-Button = %d, erwartet genau 1 (Partial-Nutzung)", pfad, got)
		}
	}

	// Append: echte Append-Daten (vorhandener KB-Block der Aufgabe).
	s2, _ := kontextFixtureServer(t, true)
	appendSeite := seite(t, s2, "/aufgabe/104?tab=kontext&role=dev&format=messages")
	if want := fixtureHTML(t, "takeover-controls-append-initial"); !strings.Contains(appendSeite, want) {
		t.Error("Append-Seite enthält das Append-Controls-Fixture nicht bytegleich")
	}
	if strings.Contains(appendSeite, fixtureHTML(t, "takeover-controls-create-initial")) {
		t.Error("Append-Seite enthält zusätzlich das Create-Controls-Fixture")
	}
}

// TestKontextTakeoverControlsPartialIstEinzigeMarkupQuelle prüft auf
// Template-Quelltextebene, dass der Bedienblock genau einmal als Partial
// definiert und produktiv aufgerufen wird — und dass der Fall „Registry-Modus
// fehlt oder unbekannt“ separat und unverändert inline bleibt.
func TestKontextTakeoverControlsPartialIstEinzigeMarkupQuelle(t *testing.T) {
	t.Parallel()
	for _, want := range []string{
		`{{- define "ctxTakeoverControls"}}`,
		`{{template "ctxTakeoverControls" .CtxTakeoverControlsDaten}}`,
		`{{template "ctxTakeover" .Takeover}}`,
	} {
		if got := strings.Count(kontextHTML, want); got != 1 {
			t.Errorf("kontext.html: %q = %d, erwartet genau 1", want, got)
		}
	}
	// Das Button-/Panel-Markup steht nur noch im Define, nicht mehr inline
	// an der Aufrufstelle.
	for _, markup := range []string{
		`<button class="button primary ctx-takeover-button"`,
		`<section class="ctx-interactive-panel" data-takeover-panel hidden>`,
		`Nur lesen · Auswahl und Übernahme bewusst vorbereiten`,
		`Modus laut Registry: `,
	} {
		if got := strings.Count(kontextHTML, markup); got != 1 {
			t.Errorf("kontext.html: %q = %d, erwartet genau 1 (nur im Partial)", markup, got)
		}
	}
	// Der unbekannte/fehlende Registry-Modus bleibt eine separate,
	// unveränderte Inline-Zeile außerhalb des Partials.
	if got := strings.Count(kontextHTML, `Keine Übernahmvorschau: Der Registry-Modus fehlt oder ist unbekannt.`); got != 1 {
		t.Errorf("kontext.html: Alert-Zeile für unbekannten Modus = %d, erwartet genau 1", got)
	}
	// Der Partial-Aufruf steht im TakeoverMode-Zweig (zwischen if und else).
	aufrufImModusZweig := regexp.MustCompile(
		`\{\{if \.TakeoverMode\}\}\s*\{\{template "ctxTakeoverControls" \.CtxTakeoverControlsDaten\}\}\s*\{\{else\}\}`,
	)
	if !aufrufImModusZweig.MatchString(kontextHTML) {
		t.Error("kontext.html: ctxTakeoverControls muss im TakeoverMode-Zweig aufgerufen werden")
	}
}

// TestKontextControlsTabsFixturesErscheinenInProduktion prüft die
// Byte-Parität der Controls- und Tabs-Fixtures (Partials ctxControls und
// ctxTabs) gegen die produktive Desktop-Kontextseite desselben
// Testprojekts: Formular mit Rollen-/Format-/Sichtwechsel, Desktop-Link und
// noscript-Fallback sowie die Aufgabenbereiche-Navigation müssen bytegleich
// aus den Fixtures in der Seite erscheinen.
func TestKontextControlsTabsFixturesErscheinenInProduktion(t *testing.T) {
	// Kein t.Parallel: server(t) setzt Umgebungsvariablen.
	s, _ := kontextFixtureServer(t, false)
	seite := seite(t, s, "/aufgabe/104?tab=kontext&role=dev&format=messages&desktop=1")
	for _, name := range []string{"kontext-controls", "kontext-tabs"} {
		if want := fixtureHTML(t, name); !strings.Contains(seite, want) {
			t.Errorf("Desktop-Kontextseite enthält Fixture %s nicht bytegleich", name)
		}
	}
	// Das Formular steht genau einmal (Partial-Nutzung, keine Inline-Kopie).
	if got := strings.Count(seite, `<form class="ctx-controls"`); got != 1 {
		t.Errorf("Desktop-Kontextseite: ctx-controls-Formular = %d, erwartet genau 1", got)
	}
	if got := strings.Count(seite, `<nav class="ctx-tabs"`); got != 1 {
		t.Errorf("Desktop-Kontextseite: ctx-tabs-Navigation = %d, erwartet genau 1", got)
	}
}

// TestKontextControlsTabsPartialSindEinzigeMarkupQuelle prüft auf
// Template-Quelltextebene, dass Formular und Navigation genau einmal als
// Partial definiert und produktiv aufgerufen werden — das Markup steht nur
// noch im Define, nicht mehr inline an der Aufrufstelle.
func TestKontextControlsTabsPartialSindEinzigeMarkupQuelle(t *testing.T) {
	t.Parallel()
	for _, want := range []string{
		`{{- define "ctxControls"}}`,
		`{{- define "ctxTabs"}}`,
		`{{template "ctxControls" .CtxControlsDaten}}`,
		`{{template "ctxTabs" .CtxTabsDaten}}`,
	} {
		if got := strings.Count(kontextHTML, want); got != 1 {
			t.Errorf("kontext.html: %q = %d, erwartet genau 1", want, got)
		}
	}
	// Formular- und Navigations-Markup steht nur noch im Define.
	for _, markup := range []string{
		`<form class="ctx-controls" method="get"`,
		`<nav class="ctx-tabs" aria-label="Aufgabenbereiche">`,
		`<a class="button secondary ctx-desktop-link" href="{{.DesktopURL}}">Desktop</a>`,
		`<a class="on" aria-current="page" href="{{.KontextURL}}">Kontext</a>`,
	} {
		if got := strings.Count(kontextHTML, markup); got != 1 {
			t.Errorf("kontext.html: %q = %d, erwartet genau 1 (nur im Partial)", markup, got)
		}
	}
	// Der Controls-Aufruf steht weiterhin in der Rollen-Guard.
	aufrufInRollenGuard := regexp.MustCompile(
		`\{\{if \.Roles\}\}\s*\{\{template "ctxControls" \.CtxControlsDaten\}\}\s*\{\{end\}\}`,
	)
	if !aufrufInRollenGuard.MatchString(kontextHTML) {
		t.Error("kontext.html: ctxControls muss in der Rollen-Guard aufgerufen werden")
	}
}

// TestStateFixturesErscheinenInProduktion prüft die Byte-Parität der
// Empty-/Fehlerhüllen-Fixtures aus den Partialen ctxEmpty und ctxError:
// kb-leer auf der produktiven Seite einer Aufgabe ohne KB-Treffer,
// error-kontext auf einer synthetischen Kontext-Fehlerseite mit denselben
// Daten wie das Fixture (gleiches Muster wie error-actions) und die echte
// Kontext-Fehlerseite auf die Hüllenstruktur mit produktiver Meldung.
func TestStateFixturesErscheinenInProduktion(t *testing.T) {
	// Kein t.Parallel: server(t) setzt Umgebungsvariablen.
	s, _ := kontextFixtureServer(t, false)

	// KB-Leerzustand: Aufgabe 105 ohne KB-Treffer rendert das Fixture
	// bytegleich (die Texte sind produktive Konstanten aus kontext.go).
	if code, env := post(t, s, Route("task.create"), map[string]any{"task": "105", "title": "Quantencomputing"}); code != http.StatusOK {
		t.Fatalf("task.create: %+v", env.Error)
	}
	if code, env := post(t, s, Route("task.edit"), map[string]any{
		"task": "105", "section": "Beschreibung", "text": "Verschränkung und Superposition.",
	}); code != http.StatusOK {
		t.Fatalf("task.edit: %+v", env.Error)
	}
	leer := seite(t, s, "/aufgabe/105?tab=kontext&role=dev&format=messages")
	if want := fixtureHTML(t, "kb-leer"); !strings.Contains(leer, want) {
		t.Errorf("Leerzustands-Seite enthält das kb-leer-Fixture nicht bytegleich")
	}

	// Echte Kontext-Fehlerseite (unbekannte Rolle): die Hülle steht mit
	// produktivem Titel, maskierter Registry-Meldung und Retry-Link auf
	// der Seite — die Partial-Daten kommen unverändert aus kontext.go.
	fehler := seite(t, s, "/aufgabe/104?tab=kontext&role=gibtsnicht&format=messages")
	for _, want := range []string{
		"<section class=\"ctx-state ctx-error\" role=\"alert\">\n      <h3>Kontext konnte nicht geladen werden</h3>\n      <p>rolle &#34;gibtsnicht&#34; ist nicht definiert</p>",
		`<a class="button primary ctx-retry" href="/aufgabe/104?format=messages&amp;role=gibtsnicht&amp;tab=kontext">Erneut versuchen</a>`,
	} {
		if !strings.Contains(fehler, want) {
			t.Errorf("Kontext-Fehlerseite fehlt %q", want)
		}
	}

	// error-kontext auf einer synthetischen Fehlerseite mit denselben
	// Daten wie das Fixture (Muster wie TestKontextErrorActionsSindDerProduktiveRetryLink).
	d := aufgabenData{ID: "104", Task: true, Tab: "kontext", Roles: []string{"dev"}, Role: "dev",
		Format: "messages", Desktop: true, Err: "Die Registry meldet: Projektkonfiguration ungültig."}
	d.Pilot, d.Kontext = true, true
	var out strings.Builder
	if err := aufgabenTmpl.Execute(&out, d); err != nil {
		t.Fatal(err)
	}
	if want := fixtureHTML(t, "error-kontext"); !strings.Contains(out.String(), want) {
		t.Errorf("Synthetische Fehlerseite enthält das error-kontext-Fixture nicht bytegleich")
	}
	if want := fixtureHTML(t, "error-actions"); !strings.Contains(out.String(), want) {
		t.Errorf("Synthetische Fehlerseite enthält das error-actions-Fixture nicht bytegleich")
	}
}

// TestSprintTaskFixturesErscheinenInProduktion prüft die Byte-Parität der
// Sprintzeilen-Fixtures gegen die produktiven Seiten: Planung, Lauf und
// Budget rendern je Zeile dasselbe Partial sprintTask; bei gleichen Daten
// muss das Fixture-Markup bytegleich in der Seite erscheinen. Das Budget
// nutzt nachweislich dieselbe Running-Variante wie der Lauf (Integrationstest
// statt eigener Budget-Zeilenstory, Coverage #17–21). Die Fixture-Daten
// (Tasks 1–4) spiegeln genau dieses Setup.
func TestSprintTaskFixturesErscheinenInProduktion(t *testing.T) {
	// Kein t.Parallel: server(t) setzt Umgebungsvariablen.
	s, root := server(t)
	for _, call := range []struct {
		route string
		body  map[string]any
	}{
		{Route("sprint.create"), map[string]any{"name": "s1"}},
		{Route("task.create"), map[string]any{"task": "1", "title": "Erste"}},
		{Route("task.create"), map[string]any{"task": "2", "title": "Zweite"}},
		{Route("task.create"), map[string]any{"task": "3", "title": "Dritte"}},
		{Route("task.create"), map[string]any{"task": "4", "title": "Vierte"}},
		{Route("sprint.add"), map[string]any{"name": "s1", "task": "1"}},
		{Route("sprint.add"), map[string]any{"name": "s1", "task": "2"}},
		{Route("sprint.add"), map[string]any{"name": "s1", "task": "3"}},
		{Route("sprint.add"), map[string]any{"name": "s1", "task": "4"}},
	} {
		if code, env := post(t, s, call.route, call.body); code != http.StatusOK {
			t.Fatalf("%s: %+v", call.route, env.Error)
		}
	}
	// Aufgaben 3 und 4 zurückstellen (ein gescheiterter Versuch je Aufgabe).
	// Direkte Schreibzugriffe nutzen Uhren im selben Monat wie der Testserver
	// (2026-08), damit die monatliche Log-Rotation die fachliche Reihenfolge
	// nicht umkehrt.
	p, err := engine.Open(root, func() time.Time {
		return time.Date(2026, 8, 25, 9, 59, 0, 0, time.UTC)
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"3", "4"} {
		rel := []event.Rel{{Object: event.TaskObj(id), Qualifier: "subject"},
			{Object: event.SprintObj("s1"), Qualifier: "sprint"}}
		if _, err := p.Events.Append(event.TypeSprintAttempt,
			map[string]any{"task": id, "role": "dev", "outcome": "gescheitert",
				"from": "backlog", "to": "backlog"}, rel); err != nil {
			t.Fatal(err)
		}
		if _, err := p.Events.Append(event.TypeTaskDeferred,
			map[string]any{"sprint": "s1", "attempts": 1}, rel); err != nil {
			t.Fatal(err)
		}
	}

	// Planung: bereit und zurückgestellt in der Planungsvariante.
	planung := seite(t, s, "/sprint/s1")
	for _, name := range []string{"sprint-zeile-bereit-planung", "sprint-zeile-zurueckgestellt-planung"} {
		if want := fixtureHTML(t, name); !strings.Contains(planung, want) {
			t.Errorf("Planung enthält Fixture %s nicht bytegleich", name)
		}
	}
	if strings.Contains(planung, `class="running-task"`) {
		t.Error("Planung enthält eine Lauf-Zeile")
	}

	// Lauf: dieselben fachlichen Daten in der Running-Variante; Entfernen
	// bleibt der Planung vorbehalten.
	sprintLock(t, root, "s1")
	lauf := seite(t, s, "/sprint/s1")
	for _, name := range []string{"sprint-zeile-bereit-lauf", "sprint-zeile-zurueckgestellt-lauf"} {
		if want := fixtureHTML(t, name); !strings.Contains(lauf, want) {
			t.Errorf("Lauf enthält Fixture %s nicht bytegleich", name)
		}
	}
	if strings.Contains(lauf, `class="planning-task"`) || strings.Contains(lauf, "task-remove") {
		t.Error("Lauf enthält Planungselemente (Entfernen ist nur Planung)")
	}

	// Budget: eigener Server mit Kostenlimit-Abschluss. Die Zeile muss
	// bytegleich zur Running-Variante desselben Fachdatums sein — das Budget
	// verwendet dasselbe Running-Partial, keine eigene Zeilenstory.
	s2, root2 := server(t)
	for _, call := range []struct {
		route string
		body  map[string]any
	}{
		{Route("sprint.create"), map[string]any{"name": "s1", "budget": "5"}},
		{Route("task.create"), map[string]any{"task": "2", "title": "Zweite"}},
		{Route("sprint.add"), map[string]any{"name": "s1", "task": "2"}},
	} {
		if code, env := post(t, s2, call.route, call.body); code != http.StatusOK {
			t.Fatalf("%s: %+v", call.route, env.Error)
		}
	}
	p2, err := engine.Open(root2, func() time.Time {
		return time.Date(2026, 8, 25, 9, 56, 0, 0, time.UTC)
	})
	if err != nil {
		t.Fatal(err)
	}
	sprintRel := []event.Rel{{Object: event.SprintObj("s1"), Qualifier: "subject"}}
	if _, err := p2.Events.Append(event.TypeSprintStarted, nil, sprintRel); err != nil {
		t.Fatal(err)
	}
	p2Finished, err := engine.Open(root2, func() time.Time {
		return time.Date(2026, 8, 25, 10, 0, 0, 0, time.UTC)
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p2Finished.Events.Append(event.TypeSprintFinished,
		map[string]any{"reason": "kostenlimit"}, sprintRel); err != nil {
		t.Fatal(err)
	}
	budget := seite(t, s2, "/sprint/s1")
	if !strings.Contains(budget, `class="running-card budget-card"`) {
		t.Fatal("Budget-Ansicht nicht erreicht")
	}
	if want := fixtureHTML(t, "sprint-zeile-bereit-lauf"); !strings.Contains(budget, want) {
		t.Error("Budget enthält das Running-Fixture nicht bytegleich")
	}

	// Legacy: ein geschlossener Sprint ohne Pilot-Scope behält seine eigenen
	// Zeilen und ruft das Partial nicht auf.
	s3, _ := server(t)
	for _, call := range []struct {
		route string
		body  map[string]any
	}{
		{Route("sprint.create"), map[string]any{"name": "s1"}},
		{Route("task.create"), map[string]any{"task": "1", "title": "Erste"}},
		{Route("sprint.add"), map[string]any{"name": "s1", "task": "1"}},
		{Route("sprint.close"), map[string]any{"name": "s1"}},
	} {
		if code, env := post(t, s3, call.route, call.body); code != http.StatusOK {
			t.Fatalf("%s: %+v", call.route, env.Error)
		}
	}
	legacy := seite(t, s3, "/sprint/s1")
	if !strings.Contains(legacy, `class="sprint-aufgabe"`) {
		t.Error("Legacy-Ansicht verliert ihre eigenen Zeilen")
	}
	if strings.Contains(legacy, `class="planning-task"`) || strings.Contains(legacy, `class="running-task"`) {
		t.Error("Legacy-Ansicht rendert das neue Partial")
	}
}
