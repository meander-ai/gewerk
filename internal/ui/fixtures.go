package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/registry"
	renderpkg "github.com/meander-ai/gewerk/internal/render"
)

// Fixtures für Storybook: benannte Anwendungen der geteilten Partials aus
// components.html mit deterministischen Daten. Produktion und Generator
// rendern dasselbe Template; ein Go-Test (fixtures_test.go) meldet, wenn die
// committed Dateien unter storybook/src/generated veraltet sind.

// fixture ist eine benannte Partial-Anwendung mit festen Daten.
type fixture struct {
	name      string
	component string
	partial   string
	data      any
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
// Basiskomponenten (components.html), Chrome (chrome.html) und Kontext
// (kontext.html). Produktion und Generator verwenden dieselben Definitionen.
func fixtureTemplates() *template.Template {
	return template.Must(template.New("fixtures").Funcs(funcs).Parse(chromeHTML + componentsHTML + kontextHTML))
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
		Hinweis:  "Generiert von cmd/fixtures (go run ./cmd/fixtures) aus internal/ui/components.html, chrome.html und kontext.html. Nicht von Hand ändern; der Go-Test meldet veraltete Dateien.",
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
