package ui

import (
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/pricing"
	"github.com/meander-ai/gewerk/internal/registry"
)

// mobileTeil schneidet die mobile Variante vor der parallelen Legacy-Variante
// aus. So prüfen die Tests nicht versehentlich ein gleichnamiges Element der
// Desktop-Ansicht.
func mobileTeil(t *testing.T, html, kind string) string {
	t.Helper()
	start := strings.Index(html, `<div class="mobile-`+kind+`">`)
	end := strings.Index(html, `<div class="legacy-`+kind+`">`)
	if start < 0 || end < 0 || end <= start {
		t.Fatalf("mobile/legacy-%s nicht gefunden", kind)
	}
	return html[start:end]
}

func mobilePostOK(t *testing.T, s *httptest.Server, route string, body map[string]any) {
	t.Helper()
	if code, env := post(t, s, route, body); code != 200 {
		t.Fatalf("%s: Status %d, Fehler %+v", route, code, env.Error)
	}
}

func mobileMove(t *testing.T, s *httptest.Server, task string, states ...string) {
	t.Helper()
	for _, to := range states {
		mobilePostOK(t, s, Route("task.move"), map[string]any{"task": task, "to": to})
	}
}

// mobileBudgetServer baut einen echten, beendeten Sprint über die Registry und
// das Event-Log. Die Startseite muss daraus dieselben Kennzahlen lesen wie die
// vorhandene Detailansicht; es gibt keine mobile Sonderprojektion.
func mobileBudgetServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	s, root := server(t)
	mobilePostOK(t, s, Route("sprint.create"), map[string]any{
		"name": "s1", "budget": "5", "retries": "3", "parallel": "1",
	})
	for _, task := range []struct{ id, title string }{
		{"1", "Login-Formular"}, {"2", "Mail-Templates"}, {"3", "Freie Aufgabe"},
	} {
		mobilePostOK(t, s, Route("task.create"), map[string]any{"task": task.id, "title": task.title})
	}
	mobilePostOK(t, s, Route("sprint.add"), map[string]any{"name": "s1", "task": "1"})
	mobilePostOK(t, s, Route("sprint.add"), map[string]any{"name": "s1", "task": "2"})
	mobileMove(t, s, "1", "ready", "design", "doing", "review", "done")
	mobileMove(t, s, "2", "ready", "design", "doing", "review")

	tbl := `{"version":"t","currency":"EUR","per":1000000,"models":{"m":{"input":1,"output":1}}}`
	if err := os.WriteFile(pricing.Path(root), []byte(tbl), 0o644); err != nil {
		t.Fatal(err)
	}
	started := time.Date(2026, 8, 25, 9, 56, 0, 0, time.UTC)
	pStarted, err := engine.Open(root, func() time.Time { return started })
	if err != nil {
		t.Fatal(err)
	}
	sprintRel := []event.Rel{{Object: event.SprintObj("s1"), Qualifier: "subject"}}
	if _, err := pStarted.Events.Append(event.TypeSprintStarted, nil, sprintRel); err != nil {
		t.Fatal(err)
	}
	whileRunning := time.Date(2026, 8, 25, 9, 59, 0, 0, time.UTC)
	p, err := engine.Open(root, func() time.Time { return whileRunning })
	if err != nil {
		t.Fatal(err)
	}
	appendUISprintRun(t, p, "mobile-run", "1", "s1", true)
	if _, err := p.Events.Append(event.TypeLLMRequest,
		map[string]any{"model": "m", "input": 5_000_000, "output": 0, "cache_read": 0, "cache_write": 0},
		[]event.Rel{{Object: event.RunObj("mobile-run"), Qualifier: "emitted_by"},
			{Object: event.TaskObj("1"), Qualifier: "charged_to"}}); err != nil {
		t.Fatal(err)
	}
	finished := time.Date(2026, 8, 25, 10, 0, 0, 0, time.UTC)
	pFinished, err := engine.Open(root, func() time.Time { return finished })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pFinished.Events.Append(event.TypeSprintFinished,
		map[string]any{"reason": "kostenlimit"}, sprintRel); err != nil {
		t.Fatal(err)
	}
	return s, root
}

func TestMobileGeld(t *testing.T) {
	for _, tc := range []struct {
		value    float64
		currency string
		want     string
	}{
		{5, "EUR", "5,00 €"},
		{2.5, "EUR", "2,50 €"},
		{2.5, "USD", "2,50 USD"},
		{2.5, "", "2,50"},
	} {
		if got := mobileGeld(tc.value, tc.currency); got != tc.want {
			t.Errorf("mobileGeld(%v, %q) = %q, erwartet %q", tc.value, tc.currency, got, tc.want)
		}
	}
}

func TestMobileSprintStatusFaelle(t *testing.T) {
	for _, tc := range []struct {
		name   string
		view   registry.SprintView
		runs   int
		status string
		tone   string
		meta   string
	}{
		{name: "laufend", view: registry.SprintView{Running: true}, runs: 2, status: "läuft", tone: "info", meta: "läuft · 2 Läufe"},
		{name: "kostenlimit", view: registry.SprintView{Finished: "zeit", Reason: "kostenlimit"}, runs: 1, status: "Kostenlimit", tone: "danger", meta: "beendet: kostenlimit · 1 Lauf"},
		{name: "fertig", view: registry.SprintView{Finished: "zeit", Reason: "fertig"}, status: "fertig", tone: "success", meta: "beendet: fertig · 0 Läufe"},
		{name: "geschlossen", view: registry.SprintView{Closed: true}, status: "geschlossen", tone: "neutral", meta: "geschlossen · 0 Läufe"},
		{name: "offen", view: registry.SprintView{Open: true}, status: "offen", tone: "neutral", meta: "offen · 0 Läufe"},
		{name: "alle fertig", view: registry.SprintView{}, status: "fertig", tone: "success", meta: "alle Aufgaben sind fertig · 0 Läufe"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, tone, meta := mobileSprintStatus(&tc.view, tc.runs)
			if status != tc.status || tone != tc.tone || meta != tc.meta {
				t.Fatalf("Status = %q/%q/%q, erwartet %q/%q/%q", status, tone, meta, tc.status, tc.tone, tc.meta)
			}
		})
	}
}

func TestMobileScopeNurStartUndBoard(t *testing.T) {
	s, root := server(t)
	if html := seite(t, s, "/"); strings.Contains(html, "data-mobile=") {
		t.Error("leere Startseite bekommt unerwartet den mobilen Scope")
	}
	mobilePostOK(t, s, Route("sprint.create"), map[string]any{"name": "s1"})
	if html := seite(t, s, "/"); strings.Contains(html, "data-mobile=") {
		t.Error("nie gestarteter Sprint bekommt unerwartet den mobilen Scope")
	}
	if html := seite(t, s, "/sprint/s1"); strings.Contains(html, "data-mobile=") {
		t.Error("direkte Sprintseite bekommt unerwartet den mobilen Scope")
	}
	if html := seite(t, s, "/board"); !strings.Contains(html, `data-mobile="board"`) {
		t.Error("Board hat den mobilen Scope nicht")
	}

	p, err := engine.Open(root, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Events.Append(event.TypeSprintStarted, nil,
		[]event.Rel{{Object: event.SprintObj("s1"), Qualifier: "subject"}}); err != nil {
		t.Fatal(err)
	}
	html := seite(t, s, "/")
	if !strings.Contains(html, `data-mobile="start"`) || !strings.Contains(html, `class="mobile-start"`) {
		t.Error("gestarteter Sprint fehlt auf der mobilen Startseite")
	}
	for _, path := range []string{"/sprint/", "/sprint/s1", "/probleme"} {
		if html := seite(t, s, path); strings.Contains(html, "data-mobile=") {
			t.Errorf("%s bekommt unerwartet den mobilen Scope", path)
		}
	}
}

func TestMobileStartkarteLesenUndAktionen(t *testing.T) {
	s, _ := mobileBudgetServer(t)
	html := seite(t, s, "/")
	mobile := mobileTeil(t, html, "start")
	for _, want := range []string{
		`data-mobile="start"`,
		`class="mobile-start"`,
		`status-badge danger`,
		`Kostenlimit`,
		`beendet: kostenlimit · 1 Lauf`,
		`aria-valuenow="50"`,
		`1 / 2 fertig`,
		`5,00 € von 5,00 €`,
		`Budget anpassen`,
		`href="/sprint/s1?planen=1#sprint-budget"`,
		`id="mobile-hinzu-3"`,
		`#3 Freie Aufgabe`,
		`name="retries"`,
		`value="3"`,
		`name="parallel"`,
		`value="1"`,
		`mobile-problems-link`,
	} {
		if !strings.Contains(html+mobile, want) {
			t.Errorf("mobile Startkarte: fehlt %q", want)
		}
	}
	for _, nein := range []string{"5.00 EUR", "#3 Freie Aufgabe · backlog", `data-sprint-action="stop"`, "onclick="} {
		if strings.Contains(mobile, nein) {
			t.Errorf("mobile Startkarte enthält unerwartet %q", nein)
		}
	}
	if !strings.Contains(html, `class="legacy-start"`) {
		t.Error("Desktop-Variante der Startseite fehlt")
	}
	assertMobileIDsUnique(t, html)
}

func TestMobileStartOpenUndLaufend(t *testing.T) {
	s, root := server(t)
	mobilePostOK(t, s, Route("sprint.create"), map[string]any{"name": "s1"})
	mobilePostOK(t, s, Route("task.create"), map[string]any{"task": "1", "title": "Erste"})
	mobilePostOK(t, s, Route("sprint.add"), map[string]any{"name": "s1", "task": "1"})
	p, err := engine.Open(root, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Events.Append(event.TypeSprintStarted, nil,
		[]event.Rel{{Object: event.SprintObj("s1"), Qualifier: "subject"}}); err != nil {
		t.Fatal(err)
	}
	mobile := mobileTeil(t, seite(t, s, "/"), "start")
	for _, want := range []string{`data-sprint-action="start"`, "mobile-add-card", "mobile-values-card", "offen"} {
		if !strings.Contains(mobile, want) {
			t.Errorf("offener mobiler Sprint: fehlt %q", want)
		}
	}

	sprintLock(t, root, "s1")
	mobile = mobileTeil(t, seite(t, s, "/"), "start")
	for _, want := range []string{`data-sprint-action="stop"`, "Anhalten", "läuft"} {
		if !strings.Contains(mobile, want) {
			t.Errorf("laufender mobiler Sprint: fehlt %q", want)
		}
	}
	for _, nein := range []string{"mobile-add-card", "mobile-values-card", `data-sprint-action="start"`, "onclick="} {
		if strings.Contains(mobile, nein) {
			t.Errorf("laufender mobiler Sprint enthält Planungselement %q", nein)
		}
	}
}

func TestMobileBoardSpaltenUndAktionen(t *testing.T) {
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
	html := seite(t, s, "/board")
	mobile := mobileTeil(t, html, "board")
	for _, want := range []string{
		`data-mobile="board"`, `aria-label="Spalte backlog"`, `aria-label="Spalte ready"`,
		`aria-label="Spalte design"`, `aria-label="Spalte doing"`, `aria-label="Spalte review"`,
		`aria-label="Spalte done"`, `data-task="109"`, `data-task="107"`, `data-task="104"`,
		`id="mobile-neu-id" name="task" value="110"`, `id="mobile-neu-titel" name="title"`,
		`form.elements.task.value.trim()`, `form.elements.title.value.trim()`,
	} {
		if !strings.Contains(html+mobile, want) {
			t.Errorf("mobiles Board: fehlt %q", want)
		}
	}
	backlog := mobileTask(t, mobile, "109")
	if !(strings.Index(backlog, ">ready</button>") < strings.Index(backlog, "▸ weiter") &&
		strings.Index(backlog, "▸ weiter") < strings.Index(backlog, ">Kontext</a>")) {
		t.Errorf("Backlog-Aktionen haben nicht die Entwurfsreihenfolge: %s", backlog)
	}
	review := mobileTask(t, mobile, "107")
	if !(strings.Index(review, ">doing</button>") < strings.Index(review, ">done</button>") &&
		strings.Index(review, ">done</button>") < strings.Index(review, "▸ weiter")) {
		t.Errorf("Review-Aktionen haben nicht die Entwurfsreihenfolge: %s", review)
	}
	if done := mobileTask(t, mobile, "104"); strings.Contains(done, "▸ weiter") {
		t.Errorf("Endzustand hat einen Weiter-Knopf: %s", done)
	}
	if !strings.Contains(html, `class="legacy-board"`) || !strings.Contains(html, `id="neu-id"`) {
		t.Error("Desktop-Variante des Boards fehlt")
	}
	assertMobileIDsUnique(t, html)
}

func mobileTask(t *testing.T, mobile, id string) string {
	t.Helper()
	re := regexp.MustCompile(`(?s)<article class="task mobile-task" data-task="` + regexp.QuoteMeta(id) + `">(.*?)</article>`)
	match := re.FindStringSubmatch(mobile)
	if match == nil {
		t.Fatalf("mobile Aufgabe %s nicht gefunden", id)
	}
	return match[1]
}

var mobileIDRE = regexp.MustCompile(`\bid="([^"]+)"`)

func assertMobileIDsUnique(t *testing.T, html string) {
	t.Helper()
	seen := map[string]bool{}
	for _, match := range mobileIDRE.FindAllStringSubmatch(html, -1) {
		id := match[1]
		if seen[id] {
			t.Errorf("doppelte ID %q", id)
		}
		seen[id] = true
	}
}

func TestMobileProblemzaehlerIstOOBZiel(t *testing.T) {
	s, _ := server(t)
	fragment := seite(t, s, "/teil/probleme")
	if n := strings.Count(fragment, `id="mobile-probleme-zahl"`); n != 1 {
		t.Fatalf("mobiler Problemzähler %d-mal im Fragment", n)
	}
	if !strings.Contains(fragment, `id="mobile-probleme-zahl" class="mobile-problem-count" hx-swap-oob="true"`) {
		t.Error("mobiler Problemzähler ist kein OOB-Ziel")
	}
}

func TestMobileNextIDBleibtEinVorschlag(t *testing.T) {
	s, _ := server(t)
	mobilePostOK(t, s, Route("task.create"), map[string]any{"task": "7", "title": "Sieben"})
	html := seite(t, s, "/board")
	if !strings.Contains(html, `id="mobile-neu-id" name="task" value="8"`) {
		t.Error("mobiles Anlegeformular schlägt nicht die nächste freie Kennung vor")
	}
}

func TestMobileScopeMetadatenFuerSSE(t *testing.T) {
	s, root := server(t)
	empty := seite(t, s, "/")
	if !strings.Contains(mainTag(t, empty), `data-mobile-scope=""`) {
		t.Error("leere Startseite hat keinen leeren mobilen Scope am main")
	}
	if !strings.Contains(empty, "function syncMobileScope()") ||
		!strings.Contains(empty, "document.addEventListener('htmx:afterSwap'") {
		t.Error("der mobile Scope wird nach einem SSE-Swap nicht synchronisiert")
	}
	mobilePostOK(t, s, Route("sprint.create"), map[string]any{"name": "s1"})
	p, err := engine.Open(root, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Events.Append(event.TypeSprintStarted, nil,
		[]event.Rel{{Object: event.SprintObj("s1"), Qualifier: "subject"}}); err != nil {
		t.Fatal(err)
	}
	if main := mainTag(t, seite(t, s, "/")); !strings.Contains(main, `data-mobile-scope="start"`) {
		t.Errorf("gestartete Startseite fehlt der SSE-Scope: %s", main)
	}
	if main := mainTag(t, seite(t, s, "/board")); !strings.Contains(main, `data-mobile-scope="board"`) {
		t.Errorf("Board fehlt der SSE-Scope: %s", main)
	}
}

func TestMobileGeschlossenesKostenlimitOhneBudgetLink(t *testing.T) {
	s, _ := mobileBudgetServer(t)
	mobilePostOK(t, s, Route("sprint.close"), map[string]any{"name": "s1"})
	mobile := mobileTeil(t, seite(t, s, "/"), "start")
	if strings.Contains(mobile, "Budget anpassen") || strings.Contains(mobile, "#sprint-budget") {
		t.Errorf("geschlossener Kostenlimit-Sprint bietet einen toten Budget-Link: %s", mobile)
	}
	if !strings.Contains(mobile, "Öffnen") {
		t.Error("geschlossener Sprint verliert den Öffnen-Link")
	}
}

func TestMobileWerteErlaubenStandardReset(t *testing.T) {
	s, _ := mobileBudgetServer(t)
	mobile := mobileTeil(t, seite(t, s, "/"), "start")
	for _, field := range []string{"retries", "parallel"} {
		re := regexp.MustCompile(`<input name="` + field + `"[^>]*\brequired\b`)
		if re.MatchString(mobile) {
			t.Errorf("%s ist Pflichtfeld und verhindert das Leeren auf den Standard", field)
		}
	}
}

func TestMobileStylesheetWirdEingebettet(t *testing.T) {
	s, _ := server(t)
	css := seite(t, s, "/static/mobile.css")
	for _, want := range []string{
		"@media (max-width: 640px)",
		"@media (max-width: 360px)",
		"body[data-mobile] .mobile-sprint-card .status-badge",
		"body[data-mobile] .mobile-add-option span { overflow-wrap: break-word; }",
		"text-transform: uppercase;\n    overflow-wrap: anywhere;",
		"body[data-mobile] .mobile-task .moves button {\n    min-width: 0;\n    max-width: 100%;",
		"white-space: normal;\n    overflow-wrap: anywhere;",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("mobile.css: fehlt %q", want)
		}
	}
}
