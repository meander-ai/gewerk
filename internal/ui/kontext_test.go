package ui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/registry"
	renderpkg "github.com/meander-ai/gewerk/internal/render"
	"github.com/meander-ai/gewerk/internal/task"
)

const kontextTestConfig = `{
  "version": 1,
  "board": {"states": ["backlog", "doing", "done"]},
  "transitions": [{"from": "backlog", "to": "doing"}, {"from": "doing", "to": "done"}],
  "scopes": {"docs": {"read": ["docs/**"]}},
  "roles": {
    "dev": {
      "grant": ["docs"],
      "deny": ["docs/intern/**"],
      "layers": [
        {"type": "kb", "paths": ["docs/conventions/**"]},
        {"type": "taskSections", "sections": ["Beschreibung"]}
      ]
    }
  }
}`

var kontextTestDocs = map[string]string{
	"docs/conventions/api.md":         "# API-Konventionen\n\nOAuth Refresh für alle Endpunkte.\n",
	"docs/glossary/refresh-token.md":  "# Refresh Token\n\nRotation des Refresh Token bei OAuth.\n",
	"docs/adr/0009-anbieterkosten.md": "# Anbieterkosten\n\nGegenprobe zu OAuth und Refresh Token.\n",
	"docs/intern/geheim.md":           "# Intern\n\nOAuth Refresh intern.\n",
}

func kontextWriteFixture(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func kontextFixtureServer(t *testing.T, existingKB bool) (*httptest.Server, string) {
	t.Helper()
	s, root := server(t)
	kontextWriteFixture(t, root, filepath.Join(brand.Dir, "config.json"), kontextTestConfig)
	for name, content := range kontextTestDocs {
		kontextWriteFixture(t, root, name, content)
	}
	if code, env := post(t, s, Route("task.create"), map[string]any{"task": "104", "title": "OAuth Refresh"}); code != 200 {
		t.Fatalf("task.create: %d %+v", code, env.Error)
	}
	if code, env := post(t, s, Route("task.edit"), map[string]any{
		"task": "104", "section": "Beschreibung", "text": "OAuth Refresh mit Token-Rotation umsetzen.",
	}); code != 200 {
		t.Fatalf("task.edit: %d %+v", code, env.Error)
	}
	if existingKB {
		// Nur Fixture-Aufbau: Der produktive Handler bekommt später ausschließlich
		// lesende Registry-Aufrufe und keinen direkten Task-Schreibzugriff.
		tk, err := task.Find(filepath.Join(root, brand.Dir, "tasks"), "104")
		if err != nil {
			t.Fatal(err)
		}
		tk.KB = []string{"docs/adr/0009-anbieterkosten.md"}
		if err := tk.Save(); err != nil {
			t.Fatal(err)
		}
	}
	return s, root
}

func kontextSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)] = string(raw)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestKontextMessagesUndKBUseRegistryViews(t *testing.T) {
	s, root := kontextFixtureServer(t, false)
	before := kontextSnapshot(t, root)
	page := seite(t, s, "/aufgabe/104?tab=kontext&role=dev&format=messages")
	for _, want := range []string{
		`<body class="pilot kontext"`,
		`data-mobile="context"`,
		"Message-Liste",
		"<dd>~44</dd>",
		"<dd>~23</dd>",
		"SYSTEM · ROLE",
		"SYSTEM · KB",
		"USER · TASKSECTIONS",
		"USER · AUFTRAG",
		"Rolle: dev",
		"docs/conventions/api.md",
		"Beschreibung",
		"Aufgabe 104 — OAuth Refresh",
		"SCORE 12",
		"SCORE 5",
		"BEREITS IM KONTEXT",
		"Vorschau vorbereiten (0)",
		`data-mode="create"`,
		"kb: []",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("Messages-/KB-Seite fehlt %q", want)
		}
	}
	if got := strings.Count(page, `class="ctx-message `); got != 4 {
		t.Errorf("Message-Karten = %d, erwartet 4", got)
	}
	if got := strings.Count(page, "<main"); got != 1 {
		t.Errorf("main-Landmarken = %d, erwartet genau die äußere", got)
	}
	ordered := []string{"SYSTEM · ROLE", "SYSTEM · KB", "USER · TASKSECTIONS", "USER · AUFTRAG"}
	last := -1
	for _, marker := range ordered {
		at := strings.Index(page, marker)
		if at <= last {
			t.Errorf("Message-Reihenfolge bei %s falsch", marker)
		}
		last = at
	}
	if strings.Contains(page, "docs/intern/geheim.md") {
		t.Error("deny-ausgeschlossener Pfad ist sichtbar")
	}
	if strings.Contains(page, `data-mode="append"`) {
		t.Error("Create-Fixture bietet unerwartet Append an")
	}
	if strings.Contains(page, `type="checkbox" checked`) {
		t.Error("KB-Auswahl ist nicht leer gestartet")
	}
	if after := kontextSnapshot(t, root); !reflect.DeepEqual(before, after) {
		t.Error("lesender Kontext-Request hat Dateien verändert")
	}
}

func TestKontextMarkdownDefaultUndExplainNormalisierung(t *testing.T) {
	s, _ := kontextFixtureServer(t, false)
	for _, query := range []string{
		"/aufgabe/104?tab=kontext&role=dev",
		"/aufgabe/104?tab=kontext&role=dev&format=markdown",
		"/aufgabe/104?tab=kontext&role=dev&format=unbekannt",
	} {
		page := seite(t, s, query)
		for _, want := range []string{"Block-Liste", "ctx-markdown", "cachefähigen Präfix", "KB-Vorschläge", "<dd>~34</dd>", "<dd>~20</dd>"} {
			if !strings.Contains(page, want) {
				t.Errorf("%s: fehlt %q", query, want)
			}
		}
		if strings.Contains(page, `class="ctx-message `) {
			t.Errorf("%s: Markdown enthält unerwartet Message-Karten", query)
		}
	}
	page := seite(t, s, "/aufgabe/104?tab=kontext&role=dev&explain=1&format=messages")
	for _, want := range []string{"Warum dieser Kontext", "layer.kb", "docs/conventions/api.md", "Markdown-Serialisierung"} {
		if !strings.Contains(page, want) {
			t.Errorf("Explain fehlt %q", want)
		}
	}
	if strings.Contains(page, "KB-Vorschläge") || strings.Contains(page, `class="ctx-message `) {
		t.Error("Explain lädt unerwartet KB- oder Message-Ansicht")
	}
}

func TestKontextAppendIstDerEinzigAngezeigteModus(t *testing.T) {
	s, _ := kontextFixtureServer(t, true)
	page := seite(t, s, "/aufgabe/104?tab=kontext&role=dev&format=messages")
	for _, want := range []string{`data-mode="append"`, "Keine neuen Pfade ausgewählt.", "Bereits in <code>kb:</code> referenziert"} {
		if !strings.Contains(page, want) {
			t.Errorf("Append-Seite fehlt %q", want)
		}
	}
	if strings.Contains(page, `data-mode="create"`) {
		t.Error("Append-Fixture bietet zusätzlich einen Create-Block an")
	}
	if strings.Count(page, "data-takeover-code data-mode=") != 1 {
		t.Error("Append-Seite hat nicht genau eine Code-Vorschau")
	}
}

func TestKontextTakeoverFailClosedUndYAMLScalar(t *testing.T) {
	if got := kontextTakeoverMode(nil); got != "" {
		t.Errorf("nil-Modus = %q", got)
	}
	var typedNil *registry.KBSuggestView
	if got := kontextTakeoverMode(typedNil); got != "" {
		t.Errorf("typed-nil-Modus = %q", got)
	}
	if got := kontextTakeoverMode(&registry.KBSuggestView{TakeOver: &registry.KBTakeOver{Mode: "unbekannt"}}); got != "" {
		t.Errorf("unbekannter Modus = %q", got)
	}
	if got := kontextYAMLScalar("docs/ein pfad.md"); got != `"docs/ein pfad.md"` {
		t.Errorf("YAML-Scalar = %q", got)
	}
	if got := kontextTakeoverCode(false, []string{"docs/ein pfad.md"}); !strings.Contains(got, `"docs/ein pfad.md"`) {
		t.Errorf("Create-Quoting fehlt: %q", got)
	}
	if got := kontextTakeoverCode(true, nil); got != "Keine neuen Pfade ausgewählt." {
		t.Errorf("leere Append-Vorschau = %q", got)
	}

	paths := []string{"docs/foo # bar.md", "docs/foo: bar.md", `docs/foo"bar.md`, "docs/foo\nbar.md"}
	quoted := []string{`"docs/foo # bar.md"`, `"docs/foo: bar.md"`, `"docs/foo\"bar.md"`, `"docs/foo\nbar.md"`}
	for _, appendMode := range []bool{false, true} {
		code := kontextTakeoverCode(appendMode, paths)
		for _, scalar := range quoted {
			if !strings.Contains(code, "- "+scalar) {
				t.Errorf("Append %t: YAML-Scalar %q fehlt in %q", appendMode, scalar, code)
			}
		}
		if strings.Contains(code, "- docs/foo # bar.md") || strings.Contains(code, "- docs/foo: bar.md") {
			t.Errorf("Append %t: unquoteter YAML-Pfad in %q", appendMode, code)
		}
	}
}

func TestKontextMessageViewsBehaltenRendererDaten(t *testing.T) {
	messages := kontextMessageViews([]renderpkg.Message{
		{Role: renderpkg.RoleSystem, Kind: renderpkg.KindRole, Stable: true, Content: "Rolle: dev"},
		{Role: renderpkg.RoleUser, Kind: "taskSections", Title: "Beschreibung", Content: "<Text & \"unverändert\">"},
		{Role: renderpkg.RoleUser, Kind: renderpkg.KindAuftrag, Content: "Aufgabe 104 — OAuth Refresh"},
	})
	if len(messages) != 3 || messages[0].Title != "Rolle: dev" || messages[1].Body != "<Text & \"unverändert\">" || messages[2].Title != "Aufgabe 104 — OAuth Refresh" {
		t.Fatalf("Message-Presentation verändert Daten: %+v", messages)
	}
	if messages[0].Compact != true || messages[1].Tone != "warning" || messages[2].Compact != true {
		t.Errorf("Message-States falsch: %+v", messages)
	}
}

func TestKontextMessageTokensZaehlenKopfAuftragUndNurDasPraefix(t *testing.T) {
	messages := []renderpkg.Message{
		{Role: renderpkg.RoleSystem, Kind: renderpkg.KindRole, Stable: true, Content: "Rolle: dev"},
		{Role: renderpkg.RoleSystem, Kind: "kb", Stable: true, Title: "docs/conventions/api.md", Content: "# API-Konventionen\n\nOAuth Refresh für alle Endpunkte."},
		{Role: renderpkg.RoleUser, Kind: "taskSections", Title: "Beschreibung", Content: "OAuth Refresh mit Token-Rotation umsetzen."},
		{Role: renderpkg.RoleUser, Kind: renderpkg.KindAuftrag, Content: "Aufgabe 104 — OAuth Refresh"},
	}
	total, stable := kontextMessageTokens(messages)
	if total != 44 || stable != 23 {
		t.Fatalf("Message-Token = %d/%d, erwartet 44/23", total, stable)
	}
	mitSpaetemStable := append(append([]renderpkg.Message(nil), messages...), renderpkg.Message{Content: "spät", Stable: true})
	total, stable = kontextMessageTokens(mitSpaetemStable)
	if total != 45 || stable != 23 {
		t.Errorf("spätes stable darf das Präfix nicht vergrößern: %d/%d, erwartet 45/23", total, stable)
	}
}

func TestKontextURLErhaeltViewState(t *testing.T) {
	d := aufgabenData{ID: "104", Role: "dev", Format: "messages", Explain: true, Desktop: true}
	want := "/aufgabe/104?desktop=1&explain=1&format=messages&role=dev&tab=kontext"
	if got := kontextURL(d, false); got != want {
		t.Errorf("Kontext-URL = %q, erwartet %q", got, want)
	}
	d.Desktop = false
	d.Explain = false
	want = "/aufgabe/104?desktop=1&format=messages&role=dev&tab=kontext"
	if got := kontextURL(d, true); got != want {
		t.Errorf("Desktop-URL = %q, erwartet %q", got, want)
	}
}

func TestKontextStateDatenSindTypisiert(t *testing.T) {
	leer := kbLeerDaten()
	if leer.Title != "Keine KB-Vorschläge" ||
		leer.Body != "Kein lesbares Dokument teilt Begriffe mit Titel oder Text der Aufgabe." ||
		leer.Footer != "Normaler Leerzustand · der Kontext bleibt sichtbar." {
		t.Errorf("kbLeerDaten verändert: %+v", leer)
	}
	d := aufgabenData{ID: "104", Role: "dev", Format: "messages", Desktop: true, Err: "kaputt", KBError: "kb kaputt"}
	kontextFehler := d.KontextErrorDaten()
	if kontextFehler.Title != "Kontext konnte nicht geladen werden" || kontextFehler.Message != "kaputt" ||
		kontextFehler.RetryURL != "/aufgabe/104?desktop=1&format=messages&role=dev&tab=kontext" {
		t.Errorf("KontextErrorDaten: %+v", kontextFehler)
	}
	kbFehler := d.KBErrorDaten()
	if kbFehler.Title != "KB-Vorschläge konnten nicht geladen werden" || kbFehler.Message != "kb kaputt" ||
		kbFehler.RetryURL != kontextFehler.RetryURL {
		t.Errorf("KBErrorDaten: %+v", kbFehler)
	}
	// Die Controls-Daten speisen das Partial ctxTakeoverControls mit genau
	// dem produktiven Modus und der produktiven Takeover-Vorschau.
	d.TakeoverMode, d.Takeover = kontextTakeoverView(&registry.KBSuggestView{
		TakeOver: &registry.KBTakeOver{Mode: "append"},
	})
	controls := d.CtxTakeoverControlsDaten()
	if controls.TakeoverMode != "append" || controls.Takeover.Mode != "append" ||
		controls.Takeover.Code != "Keine neuen Pfade ausgewählt." {
		t.Errorf("CtxTakeoverControlsDaten: %+v", controls)
	}
}

func TestKontextDesktopUndRetriesBehaltenViewState(t *testing.T) {
	s, _ := kontextFixtureServer(t, false)
	page := seite(t, s, "/aufgabe/104?tab=kontext&role=dev&format=messages&desktop=1")
	for _, want := range []string{
		`<input type="hidden" name="desktop" value="1">`,
		`href="/aufgabe/104?desktop=1&amp;format=messages&amp;role=dev&amp;tab=kontext"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("Desktop-Seite fehlt %q", want)
		}
	}
	if strings.Contains(page, `data-mobile="context"`) {
		t.Error("desktop=1 aktiviert den mobilen Scope")
	}

	page = seite(t, s, "/aufgabe/104?tab=kontext&role=gibtsnicht&format=messages&explain=1&desktop=1")
	want := `href="/aufgabe/104?desktop=1&amp;explain=1&amp;format=markdown&amp;role=gibtsnicht&amp;tab=kontext"`
	if !strings.Contains(page, want) {
		t.Errorf("Kontext-Retry verliert View-State; fehlt %q", want)
	}

	d := aufgabenData{ID: "104", Task: true, Tab: "kontext", Roles: []string{"dev"}, Role: "dev", Format: "messages", Desktop: true, View: &registry.ContextView{}, KBError: "kaputt"}
	d.Pilot, d.Kontext = true, true
	var out strings.Builder
	if err := aufgabenTmpl.Execute(&out, d); err != nil {
		t.Fatal(err)
	}
	want = `href="/aufgabe/104?desktop=1&amp;format=messages&amp;role=dev&amp;tab=kontext"`
	if !strings.Contains(out.String(), want) {
		t.Errorf("KB-Retry verliert View-State; fehlt %q", want)
	}
}

func TestKontextStandMismatchSperrtKBUndTakeover(t *testing.T) {
	_, root := kontextFixtureServer(t, false)
	project, err := engine.Open(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	app := &Server{Root: root}
	ctx := &registry.Ctx{Root: root, Project: project}
	request := func() *http.Request {
		return httptest.NewRequest("GET", "/aufgabe/104?tab=kontext&role=dev&format=messages&desktop=1", nil)
	}
	data := func() *aufgabenData {
		d := &aufgabenData{ID: "104", Task: true, Tab: "kontext", Roles: []string{"dev"}, Desktop: true}
		d.Pilot, d.Kontext = true, true
		return d
	}

	gitignorePath := filepath.Join(root, ".gitignore")
	gitignoreBefore, err := os.ReadFile(gitignorePath)
	if err != nil {
		t.Fatal(err)
	}
	d := data()
	app.loadKontextWithHook(ctx, d, request(), func() {
		if _, err := project.Events.Append(event.TypeTaskMoved, map[string]any{"from": "backlog", "to": "doing"},
			[]event.Rel{{Object: event.TaskObj("104"), Qualifier: "subject"}}); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(root, brand.Dir, "tasks", "104-oauth-refresh.md")
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		changed := strings.Replace(string(raw), "schema: 1\n---", "schema: 1\nkb: []\n---", 1)
		if changed == string(raw) {
			t.Fatal("kb:-Fixture wurde nicht eingefügt")
		}
		if err := os.WriteFile(path, []byte(changed), 0o644); err != nil {
			t.Fatal(err)
		}
	})

	if d.View == nil || d.View.State != "backlog" {
		t.Fatalf("lesbarer Ausgangs-Kontext fehlt: %+v", d.View)
	}
	if d.KB != nil || !strings.Contains(d.KBError, "unterschiedlichen Ständen") {
		t.Errorf("Mismatch wurde nicht fail-closed gemeldet: KB=%+v Fehler=%q", d.KB, d.KBError)
	}
	if d.TakeoverMode != "" {
		t.Errorf("Mismatch enthält Takeover-Modus %q", d.TakeoverMode)
	}
	var out strings.Builder
	if err := aufgabenTmpl.Execute(&out, *d); err != nil {
		t.Fatal(err)
	}
	if page := out.String(); !strings.Contains(page, "bitte neu laden") || strings.Contains(page, "data-takeover-code data-mode=") {
		t.Errorf("Mismatch-Ansicht enthält eine Übernahme oder keinen Reload-Hinweis")
	}
	// Die KB-Fehlerhülle rendert auf der produktiven Mismatch-Seite
	// bytegleich zum error-kb-Fixture (gleiche typisierte Daten aus
	// kontext.go: Titel, Mismatch-Meldung, Retry-URL mit View-State).
	if want := fixtureHTML(t, "error-kb"); !strings.Contains(out.String(), want) {
		t.Errorf("Mismatch-Seite enthält das error-kb-Fixture nicht bytegleich")
	}
	if _, err := os.Stat(filepath.Join(root, brand.Dir, "events", ".state.lock")); !os.IsNotExist(err) {
		t.Errorf("lesender LoadKontext hat eine State-Lockdatei erzeugt: %v", err)
	}
	gitignoreAfter, err := os.ReadFile(gitignorePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(gitignoreAfter) != string(gitignoreBefore) {
		t.Error("lesender LoadKontext hat .gitignore verändert")
	}

	second := data()
	app.loadKontext(ctx, second, request())
	if second.View == nil || second.View.State != "doing" || second.KB == nil || second.KB.State != "doing" {
		t.Fatalf("zweiter Stand ist nicht übereinstimmend doing: View=%+v KB=%+v Fehler=%q", second.View, second.KB, second.KBError)
	}
	if second.TakeoverMode != "append" {
		t.Errorf("zweiter Stand bietet %q statt append", second.TakeoverMode)
	}
}

func TestKontextLeerUndFehlerZustaende(t *testing.T) {
	s, _ := kontextFixtureServer(t, false)
	if code, env := post(t, s, Route("task.create"), map[string]any{"task": "105", "title": "Quantencomputing"}); code != 200 {
		t.Fatalf("task.create: %d %+v", code, env.Error)
	}
	if code, env := post(t, s, Route("task.edit"), map[string]any{
		"task": "105", "section": "Beschreibung", "text": "Verschränkung und Superposition.",
	}); code != 200 {
		t.Fatalf("task.edit: %d %+v", code, env.Error)
	}
	page := seite(t, s, "/aufgabe/105?tab=kontext&role=dev&format=messages")
	for _, want := range []string{"Keine KB-Vorschläge", "Normaler Leerzustand", "der Kontext bleibt sichtbar"} {
		if !strings.Contains(page, want) {
			t.Errorf("Leerzustand fehlt %q", want)
		}
	}
	if strings.Contains(page, `<button class="button primary ctx-takeover-button"`) || strings.Contains(page, "data-takeover-code data-mode=") {
		t.Error("Leerzustand bietet eine Übernahme an")
	}

	page = seite(t, s, "/aufgabe/104?tab=kontext&role=gibtsnicht&format=messages")
	for _, want := range []string{"Kontext konnte nicht geladen werden", "gibtsnicht", "nicht definiert", `role="alert"`} {
		if !strings.Contains(page, want) {
			t.Errorf("Fehlerzustand fehlt %q", want)
		}
	}
}

func TestKontextEscapedTemplateInhalte(t *testing.T) {
	s, _ := kontextFixtureServer(t, false)
	if code, env := post(t, s, Route("task.edit"), map[string]any{
		"task": "104", "title": "OAuth <Refresh> & \"Test\"",
	}); code != 200 {
		t.Fatalf("Titel-Fixture: %d %+v", code, env.Error)
	}
	if code, env := post(t, s, Route("task.edit"), map[string]any{
		"task": "104", "section": "Beschreibung", "text": "<Text & \"unverändert\">",
	}); code != 200 {
		t.Fatalf("Text-Fixture: %d %+v", code, env.Error)
	}
	page := seite(t, s, "/aufgabe/104?tab=kontext&role=dev&format=messages")
	for _, raw := range []string{"OAuth <Refresh>", "<Text & \"unverändert\">"} {
		if strings.Contains(page, raw) {
			t.Errorf("unescapter Template-Inhalt: %q", raw)
		}
	}
	for _, escaped := range []string{"OAuth &lt;Refresh&gt; &amp;", "&lt;Text &amp;"} {
		if !strings.Contains(page, escaped) {
			t.Errorf("escapeter Inhalt fehlt: %q", escaped)
		}
	}
}

// mobileNavigationTeil schneidet die mobile Navigation aus der Seite; die
// Desktop-Leiste und die Kontext-Tabs tragen eigene aktiv-Markierungen und
// dürfen die Zählung nicht verfälschen.
func mobileNavigationTeil(t *testing.T, html string) string {
	t.Helper()
	start := strings.Index(html, `<nav class="mobile-navigation"`)
	if start < 0 {
		t.Fatalf("mobile Navigation nicht gefunden")
	}
	end := strings.Index(html[start:], "</nav>")
	if end < 0 {
		t.Fatalf("mobile Navigation nicht geschlossen")
	}
	return html[start : start+end]
}

// pruefeGenauEinAktiverLink verlangt genau einen aktiven mobilen Link, genau
// ein aria-current und beides am selben Link mit dem erwarteten Ziel.
func pruefeGenauEinAktiverLink(t *testing.T, html, wantHref string) {
	t.Helper()
	nav := mobileNavigationTeil(t, html)
	if got := strings.Count(nav, "mobile-nav-link on"); got != 1 {
		t.Errorf("aktive mobile Links = %d, erwartet genau 1", got)
	}
	if got := strings.Count(nav, `aria-current="page"`); got != 1 {
		t.Errorf("aria-current in mobiler Navigation = %d, erwartet genau 1", got)
	}
	want := `class="mobile-nav-link on" aria-current="page" href="` + wantHref + `"`
	if !strings.Contains(nav, want) {
		t.Errorf("aktiver Link mit aria-current für %s fehlt: %s", wantHref, nav)
	}
}

func TestMobileNavigationGenauEinAktiverLink(t *testing.T) {
	s, _ := server(t)
	pruefeGenauEinAktiverLink(t, seite(t, s, "/"), "/")
	pruefeGenauEinAktiverLink(t, seite(t, s, "/board"), "/board")
	pruefeGenauEinAktiverLink(t, seite(t, s, "/sprint"), "/")

	// Im Kontext ist produktiv „Aufgaben“ aktiv, nicht Board.
	s2, _ := kontextFixtureServer(t, false)
	kontext := seite(t, s2, "/aufgabe/104?tab=kontext&role=dev&format=messages")
	pruefeGenauEinAktiverLink(t, kontext, "/aufgabe/")
	nav := mobileNavigationTeil(t, kontext)
	if strings.Contains(nav, `mobile-nav-link on" aria-current="page" href="/board"`) {
		t.Error("Board ist im Kontext aktiv; produktiv ist Aufgaben aktiv")
	}
}

func TestKontextErrorActionsSindDerProduktiveRetryLink(t *testing.T) {
	s, _ := kontextFixtureServer(t, false)
	page := seite(t, s, "/aufgabe/104?tab=kontext&role=gibtsnicht&format=messages")
	if !strings.Contains(page, `<a class="button primary ctx-retry" href=`) {
		t.Error("Kontext-Fehler ohne produktiven Retry-Link")
	}
	if strings.Contains(page, `<button class="button primary ctx-retry"`) {
		t.Error("Kontext-Fehler mit funktionslosem Button statt Retry-Link")
	}

	// KB-Fehler über denselben Template-Pfad wie der bestehende URL-Test;
	// beide Fehlerstellen rendern dasselbe Partial ctxErrorActions.
	d := aufgabenData{ID: "104", Task: true, Tab: "kontext", Roles: []string{"dev"}, Role: "dev",
		Format: "messages", Desktop: true, View: &registry.ContextView{}, KBError: "kaputt"}
	d.Pilot, d.Kontext = true, true
	var out strings.Builder
	if err := aufgabenTmpl.Execute(&out, d); err != nil {
		t.Fatal(err)
	}
	want := `<a class="button primary ctx-retry" href="/aufgabe/104?desktop=1&amp;format=messages&amp;role=dev&amp;tab=kontext">Erneut versuchen</a>`
	if !strings.Contains(out.String(), want) {
		t.Errorf("KB-Fehler ohne produktiven Retry-Link; fehlt %q", want)
	}
	if fixture := fixtureHTML(t, "error-actions"); !strings.Contains(out.String(), fixture) {
		t.Error("KB-Fehler enthält das error-actions-Fixture nicht bytegleich")
	}
}

func TestKontextLoadingIndicatorBindetVorNavigation(t *testing.T) {
	s, _ := kontextFixtureServer(t, false)
	for _, pfad := range []string{
		"/aufgabe/104?tab=kontext&role=dev&format=messages",
		"/aufgabe/104?tab=kontext&role=gibtsnicht&format=messages", // Fehlerseite
	} {
		page := seite(t, s, pfad)
		if !strings.Contains(page, `<section class="ctx-state ctx-loading" data-ctx-loading role="status" aria-live="polite" hidden>`) {
			t.Errorf("%s: Ladeindikator fehlt oder startet nicht versteckt", pfad)
		}
		for _, want := range []string{
			`root.querySelectorAll('form[method="get"]')`,
			`root.querySelectorAll('a.ctx-retry')`,
			`window.addEventListener('pageshow', restore)`,
			`root.setAttribute('aria-busy', 'true')`,
			// Review-Fix: am Retry-Link zählt nur der unbelegte Primärklick
			// ohne Modifier, damit hidden/aria-busy bei neuem Tab/Fenster
			// nicht auf der alten Seite hängen bleiben.
			`event.defaultPrevented || event.button !== 0`,
			`event.metaKey || event.ctrlKey || event.shiftKey || event.altKey`,
		} {
			if !strings.Contains(page, want) {
				t.Errorf("%s: Loading-Bindung fehlt %q", pfad, want)
			}
		}
		// Die Loading-Bindung ist ein eigenständiges klassisches Inline-Skript
		// und steht vor dem Takeover-Modul-Bootstrap: Sie bindet auch dann,
		// wenn die Takeover-Bindung im gemeinsamen Modul wegen fehlendem
		// Button/Panel früh zurückkehrt — Fehlerseiten ohne Übernahme-Panel
		// verlieren den Ladeindikator nicht.
		loading := strings.Index(page, `root.querySelector('[data-ctx-loading]')`)
		bootstrap := strings.Index(page, `<script type="module">`)
		if loading < 0 || bootstrap < 0 || loading > bootstrap {
			t.Errorf("%s: Loading-Skript steht nicht vor dem Takeover-Modul-Bootstrap", pfad)
		}
		for _, want := range []string{
			`import { bindKbInteractive } from "/static/kb-interactive.mjs"`,
			`if (root) bindKbInteractive(root)`,
		} {
			if !strings.Contains(page, want) {
				t.Errorf("%s: Takeover-Bootstrap fehlt %q", pfad, want)
			}
		}
		// Die alte Inline-IIFE ist ersetzt; die Seite enthält die
		// Takeover-Logik nicht mehr inline.
		if strings.Contains(page, "Vorschau vorbereiten (${") {
			t.Errorf("%s: alte Takeover-IIFE ist noch inline in der Seite", pfad)
		}
	}
	// Die Takeover-Bindung steht genau einmal im eingebetteten gemeinsamen
	// Modul, das der Bootstrap aus /static/ lädt (von Storybook importiert
	// dieselbe Datei; es gibt keine zweite Kopie).
	raw, err := staticFS.ReadFile("static/kb-interactive.mjs")
	if err != nil {
		t.Fatalf("kb-interactive.mjs ist nicht eingebettet: %v", err)
	}
	for _, want := range []string{
		"export function bindKbInteractive",
		`root.querySelector('[data-action="takeover"]')`,
		`root.querySelector("[data-takeover-panel]")`,
		".ctx-kb-input",
		"dataset.yaml",
		"scrollIntoView",
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("kb-interactive.mjs fehlt %q", want)
		}
	}
}
