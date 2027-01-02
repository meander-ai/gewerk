package ui

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
			"ctxMessage", "ctxTakeover", "ctxErrorActions", "ctxSummary",
			"ctxKBSuggestion", "ctxKBAlready", "ctxLoading":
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
