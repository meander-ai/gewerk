package ui

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/easyt1ger/gewerk/internal/brand"
	"github.com/easyt1ger/gewerk/internal/registry"
	"github.com/easyt1ger/gewerk/internal/scaffold"
)

func server(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	root := t.TempDir()
	if _, err := scaffold.Init(root); err != nil {
		t.Fatal(err)
	}
	t.Setenv(brand.EnvRoot, root)
	tick, _ := time.Parse(time.RFC3339, "2026-08-25T10:00:00Z")
	now := func() time.Time {
		cur := tick
		tick = tick.Add(time.Second)
		return cur
	}
	s := httptest.NewServer((&Server{Root: root, Now: now}).Handler())
	t.Cleanup(s.Close)
	return s, root
}

func post(t *testing.T, s *httptest.Server, route string, body map[string]any) (int, Envelope) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(s.URL+route, "application/json", strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var env Envelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		t.Fatalf("%s: keine Envelope: %v", route, err)
	}
	return resp.StatusCode, env
}

// TestJedesKommandoHatEineRoute ist der Test, der §5.1 aus einer Behauptung
// eine Eigenschaft macht:
//
//	Kommandos werden einmal als Daten definiert; daraus generiert werden:
//	CLI-Parser, MCP-Tool-Schema, HTTP-Routen der UI, Referenzdoku. Parität
//	zwischen UI und CLI ist damit eine Eigenschaft, kein Versprechen.
//
// Ein neu hinzugefügtes Kommando muss ohne Zutun erreichbar sein. Wäre die
// Routenliste von Hand gepflegt, fiele das hier auf — und zwar sofort und
// nicht erst, wenn jemand die fehlende Route sucht.
func TestJedesKommandoHatEineRoute(t *testing.T) {
	s, _ := server(t)
	cmds := registry.All()
	if len(cmds) == 0 {
		t.Fatal("leere Registry — der Test liefe ins Leere")
	}
	for _, cmd := range cmds {
		route := Route(cmd.Name)
		code, env := post(t, s, route, nil)
		if code == http.StatusNotFound {
			t.Errorf("%s: keine Route unter %s", cmd.Name, route)
			continue
		}
		// Fehlende Argumente sind in Ordnung — es geht um die Erreichbarkeit.
		if code != http.StatusOK && env.Error == nil {
			t.Errorf("%s: Status %d ohne Fehlerangabe", cmd.Name, code)
		}
	}
}

// TestUnbekannteRouteIst404: die Routenliste ist nicht offen.
func TestUnbekannteRouteIst404(t *testing.T) {
	s, _ := server(t)
	resp, err := http.Post(s.URL+"/api/task/erfunden", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("Status = %d", resp.StatusCode)
	}
}

// TestSchreibenGehtDurchDieRegistry ist Invariante 3 auf HTTP-Ebene: die UI
// hat keinen eigenen Schreibpfad, sie ruft dieselbe Effect-Funktion.
func TestSchreibenGehtDurchDieRegistry(t *testing.T) {
	s, root := server(t)

	if code, env := post(t, s, Route("task.create"),
		map[string]any{"task": "104", "title": "OAuth"}); code != http.StatusOK {
		t.Fatalf("create: %d %+v", code, env.Error)
	}
	// Die Aufgabe steht danach im Log der CLI — nicht in einem UI-eigenen Ort.
	if _, err := os.Stat(filepath.Join(root, brand.Dir, "tasks", "104-oauth.md")); err != nil {
		t.Fatalf("Task-Datei fehlt: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(root, brand.Dir, "events"))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".jsonl") {
			found = true
		}
	}
	if !found {
		t.Fatal("kein Event-Log — die UI hat am Log vorbei geschrieben")
	}

	code, env := post(t, s, Route("task.move"), map[string]any{"task": "104", "to": "ready"})
	if code != http.StatusOK {
		t.Fatalf("move: %d %+v", code, env.Error)
	}
}

// TestFehlerTragenDieselbeForm wie in der CLI (§5.2).
func TestFehlerTragenDieselbeForm(t *testing.T) {
	s, _ := server(t)
	code, env := post(t, s, Route("task.move"), map[string]any{"task": "999", "to": "ready"})
	if code == http.StatusOK {
		t.Fatal("Übergang für eine unbekannte Aufgabe gelang")
	}
	if env.OK || env.Error == nil {
		t.Fatalf("Envelope = %+v", env)
	}
	if env.Error.Code == "" || env.Error.Hint == "" {
		t.Fatalf("Fehler ohne Code oder Handlungsanweisung: %+v", env.Error)
	}
}

// TestFehlendeArgumenteWerdenGenannt, statt in den Effekt zu laufen.
func TestFehlendeArgumenteWerdenGenannt(t *testing.T) {
	s, _ := server(t)
	code, env := post(t, s, Route("task.move"), map[string]any{"task": "104"})
	if code == http.StatusOK {
		t.Fatal("Aufruf ohne Ziel gelang")
	}
	if env.Error == nil || !strings.Contains(env.Error.Message, "to") {
		t.Fatalf("Fehler = %+v", env.Error)
	}
}

// TestStdinKommandoWirdAbgewiesen: über HTTP gibt es keinen Datenstrom.
func TestStdinKommandoWirdAbgewiesen(t *testing.T) {
	s, _ := server(t)
	var stdinCmd string
	for _, c := range registry.All() {
		if c.NeedsStdin {
			stdinCmd = c.Name
		}
	}
	if stdinCmd == "" {
		t.Skip("kein Kommando liest stdin")
	}
	code, env := post(t, s, Route(stdinCmd), map[string]any{"from": "pi"})
	if code == http.StatusOK {
		t.Fatal("ein stdin-Kommando lief über HTTP")
	}
	if env.Error == nil || env.Error.Code != "NEEDS_STDIN" {
		t.Fatalf("Fehler = %+v", env.Error)
	}
}

// TestNurPost: lesende Anfragen dürfen nichts auslösen.
func TestNurPost(t *testing.T) {
	s, _ := server(t)
	resp, err := http.Get(s.URL + Route("task.create"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET auf ein Kommando = %d", resp.StatusCode)
	}
}

// TestRegistryIstAbfragbar — §5.1 nennt die Referenzdoku als weiteres
// Erzeugnis derselben Quelle.
func TestRegistryIstAbfragbar(t *testing.T) {
	s, _ := server(t)
	resp, err := http.Get(s.URL + "/api/commands")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var env struct {
		Data []CommandDesc `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		t.Fatal(err)
	}
	if len(env.Data) != len(registry.All()) {
		t.Fatalf("%d beschriebene Kommandos, %d in der Registry", len(env.Data), len(registry.All()))
	}
	for _, d := range env.Data {
		if d.Route != Route(d.Name) {
			t.Errorf("%s: Route = %q", d.Name, d.Route)
		}
	}
}

func TestBoardZeigtDasBoard(t *testing.T) {
	s, _ := server(t)
	if code, env := post(t, s, Route("task.create"),
		map[string]any{"task": "7", "title": "Sichtbar"}); code != http.StatusOK {
		t.Fatalf("create: %+v", env.Error)
	}
	resp, err := http.Get(s.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw := make([]byte, 64*1024)
	n, _ := resp.Body.Read(raw)
	body := string(raw[:n])
	for _, want := range []string{"Sichtbar", "backlog", "/api/task/move"} {
		if !strings.Contains(body, want) {
			t.Errorf("Board zeigt %q nicht", want)
		}
	}
}

// TestNurRueckschleife: das Board hat keine Anmeldung, und jeder Aufruf
// schreibt Zustand. An ein Netz gehört es nicht.
func TestNurRueckschleife(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:7777", "192.168.1.10:7777"} {
		if ln, err := Listen(addr); err == nil {
			ln.Close()
			t.Errorf("%s wurde gebunden", addr)
		}
	}
	ln, err := Listen("127.0.0.1:0")
	if err != nil {
		t.Fatalf("Rückschleife abgelehnt: %v", err)
	}
	ln.Close()
}

// get liest die Board-Seite.
func get(t *testing.T, s *httptest.Server) string {
	t.Helper()
	resp, err := http.Get(s.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// TestSpaltenLassenSichUeberDasBoardAendern: `board add` und `board remove`
// sind Kommandos der Registry und damit ohne Zutun über HTTP erreichbar. Der
// Test hält fest, dass die Seite sie auch wirklich anbietet — eine Route, die
// niemand aufruft, ist keine Oberfläche.
func TestSpaltenLassenSichUeberDasBoardAendern(t *testing.T) {
	s, _ := server(t)

	if code, env := post(t, s, Route("board.add"), map[string]any{"state": "deploy"}); code != http.StatusOK {
		t.Fatalf("board.add: %d %+v", code, env.Error)
	}
	page := get(t, s)
	if !strings.Contains(page, "deploy") {
		t.Error("die neue Spalte steht nicht auf der Seite")
	}
	for _, want := range []string{"/api/board/add", "/api/board/remove", "addState(", "removeState("} {
		if !strings.Contains(page, want) {
			t.Errorf("die Seite kennt %q nicht", want)
		}
	}

	if code, env := post(t, s, Route("board.remove"), map[string]any{"state": "deploy"}); code != http.StatusOK {
		t.Fatalf("board.remove: %d %+v", code, env.Error)
	}
	if strings.Contains(get(t, s), ">deploy") {
		t.Error("die Spalte steht nach dem Entfernen noch auf der Seite")
	}
}

// TestStartUndEndeSindNichtEntfernbar — die Seite bietet gar nicht erst an,
// was §4.2 ausschließt.
func TestStartUndEndeSindNichtEntfernbar(t *testing.T) {
	s, _ := server(t)
	page := get(t, s)
	for _, forbidden := range []string{"removeState('backlog'", "removeState('done'"} {
		if strings.Contains(page, forbidden) {
			t.Errorf("die Seite bietet %s an", forbidden)
		}
	}
	if !strings.Contains(page, "removeState('doing'") {
		t.Error("die Seite bietet für doing keinen Knopf an")
	}
}

// TestGestrandeteStehenAufDerSeite: was das Board nicht zeigen kann, muss es
// wenigstens melden.
func TestGestrandeteStehenAufDerSeite(t *testing.T) {
	s, root := server(t)
	for _, step := range []map[string]any{
		{"task": "1", "title": "Test"},
	} {
		if code, env := post(t, s, Route("task.create"), step); code != http.StatusOK {
			t.Fatalf("create: %d %+v", code, env.Error)
		}
	}
	for _, to := range []string{"ready", "doing"} {
		if code, env := post(t, s, Route("task.move"), map[string]any{"task": "1", "to": to}); code != http.StatusOK {
			t.Fatalf("move %s: %d %+v", to, code, env.Error)
		}
	}
	// Von Hand aus der Config entfernt — der Weg, auf dem der Schaden entsteht.
	cfg := `{"board":{"states":["backlog","ready","review","done"]},"transitions":[
	  {"from":"backlog","to":"ready"},{"from":"ready","to":"review"},{"from":"review","to":"done"}]}`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	page := get(t, s)
	if !strings.Contains(page, "gestrandet") {
		t.Fatal("die Seite meldet die gestrandete Spalte nicht")
	}
	if !strings.Contains(page, "recoverState(") {
		t.Error("die Seite bietet keinen Weg zurück an")
	}

	// Und der angebotene Weg führt tatsächlich hinaus.
	if code, env := post(t, s, Route("board.remove"),
		map[string]any{"state": "doing", "to": "ready"}); code != http.StatusOK {
		t.Fatalf("board.remove: %d %+v", code, env.Error)
	}
	if strings.Contains(get(t, s), "gestrandet") {
		t.Error("die Meldung steht noch da, obwohl abgeräumt wurde")
	}
}

// TestWeiterKnopfNenntKeinZiel: `advance` ist der Knopf, der die Frage nicht
// stellt. Stünde dort eine Zielspalte, wäre es wieder `move`.
func TestWeiterKnopfNenntKeinZiel(t *testing.T) {
	s, _ := server(t)
	if code, env := post(t, s, Route("task.create"),
		map[string]any{"task": "1", "title": "Test"}); code != http.StatusOK {
		t.Fatalf("create: %d %+v", code, env.Error)
	}
	page := get(t, s)
	if !strings.Contains(page, "advance()") || !strings.Contains(page, "/api/task/advance") {
		t.Fatal("die Seite bietet advance nicht an")
	}

	code, env := post(t, s, Route("task.advance"), map[string]any{"task": "1"})
	if code != http.StatusOK {
		t.Fatalf("advance: %d %+v", code, env.Error)
	}
	data, _ := env.Data.(map[string]any)
	if data["to"] != "ready" {
		t.Fatalf("ziel = %v, erwartet ready", data["to"])
	}
}

// TestTeamSeiteZeigtDieMannschaft: die Frage "wer ist da und was darf er"
// ließ sich bisher nur durch Lesen der Config beantworten.
func TestTeamSeiteZeigtDieMannschaft(t *testing.T) {
	s, root := server(t)
	cfg := `{
	  "board": {"states": ["backlog", "doing", "done"]},
	  "transitions": [
	    {"from": "backlog", "to": "doing", "assign": "dev"},
	    {"from": "doing", "to": "done"}
	  ],
	  "deny": ["**/.env*"],
	  "scopes": {"code": {"read": ["src/**"], "write": ["src/**"]}},
	  "bundles": {"alles": ["code"]},
	  "runners": {"pi": {"run": "sh pi.sh"}},
	  "roles": {
	    "dev": {"grant": ["alles"], "runner": "pi", "commands": ["task.advance"],
	            "layers": [{"type": "workflow"}, {"type": "roleBrief", "path": "roles/dev.md"}]}
	  }
	}`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	resp, err := http.Get(s.URL + "/team")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	page := string(raw)

	for _, want := range []string{
		"dev",                 // die Rolle
		"läuft mit pi",        // ihr Runner
		"task.advance",        // ihre Kommandofläche
		"src/**",              // wohin sie sehen darf, aufgelöst statt nur benannt
		"über alles",          // das Bundle, über das der Scope kam
		"backlog -&gt; doing", // wo sie zugewiesen ist
		"roleBrief: roles/dev.md",
		"**/.env*", // die projektweite Sperrliste
	} {
		if !strings.Contains(page, want) {
			t.Errorf("die Team-Seite nennt %q nicht", want)
		}
	}
}

// TestKontextSeiteZeigtDenPrompt: "was hat der Agent eigentlich gesehen" —
// die Frage nach jedem schiefgelaufenen Lauf, im Browser beantwortet.
func TestKontextSeiteZeigtDenPrompt(t *testing.T) {
	s, root := server(t)
	cfg := `{
	  "board": {"states": ["backlog", "doing", "done"]},
	  "transitions": [{"from": "backlog", "to": "doing"}, {"from": "doing", "to": "done"}],
	  "scopes": {"briefs": {"read": ["roles/**"]}},
	  "roles": {"dev": {"grant": ["briefs"], "commands": ["task.advance"],
	    "layers": [{"type": "workflow"}, {"type": "roleBrief", "path": "roles/dev.md"}]}}
	}`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "roles"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "roles", "dev.md"),
		[]byte("Du baust die Sache."), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, env := post(t, s, Route("task.create"),
		map[string]any{"task": "7", "title": "Eine Aufgabe"}); code != http.StatusOK {
		t.Fatalf("create: %d %+v", code, env.Error)
	}

	get := func(q string) string {
		resp, err := http.Get(s.URL + "/kontext" + q)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return string(raw)
	}

	// Ohne Auswahl: die Seite zeigt etwas, kein leeres Formular.
	page := get("")
	if !strings.Contains(page, "Du baust die Sache.") {
		t.Errorf("der Prompt steht nicht auf der Seite:\n%s", page)
	}
	if !strings.Contains(page, "Token gerendert") {
		t.Error("die Tokenzahlen fehlen")
	}

	// Und der Warum-Reiter beantwortet die andere Hälfte.
	page = get("?task=7&role=dev&explain=1")
	if !strings.Contains(page, "layer.roleBrief") {
		t.Errorf("der --explain-Bericht fehlt:\n%s", page)
	}
}

// TestAufgabeAnlegenUeberDasBoard, samt Vorschlag für die nächste Kennung.
func TestAufgabeAnlegenUeberDasBoard(t *testing.T) {
	s, _ := server(t)
	page := get(t, s)
	if !strings.Contains(page, "anlegen(event)") || !strings.Contains(page, `value="1"`) {
		t.Fatalf("das Formular fehlt oder schlägt keine Kennung vor")
	}

	if code, env := post(t, s, Route("task.create"),
		map[string]any{"task": "1", "title": "Erste"}); code != http.StatusOK {
		t.Fatalf("create: %d %+v", code, env.Error)
	}
	page = get(t, s)
	if !strings.Contains(page, "Erste") {
		t.Error("die Aufgabe steht nicht auf dem Board")
	}
	// Die nächste Kennung zählt weiter, statt wieder 1 vorzuschlagen.
	if !strings.Contains(page, `value="2"`) {
		t.Error("die vorgeschlagene Kennung ist nicht mitgewachsen")
	}
}

// TestJedeSeiteTraegtDieNavigation — drei Seiten, ein Gerüst. Ohne diesen
// Test liefen sie binnen einer Änderung auseinander.
func TestJedeSeiteTraegtDieNavigation(t *testing.T) {
	s, _ := server(t)
	for _, pfad := range []string{"/", "/team", "/kontext"} {
		resp, err := http.Get(s.URL + pfad)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("%s: Status %d", pfad, resp.StatusCode)
		}
		for _, want := range []string{`href="/"`, `href="/team"`, `href="/kontext"`} {
			if !strings.Contains(string(raw), want) {
				t.Errorf("%s: die Navigation kennt %s nicht", pfad, want)
			}
		}
	}
}

// TestRolleUeberDieUiAnlegenUndBearbeiten: die Seite, um die es hier geht —
// Rolle definieren und ihren Prompt schreiben, ohne die Config zu öffnen.
func TestRolleUeberDieUiAnlegenUndBearbeiten(t *testing.T) {
	s, root := server(t)
	cfg := `{
	  "board": {"states": ["backlog", "doing", "done"]},
	  "transitions": [{"from": "backlog", "to": "doing"}, {"from": "doing", "to": "done"}],
	  "scopes": {"briefs": {"read": ["roles/**"]}}
	}`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	spec := `{"grant":["briefs"],"commands":["next"],` +
		`"layers":[{"type":"workflow"},{"type":"roleBrief","path":"roles/dev.md"}]}`
	if code, env := post(t, s, Route("role.set"),
		map[string]any{"role": "dev", "spec": spec}); code != http.StatusOK {
		t.Fatalf("role.set: %d %+v", code, env.Error)
	}

	page := func(pfad string) string {
		resp, err := http.Get(s.URL + pfad)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return string(raw)
	}

	// Die Team-Seite verlinkt sie, die Rollenseite zeigt beide Felder.
	if !strings.Contains(page("/team"), `href="/rolle/dev"`) {
		t.Error("die Team-Seite verlinkt die Rolle nicht")
	}
	p := page("/rolle/dev")
	if !strings.Contains(p, "roles/dev.md") || !strings.Contains(p, `id="spec"`) {
		t.Fatalf("die Rollenseite ist unvollständig:\n%s", p)
	}
	if !strings.Contains(p, "gibt es noch nicht") {
		t.Error("dass die Beschreibungsdatei fehlt, wird nicht gesagt")
	}

	// Beschreibung schreiben — und sie steht danach im Textfeld.
	if code, env := post(t, s, Route("role.brief"),
		map[string]any{"role": "dev", "text": "Du baust die Sache."}); code != http.StatusOK {
		t.Fatalf("role.brief: %d %+v", code, env.Error)
	}
	if !strings.Contains(page("/rolle/dev"), "Du baust die Sache.") {
		t.Error("die geschriebene Beschreibung steht nicht auf der Seite")
	}
	raw, err := os.ReadFile(filepath.Join(root, "roles", "dev.md"))
	if err != nil {
		t.Fatalf("die Datei wurde nicht angelegt: %v", err)
	}
	if string(raw) != "Du baust die Sache.\n" {
		t.Fatalf("inhalt = %q", raw)
	}

	// Entfernen führt zurück auf ein Team ohne sie.
	if code, env := post(t, s, Route("role.remove"), map[string]any{"role": "dev"}); code != http.StatusOK {
		t.Fatalf("role.remove: %d %+v", code, env.Error)
	}
	if strings.Contains(page("/team"), `href="/rolle/dev"`) {
		t.Error("die entfernte Rolle steht noch auf der Team-Seite")
	}
	// Die Beschreibung bleibt liegen — sie gehört dem Nutzer.
	if _, err := os.Stat(filepath.Join(root, "roles", "dev.md")); err != nil {
		t.Error("die Beschreibungsdatei wurde mitgelöscht")
	}
}

// TestScopeWarnungAufDerRollenseite: die Datei ist da und trotzdem unsichtbar
// — der Fehler, den man sonst nur über `context --explain` findet.
func TestScopeWarnungAufDerRollenseite(t *testing.T) {
	s, root := server(t)
	cfg := `{
	  "board": {"states": ["backlog", "doing", "done"]},
	  "transitions": [{"from": "backlog", "to": "doing"}, {"from": "doing", "to": "done"}],
	  "scopes": {"code": {"read": ["src/**"]}},
	  "roles": {"dev": {"grant": ["code"], "commands": ["next"],
	    "layers": [{"type": "roleBrief", "path": "roles/dev.md"}]}}
	}`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, env := post(t, s, Route("role.brief"),
		map[string]any{"role": "dev", "text": "steht da"}); code != http.StatusOK {
		t.Fatalf("role.brief: %d %+v", code, env.Error)
	}
	resp, err := http.Get(s.URL + "/rolle/dev")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(raw), "keinem Scope") {
		t.Errorf("die Warnung fehlt:\n%s", raw)
	}
}

// TestAufgabenseiteZeigtAuchWasFehlt: aufgeführt werden nicht nur die
// Abschnitte der Datei, sondern auch die, die eine Rolle anfordert und die
// noch fehlen. Genau die sind der Grund, warum ein Prompt dünn bleibt — und in
// der Datei sieht man sie nicht, sie sind ja nicht da.
func TestAufgabenseiteZeigtAuchWasFehlt(t *testing.T) {
	s, root := server(t)
	cfg := `{
	  "board": {"states": ["backlog", "doing", "done"]},
	  "transitions": [{"from": "backlog", "to": "doing"}, {"from": "doing", "to": "done"}],
	  "roles": {"dev": {"commands": ["next"], "layers": [
	    {"type": "taskSections", "sections": ["Beschreibung", "Offene Fragen"]}]}}
	}`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, env := post(t, s, Route("task.create"),
		map[string]any{"task": "1", "title": "Erste"}); code != http.StatusOK {
		t.Fatalf("create: %d %+v", code, env.Error)
	}

	seite := func() string {
		resp, err := http.Get(s.URL + "/aufgabe/1")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return string(raw)
	}

	p := seite()
	for _, want := range []string{
		"Beschreibung",       // steht in der Datei
		"Akzeptanzkriterien", // auch, aber von niemandem angefordert
		"Offene Fragen",      // angefordert und fehlt
		"fehlt noch",
		"Von keiner Rolle angefordert",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("die Seite sagt %q nicht", want)
		}
	}

	// Schreiben — und danach steht es da.
	if code, env := post(t, s, Route("task.edit"), map[string]any{
		"task": "1", "section": "Offene Fragen", "text": "Welcher Endpunkt?"}); code != http.StatusOK {
		t.Fatalf("task.edit: %d %+v", code, env.Error)
	}
	if !strings.Contains(seite(), "Welcher Endpunkt?") {
		t.Error("der geschriebene Abschnitt steht nicht auf der Seite")
	}
	raw, err := os.ReadFile(filepath.Join(root, brand.Dir, "tasks", "1-erste.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "## Offene Fragen\n\nWelcher Endpunkt?") {
		t.Errorf("die Datei sieht anders aus:\n%s", raw)
	}

	// Und der Titel.
	if code, env := post(t, s, Route("task.edit"),
		map[string]any{"task": "1", "title": "Umbenannt"}); code != http.StatusOK {
		t.Fatalf("task.edit title: %d %+v", code, env.Error)
	}
	if !strings.Contains(get(t, s), "Umbenannt") {
		t.Error("der neue Titel steht nicht auf dem Board")
	}
}

// TestBoardVerlinktDieAufgabe — ohne den Weg dorthin ist die Seite nicht zu
// finden.
func TestBoardVerlinktDieAufgabe(t *testing.T) {
	s, _ := server(t)
	if code, env := post(t, s, Route("task.create"),
		map[string]any{"task": "1", "title": "Erste"}); code != http.StatusOK {
		t.Fatalf("create: %d %+v", code, env.Error)
	}
	if !strings.Contains(get(t, s), `href="/aufgabe/1"`) {
		t.Error("das Board verlinkt die Aufgabenseite nicht")
	}
}

// TestKeinWeiterImEndzustand: dort kann `advance` nur NOTHING_TO_DO liefern.
// Den Knopf trotzdem anzubieten hieße, eine Sackgasse als Weg auszuweisen.
func TestKeinWeiterImEndzustand(t *testing.T) {
	s, _ := server(t)
	if code, env := post(t, s, Route("task.create"),
		map[string]any{"task": "1", "title": "Erste"}); code != http.StatusOK {
		t.Fatalf("create: %d %+v", code, env.Error)
	}
	if !strings.Contains(get(t, s), "▸ weiter") {
		t.Fatal("in backlog fehlt der Knopf")
	}
	for _, to := range []string{"ready", "doing", "review", "done"} {
		if code, env := post(t, s, Route("task.move"),
			map[string]any{"task": "1", "to": to}); code != http.StatusOK {
			t.Fatalf("move %s: %d %+v", to, code, env.Error)
		}
	}
	if strings.Contains(get(t, s), "▸ weiter") {
		t.Error("im Endzustand steht noch ein Weiter-Knopf")
	}
}

// TestWorkflowSeiteZeigtDieRoutingTabelle: die Reihenfolge der Kanten hat
// seit ADR 0016 Bedeutung, und in der Config sieht man sie zwar, aber nicht,
// was sie bedeutet.
func TestWorkflowSeiteZeigtDieRoutingTabelle(t *testing.T) {
	s, root := server(t)
	cfg := `{
	  "board": {"states": ["backlog", "doing", "blockiert", "done"]},
	  "transitions": [
	    {"from": "backlog", "to": "doing", "assign": "dev"},
	    {"from": "doing", "to": "done", "gates": [{"name": "tests", "run": "true"}]},
	    {"from": "doing", "to": "blockiert"},
	    {"from": "blockiert", "to": "doing"}
	  ],
	  "routers": {"doing": {"run": "sh urteil.sh"}},
	  "roles": {"dev": {"commands": ["next"]}}
	}`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(s.URL + "/workflow")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	page := string(raw)
	for _, want := range []string{
		"gate tests",     // was an der Kante hängt
		"assign dev",     //
		"Nacharbeit",     // die Rückwärtskante ist als solche markiert
		"sh urteil.sh",   // der Router der Spalte
		"transition/set", // und sie ist zu ändern
	} {
		if !strings.Contains(page, want) {
			t.Errorf("die Workflow-Seite zeigt %q nicht", want)
		}
	}

	// Eine zweite Kante anlegen — das, was `board add` nicht kann.
	if code, env := post(t, s, Route("transition.set"), map[string]any{
		"from": "backlog", "to": "blockiert", "spec": "{}"}); code != http.StatusOK {
		t.Fatalf("transition.set: %d %+v", code, env.Error)
	}
	if code, env := post(t, s, Route("transition.remove"), map[string]any{
		"from": "backlog", "to": "blockiert"}); code != http.StatusOK {
		t.Fatalf("transition.remove: %d %+v", code, env.Error)
	}
}

// TestTeamSeiteBearbeitetScopesUndRunner — eine Rolle ließ sich anlegen, aber
// nicht das, worauf sie zeigt. Eine Rolle ohne Scope sieht nichts.
func TestTeamSeiteBearbeitetScopesUndRunner(t *testing.T) {
	s, _ := server(t)
	seite := func() string {
		resp, err := http.Get(s.URL + "/team")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return string(raw)
	}
	for _, want := range []string{"Scopes", "Bundles", "Runner", "Router", "config/set"} {
		if !strings.Contains(seite(), want) {
			t.Errorf("die Team-Seite kennt %q nicht", want)
		}
	}

	if code, env := post(t, s, Route("config.set"), map[string]any{
		"section": "scopes", "name": "code", "spec": `{"read":["src/**"],"write":["src/**"]}`}); code != http.StatusOK {
		t.Fatalf("config.set: %d %+v", code, env.Error)
	}
	if !strings.Contains(seite(), "src/**") {
		t.Error("der neue Scope steht nicht auf der Seite")
	}

	// Und er lässt sich nicht wegnehmen, solange eine Rolle ihn nennt.
	if code, env := post(t, s, Route("role.set"), map[string]any{
		"role": "dev", "spec": `{"grant":["code"],"commands":["next"]}`}); code != http.StatusOK {
		t.Fatalf("role.set: %d %+v", code, env.Error)
	}
	code, env := post(t, s, Route("config.remove"),
		map[string]any{"section": "scopes", "name": "code"})
	if code == http.StatusOK {
		t.Fatal("der benutzte Scope wurde entfernt")
	}
	if !strings.Contains(env.Error.Message, "rolle dev") {
		t.Errorf("die Meldung nennt die Rolle nicht: %+v", env.Error)
	}
}

// TestZustaendeAufBeidenSeiten: bearbeitet werden sie auf der Team-Seite,
// weil sie eine Rechteachse sind (§4.6) — angesehen auf der Workflow-Seite,
// weil sie eine Eigenschaft der Spalte sind. Beide Stellen müssen sie kennen.
func TestZustaendeAufBeidenSeiten(t *testing.T) {
	s, _ := server(t)
	if code, env := post(t, s, Route("config.set"), map[string]any{
		"section": "states", "name": "review", "spec": `{"readonly":true}`}); code != http.StatusOK {
		t.Fatalf("config.set: %d %+v", code, env.Error)
	}
	seite := func(pfad string) string {
		resp, err := http.Get(s.URL + pfad)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return string(raw)
	}
	if p := seite("/team"); !strings.Contains(p, "Zustände") || !strings.Contains(p, "schreibgeschützt") {
		t.Error("die Team-Seite führt den Zustandsblock nicht zum Bearbeiten")
	}
	if p := seite("/workflow"); !strings.Contains(p, "Hier gilt") || !strings.Contains(p, "schreibgeschützt") {
		t.Error("die Workflow-Seite zeigt nicht, was in der Spalte gilt")
	}
	if code, env := post(t, s, Route("config.remove"),
		map[string]any{"section": "states", "name": "review"}); code != http.StatusOK {
		t.Fatalf("config.remove: %d %+v", code, env.Error)
	}
	if strings.Contains(seite("/workflow"), "Hier gilt") {
		t.Error("der entfernte Block steht noch da")
	}
}
