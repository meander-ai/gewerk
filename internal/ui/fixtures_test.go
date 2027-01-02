package ui

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/pricing"
	"github.com/meander-ai/gewerk/internal/registry"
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
			"ctxEmpty", "ctxError", "ctxShellHeader",
			"ctxControls", "ctxTabs",
			"sprintTask", "sprintListeZeile", "boardTask", "boardStranded",
			"sprintRunningCard", "sprintBudgetCard", "sprintPlanningCard", "sprintMetrics",
			"sprintStartHeader", "sprintStartEmpty", "sprintListeHeader",
			"sprintRunningHeader", "sprintBudgetHeader", "sprintPlanningHeader",
			"mobileSprintCard", "mobileAddCard", "mobileValuesCard", "mobileProblemsLink",
			"mobileBoardNewTask", "mobileBoardTask", "mobileBoardColumn", "mobileBoard":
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
	// Die Shell-Definitionen liegen kanonisch in kontextshell.html; die
	// Aufrufstellen verteilen sich auf kontext.html und diese Shell-Datei.
	quelle := kontextHTML + kontextshellHTML
	for _, want := range []string{
		`{{- define "ctxControls"}}`,
		`{{- define "ctxTabs"}}`,
		`{{template "ctxControls" .CtxControlsDaten}}`,
		`{{template "ctxTabs" .CtxTabsDaten}}`,
	} {
		if got := strings.Count(quelle, want); got != 1 {
			t.Errorf("kontext.html+kontextshell.html: %q = %d, erwartet genau 1", want, got)
		}
	}
	// Formular- und Navigations-Markup steht nur noch im Define.
	for _, markup := range []string{
		`<form class="ctx-controls" method="get"`,
		`<nav class="ctx-tabs" aria-label="Aufgabenbereiche">`,
		`<a class="button secondary ctx-desktop-link" href="{{.DesktopURL}}">Desktop</a>`,
		`<a class="on" aria-current="page" href="{{.KontextURL}}">Kontext</a>`,
	} {
		if got := strings.Count(quelle, markup); got != 1 {
			t.Errorf("kontext.html+kontextshell.html: %q = %d, erwartet genau 1 (nur im Partial)", markup, got)
		}
	}
	// Der Controls-Aufruf steht weiterhin in der Rollen-Guard der Shell.
	aufrufInRollenGuard := regexp.MustCompile(
		`\{\{if \.Roles\}\}\s*\{\{template "ctxControls" \.CtxControlsDaten\}\}\s*\{\{end\}\}`,
	)
	if !aufrufInRollenGuard.MatchString(kontextshellHTML) {
		t.Error("kontextshell.html: ctxControls muss in der Rollen-Guard aufgerufen werden")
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

// TestSprintListeFixturesErscheinenInProduktion prüft die Byte-Parität der
// Sprint-Listen-Zeilen: Die liste-Seite rendert jede Zeile über dasselbe
// Partial sprintListeZeile, das die Fixtures speisen. Der Test rendert die
// Seite mit den geteilten Beispiel-Einträgen (sprintListeBeispielEintraege)
// und verlangt jedes Fixture-Markup bytegleich in der Ausgabe; so bleiben
// Fixtures und Seite an denselben Daten hängen, ohne dass Registry-Szenarien
// die Kosten- und Währungsfelder erraten müssten.
func TestSprintListeFixturesErscheinenInProduktion(t *testing.T) {
	t.Parallel()
	d := sprintListData{chrome: chrome{Brand: "gewerk", Nav: "sprint", Pilot: true},
		Sprints: sprintListeBeispielEintraege()}
	var buf bytes.Buffer
	if err := sprintsTmpl.ExecuteTemplate(&buf, "liste", d); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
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
		name := "sprint-liste-zeile-" + state
		if !strings.Contains(html, fixtureHTML(t, name)) {
			t.Errorf("Fixture %s erscheint nicht bytegleich in der Sprint-Liste", name)
		}
	}
	// Die Seite trägt den Pilot-Scope und das Sprungziel des Formulars.
	if !strings.Contains(html, `class="pilot"`) {
		t.Error("Sprint-Liste ohne Pilot-Scope")
	}
	if !strings.Contains(html, `id="anlegen"`) {
		t.Error("Anlegeformular hat kein Sprungziel")
	}
}

// TestBoardTaskFixturesErscheinenInProduktion beweist die Byte-Parität der
// Board-Aufgabenkarten gegen die echte Seite /board: Die Backlog-Karte des
// Fixtures spiegelt das Setup Aufgabe 1 „Erste“ in backlog mit Zug ready,
// Weiter-Knopf und Kontext-Link; die End-Karte erscheint nach dem Verschieben
// in den Endzustand ohne Weiter-Knopf; die Fanout-Karte erscheint in einem
// echten Registry-Szenario mit Perspektiven (Coverage B5).
func TestBoardTaskFixturesErscheinenInProduktion(t *testing.T) {
	// Kein t.Parallel: server(t) setzt Umgebungsvariablen.
	s, _ := server(t)
	if code, env := post(t, s, Route("task.create"), map[string]any{"task": "1", "title": "Erste"}); code != http.StatusOK {
		t.Fatalf("create: %+v", env.Error)
	}
	html := seite(t, s, "/board")
	if !strings.Contains(html, fixtureHTML(t, "board-task-backlog")) {
		t.Errorf("Fixture board-task-backlog erscheint nicht bytegleich auf /board")
	}
	// Endzustand: kein Weiter-Knopf, dafür die End-Karte bytegleich.
	// Der Weg folgt den Kanten der Testkonfiguration (backlog→ready→doing→
	// review→done); ein direkter Sprung wäre kein erlaubter Übergang.
	for _, to := range []string{"ready", "doing", "review", "done"} {
		if code, env := post(t, s, Route("task.move"), map[string]any{"task": "1", "to": to}); code != http.StatusOK {
			t.Fatalf("move %s: %+v", to, env.Error)
		}
	}
	html = seite(t, s, "/board")
	if !strings.Contains(html, fixtureHTML(t, "board-task-end")) {
		t.Errorf("Fixture board-task-end erscheint nicht bytegleich auf /board")
	}
	if strings.Contains(html, "board-task-backlog") {
		t.Errorf("Backlog-Karte steht noch im Endzustand")
	}

	// Fanout (Coverage B5): eigener Server mit einer Fanout-Konfiguration,
	// sofort befragt, weil FindRoot die Umgebungsvariable GEWERK_ROOT
	// vorzieht und server(t) sie je Server neu setzt. Die Registry füllt
	// BoardView.Fanout über fanoutView (registry/next.go), sobald die Spalte
	// einen Übergang mit `fanout` und Quorum-Gate trägt; die Perspektiven
	// zählen die Artefaktdateien je Rolle im Aufgabenverzeichnis
	// (gate.Tally: Datei vorhanden und nicht leer heißt geliefert). Das
	// Szenario erzeugt genau den FanoutView des Fixtures board-task-fanout:
	// Aufgabe 3 „Dritte“ in review, Züge doing/done (Config.AllowedNext in
	// Spaltenfolge), eine gelieferte Perspektive (sec) und eine offene
	// (security) — Have 1, Total 2, Open ["security"].
	s2, root2 := server(t)
	cfg := `{"version":1,
	  "board":{"states":["backlog","doing","review","done"],"start":"backlog","end":"done"},
	  "transitions":[
	    {"from":"backlog","to":"doing"},
	    {"from":"doing","to":"review"},
	    {"from":"review","to":"doing"},
	    {"from":"review","to":"done","fanout":["sec","security"],
	     "gates":[{"name":"quorum","type":"quorum","artifact":"review.${role}.md",
	               "require":"all","blockOn":"any_reject","reject":"ABGELEHNT"}]}],
	  "roles":{"sec":{},"security":{}}}`
	if err := os.WriteFile(filepath.Join(root2, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, env := post(t, s2, Route("task.create"), map[string]any{"task": "3", "title": "Dritte"}); code != http.StatusOK {
		t.Fatalf("create: %+v", env.Error)
	}
	for _, to := range []string{"doing", "review"} {
		if code, env := post(t, s2, Route("task.move"), map[string]any{"task": "3", "to": to}); code != http.StatusOK {
			t.Fatalf("move %s: %+v", to, env.Error)
		}
	}
	// Die Perspektive sec hat geliefert (review.sec.md liegt im
	// Artefaktverzeichnis der Aufgabe), security nicht — der Teilzustand
	// „1 von 2“ aus §4.9, den die Karte als Perspektiven-Zeile zeigt.
	dir := filepath.Join(root2, brand.Dir, "tasks", "3")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "review.sec.md"), []byte("OK\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	html = seite(t, s2, "/board")
	if !strings.Contains(html, fixtureHTML(t, "board-task-fanout")) {
		t.Errorf("Fixture board-task-fanout erscheint nicht bytegleich auf /board")
	}
}

// TestBoardRecoveryFixtureErscheintInProduktion prüft die Byte-Parität der
// Recovery-Warnkarte (Coverage B6): Die Seite /board rendert den
// Stranded-Abschnitt über dasselbe Partial boardStranded (boardrecovery.html),
// das das Fixture speist. Der Test rendert die Seite zum einen über das
// Produktiv-Template mit den geteilten Beispieldaten
// (boardRecoveryBeispielDaten, Muster
// TestMobileBoardFixturesErscheinenInProduktion) und zum anderen über den
// echten Handler mit dem Szenario aus TestGestrandeteStehenAufDerSeite; bei
// gleichen Daten muss das Fixture-Markup bytegleich erscheinen. Die
// Bestands-Pins bleiben davon unberührt: TestGestrandeteStehenAufDerSeite
// (recoverState(/removeState() und die mobile.css-Haken .stranded .col/.task.
func TestBoardRecoveryFixtureErscheintInProduktion(t *testing.T) {
	// Kein t.Parallel: server(t) setzt Umgebungsvariablen.
	// Template-Ebene: dieselben Beispieldaten speisen Fixture und
	// Produktiv-Template.
	d := boardRecoveryBeispielDaten()
	var buf bytes.Buffer
	if err := boardTmpl.Execute(&buf, d); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), fixtureHTML(t, "board-stranded")) {
		t.Errorf("Board-Template enthält Fixture board-stranded nicht bytegleich")
	}
	// Guard-Negativfall: ohne gestrandete Spalten rendert die Karte nicht.
	ohne := d
	ohne.Stranded = nil
	var bufOhne bytes.Buffer
	if err := boardTmpl.Execute(&bufOhne, ohne); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(bufOhne.String(), "stranded-card") {
		t.Errorf("Board-Template rendert die Recovery-Karte ohne gestrandete Spalten")
	}

	// Handler-Ebene: das echte Szenario aus TestGestrandeteStehenAufDerSeite
	// (Aufgabe 1 „Test“ in doing, die Config kennt doing nicht mehr).
	s, root := server(t)
	if code, env := post(t, s, Route("task.create"), map[string]any{"task": "1", "title": "Test"}); code != http.StatusOK {
		t.Fatalf("create: %+v", env.Error)
	}
	for _, to := range []string{"ready", "doing"} {
		if code, env := post(t, s, Route("task.move"), map[string]any{"task": "1", "to": to}); code != http.StatusOK {
			t.Fatalf("move %s: %+v", to, env.Error)
		}
	}
	// Von Hand aus der Config entfernt — der Weg, auf dem der Schaden entsteht.
	cfg := `{"board":{"states":["backlog","ready","review","done"]},"transitions":[
	  {"from":"backlog","to":"ready"},{"from":"ready","to":"review"},{"from":"review","to":"done"}]}`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	html := seite(t, s, "/board")
	if !strings.Contains(html, fixtureHTML(t, "board-stranded")) {
		t.Errorf("Fixture board-stranded erscheint nicht bytegleich auf /board")
	}
}

// TestMobileKartenFixturesErscheinenInProduktion prüft die Byte-Parität der
// mobilen Startkarten: Die Detailseite rendert die Karten über dieselben
// Partiale (mobilecards.html), die die Fixtures speisen. Der Test rendert die
// Seite mit den geteilten Beispieldaten (mobileBeispielDaten) und verlangt
// jedes Karten-Fixture bytegleich in der Ausgabe; die echten Handler-Daten
// und ihr Erscheinen auf / pinnen die mobilen Bestands-Tests (mobile_test.go).
func TestMobileKartenFixturesErscheinenInProduktion(t *testing.T) {
	t.Parallel()
	d := mobileBeispielDaten()
	var buf bytes.Buffer
	if err := sprintsTmpl.ExecuteTemplate(&buf, "detail", d); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, name := range []string{
		"mobile-sprint-card-kostenlimit", "mobile-add-card",
		"mobile-values-card", "mobile-problems-link",
	} {
		if !strings.Contains(html, fixtureHTML(t, name)) {
			t.Errorf("Fixture %s erscheint nicht bytegleich in der Detailseite", name)
		}
	}
	// Der mobile Scope und die Desktop-Variante bleiben bestehen.
	if !strings.Contains(html, `data-mobile="start"`) {
		t.Error("Detailseite ohne mobilen Scope")
	}
	if !strings.Contains(html, `class="legacy-start"`) {
		t.Error("Desktop-Variante der Startseite fehlt")
	}
}

// TestMobileBoardFixturesErscheinenInProduktion prüft die Byte-Parität des
// mobilen Boards: Die Seite /board rendert den mobilen Abschnitt über
// dieselben Partiale (mobileboard.html), die die Fixtures speisen. Der Test
// rendert die Seite zum einen über das Produktiv-Template mit den geteilten
// Beispieldaten (mobileBoardBeispielDaten, Muster
// TestMobileKartenFixturesErscheinenInProduktion) und zum anderen über den
// echten Handler mit dem Szenario aus TestMobileBoardSpaltenUndAktionen; bei
// gleichen Daten muss jedes Fixture-Markup bytegleich erscheinen. Die
// mobilen Bestands-Tests (mobile_test.go) pinnen dieselben Haken mit ihren
// eigenen Szenarien.
func TestMobileBoardFixturesErscheinenInProduktion(t *testing.T) {
	// Kein t.Parallel: server(t) setzt Umgebungsvariablen.
	namen := []string{
		"mobile-board-anlegeformular",
		"mobile-board-karte-backlog", "mobile-board-karte-review", "mobile-board-karte-done",
		"mobile-board-spalte-backlog", "mobile-board-spalte-leer",
		"mobile-board-spalte-review", "mobile-board-spalte-done",
		"mobile-board-gesamt",
	}
	// Template-Ebene: dieselben Beispieldaten speisen Fixtures und
	// Produktiv-Template.
	d := mobileBoardBeispielDaten()
	var buf bytes.Buffer
	if err := boardTmpl.Execute(&buf, d); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, name := range namen {
		if !strings.Contains(html, fixtureHTML(t, name)) {
			t.Errorf("Board-Template enthält Fixture %s nicht bytegleich", name)
		}
	}
	// Wrapper und Guard bleiben: mobileTeil findet beide Sektionen.
	if !strings.Contains(html, `<div class="mobile-board">`) || !strings.Contains(html, `<div class="legacy-board">`) {
		t.Error("mobile/legacy-board-Wrapper fehlen im Board-Template")
	}

	// Handler-Ebene: das echte Szenario aus TestMobileBoardSpaltenUndAktionen.
	s, _ := server(t)
	for _, task := range []struct{ id, title string }{
		{"109", "Freie Aufgabe"}, {"107", "Mail-Templates"}, {"108", "Rate-Limit"},
		{"104", "Login-Formular"}, {"105", "Passwort vergessen"},
	} {
		mobilePostOK(t, s, Route("task.create"), map[string]any{"task": task.id, "title": task.title})
	}
	for _, id := range []string{"107", "108"} {
		mobileMove(t, s, id, "ready", "design", "doing", "review")
	}
	for _, id := range []string{"104", "105"} {
		mobileMove(t, s, id, "ready", "design", "doing", "review", "done")
	}
	board := seite(t, s, "/board")
	for _, name := range namen {
		if !strings.Contains(board, fixtureHTML(t, name)) {
			t.Errorf("Board-Seite enthält Fixture %s nicht bytegleich", name)
		}
	}
}

// TestKontextShellFixturesErscheinenInProduktion prüft die Byte-Parität der
// Kontext-Shell-Fixtures (Header, Controls, Tabs aus kontextshell.html): Die
// produktive Kontextseite rendert die Shell über dieselben Partiale, die die
// Fixtures speisen. Der Test rendert die Seite zum einen über das
// Produktiv-Template mit den geteilten Beispieldaten
// (kontextShellBeispielDaten, Muster
// TestMobileKartenFixturesErscheinenInProduktion) und zum anderen über den
// echten Handler des Kontext-Testprojekts aus kontext_test.go; bei gleichen
// Daten muss jedes Fixture-Markup bytegleich erscheinen.
func TestKontextShellFixturesErscheinenInProduktion(t *testing.T) {
	// Kein t.Parallel: kontextFixtureServer(t) setzt Umgebungsvariablen.
	render := func(t *testing.T, d aufgabenData) string {
		t.Helper()
		d.Pilot, d.Kontext = true, true
		var buf bytes.Buffer
		if err := aufgabenTmpl.ExecuteTemplate(&buf, "kontext", d); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}

	// Template-Ebene: dieselben Beispieldaten speisen Fixtures und
	// Produktiv-Template.
	shell := kontextShellBeispielDaten()
	html := render(t, shell)
	for _, name := range []string{"kontext-shell-header", "kontext-shell-controls", "kontext-shell-tabs"} {
		if !strings.Contains(html, fixtureHTML(t, name)) {
			t.Errorf("Fixture %s erscheint nicht bytegleich im Kontext-Template", name)
		}
	}
	// Explain an: Die Sicht „Warum“ ist gewählt, das Format steht auf
	// Markdown (wie die Produktions-Normalisierung in loadKontext).
	explain := shell
	explain.Explain = true
	explain.Format = registry.FormatMarkdown
	if html := render(t, explain); !strings.Contains(html, fixtureHTML(t, "kontext-shell-controls-explain")) {
		t.Error("Fixture kontext-shell-controls-explain erscheint nicht bytegleich im Explain-Zustand")
	}
	// Desktop-Zustand: verstecktes Feld desktop=1 und Desktop-Link mit
	// desktop=1 über den produktiven Builder; Header, Controls und Tabs
	// behalten diesen Zustand auch in den Storybook-Fixtures.
	desktop := shell
	desktop.Desktop = true
	desktopHTML := render(t, desktop)
	for _, name := range []string{"kontext-shell-header-desktop", "kontext-shell-controls-desktop", "kontext-shell-tabs-desktop"} {
		if !strings.Contains(desktopHTML, fixtureHTML(t, name)) {
			t.Errorf("Fixture %s erscheint nicht bytegleich im Desktop-Zustand", name)
		}
	}
	// Ohne Rollen: der Header rendert ohne Controls-Formular.
	ohne := shell
	ohne.Roles = nil
	ohne.Role = ""
	html = render(t, ohne)
	if !strings.Contains(html, fixtureHTML(t, "kontext-shell-header-ohne-rollen")) {
		t.Error("Fixture kontext-shell-header-ohne-rollen erscheint nicht bytegleich ohne Roles")
	}
	if strings.Contains(html, fixtureHTML(t, "kontext-shell-controls")) {
		t.Error("Ohne Roles darf das Controls-Formular nicht rendern")
	}

	// Handler-Ebene: Das Kontext-Testprojekt liefert genau die
	// Beispieldaten (Aufgabe 104 „OAuth Refresh“, Rolle dev, Startzustand
	// backlog); die Fixtures müssen bytegleich auf den echten Seiten
	// erscheinen.
	s, _ := kontextFixtureServer(t, false)
	messages := seite(t, s, "/aufgabe/104?tab=kontext&role=dev&format=messages")
	for _, name := range []string{"kontext-shell-header", "kontext-shell-controls", "kontext-shell-tabs"} {
		if !strings.Contains(messages, fixtureHTML(t, name)) {
			t.Errorf("Messages-Seite enthält Fixture %s nicht bytegleich", name)
		}
	}
	explainSeite := seite(t, s, "/aufgabe/104?tab=kontext&role=dev&explain=1")
	if !strings.Contains(explainSeite, fixtureHTML(t, "kontext-shell-controls-explain")) {
		t.Error("Explain-Seite enthält kontext-shell-controls-explain nicht bytegleich")
	}
	desktopSeite := seite(t, s, "/aufgabe/104?tab=kontext&role=dev&format=messages&desktop=1")
	for _, name := range []string{"kontext-shell-header-desktop", "kontext-shell-controls-desktop", "kontext-shell-tabs-desktop"} {
		if !strings.Contains(desktopSeite, fixtureHTML(t, name)) {
			t.Errorf("Desktop-Seite enthält %s nicht bytegleich", name)
		}
	}
}

// sprintPlanningHandlerServer baut das Planungs-Szenario der Beispieldaten
// (sprintPlanningBeispielDaten) über die echten Routen: Sprint „s1“ ohne
// gespeicherte Werte, Aufgaben 1 „Erste“ und 2 „Zweite“ im Sprint,
// Aufgabe 3 „Frei“ als freie Aufgabe.
func sprintPlanningHandlerServer(t *testing.T) *httptest.Server {
	t.Helper()
	s, _ := server(t)
	for _, call := range []struct {
		route string
		body  map[string]any
	}{
		{Route("sprint.create"), map[string]any{"name": "s1"}},
		{Route("task.create"), map[string]any{"task": "1", "title": "Erste"}},
		{Route("task.create"), map[string]any{"task": "2", "title": "Zweite"}},
		{Route("task.create"), map[string]any{"task": "3", "title": "Frei"}},
		{Route("sprint.add"), map[string]any{"name": "s1", "task": "1"}},
		{Route("sprint.add"), map[string]any{"name": "s1", "task": "2"}},
	} {
		if code, env := post(t, s, call.route, call.body); code != http.StatusOK {
			t.Fatalf("%s: %+v", call.route, env.Error)
		}
	}
	return s
}

// sprintRunningHandlerServer baut das Lauf-Szenario der Beispieldaten
// (sprintRunningBeispielDaten): Sprint „s1“ mit den Aufgaben 1 „Erste“ und
// 2 „Zweite“, ein abgeschlossener Lauf an Aufgabe 1 mit 1,25 USD über eine
// eigene Preistabelle (Muster mobileBudgetServer in mobile_test.go) und die
// Zustands-Sperre als Laufzustand ohne sprint_started-Ereignis.
func sprintRunningHandlerServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	s, root := server(t)
	for _, call := range []struct {
		route string
		body  map[string]any
	}{
		{Route("sprint.create"), map[string]any{"name": "s1"}},
		{Route("task.create"), map[string]any{"task": "1", "title": "Erste"}},
		{Route("task.create"), map[string]any{"task": "2", "title": "Zweite"}},
		{Route("sprint.add"), map[string]any{"name": "s1", "task": "1"}},
		{Route("sprint.add"), map[string]any{"name": "s1", "task": "2"}},
	} {
		if code, env := post(t, s, call.route, call.body); code != http.StatusOK {
			t.Fatalf("%s: %+v", call.route, env.Error)
		}
	}
	tbl := `{"version":"t","currency":"USD","per":1000000,"models":{"m":{"input":1,"output":1}}}`
	if err := os.WriteFile(pricing.Path(root), []byte(tbl), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := engine.Open(root, func() time.Time {
		return time.Date(2026, 8, 25, 9, 59, 0, 0, time.UTC)
	})
	if err != nil {
		t.Fatal(err)
	}
	appendUISprintRun(t, p, "run-1", "1", "s1", true)
	if _, err := p.Events.Append(event.TypeLLMRequest,
		map[string]any{"model": "m", "input": 1_250_000, "output": 0, "cache_read": 0, "cache_write": 0},
		[]event.Rel{{Object: event.RunObj("run-1"), Qualifier: "emitted_by"},
			{Object: event.TaskObj("1"), Qualifier: "charged_to"}}); err != nil {
		t.Fatal(err)
	}
	sprintLock(t, root, "s1")
	return s, root
}

// sprintBudgetHandlerServer baut das Budget-Szenario der Beispieldaten
// (sprintBudgetBeispielDaten) wie im Sprintzeilen-Paritätstest: Sprint „s1“
// mit Budget 5, Aufgabe 2 „Zweite“ im Sprint, sprint_started und
// sprint_finished mit Grund „kostenlimit“.
func sprintBudgetHandlerServer(t *testing.T) *httptest.Server {
	t.Helper()
	s, root := server(t)
	for _, call := range []struct {
		route string
		body  map[string]any
	}{
		{Route("sprint.create"), map[string]any{"name": "s1", "budget": "5"}},
		{Route("task.create"), map[string]any{"task": "2", "title": "Zweite"}},
		{Route("sprint.add"), map[string]any{"name": "s1", "task": "2"}},
	} {
		if code, env := post(t, s, call.route, call.body); code != http.StatusOK {
			t.Fatalf("%s: %+v", call.route, env.Error)
		}
	}
	sprintRel := []event.Rel{{Object: event.SprintObj("s1"), Qualifier: "subject"}}
	p, err := engine.Open(root, func() time.Time {
		return time.Date(2026, 8, 25, 9, 56, 0, 0, time.UTC)
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Events.Append(event.TypeSprintStarted, nil, sprintRel); err != nil {
		t.Fatal(err)
	}
	pFinished, err := engine.Open(root, func() time.Time {
		return time.Date(2026, 8, 25, 10, 0, 0, 0, time.UTC)
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pFinished.Events.Append(event.TypeSprintFinished,
		map[string]any{"reason": "kostenlimit"}, sprintRel); err != nil {
		t.Fatal(err)
	}
	return s
}

// TestSprintKartenFixturesErscheinenInProduktion prüft die Byte-Parität der
// Sprint-Detail-Hüllen (Lauf-, Budget- und Planungs-Karte sowie der
// gemeinsame Metrik-Block aus sprintcards.html) gegen die produktiven
// Seiten: Die Fixture-Daten spiegeln die Handler-Szenarien der Helfer oben;
// bei gleichen Daten muss das Fixture-Markup bytegleich erscheinen — auf
// Template-Ebene (Muster TestMobileKartenFixturesErscheinenInProduktion) und
// auf den echten Handler-Seiten. Die Sprint-Bestands-Tests (ui_test.go)
// pinnen dieselben Hüllen zusätzlich mit ihren eigenen Szenarien.
func TestSprintKartenFixturesErscheinenInProduktion(t *testing.T) {
	// Kein t.Parallel: die Handler-Server setzen Umgebungsvariablen.
	render := func(t *testing.T, d sprintDetailData) string {
		t.Helper()
		var buf bytes.Buffer
		if err := sprintsTmpl.ExecuteTemplate(&buf, "detail", d); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}

	// Template-Ebene: dieselben Beispieldaten speisen Fixtures und
	// Produktiv-Template.
	lauf := render(t, sprintRunningBeispielDaten())
	for _, name := range []string{"sprint-running-card", "sprint-metriken-kosten-bekannt"} {
		if want := fixtureHTML(t, name); !strings.Contains(lauf, want) {
			t.Errorf("Lauf-Detailseite enthält Fixture %s nicht bytegleich", name)
		}
	}
	if want := fixtureHTML(t, "sprint-budget-card"); !strings.Contains(render(t, sprintBudgetBeispielDaten()), want) {
		t.Error("Budget-Detailseite enthält sprint-budget-card nicht bytegleich")
	}
	if want := fixtureHTML(t, "sprint-planning-card"); !strings.Contains(render(t, sprintPlanningBeispielDaten()), want) {
		t.Error("Planungs-Detailseite enthält sprint-planning-card nicht bytegleich")
	}
	if want := fixtureHTML(t, "sprint-metriken-kosten-unbekannt"); !strings.Contains(render(t, sprintMetrikenUnbekanntBeispielDaten()), want) {
		t.Error("Lauf-Detailseite ohne Preistabelle enthält sprint-metriken-kosten-unbekannt nicht bytegleich")
	}

	// Handler-Ebene: die echten Seiten derselben Szenarien. Jeder Server
	// wird sofort nach seiner Erzeugung befragt, weil FindRoot die
	// Umgebungsvariable GEWERK_ROOT vorzieht und server(t) sie je Server
	// neu setzt (Muster der Bestands-Tests).
	if want := fixtureHTML(t, "sprint-planning-card"); !strings.Contains(seite(t, sprintPlanningHandlerServer(t), "/sprint/s1"), want) {
		t.Error("Planungsseite enthält sprint-planning-card nicht bytegleich")
	}
	sLauf, rootLauf := sprintRunningHandlerServer(t)
	laufSeite := seite(t, sLauf, "/sprint/s1")
	for _, name := range []string{"sprint-running-card", "sprint-metriken-kosten-bekannt"} {
		if want := fixtureHTML(t, name); !strings.Contains(laufSeite, want) {
			t.Errorf("Laufseite enthält Fixture %s nicht bytegleich", name)
		}
	}
	// Beispielstate „fehlende Preistabelle“: ohne pricing.json meldet die
	// Registry unbekannte Kosten (CostKnown=false, leere Währung); die
	// Metriken müssen bytegleich dem benannten Beispielstate erscheinen.
	if err := os.Remove(pricing.Path(rootLauf)); err != nil {
		t.Fatal(err)
	}
	if want := fixtureHTML(t, "sprint-metriken-kosten-unbekannt"); !strings.Contains(seite(t, sLauf, "/sprint/s1"), want) {
		t.Error("Laufseite ohne Preistabelle enthält sprint-metriken-kosten-unbekannt nicht bytegleich")
	}
	if want := fixtureHTML(t, "sprint-budget-card"); !strings.Contains(seite(t, sprintBudgetHandlerServer(t), "/sprint/s1"), want) {
		t.Error("Budgetseite enthält sprint-budget-card nicht bytegleich")
	}
}

// TestSprintHeaderFixturesErscheinenInProduktion prüft die Byte-Parität der
// Sprint-Header und des Leer-Zustands (sprintheader.html: sprintStartHeader,
// sprintStartEmpty, sprintListeHeader, sprintRunningHeader, sprintBudgetHeader,
// sprintPlanningHeader) gegen die produktiven Seiten: Die Fixture-Daten
// spiegeln die Handler-Szenarien (sprintStartBeispielDaten wie
// TestPilotLeerzustandUndScope; die Detail-Header wie die Karten-Beispieldaten);
// bei gleichen Daten muss das Fixture-Markup bytegleich erscheinen — auf
// Template-Ebene (Muster TestSprintKartenFixturesErscheinenInProduktion) und
// auf den echten Handler-Seiten. Die gepinnten Strings aus
// TestPilotLeerzustandUndScope (class="empty-card", class="button primary",
// „Live bereit“, href="/sprint/#anlegen“) und TestStromHaengtAmUmschlag
// (SSE-Skript in chrome.html) bleiben davon unberührt.
func TestSprintHeaderFixturesErscheinenInProduktion(t *testing.T) {
	// Kein t.Parallel: die Handler-Server setzen Umgebungsvariablen.
	render := func(t *testing.T, name string, d any) string {
		t.Helper()
		var buf bytes.Buffer
		if err := sprintsTmpl.ExecuteTemplate(&buf, name, d); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}

	// Template-Ebene Startseite: Leer-Zustand mit den geteilten Beispieldaten.
	start := render(t, "start", sprintStartBeispielDaten())
	for _, name := range []string{"sprint-start-header", "sprint-start-empty"} {
		if want := fixtureHTML(t, name); !strings.Contains(start, want) {
			t.Errorf("Startseite enthält Fixture %s nicht bytegleich", name)
		}
	}
	// Gepinnte Strings des Leer-Zustands (TestPilotLeerzustandUndScope).
	for _, want := range []string{`class="empty-card"`, `class="button primary"`,
		`Live bereit`, `href="/sprint/#anlegen"`, `Vorhandenen Sprint öffnen`} {
		if !strings.Contains(start, want) {
			t.Errorf("Startseite: gepinnter String fehlt %q", want)
		}
	}

	// Template-Ebene Sprint-Liste: Listen-Kopf.
	liste := render(t, "liste", sprintListData{chrome: chrome{Brand: brand.Name, Nav: "sprint", Pilot: true},
		Sprints: sprintListeBeispielEintraege()})
	if want := fixtureHTML(t, "sprint-liste-header"); !strings.Contains(liste, want) {
		t.Error("Sprint-Liste enthält sprint-liste-header nicht bytegleich")
	}

	// Template-Ebene Detail: die drei Header-Varianten.
	if want := fixtureHTML(t, "sprint-running-header"); !strings.Contains(render(t, "detail", sprintRunningBeispielDaten()), want) {
		t.Error("Lauf-Detailseite enthält sprint-running-header nicht bytegleich")
	}
	if want := fixtureHTML(t, "sprint-budget-header"); !strings.Contains(render(t, "detail", sprintBudgetBeispielDaten()), want) {
		t.Error("Budget-Detailseite enthält sprint-budget-header nicht bytegleich")
	}
	if want := fixtureHTML(t, "sprint-planning-header"); !strings.Contains(render(t, "detail", sprintPlanningBeispielDaten()), want) {
		t.Error("Planungs-Detailseite enthält sprint-planning-header nicht bytegleich")
	}

	// Handler-Ebene Startseite: leeres Projekt rendert den Leer-Zustand.
	s, _ := server(t)
	startSeite := seite(t, s, "/")
	for _, name := range []string{"sprint-start-header", "sprint-start-empty"} {
		if want := fixtureHTML(t, name); !strings.Contains(startSeite, want) {
			t.Errorf("Startseite (Handler) enthält Fixture %s nicht bytegleich", name)
		}
	}

	// Handler-Ebene Sprint-Liste: der Listen-Kopf erscheint bytegleich.
	if want := fixtureHTML(t, "sprint-liste-header"); !strings.Contains(seite(t, s, "/sprint/"), want) {
		t.Error("Sprint-Liste (Handler) enthält sprint-liste-header nicht bytegleich")
	}

	// Handler-Ebene Detail: die Header auf den echten Seiten derselben
	// Szenarien wie TestSprintKartenFixturesErscheinenInProduktion.
	if want := fixtureHTML(t, "sprint-planning-header"); !strings.Contains(seite(t, sprintPlanningHandlerServer(t), "/sprint/s1"), want) {
		t.Error("Planungsseite (Handler) enthält sprint-planning-header nicht bytegleich")
	}
	sLauf, _ := sprintRunningHandlerServer(t)
	if want := fixtureHTML(t, "sprint-running-header"); !strings.Contains(seite(t, sLauf, "/sprint/s1"), want) {
		t.Error("Laufseite (Handler) enthält sprint-running-header nicht bytegleich")
	}
	if want := fixtureHTML(t, "sprint-budget-header"); !strings.Contains(seite(t, sprintBudgetHandlerServer(t), "/sprint/s1"), want) {
		t.Error("Budgetseite (Handler) enthält sprint-budget-header nicht bytegleich")
	}
}
