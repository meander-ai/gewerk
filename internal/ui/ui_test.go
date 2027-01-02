package ui

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/pricing"
	"github.com/meander-ai/gewerk/internal/registry"
	"github.com/meander-ai/gewerk/internal/runner"
	"github.com/meander-ai/gewerk/internal/scaffold"
)

func server(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	root := t.TempDir()
	// Die Fixture bildet ein Repo-Projekt ab: Seit ADR 0036 legt scaffold
	// .gitkeep und .gitignore nur noch an, wenn unter root ein Git-Repo
	// liegt, und einzelne Tests lesen diese Artefakte. Die Attrappe genügt
	// der Prüfung — scaffold führt kein git aus.
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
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
func TestCliOnlyKommandoWirdAbgewiesen(t *testing.T) {
	s, _ := server(t)
	// `update` steht ausdrücklich dabei: Ein Selbst-Update über das Board
	// wäre der eine Aufruf, den das HTTP nie auslösen darf (ADR 0029).
	for _, name := range []string{"sprint.run", "update"} {
		code, env := post(t, s, Route(name), map[string]any{"name": "s1"})
		if code == http.StatusOK || env.Error == nil || env.Error.Code != "CLI_ONLY" {
			t.Fatalf("%s über HTTP: Status %d, Fehler %+v", name, code, env.Error)
		}
	}
}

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
	resp, err := http.Get(s.URL + "/board")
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
	resp, err := http.Get(s.URL + "/board")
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
// die Frage nach jedem schiefgelaufenen Lauf, im Browser beantwortet.
func TestKontextIstEinReiterDerAufgabe(t *testing.T) {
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
		resp, err := http.Get(s.URL + "/aufgabe/7" + q)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return string(raw)
	}

	// Ohne Rollenwahl nimmt die Seite die erste — sie soll etwas zeigen.
	page := get("?tab=kontext")
	if !strings.Contains(page, "Du baust die Sache.") {
		t.Errorf("der Prompt steht nicht auf der Seite:\n%s", page)
	}
	if !strings.Contains(page, "cachefähigen Präfix") {
		t.Error("die Tokenzahlen fehlen")
	}

	// Und der Warum-Reiter beantwortet die andere Hälfte.
	page = get("?tab=kontext&role=dev&explain=1")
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
		resp, err := http.Get(s.URL + "/aufgabe/1?tab=text")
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
		"von keiner Rolle angefordert",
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

// seite holt eine Seite als Text.
func seite(t *testing.T, s *httptest.Server, pfad string) string {
	t.Helper()
	resp, err := http.Get(s.URL + pfad)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s: Status %d", pfad, resp.StatusCode)
	}
	return string(raw)
}

// TestInhaltUndEinstellungenSindGetrennt ist der Zweck des Umbaus. Auf dem
// Board stand, wie man Spalten anlegt — das ist eine Einstellung und kein
// Inhalt, und wer eine Aufgabe bewegen will, hat damit nichts zu tun.
func TestInhaltUndEinstellungenSindGetrennt(t *testing.T) {
	s, _ := server(t)
	board := seite(t, s, "/board")
	for _, darfNicht := range []string{"addState(", "+ Spalte", "Spalte dahinter einfügen"} {
		if strings.Contains(board, darfNicht) {
			t.Errorf("das Board trägt noch %q — das gehört in die Einstellungen", darfNicht)
		}
	}
	// Ausnahme mit Grund: der Weg aus einer gestrandeten Spalte heraus ruft
	// zwar `board/add` auf, ist aber keine Einstellung — diese Aufgaben stehen
	// auf keinem Board, und das ist ein Schaden am Inhalt.
	if !strings.Contains(board, "recoverState(") {
		t.Error("der Weg aus einer gestrandeten Spalte fehlt auf dem Board")
	}
	if !strings.Contains(board, `href="/einstellungen`) {
		t.Error("das Board verweist nicht dorthin, wo Spalten jetzt geändert werden")
	}

	// Spalten anlegen und entfernen steht jetzt an der Spalte selbst.
	sp := seite(t, s, "/einstellungen/spalte/doing")
	for _, braucht := range []string{"spalteWeg(", "transition/set", "Routing-Tabelle"} {
		if !strings.Contains(sp, braucht) {
			t.Errorf("die Spaltenseite kennt %q nicht", braucht)
		}
	}
	if !strings.Contains(seite(t, s, "/einstellungen/projekt"), "board/add") {
		t.Error("in der Liste fehlt das Feld für eine neue Spalte")
	}
}

// TestEinstellungenHabenLinksEineListe: links die Liste, rechts der Inhalt —
// und die Liste kennt jede Ebene der Kaskade.
func TestEinstellungenHabenLinksEineListe(t *testing.T) {
	s, root := server(t)
	cfg := `{
	  "board": {"states": ["backlog", "doing", "done"], "brief": "gewerk/board.md"},
	  "transitions": [{"from": "backlog", "to": "doing"}, {"from": "doing", "to": "done"}],
	  "scopes": {"code": {"read": ["src/**"]}},
	  "gewerke": {"redaktion": {"roles": ["lektor"], "states": ["doing"]}},
	  "roles": {"lektor": {"grant": ["code"], "commands": ["next"]}}
	}`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	p := seite(t, s, "/einstellungen/projekt")
	for _, braucht := range []string{
		"Projekt", "Gewerke", "Agenten", "Rechte", "Ausführung", // die Gruppen
		`href="/einstellungen/gewerk/redaktion"`,
		`href="/einstellungen/agent/lektor"`,
		`href="/einstellungen/scopes"`,
		`href="/einstellungen/runners"`,
		`href="/einstellungen/spalte/doing"`,
	} {
		if !strings.Contains(p, braucht) {
			t.Errorf("die Liste kennt %q nicht", braucht)
		}
	}
	// Und rechts steht der gewählte Punkt.
	if !strings.Contains(p, "Das Projekt") || !strings.Contains(p, "gewerk/board.md") {
		t.Error("der Detailbereich zeigt das Projekt nicht")
	}
	// Der aktive Punkt ist markiert.
	if !strings.Contains(p, `class="on"`) {
		t.Error("kein Punkt der Liste ist als aktiv markiert")
	}
}

// TestAgentUndGewerkAlsDetail: für jede der beiden gibt es einen Punkt links
// und rechts Beschreibung plus JSON.
func TestAgentUndGewerkAlsDetail(t *testing.T) {
	s, root := server(t)
	cfg := `{
	  "board": {"states": ["backlog", "doing", "done"]},
	  "transitions": [{"from": "backlog", "to": "doing"}, {"from": "doing", "to": "done"}],
	  "scopes": {"briefs": {"read": ["gewerk/**", "roles/**"]}},
	  "gewerke": {"redaktion": {"roles": ["lektor"], "states": ["doing"],
	     "brief": "gewerk/redaktion.md"}},
	  "roles": {"lektor": {"grant": ["briefs"], "commands": ["next"],
	     "layers": [{"type": "roleBrief", "path": "roles/lektor.md"}]}}
	}`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	a := seite(t, s, "/einstellungen/agent/lektor")
	if !strings.Contains(a, "roles/lektor.md") || !strings.Contains(a, `id="spec"`) {
		t.Error("die Agentenseite ist unvollständig")
	}
	if !strings.Contains(a, "redaktion") {
		t.Error("die Agentenseite nennt sein Gewerk nicht")
	}
	if !strings.Contains(a, "Holt Arbeit in") {
		t.Error("die Agentenseite sagt nicht, wo er Arbeit findet")
	}

	g := seite(t, s, "/einstellungen/gewerk/redaktion")
	if !strings.Contains(g, "gewerk/redaktion.md") {
		t.Error("die Gewerkseite zeigt den Prompt-Beitrag nicht")
	}
	if !strings.Contains(g, "gewährt nichts") {
		t.Error("die Gewerkseite sagt nicht, dass ein Gewerk nur verengt")
	}

	// Und beide Prompt-Beiträge sind zu schreiben.
	for _, tc := range []struct{ level, name string }{
		{"gewerk", "redaktion"}, {"rolle", "lektor"},
	} {
		if code, env := post(t, s, Route("brief"), map[string]any{
			"level": tc.level, "name": tc.name, "text": "Text für " + tc.name}); code != http.StatusOK {
			t.Fatalf("brief %s: %d %+v", tc.level, code, env.Error)
		}
	}
	if !strings.Contains(seite(t, s, "/einstellungen/gewerk/redaktion"), "Text für redaktion") {
		t.Error("der geschriebene Gewerk-Beitrag steht nicht auf der Seite")
	}
}

// TestBoardBriefUeberDieUi — die oberste Ebene der Kaskade.
func TestBoardBriefUeberDieUi(t *testing.T) {
	s, root := server(t)
	if code, env := post(t, s, Route("board.set"),
		map[string]any{"spec": `{"brief":"gewerk/board.md"}`}); code != http.StatusOK {
		t.Fatalf("board.set: %d %+v", code, env.Error)
	}
	if code, env := post(t, s, Route("brief"),
		map[string]any{"level": "board", "text": "Wir bauen einen Webshop."}); code != http.StatusOK {
		t.Fatalf("brief board: %d %+v", code, env.Error)
	}
	if !strings.Contains(seite(t, s, "/einstellungen/projekt"), "Wir bauen einen Webshop.") {
		t.Error("der Board-Beitrag steht nicht auf der Projektseite")
	}
	raw, err := os.ReadFile(filepath.Join(root, "gewerk", "board.md"))
	if err != nil {
		t.Fatalf("die Datei wurde nicht angelegt: %v", err)
	}
	if string(raw) != "Wir bauen einen Webshop.\n" {
		t.Fatalf("inhalt = %q", raw)
	}
}

// TestJedeSeiteTraegtDieNavigation — Inhalt links, Einstellungen rechts.
func TestJedeSeiteTraegtDieNavigation(t *testing.T) {
	s, _ := server(t)
	for _, pfad := range []string{"/", "/aufgabe", "/einstellungen/projekt", "/einstellungen/spalte/doing"} {
		p := seite(t, s, pfad)
		for _, want := range []string{`href="/"`, `href="/board"`, `href="/aufgabe/"`, `href="/lauf/"`, `href="/probleme"`, `href="/einstellungen"`} {
			if !strings.Contains(p, want) {
				t.Errorf("%s: die Navigation kennt %s nicht", pfad, want)
			}
		}
		if strings.Contains(p, `href="/team"`) {
			t.Errorf("%s: verweist noch auf die aufgelöste Team-Seite", pfad)
		}
	}
}

// TestEinstellungenOhneBereich landet auf etwas Sinnvollem.
func TestEinstellungenOhneBereich(t *testing.T) {
	s, _ := server(t)
	resp, err := http.Get(s.URL + "/einstellungen")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Status = %d", resp.StatusCode)
	}
	raw, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(raw), "Das Projekt") {
		t.Error("/einstellungen führt nicht auf die Projektseite")
	}
}

// TestGateEditorHatTypischeFelder: ein Gate als rohes JSON zu bearbeiten war
// zu grob — §4.3 kennt drei Typen mit je eigenen Pflichtfeldern, und welches
// Feld zu welchem Typ gehört, sollte die Seite wissen und nicht der Nutzer.
func TestGateEditorHatTypischeFelder(t *testing.T) {
	s, root := server(t)
	cfg := `{
	  "board": {"states": ["backlog", "doing", "done"]},
	  "transitions": [
	    {"from": "backlog", "to": "doing", "gates": [{"name": "tests", "run": "go test ./..."}]},
	    {"from": "doing", "to": "done"}
	  ],
	  "roles": {"dev": {"commands": ["next"]}}
	}`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	p := seite(t, s, "/einstellungen/spalte/backlog")
	for _, braucht := range []string{
		"g-name", "g-type", "g-run", // cmd
		"g-artifact", "g-sections", // artifact
		"g-require", "g-blockon", "g-reject", // quorum
		"gateSpeichern(", "gateWeg(", "gateAnlegen(",
		"go test ./...",       // der vorhandene Wert steht im Feld
		"k-assign", "k-human", // die Kante selbst, nicht als JSON
	} {
		if !strings.Contains(p, braucht) {
			t.Errorf("der Gate-Editor kennt %q nicht", braucht)
		}
	}

	// Und er schreibt wirklich.
	if code, env := post(t, s, Route("gate.set"), map[string]any{
		"from": "backlog", "to": "doing", "name": "lint",
		"spec": `{"type":"cmd","run":"golangci-lint run"}`}); code != http.StatusOK {
		t.Fatalf("gate.set: %d %+v", code, env.Error)
	}
	if !strings.Contains(seite(t, s, "/einstellungen/spalte/backlog"), "golangci-lint run") {
		t.Error("das neue Gate steht nicht auf der Seite")
	}
	if code, env := post(t, s, Route("gate.remove"), map[string]any{
		"from": "backlog", "to": "doing", "name": "lint"}); code != http.StatusOK {
		t.Fatalf("gate.remove: %d %+v", code, env.Error)
	}
}

// TestFarbenSindAbgeleitetUndStabil: derselbe Name ergibt überall denselben
// Ton. Konfiguriert wäre eine Farbe ein Feld mehr, das nichts entscheidet —
// und das erste, das jemand vergisst.
func TestFarbenSindAbgeleitetUndStabil(t *testing.T) {
	a, b := farbe("entwurf"), farbe("entwurf")
	if a != b {
		t.Fatalf("derselbe Name ergibt zwei Farben: %s / %s", a, b)
	}
	if farbe("entwurf") == farbe("review") {
		t.Error("zwei Namen ergeben dieselbe Farbe — dann trägt sie keine Auskunft")
	}
	if !strings.HasPrefix(string(a), "hsl(") {
		t.Fatalf("farbe = %q", a)
	}

	s, _ := server(t)
	if code, env := post(t, s, Route("task.create"),
		map[string]any{"task": "1", "title": "Erste"}); code != http.StatusOK {
		t.Fatalf("create: %d %+v", code, env.Error)
	}
	// Auf dem Board trägt jede Spalte ihre Farbe.
	if !strings.Contains(get(t, s), string(farbe("backlog"))) {
		t.Error("die Spaltenfarbe steht nicht auf dem Board")
	}
	// In der Seitenleiste auch.
	if !strings.Contains(seite(t, s, "/einstellungen/projekt"), string(farbe("doing"))) {
		t.Error("die Seitenleiste färbt die Spalten nicht")
	}
}

// TestWerkzeugeInDerUI: Toolsets haben eine eigene Seite, und die
// Agentenseite zeigt je Spalte, was der Käfig entscheiden wird — samt der
// Ebene, die etwas weggenommen hat.
func TestWerkzeugeInDerUI(t *testing.T) {
	s, root := server(t)
	cfg := `{
	  "board": {"states": ["backlog", "doing", "review", "done"]},
	  "transitions": [{"from": "backlog", "to": "doing"}, {"from": "doing", "to": "review"},
	     {"from": "review", "to": "done"}],
	  "toolsets": {
	    "lesen": {"tools": ["read", "grep"]},
	    "schreiben": {"tools": ["edit", "write"]},
	    "uebergabe": {"tools": ["bash"], "bash": ["gewerk task advance *"]}},
	  "states": {"review": {"readonly": true, "tools": ["lesen"]}},
	  "roles": {
	    "dev": {"commands": ["next"], "tools": ["lesen", "schreiben", "uebergabe"]},
	    "stumm": {"commands": ["next"]}}
	}`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	liste := seite(t, s, "/einstellungen/toolsets")
	for _, braucht := range []string{`href="/einstellungen/toolsets"`, "uebergabe",
		`onsubmit="neuAnlegen(event, 'toolsets')"`,
		"Shell: gewerk task advance *", `data-section="toolsets"`} {
		if !strings.Contains(liste, braucht) {
			t.Errorf("die Werkzeugseite kennt %q nicht", braucht)
		}
	}

	dev := seite(t, s, "/einstellungen/agent/dev")
	if !strings.Contains(dev, "Werkzeuge je Spalte") {
		t.Fatal("die Agentenseite zeigt keine Werkzeuge")
	}
	if !strings.Contains(dev, "weggenommen: edit (spalte") {
		t.Errorf("die Spalte review nimmt edit weg, die Seite sagt es nicht:\n%s", dev)
	}
	if strings.Contains(dev, "führt keine") {
		t.Error("Warnung bei einem Agenten mit tools")
	}

	stumm := seite(t, s, "/einstellungen/agent/stumm")
	if !strings.Contains(stumm, "führt keine") {
		t.Error("keine Warnung bei einem Agenten ohne tools")
	}

	// Anlegen geht über denselben Weg wie jeder Abschnitt.
	if code, env := post(t, s, Route("config.set"), map[string]any{
		"section": "toolsets", "name": "suchen", "spec": `{"tools":["find","ls"]}`}); code != 200 || !env.OK {
		t.Fatalf("toolset anlegen: %d %+v", code, env.Error)
	}
	if !strings.Contains(seite(t, s, "/einstellungen/toolsets"), "find, ls") {
		t.Error("das neue Toolset fehlt")
	}
}

// TestGateEditorKenntJudge: eine Kante mit Richter wird mit ihren Feldern
// gezeigt, und über denselben Weg wie das Formular gespeichert, bleiben alle
// vier erhalten. Kannte der Editor den Typ nicht, verlöre ein Speichern
// `role`, `accept`, `reject` und `budget` — und die Config wäre ungültig.
func TestGateEditorKenntJudge(t *testing.T) {
	s, root := server(t)
	cfg := `{
	  "board": {"states": ["backlog", "doing", "done"]},
	  "transitions": [
	    {"from": "backlog", "to": "doing", "assign": "dev"},
	    {"from": "doing", "to": "done", "gates": [{"name": "richter", "type": "judge", "role": "lektor",
	       "accept": "URTEIL: JA", "reject": "URTEIL: NEIN", "budget": 0.5}]}
	  ],
	  "roles": {"dev": {"commands": ["next"]}, "lektor": {"commands": ["next"]}}
	}`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	p := seite(t, s, "/einstellungen/spalte/doing")
	for _, braucht := range []string{
		"g-role", "g-accept", "g-budget", "nur-judge",
		`<option selected>lektor</option>`, `value="URTEIL: JA"`, `value="URTEIL: NEIN"`, `value="0.5"`,
		`<option selected>judge</option>`,
	} {
		if !strings.Contains(p, braucht) {
			t.Errorf("der Gate-Editor zeigt %q nicht", braucht)
		}
	}

	// Gespeichert wie vom Formular: dieselbe Route, dasselbe JSON.
	if code, env := post(t, s, Route("gate.set"), map[string]any{
		"from": "doing", "to": "done", "name": "richter",
		"spec": `{"type":"judge","role":"lektor","accept":"URTEIL: JA","reject":"URTEIL: NEIN","budget":0.75}`}); code != http.StatusOK {
		t.Fatalf("gate.set: %d %+v", code, env.Error)
	}
	raw, err := os.ReadFile(filepath.Join(root, brand.Dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, braucht := range []string{`"role": "lektor"`, `"accept": "URTEIL: JA"`, `"reject": "URTEIL: NEIN"`, `"budget": 0.75`} {
		if !strings.Contains(string(raw), braucht) {
			t.Errorf("%s fehlt nach dem Speichern:\n%s", braucht, raw)
		}
	}
}

// verlaufProjekt legt Aufgabe 1 an und lässt einen Lauf darüber laufen, der
// ein anderes Modell benutzt als vorgesehen und einen Verlauf schreibt.
func verlaufProjekt(t *testing.T) (*httptest.Server, string, string) {
	t.Helper()
	s, root := server(t)
	cfg := `{
	  "board": {"states": ["backlog", "doing", "done"]},
	  "transitions": [{"from": "backlog", "to": "doing"}, {"from": "doing", "to": "done"}],
	  "roles": {"dev": {"commands": ["task.advance"], "layers": [{"type": "workflow"}]}}
	}`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, env := post(t, s, Route("task.create"),
		map[string]any{"task": "1", "title": "Erste"}); code != http.StatusOK {
		t.Fatalf("create: %d %+v", code, env.Error)
	}
	p, err := engine.Open(root, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(t.TempDir(), "r.sh")
	body := "cat > \"$GEWERK_TRANSCRIPT\" <<'EOF'\n" +
		`{"kind":"message","role":"user","text":"bitte bauen"}` + "\n" +
		`{"kind":"thinking","text":"ich überlege <b>kurz</b>"}` + "\n" +
		`{"kind":"tool_call","tool":"write","call_id":"c1","input":{"path":"infra/redis.tf"}}` + "\n" +
		`{"kind":"tool_result","tool":"write","call_id":"c1","text":"verboten","error":true}` + "\n" +
		`{"kind":"message","role":"assistant","text":"fertig"}` + "\n" +
		"EOF\n" +
		`printf '%s' '{"usage":[{"model":"m-benutzt","provider":"p1","api":"api-x","input":1,"output":1}]}'` + "\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := p.ExecuteRun(runner.Spec{Name: "probe", Command: "sh " + script, Timeout: 10 * time.Second},
		runner.Request{Run: "c0ffee", Task: "1", Role: "dev", State: "backlog", Context: "# Rolle: dev\n",
			Model: "m-vorgesehen"}, engine.Human()); err != nil {
		t.Fatal(err)
	}
	return s, root, "c0ffee"
}

func TestVerlaufIstDerStandardReiter(t *testing.T) {
	s, _, _ := verlaufProjekt(t)
	html := seite(t, s, "/aufgabe/1")
	for _, want := range []string{`class="on">Verlauf`, "angelegt", "m-benutzt"} {
		if !strings.Contains(html, want) {
			t.Errorf("fehlt %q", want)
		}
	}
}

func TestLaufansichtZeigtModellApiUndChat(t *testing.T) {
	s, _, run := verlaufProjekt(t)
	html := seite(t, s, "/aufgabe/1?lauf="+run)
	for _, want := range []string{"m-benutzt", "api-x", "laut Config", "m-vorgesehen", "infra/redis.tf",
		"bitte bauen", "fertig", "Kosten unbekannt: Preissatz fehlt"} {
		if !strings.Contains(html, want) {
			t.Errorf("fehlt %q", want)
		}
	}
	if strings.Contains(html, `class="modell mismatch"`) == false || !strings.Contains(html, `<span class="rot">`) {
		t.Error("die Abweichung vom vorgesehenen Modell ist nicht rot")
	}
	if strings.Contains(html, "<b>kurz</b>") {
		t.Error("Verlaufstext ist nicht maskiert")
	}
}

func TestLaufansichtOhneAufzeichnung(t *testing.T) {
	s, root, run := verlaufProjekt(t)
	if err := os.RemoveAll(filepath.Join(root, ".gewerk", "runs", run)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(seite(t, s, "/aufgabe/1?lauf="+run), "kein Verlauf aufgezeichnet") {
		t.Fatal("der Hinweis fehlt")
	}
}

func TestLaufansichtZeigtKostenMitPreissatz(t *testing.T) {
	s, root, run := verlaufProjekt(t)
	tbl := `{"version":"t","currency":"EUR","per":1000000,"models":{"m-benutzt":{"input":1000000,"output":1000000}}}`
	if err := os.WriteFile(pricing.Path(root), []byte(tbl), 0o644); err != nil {
		t.Fatal(err)
	}
	html := seite(t, s, "/aufgabe/1?lauf="+run)
	if !strings.Contains(html, "Kosten 2.0000 EUR") || strings.Contains(html, "Kosten unbekannt") {
		t.Errorf("Kosten fehlen:\n%s", html)
	}
}

func TestLaufansichtUnvollstaendigerVerlauf(t *testing.T) {
	s, root, run := verlaufProjekt(t)
	f, err := os.OpenFile(filepath.Join(root, ".gewerk", "runs", run, engine.TranscriptFileName), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("{kaputt\n")
	f.Close()
	if !strings.Contains(seite(t, s, "/aufgabe/1?lauf="+run), "Der Verlauf ist unvollständig") {
		t.Fatal("der Hinweis fehlt")
	}
}

func TestLaufansichtVeraenderterKontextIstRot(t *testing.T) {
	s, root, run := verlaufProjekt(t)
	if err := os.WriteFile(filepath.Join(root, ".gewerk", "runs", run, engine.ContextFileName), []byte("anders"), 0o644); err != nil {
		t.Fatal(err)
	}
	html := seite(t, s, "/aufgabe/1?lauf="+run)
	if !strings.Contains(html, `<summary class="rot">Kontext (verändert)`) {
		t.Fatal("verändert ist nicht hervorgehoben")
	}
	if strings.Contains(seite(t, s, "/aufgabe/1"), `<summary class="rot">`) == false {
		t.Fatal("auch der Standardlauf zeigt es")
	}
}

func TestAufgabeOhneLaeufe(t *testing.T) {
	s, _, _ := verlaufProjekt(t)
	if code, env := post(t, s, Route("task.create"), map[string]any{"task": "2", "title": "Zweite"}); code != http.StatusOK {
		t.Fatalf("create: %d %+v", code, env.Error)
	}
	html := seite(t, s, "/aufgabe/2")
	if !strings.Contains(html, "Noch kein Lauf für diese Aufgabe.") || !strings.Contains(html, "0 Läufe") {
		t.Error("Hinweis oder Zähler fehlt")
	}
	if !strings.Contains(seite(t, s, "/aufgabe/1"), "1 Lauf ") {
		t.Error("Zähler der Aufgabe 1 fehlt")
	}
}

func TestFremdeLaufkennungInDerUrl(t *testing.T) {
	s, _, _ := verlaufProjekt(t)
	html := seite(t, s, "/aufgabe/1?lauf=..%2F..%2Fconfig")
	if strings.Contains(html, `"board"`) {
		t.Fatal("Config-Inhalt ausgeliefert")
	}
	if !strings.Contains(html, "ungültige Lauf-Kennung") {
		t.Error("kein Fehler auf der Seite")
	}
}

// Ein Lauf einer anderen Aufgabe wird nicht unter dieser gezeigt: sonst ließe
// sich über jede Aufgabenseite jeder Lauf, samt Kontext, aufrufen.
func TestLaufAusFremderAufgabeWirdNichtGezeigt(t *testing.T) {
	s, _, run := verlaufProjekt(t)
	if code, env := post(t, s, Route("task.create"),
		map[string]any{"task": "2", "title": "Zweite"}); code != http.StatusOK {
		t.Fatalf("create: %d %+v", code, env.Error)
	}
	html := seite(t, s, "/aufgabe/2?lauf="+run)
	if !strings.Contains(html, "gehört zu Aufgabe") {
		t.Errorf("keine Fehlermeldung:\n%s", html)
	}
	if strings.Contains(html, "bitte bauen") || strings.Contains(html, "m-benutzt") {
		t.Error("der fremde Lauf wird angezeigt")
	}
}

func TestStatischeDateienSindEingebettet(t *testing.T) {
	s, _ := server(t)
	for _, p := range []string{"/static/htmx.min.js", "/static/sse.js", "/static/kb-interactive.mjs", "/static/sprint-actions.mjs"} {
		resp, err := http.Get(s.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/javascript") {
			t.Fatalf("%s: %d %s", p, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
		if resp.Header.Get("Cache-Control") != "max-age=86400" {
			t.Errorf("%s: Cache-Control = %q", p, resp.Header.Get("Cache-Control"))
		}
	}
}

func TestPilotStylesheetWirdEingebettet(t *testing.T) {
	s, _ := server(t)
	resp, err := http.Get(s.URL + "/static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/css") {
		t.Fatalf("app.css: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if resp.Header.Get("Cache-Control") != "no-cache" {
		t.Errorf("app.css: Cache-Control = %q", resp.Header.Get("Cache-Control"))
	}
	css := string(raw)
	for _, want := range []string{
		"--color-surface-base: #ffffff",
		"--color-surface-base: #111418",
		"--color-text-default: #262626",
		"--color-text-default: #f3f4f6",
		"body.pilot .empty-card",
		"body.pilot .button.primary",
		"body.pilot .planning-card",
		"body.pilot .value-cards",
		"body.pilot .status-badge.danger",
		"body.pilot .running-card",
		"body.pilot .running-metrics",
		"body.pilot .running-task",
		"body.pilot .running-status.warning",
		"body.pilot .running-progress",
		"body.pilot .budget-card",
		"body.pilot .budget-alert",
		"body.pilot .budget-actions",
		"body.pilot .budget-subtitle-mobile",
		"body.pilot .budget-alert {\n    order: 0;",
		"body.pilot .budget-card .running-progress { order: 1; }",
		"@media (prefers-color-scheme: dark)",
		"@media (max-width: 640px)",
		".pilot-only { display: none; }",
		"body.pilot .pilot-only { display: inline; }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("app.css: fehlt %q", want)
		}
	}
	if strings.Count(css, "{") != strings.Count(css, "}") {
		t.Errorf("app.css: Klammern sind nicht ausgeglichen")
	}
}

// TestKeinCDN: kein Skript und kein Stylesheet kommt von außen. Links im Text
// sind erlaubt, nur geladen wird nichts.
func TestKeinCDN(t *testing.T) {
	s, _ := server(t)
	html := seite(t, s, "/board")
	for _, nein := range []string{`src="http`, `href="http`, "unpkg"} {
		if strings.Contains(html, nein) {
			t.Fatalf("externe Quelle im Markup: %s", nein)
		}
	}
	if !strings.Contains(html, `src="/static/htmx.min.js"`) {
		t.Fatal("htmx fehlt")
	}
}

func TestLeisteAufJederSeite(t *testing.T) {
	s, _ := server(t)
	for _, p := range []string{"/", "/board", "/aufgabe/", "/einstellungen/projekt"} {
		html := seite(t, s, p)
		for _, want := range []string{`href="/"`, `href="/board"`, `href="/aufgabe/"`, `href="/lauf/"`, `href="/probleme"`, `href="/einstellungen"`, `id="probleme"`, `id="inhalt"`} {
			if !strings.Contains(html, want) {
				t.Errorf("%s: fehlt %s", p, want)
			}
		}
	}
}

// problemeProjekt legt Aufgabe 1 an.
func problemeProjekt(t *testing.T) (*httptest.Server, string, *engine.Project) {
	t.Helper()
	s, root := server(t)
	if code, env := post(t, s, Route("task.create"), map[string]any{"task": "1", "title": "Erste"}); code != http.StatusOK {
		t.Fatalf("create: %d %+v", code, env.Error)
	}
	p, err := engine.Open(root, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	return s, root, p
}

// gateAbgelehnt schreibt eine Gate-Ablehnung für Aufgabe 1 ins Log.
func gateAbgelehnt(t *testing.T, p *engine.Project, gate, grund string) {
	t.Helper()
	time.Sleep(2 * time.Millisecond)
	_, err := p.Events.Append(event.TypeGateEvaluated, map[string]any{
		"gate": gate, "pass": false, "reason": grund, "from": "backlog", "to": "ready", "actor": "human",
	}, []event.Rel{
		{Object: event.TaskObj("1"), Qualifier: "subject"},
		{Object: event.GateObj(gate), Qualifier: "evaluated_by"},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestProblemeFragmentLeer(t *testing.T) {
	s, _ := server(t)
	html := seite(t, s, "/teil/probleme")
	if !strings.Contains(html, "Keine Probleme.") || strings.Contains(html, "<html") {
		t.Errorf("Fragment: %s", html)
	}
}

func TestProblemeFragmentVerlinktDenLauf(t *testing.T) {
	s, _, p := problemeProjekt(t)
	script := filepath.Join(t.TempDir(), "r.sh")
	if err := os.WriteFile(script, []byte("echo kaputt >&2\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := p.ExecuteRun(runner.Spec{Name: "probe", Command: "sh " + script, Timeout: 10 * time.Second},
		runner.Request{Run: "f1", Task: "1", Role: "dev", State: p.Config.Board.Start,
			Context: "# Rolle: dev\n"}, engine.Human())
	if err == nil {
		t.Fatal("Lauf hätte scheitern müssen")
	}
	html := seite(t, s, "/teil/probleme")
	if !strings.Contains(html, `href="/aufgabe/1?lauf=f1"`) || !strings.Contains(html, "Probleme · 1") {
		t.Errorf("Fragment: %s", html)
	}
}

func TestProblemeSindMaskiert(t *testing.T) {
	s, _, p := problemeProjekt(t)
	gateAbgelehnt(t, p, "tests", "<script>alert(1)</script>")
	for _, pfad := range []string{"/teil/probleme", "/probleme"} {
		html := seite(t, s, pfad)
		if !strings.Contains(html, "&lt;script&gt;") || strings.Contains(html, "<script>alert") {
			t.Errorf("%s nicht maskiert: %s", pfad, html)
		}
	}
}

func TestProblemeSeiteZeigtAlle(t *testing.T) {
	s, _, p := problemeProjekt(t)
	for i := 0; i < 10; i++ {
		gateAbgelehnt(t, p, "g"+strconv.Itoa(i), "nein")
	}
	frag := seite(t, s, "/teil/probleme")
	if n := strings.Count(frag, `class="karte`); n != 8 || !strings.Contains(frag, "alle 10 ansehen") {
		t.Errorf("Fragment: %d Karten: %s", n, frag)
	}
	if n := strings.Count(seite(t, s, "/probleme"), `<tr class="problem`); n != 10 {
		t.Errorf("Seite: %d Zeilen", n)
	}
}

func TestProblemeSpalteLaedtLive(t *testing.T) {
	s, _ := server(t)
	for _, pfad := range []string{"/board", "/probleme", "/einstellungen", "/aufgabe/"} {
		html := seite(t, s, pfad)
		if !strings.Contains(html, `id="probleme"`) || !strings.Contains(html, `hx-get="/teil/probleme"`) ||
			!regexp.MustCompile(`hx-trigger="[^"]*sse:log`).MatchString(html) {
			t.Errorf("%s: Spalte lädt nicht live", pfad)
		}
	}
}

func TestModellKonfliktVerweistAufDenAgenten(t *testing.T) {
	s, root := server(t)
	cfg := `{
	  "board": {"states": ["backlog", "review", "done"]},
	  "transitions": [{"from": "backlog", "to": "review"}, {"from": "review", "to": "done"}],
	  "gewerke": {
	    "a": {"roles": ["setzer"], "states": ["review"], "model": "m-a"},
	    "b": {"roles": ["setzer"], "states": ["review"], "model": "m-b"}},
	  "roles": {"setzer": {"commands": ["next"]}}
	}`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if html := seite(t, s, "/teil/probleme"); !strings.Contains(html, `href="/einstellungen/agent/setzer"`) {
		t.Errorf("Fragment: %s", html)
	}
}

// richterLauf schreibt einen offenen Richterlauf für Aufgabe 1 ins Log.
func richterLauf(t *testing.T, root, run string) {
	t.Helper()
	p, err := engine.Open(root, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Events.Append(event.TypeRunStarted,
		map[string]any{"role": "dev", "state": "backlog", "runner": "probe", "actor": "human",
			"kind": "judge", "gate": "review"},
		[]event.Rel{{Object: event.RunObj(run), Qualifier: "subject"},
			{Object: event.TaskObj("1"), Qualifier: "works_on"},
			{Object: event.RoleObj("dev"), Qualifier: "acting_as"}}); err != nil {
		t.Fatal(err)
	}
}

func TestLaufSeiteListe(t *testing.T) {
	s, _, run := verlaufProjekt(t)
	html := seite(t, s, "/lauf/")
	if !strings.Contains(html, run) || !strings.Contains(html, `href="/aufgabe/1?lauf=`+run+`"`) ||
		!strings.Contains(html, "m-benutzt") {
		t.Errorf("Liste:\n%s", html)
	}
	if !strings.Contains(html, `class="punkt-nav on" href="/lauf/"`) {
		t.Error("Leiste markiert Läufe nicht")
	}
	if leer := seite(t, s, "/lauf/?task=2"); strings.Contains(leer, run) || !strings.Contains(leer, "Keine Läufe.") {
		t.Error("Filter task wirkt nicht")
	}
	if strings.Contains(seite(t, s, "/lauf/?failed=1"), "m-benutzt") {
		t.Error("Filter failed wirkt nicht")
	}
}

func TestLaufSeiteEinzeln(t *testing.T) {
	s, _, run := verlaufProjekt(t)
	html := seite(t, s, "/lauf/"+run)
	if !strings.Contains(html, ".rot {") {
		t.Error("die Regel .rot fehlt auf der Laufseite")
	}
	for _, want := range []string{"m-benutzt", "api-x", "zur Aufgabe", `href="/aufgabe/1?lauf=` + run + `"`} {
		if !strings.Contains(html, want) {
			t.Errorf("fehlt %q", want)
		}
	}
}

func TestLaufSeiteFremdeKennung(t *testing.T) {
	s, _, _ := verlaufProjekt(t)
	html := seite(t, s, "/lauf/..%2Fconfig")
	if strings.Contains(html, `"board"`) {
		t.Fatal("Config-Inhalt ausgeliefert")
	}
	if !strings.Contains(html, "Lauf-Kennung") {
		t.Errorf("kein Fehler auf der Seite:\n%s", html)
	}
}

func TestRichterlaufIstGekennzeichnet(t *testing.T) {
	s, root, _ := verlaufProjekt(t)
	richterLauf(t, root, "j00001")
	if html := seite(t, s, "/aufgabe/1"); !strings.Contains(html, "Richter · review") {
		t.Error("Zeitleiste kennzeichnet den Richterlauf nicht")
	}
	if html := seite(t, s, "/aufgabe/1?lauf=j00001"); !strings.Contains(html, "Richter · review") {
		t.Error("Laufansicht kennzeichnet den Richterlauf nicht")
	}
	if html := seite(t, s, "/lauf/"); !strings.Contains(html, "Richter · review") {
		t.Error("Laufliste kennzeichnet den Richterlauf nicht")
	}
}

func TestHinweisAufRunnersUpdate(t *testing.T) {
	s, root, run := verlaufProjekt(t)
	if err := os.RemoveAll(filepath.Join(root, ".gewerk", "runs", run)); err != nil {
		t.Fatal(err)
	}
	for _, pfad := range []string{"/aufgabe/1?lauf=" + run, "/lauf/" + run} {
		if !strings.Contains(seite(t, s, pfad), "runners update") {
			t.Errorf("%s: Hinweis fehlt", pfad)
		}
	}
}

// mainTag gibt das öffnende <main ...> einer Seite zurück.
func mainTag(t *testing.T, html string) string {
	t.Helper()
	i := strings.Index(html, "<main")
	if i < 0 {
		t.Fatal("kein <main>")
	}
	j := strings.Index(html[i:], ">")
	return html[i : i+j+1]
}

func TestLiveSeitenTragenDenAusloeser(t *testing.T) {
	s, _ := server(t)
	if code, env := post(t, s, Route("task.create"), map[string]any{"task": "1", "title": "Erste"}); code != http.StatusOK {
		t.Fatalf("create: %d %+v", code, env.Error)
	}
	for _, pfad := range []string{"/board", "/", "/aufgabe/1", "/aufgabe/1?lauf=abc&tab=text", "/lauf/", "/probleme"} {
		m := mainTag(t, seite(t, s, pfad))
		if !strings.Contains(m, `hx-trigger="sse:log[darfAktualisieren()]"`) {
			t.Errorf("%s: Auslöser fehlt: %s", pfad, m)
		}
		if !strings.Contains(seite(t, s, pfad), "function darfAktualisieren") {
			t.Errorf("%s: Skript definiert darfAktualisieren nicht", pfad)
		}
		want := `hx-get="` + strings.ReplaceAll(pfad, "&", "&amp;") + `"`
		if !strings.Contains(m, want) {
			t.Errorf("%s: %s fehlt in %s", pfad, want, m)
		}
		if !strings.Contains(m, `hx-select="#inhalt"`) || !strings.Contains(m, `hx-swap="outerHTML"`) {
			t.Errorf("%s: select/swap fehlt: %s", pfad, m)
		}
	}
}

func TestEinstellungenSindNichtLive(t *testing.T) {
	s, _ := server(t)
	m := mainTag(t, seite(t, s, "/einstellungen/projekt"))
	if strings.Contains(m, "hx-") {
		t.Errorf("Einstellungen dürfen nicht live sein: %s", m)
	}
}

// Die Seiten, die Kopf und Fuß tragen.
var chromeSeiten = []string{"/board", "/aufgabe/", "/lauf/", "/probleme", "/einstellungen/projekt"}

// TestAusgabeStehtAusserhalbDesInhalts: #out zeigt, warum ein Zug abgelehnt
// wurde. Die Ablehnung steht im Log, der Weckruf tauscht #inhalt aus — stünde
// #out darin, wäre die Meldung nach einer Sekunde weg.
func TestAusgabeStehtAusserhalbDesInhalts(t *testing.T) {
	s, _ := server(t)
	for _, pfad := range chromeSeiten {
		html := seite(t, s, pfad)
		i := strings.Index(html, `<main id="inhalt"`)
		j := strings.Index(html, "</main>")
		k := strings.Index(html, `id="out"`)
		if i < 0 || j < i || k < 0 {
			t.Fatalf("%s: main=%d /main=%d out=%d", pfad, i, j, k)
		}
		if k > i && k < j {
			t.Errorf("%s: #out steht in main#inhalt", pfad)
		}
		if strings.Count(html, `id="out"`) != 1 {
			t.Errorf("%s: #out nicht genau einmal", pfad)
		}
	}
}

// TestStromHaengtAmUmschlag: der Strom hängt an einem Element um Inhalt und
// Spalte, nicht an body, und das Skript schließt ihn bei verborgenem Tab.
// Ob Browser ihn wirklich schließen und wieder öffnen, prüft kein Go-Test.
func TestStromHaengtAmUmschlag(t *testing.T) {
	s, _ := server(t)
	for _, pfad := range chromeSeiten {
		html := seite(t, s, pfad)
		body := html[strings.Index(html, "<body"):]
		body = body[:strings.Index(body, ">")]
		if strings.Contains(body, "sse-connect") {
			t.Errorf("%s: sse-connect steht noch an body: %s", pfad, body)
		}
		l := strings.Index(html, `<div id="live"`)
		m := strings.Index(html, `<main id="inhalt"`)
		a := strings.Index(html, `<aside id="probleme"`)
		e := strings.Index(html, "</aside>\n</div>")
		if l < 0 || !(l < m && m < a && a < e) {
			t.Errorf("%s: live=%d main=%d aside=%d ende=%d", pfad, l, m, a, e)
			continue
		}
		tag := html[l : l+strings.Index(html[l:], ">")]
		if !regexp.MustCompile(`sse-connect="/events\?seit=[0-9]+"`).MatchString(tag) {
			t.Errorf("%s: #live ohne sse-connect: %s", pfad, tag)
		}
		for _, want := range []string{"visibilitychange", "'hidden'", "htmx.createEventSource",
			"htmx:sseMessage", "lastEventId", ".close()", "htmx.process(", "/events?seit="} {
			if !strings.Contains(html, want) {
				t.Errorf("%s: Skript fehlt %q", pfad, want)
			}
		}
	}
}

// TestAuswahlVergleichtDenIndex: eine Auswahl gilt als unverändert, solange
// ihr selectedIndex auf der vorgewählten Option steht (oder auf 0, wenn keine
// vorgewählt ist) — sonst blockierte ?role=unbekannt die Aktualisierung für
// immer. Nur die Mehrfachauswahl vergleicht je Option.
func TestAuswahlVergleichtDenIndex(t *testing.T) {
	s, _ := server(t)
	html := seite(t, s, "/board")
	for _, want := range []string{"selectedIndex", "defaultSelected", "f.multiple"} {
		if !strings.Contains(html, want) {
			t.Errorf("darfAktualisieren: fehlt %q", want)
		}
	}
}

// TestStileSindGeschlossen: jede Regel in jedem <style> hat ihre Klammern.
// Ein verwaistes Bruchstück wie "background: …; }" schließt sonst den Block
// davor und frisst die Regel dahinter.
func TestStileSindGeschlossen(t *testing.T) {
	s, _, run := verlaufProjekt(t)
	for _, pfad := range []string{"/board", "/aufgabe/1", "/aufgabe/1?lauf=" + run, "/lauf/", "/lauf/" + run, "/probleme"} {
		html := seite(t, s, pfad)
		for _, m := range regexp.MustCompile(`(?s)<style>(.*?)</style>`).FindAllStringSubmatch(html, -1) {
			tiefe := 0
			for _, r := range m[1] {
				switch r {
				case '{':
					tiefe++
				case '}':
					tiefe--
				}
				if tiefe < 0 || tiefe > 2 {
					t.Errorf("%s: Klammern im Stil kaputt", pfad)
					break
				}
			}
			if tiefe != 0 {
				t.Errorf("%s: Stil endet mit Tiefe %d", pfad, tiefe)
			}
		}
	}
}

// TestLaufListeHatIhreStile: die Liste rendert weder Zeitleiste noch
// Laufansicht, also kommen deren Regeln nicht mit.
func TestLaufListeHatIhreStile(t *testing.T) {
	s, _, _ := verlaufProjekt(t)
	html := seite(t, s, "/lauf/")
	for _, want := range []string{".richter {", ".rot {"} {
		if !strings.Contains(html, want) {
			t.Errorf("/lauf/: Regel %s fehlt", want)
		}
	}
}

// TestProblemeFehlerLeertDieZahl: scheitert `problems`, darf die Zahl an der
// Leiste nicht auf dem alten Stand stehen bleiben.
func TestProblemeFehlerLeertDieZahl(t *testing.T) {
	leer := t.TempDir()
	t.Setenv(brand.EnvRoot, leer)
	s := httptest.NewServer((&Server{Root: leer}).Handler())
	t.Cleanup(s.Close)
	html := seite(t, s, "/teil/probleme")
	if !strings.Contains(html, `class="err"`) {
		t.Fatalf("kein Fehler im Fragment: %s", html)
	}
	if !strings.Contains(html, `<span id="probleme-zahl" hx-swap-oob="true"></span>`) {
		t.Errorf("Fehlerzweig ohne leere Zahl: %s", html)
	}
}

// TestProblemeVollseiteTraegtDenPilotScope: die Vollseite /probleme
// trägt den Pilot-Scope (Penpot "04 Seiten" → "Probleme · Desktop"); das
// Fragment der Spalte rendert für alle Seiten ohne Pilot-Flag und bleibt
// bytegleich, weil seine OOB-Zähler und Karten umfangreich gepinnt sind.
// Inzwischen tragen sämtliche Vollseiten den Pilot-Scope (/, /sprint,
// /board, /aufgabe, /lauf/, /probleme, /einstellungen und seit der
// ADR-Migration auch /adr); eine seitenbezogene Negativprobe gibt es
// deshalb nicht mehr — Wächter ist die Fragment-Negativprobe unten.
func TestProblemeVollseiteTraegtDenPilotScope(t *testing.T) {
	s, _, p := problemeProjekt(t)
	gateAbgelehnt(t, p, "tests", "nein")
	voll := seite(t, s, "/probleme")
	for _, want := range []string{
		`<body class="pilot"`,
		`class="pilot-header"`,
		`PROJEKT / PROBLEME`,
		`class="card"`,
		`class="ds-table"`,
		`<tr class="problem"`,
	} {
		if !strings.Contains(voll, want) {
			t.Errorf("Probleme-Vollseite: fehlt %q", want)
		}
	}
	fragment := seite(t, s, "/teil/probleme")
	if strings.Contains(fragment, "<body") || strings.Contains(fragment, "pilot-header") {
		t.Errorf("Fragment darf keinen Pilot-Scope tragen: %s", fragment)
	}
	// Die frühere Negativprobe auf /adr/ ist mit der ADR-Migration
	// entfallen: /adr/ trägt jetzt gewollt den Pilot-Scope
	// (TestADRSeiteTraegtDenPilotScope), und es gibt keine
	// Legacy-Vollseite mehr, die als Negativprobe dienen könnte.
}

// TestEinstellungenTraegtDenPilotScope: die Einstellungsseiten tragen seit
// ihrer Migration den Pilot-Scope (Penpot "04 Seiten" → "Einstellungen ·
// Desktop" und "Workflow-Detail · Desktop") mit der eigenen body-Klasse
// "einstellungen", über die die Overrides in app.css scoped sind. Muster B:
// Bestands-Markup und seine Pins bleiben unverändert.
func TestEinstellungenTraegtDenPilotScope(t *testing.T) {
	s, _ := server(t)
	for _, pfad := range []string{"/einstellungen", "/einstellungen/projekt", "/einstellungen/spalte/doing"} {
		got := seite(t, s, pfad)
		for _, want := range []string{
			`<body class="pilot einstellungen"`,
			`class="pilot-header"`,
			`PROJEKT / EINSTELLUNGEN`,
		} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: fehlt %q", pfad, want)
			}
		}
	}
}

// TestADRSeiteTraegtDenPilotScope: die ADR-Seiten tragen seit ihrer
// Migration den Pilot-Scope (Penpot "04 Seiten" → "ADR-Liste · Desktop"
// und "ADR-Detail · Desktop") mit der eigenen body-Klasse "adr", über die
// die Overrides in app.css scoped sind. Muster B wie bei den
// Einstellungsseiten: Bestands-Markup und seine Pins (adr-eintrag on,
// adr-graph-Klassen, Formular-Haken) bleiben unverändert; neu ist nur der
// Pilot-Header mit Eyebrow, in den die bisherige h1 gewandert ist.
func TestADRSeiteTraegtDenPilotScope(t *testing.T) {
	s, root := server(t)
	writeADRPageFixture(t, root)
	for _, pfad := range []string{"/adr/", "/adr/0001"} {
		got := seite(t, s, pfad)
		for _, want := range []string{
			`<body class="pilot adr"`,
			`class="pilot-header"`,
			`PROJEKT / ADR`,
		} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: fehlt %q", pfad, want)
			}
		}
	}
}

// offenerLauf schreibt nur run_started: der Lauf läuft noch oder wurde
// unterbrochen.
func offenerLauf(t *testing.T, root, run string) {
	t.Helper()
	p, err := engine.Open(root, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Events.Append(event.TypeRunStarted,
		map[string]any{"role": "dev", "state": "backlog", "runner": "probe", "actor": "human"},
		[]event.Rel{{Object: event.RunObj(run), Qualifier: "subject"},
			{Object: event.TaskObj("1"), Qualifier: "works_on"},
			{Object: event.RoleObj("dev"), Qualifier: "acting_as"}}); err != nil {
		t.Fatal(err)
	}
}

// TestOffenerLaufHeisstUeberallOffen: ein Wort für einen Lauf ohne Ende — in
// der Liste, in der Laufansicht und in der Zeitleiste. Die lange Fassung
// steht im title.
func TestOffenerLaufHeisstUeberallOffen(t *testing.T) {
	s, root, _ := verlaufProjekt(t)
	offenerLauf(t, root, "0ffe11")
	const lang = "läuft noch oder wurde unterbrochen"
	const wort = `title="` + lang + `">offen<`
	for _, pfad := range []string{"/lauf/", "/lauf/0ffe11", "/aufgabe/1?lauf=0ffe11"} {
		html := seite(t, s, pfad)
		if !strings.Contains(html, wort) {
			t.Errorf("%s: %s fehlt", pfad, wort)
		}
		if n, m := strings.Count(html, lang), strings.Count(html, `title="`+lang+`"`); n != m {
			t.Errorf("%s: %q steht %d-mal, davon nur %d-mal als title", pfad, lang, n, m)
		}
		if strings.Contains(html, ">läuft<") {
			t.Errorf("%s: noch \"läuft\" statt \"offen\"", pfad)
		}
	}
}

// TestProblemVerweistAufSprint sichert die Sprint-Verweise von Task 5:
// deferred führt zur Sprint-Aufgabe, budget_limit zum Sprint.
func TestProblemVerweistAufSprint(t *testing.T) {
	deferred := registry.Problem{Kind: registry.ProblemDeferred, Task: "1", Sprint: "s1"}
	if got := problemLink(deferred); got != "/sprint/s1#aufgabe-1" {
		t.Errorf("deferred: %s", got)
	}
	budget := registry.Problem{Kind: registry.ProblemBudgetLimit, Sprint: "s1"}
	if got := problemLink(budget); got != "/sprint/s1" {
		t.Errorf("budget_limit: %s", got)
	}
}

// === Task 6: Sprints in der App, und / ist die Sprint-Startseite ===

// sprintLock hält die exklusive Sperre eines Sprints wie eine laufende
// Schleife und notiert die PID der Test-Prozess — so sieht sprintRunning
// einen laufenden Sprint, ohne die Registry-Interna zu kennen.
func sprintLock(t *testing.T, root, name string) {
	t.Helper()
	p := filepath.Join(root, ".gewerk", "sprints", name+".lock")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(p, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte(strconv.Itoa(os.Getpid())+"\n"), 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
}

func TestStartseiteOhneSprint(t *testing.T) {
	s, _ := server(t)
	html := seite(t, s, "/")
	if !strings.Contains(html, `href="/sprint/"`) {
		t.Errorf("Startseite ohne Sprint verweist nicht auf /sprint/: %s", html)
	}
	// Das Board steht nicht mehr auf "/".
	if strings.Contains(html, "addState(") || strings.Contains(html, "/api/board/") {
		t.Errorf("Startseite zeigt das Board: %s", html)
	}
}

func TestPilotLeerzustandUndScope(t *testing.T) {
	s, _ := server(t)
	start := seite(t, s, "/")
	for _, want := range []string{
		`<body class="pilot"`,
		`href="/static/app.css"`,
		`class="empty-card"`,
		`class="button primary"`,
		`Live bereit`,
		`href="/sprint/#anlegen"`,
		`Vorhandenen Sprint öffnen`,
	} {
		if !strings.Contains(start, want) {
			t.Errorf("Pilot-Startseite: fehlt %q", want)
		}
	}
	board := seite(t, s, "/board")
	if !strings.Contains(board, `<body class="pilot"`) {
		t.Errorf("Board hat den Pilot-Scope nicht (Penpot „04 Seiten“ → „Board · Desktop“)")
	}
	if strings.Contains(board, `class="empty-card"`) {
		t.Errorf("Sprint-Leerzustand läuft auf das Board über")
	}
	if liste := seite(t, s, "/sprint/"); !strings.Contains(liste, `id="anlegen"`) {
		t.Errorf("Anlegeformular hat kein Sprungziel: %s", liste)
	}
}

func TestPilotBleibtBeiNieGestartetemSprintAus(t *testing.T) {
	s, _ := server(t)
	if code, env := post(t, s, Route("sprint.create"), map[string]any{"name": "s1"}); code != http.StatusOK {
		t.Fatalf("create: %+v", env.Error)
	}
	html := seite(t, s, "/")
	if strings.Contains(html, `<body class="pilot"`) {
		t.Errorf("Nie gestarteter Sprint bekommt fälschlich den Leerzustands-Piloten")
	}
	if !strings.Contains(html, "Es gibt Sprints, aber keiner wurde gestartet.") {
		t.Errorf("Bestehender Hinweis geht verloren: %s", html)
	}
}

func TestPilotPlanungsansichtUndScope(t *testing.T) {
	s, root := server(t)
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
	html := seite(t, s, "/sprint/s1")
	for _, want := range []string{
		`<body class="pilot"`,
		`SPRINT / PLANUNG`,
		`class="planning-card"`,
		`class="value-cards"`,
		`name="retries" type="number" min="1"`,
		`value="s1" readonly`,
		`status-badge neutral`,
		`>Erste</a>`,
		`>Zweite</a>`,
		`data-sprint-action="start"`,
		`data-sprint-action="close"`,
		`data-sprint-action="remove"`,
		`id="hinzu-3"`,
		`Zur Übersicht`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("Planungsansicht: fehlt %q", want)
		}
	}
	if n := strings.Count(html, `class="planning-task"`); n != 2 {
		t.Errorf("Planungsansicht: %d Aufgabenzeilen statt 2", n)
	}

	// Dieselbe Detailroute wechselt von der Planung in den Lauf-Scope; die
	// Startseite behält auch bei einer laufenden Schleife ihre Bestandsansicht.
	sprintLock(t, root, "s1")
	html = seite(t, s, "/sprint/s1")
	for _, want := range []string{`<body class="pilot"`, "SPRINT / LÄUFT", `class="running-card"`, `data-sprint-action="stop"`} {
		if !strings.Contains(html, want) {
			t.Errorf("Laufansicht: fehlt %q", want)
		}
	}
	for _, nein := range []string{`class="planning-card"`, `data-sprint-action="start"`, `id="hinzu-3"`} {
		if strings.Contains(html, nein) {
			t.Errorf("Laufansicht enthält Planungs-Element %q", nein)
		}
	}
	if start := seite(t, s, "/"); strings.Contains(start, `<body class="pilot"`) || !strings.Contains(start, "läuft") {
		t.Errorf("Startseite verliert ihren Bestands-Laufzustand: %s", start)
	}
}

// appendUISprintRun schreibt einen Sprint-Lauf ohne einen Runner zu starten.
func appendUISprintRun(t *testing.T, p *engine.Project, run, task, sprint string, finish bool) {
	t.Helper()
	rel := []event.Rel{{Object: event.RunObj(run), Qualifier: "subject"},
		{Object: event.TaskObj(task), Qualifier: "works_on"},
		{Object: event.RoleObj("dev"), Qualifier: "acting_as"}}
	if _, err := p.Events.Append(event.TypeRunStarted,
		map[string]any{"role": "dev", "state": "backlog", "sprint": sprint, "actor": "human"}, rel); err != nil {
		t.Fatal(err)
	}
	if finish {
		if _, err := p.Events.Append(event.TypeRunFinished,
			map[string]any{"role": "dev", "ok": true}, rel); err != nil {
			t.Fatal(err)
		}
	}
}

func appendUISprintAttempt(t *testing.T, p *engine.Project, sprint, task, outcome, from, to string) {
	t.Helper()
	if _, err := p.Events.Append(event.TypeSprintAttempt,
		map[string]any{"task": task, "role": "dev", "outcome": outcome, "from": from, "to": to},
		[]event.Rel{{Object: event.TaskObj(task), Qualifier: "subject"},
			{Object: event.SprintObj(sprint), Qualifier: "sprint"}}); err != nil {
		t.Fatal(err)
	}
}

func TestRelativZeit(t *testing.T) {
	now := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		start string
		want  string
	}{
		{"2026-08-25T12:00:30Z", "gerade eben"},
		{"2026-08-25T11:59:00Z", "vor 1 Min."},
		{"2026-08-25T11:56:00Z", "vor 4 Min."},
		{"2026-08-25T10:00:00Z", "vor 2 Std."},
		{"2026-08-24T12:00:00Z", "vor 1 Tag"},
		{"2026-08-22T12:00:00Z", "vor 3 Tagen"},
		{"2026-08-25T13:00:00Z", "gerade eben"},
		{"kaputt", "kaputt"},
	} {
		if got := relativZeit(tc.start, now); got != tc.want {
			t.Errorf("relativZeit(%q) = %q, erwartet %q", tc.start, got, tc.want)
		}
	}
}

func TestPilotLaufansichtKennzahlenUndAktionen(t *testing.T) {
	s, root := server(t)
	if code, env := post(t, s, Route("sprint.create"), map[string]any{"name": "s1", "budget": "5"}); code != http.StatusOK {
		t.Fatalf("create: %+v", env.Error)
	}
	for i, title := range []string{"Login-Formular", "Passwort vergessen", "Mail-Templates", "Rate-Limit"} {
		id := strconv.Itoa(i + 1)
		for _, call := range []struct {
			route string
			body  map[string]any
		}{
			{Route("task.create"), map[string]any{"task": id, "title": title}},
			{Route("sprint.add"), map[string]any{"name": "s1", "task": id}},
		} {
			if code, env := post(t, s, call.route, call.body); code != http.StatusOK {
				t.Fatalf("%s: %+v", call.route, env.Error)
			}
		}
	}
	for _, move := range []struct {
		task string
		to   []string
	}{
		{"1", []string{"ready", "design", "doing", "review", "done"}},
		{"3", []string{"ready", "design", "doing", "review"}},
	} {
		for _, to := range move.to {
			if code, env := post(t, s, Route("task.move"), map[string]any{"task": move.task, "to": to}); code != http.StatusOK {
				t.Fatalf("move %s nach %s: %+v", move.task, to, env.Error)
			}
		}
	}
	tbl := `{"version":"t","currency":"EUR","per":1000000,"models":{"m":{"input":1,"output":1}}}`
	if err := os.WriteFile(pricing.Path(root), []byte(tbl), 0o644); err != nil {
		t.Fatal(err)
	}

	// Die Testuhr von server(t) steht bei 2026-08-25 10:00 UTC. Der Start vor
	// vier Minuten muss deshalb genau „vor 4 Min.“ ergeben.
	started := time.Date(2026, 8, 25, 9, 56, 0, 0, time.UTC)
	pStarted, err := engine.Open(root, func() time.Time { return started })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pStarted.Events.Append(event.TypeSprintStarted, nil,
		[]event.Rel{{Object: event.SprintObj("s1"), Qualifier: "subject"}}); err != nil {
		t.Fatal(err)
	}
	p, err := engine.Open(root, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	for _, run := range []string{"run-1a", "run-1b", "run-1c"} {
		appendUISprintRun(t, p, run, "1", "s1", true)
	}
	appendUISprintRun(t, p, "run-2", "2", "s1", false) // läuft
	appendUISprintRun(t, p, "run-3", "3", "s1", true)
	if _, err := p.Events.Append(event.TypeLLMRequest,
		map[string]any{"model": "m", "input": 2_000_000, "output": 0, "cache_read": 0, "cache_write": 0},
		[]event.Rel{{Object: event.RunObj("run-1a"), Qualifier: "emitted_by"},
			{Object: event.TaskObj("1"), Qualifier: "charged_to"}}); err != nil {
		t.Fatal(err)
	}
	appendUISprintAttempt(t, p, "s1", "3", "wartet", "review", "review")
	appendUISprintAttempt(t, p, "s1", "4", "gescheitert", "backlog", "backlog")
	if _, err := p.Events.Append(event.TypeTaskDeferred,
		map[string]any{"sprint": "s1", "attempts": 1},
		[]event.Rel{{Object: event.TaskObj("4"), Qualifier: "subject"},
			{Object: event.SprintObj("s1"), Qualifier: "sprint"}}); err != nil {
		t.Fatal(err)
	}
	sprintLock(t, root, "s1")

	html := seite(t, s, "/sprint/s1")
	for _, want := range []string{
		`<body class="pilot"`,
		"SPRINT / LÄUFT",
		"Gestartet vor 4 Min.",
		"läuft seit 4 Min.",
		`<span>Kosten</span><strong>2.00 EUR</strong>`,
		`<span>Fortschritt</span><strong>1 / 4</strong>`,
		`<span>Läufe</span><strong>5</strong>`,
		`aria-valuenow="25"`,
		`style="width: 25%"`,
		"2.00 EUR von 5.00 EUR",
		`running-status success`,
		`running-status info`,
		`running-status warning`,
		`running-status danger`,
		"wartet auf Mensch",
		"zurückgestellt",
		`data-sprint-action="stop"`,
		`data-sprint-action="close"`,
		`data-sprint-action="retry"`,
		"htmx:sseOpen",
		"htmx:sseError",
		"htmx:sseClose",
		"EventSource.OPEN",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("Laufansicht: fehlt %q", want)
		}
	}
	for _, nein := range []string{`class="planning-card"`, `class="value-cards"`, `data-sprint-action="start"`, `data-sprint-action="remove"`} {
		if strings.Contains(html, nein) {
			t.Errorf("Laufansicht enthält unzulässiges Planungselement %q", nein)
		}
	}
	if n := strings.Count(html, `class="running-task"`); n != 4 {
		t.Errorf("Laufansicht: %d Aufgabenzeilen statt 4", n)
	}
	if m := mainTag(t, html); !strings.Contains(m, `hx-trigger="sse:log[darfAktualisieren()]"`) {
		t.Errorf("Laufansicht aktualisiert sich nicht über SSE: %s", m)
	}
	// Dasselbe Skript wird bei jedem htmx-Swap erneut ausgeführt. Eine const-
	// Deklaration würde dort mit "Identifier 'NAME' has already been declared"
	// abbrechen; var ist absichtlich erneut deklarierbar.
	if !strings.Contains(html, "var NAME = document.getElementById('sprint-seite').dataset.name") ||
		strings.Contains(html, "const NAME = document.getElementById('sprint-seite').dataset.name") {
		t.Error("Sprint-Skript ist nicht für wiederholte SSE-Swaps deklariert")
	}
}

func TestPilotKostenlimitUndPlanungsmodus(t *testing.T) {
	s, root := server(t)
	if code, env := post(t, s, Route("sprint.create"), map[string]any{"name": "s1", "budget": "5"}); code != http.StatusOK {
		t.Fatalf("create: %+v", env.Error)
	}
	for i, title := range []string{"Login-Formular", "Rate-Limit"} {
		id := strconv.Itoa(i + 1)
		for _, call := range []struct {
			route string
			body  map[string]any
		}{
			{Route("task.create"), map[string]any{"task": id, "title": title}},
			{Route("sprint.add"), map[string]any{"name": "s1", "task": id}},
		} {
			if code, env := post(t, s, call.route, call.body); code != http.StatusOK {
				t.Fatalf("%s: %+v", call.route, env.Error)
			}
		}
	}
	for _, move := range []struct {
		task string
		to   []string
	}{
		{"1", []string{"ready", "design", "doing", "review", "done"}},
		{"2", []string{"ready", "design", "doing", "review"}},
	} {
		for _, to := range move.to {
			if code, env := post(t, s, Route("task.move"), map[string]any{"task": move.task, "to": to}); code != http.StatusOK {
				t.Fatalf("move %s nach %s: %+v", move.task, to, env.Error)
			}
		}
	}
	tbl := `{"version":"t","currency":"EUR","per":1000000,"models":{"m":{"input":1,"output":1}}}`
	if err := os.WriteFile(pricing.Path(root), []byte(tbl), 0o644); err != nil {
		t.Fatal(err)
	}
	// Alle direkt geschriebenen Events nutzen Uhren im selben Monat wie der
	// Testserver (2026-08). Das Log rotiert monatlich und Store.All liest die
	// Dateien in Namensreihenfolge: Eine zusätzliche reale Uhr (time.Now)
	// schrieb die Läufe in eine spätere Monatsdatei und kehrte damit die
	// fachliche Reihenfolge um — das task_undeferred des Retry läge dann im
	// Log vor dem task_deferred und die Zurückstellung bliebe bestehen.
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
	for _, run := range []string{"b1a", "b1b", "b1c"} {
		appendUISprintRun(t, p, run, "1", "s1", true)
	}
	for _, run := range []string{"b2a", "b2b"} {
		appendUISprintRun(t, p, run, "2", "s1", true)
	}
	if _, err := p.Events.Append(event.TypeLLMRequest,
		map[string]any{"model": "m", "input": 5_000_000, "output": 0, "cache_read": 0, "cache_write": 0},
		[]event.Rel{{Object: event.RunObj("b1a"), Qualifier: "emitted_by"},
			{Object: event.TaskObj("1"), Qualifier: "charged_to"}}); err != nil {
		t.Fatal(err)
	}
	appendUISprintAttempt(t, p, "s1", "2", "gescheitert", "review", "review")
	if _, err := p.Events.Append(event.TypeTaskDeferred,
		map[string]any{"sprint": "s1", "attempts": 1},
		[]event.Rel{{Object: event.TaskObj("2"), Qualifier: "subject"},
			{Object: event.SprintObj("s1"), Qualifier: "sprint"}}); err != nil {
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

	html := seite(t, s, "/sprint/s1")
	for _, want := range []string{
		`<body class="pilot"`,
		"SPRINT / UNTERBROCHEN",
		`class="running-card budget-card"`,
		`class="budget-alert"`,
		"Kostenlimit erreicht",
		"5.00 EUR von 5.00 EUR ausgegeben. Der letzte Lauf endete regulär; kein neuer startet.",
		`<span>Kosten</span><strong>5.00 EUR</strong>`,
		`<span>Fortschritt</span><strong>1 / 2</strong>`,
		`<span>Läufe</span><strong>5</strong>`,
		`aria-valuenow="50"`,
		`style="width: 50%"`,
		"1 / 2 fertig · 5.00 EUR von 5.00 EUR",
		"1 fertig · 0 wartet · 1 zurückgestellt",
		`running-status success`,
		`running-status danger`,
		`data-sprint-action="close"`,
		`data-sprint-action="retry"`,
		`href="/sprint/s1?planen=1#sprint-budget"`,
		"Budget anpassen",
		`id="sprint-live-status"`,
		"htmx:sseOpen",
		"htmx:sseError",
		"htmx:sseClose",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("Budget-Ansicht: fehlt %q", want)
		}
	}
	for _, nein := range []string{`class="planning-card"`, `class="value-cards"`, `data-sprint-action="start"`, `data-sprint-action="stop"`} {
		if strings.Contains(html, nein) {
			t.Errorf("Budget-Ansicht enthält unpassendes Element %q", nein)
		}
	}
	if n := strings.Count(html, `class="running-task"`); n != 2 {
		t.Errorf("Budget-Ansicht: %d Aufgabenzeilen statt 2", n)
	}
	if m := mainTag(t, html); !strings.Contains(m, `hx-trigger="sse:log[darfAktualisieren()]"`) {
		t.Errorf("Budget-Ansicht aktualisiert sich nicht über SSE: %s", m)
	}
	if start := seite(t, s, "/"); strings.Contains(start, `<body class="pilot"`) || !strings.Contains(start, "beendet: kostenlimit") {
		t.Errorf("Startseite verliert ihren Bestands-Budgetzustand: %s", start)
	}

	planning := seite(t, s, "/sprint/s1?planen=1")
	for _, want := range []string{`<body class="pilot"`, `class="planning-card"`, `id="sprint-budget"`, `data-sprint-action="start"`} {
		if !strings.Contains(planning, want) {
			t.Errorf("Planungsmodus: fehlt %q", want)
		}
	}
	if strings.Contains(planning, `class="running-card budget-card"`) {
		t.Error("Planungsmodus bleibt in der Budget-Ansicht gefangen")
	}

	// Retry hebt nur die Zurückstellung auf; der Budget-Abschluss bleibt bestehen.
	if code, env := post(t, s, Route("sprint.retry"), map[string]any{"name": "s1", "task": "2"}); code != http.StatusOK {
		t.Fatalf("retry: %+v", env.Error)
	}
	html = seite(t, s, "/sprint/s1")
	if !strings.Contains(html, `class="running-card budget-card"`) || !strings.Contains(html, `running-status neutral`) {
		t.Errorf("Retry verliert Budget-Zustand oder neuen Bereit-Status: %s", html)
	}
	if strings.Contains(html, `data-sprint-action="retry"`) {
		t.Error("Retry bleibt nach dem Aufheben der Zurückstellung sichtbar")
	}

	// Auch wenn inzwischen alle Aufgaben fertig sind, bleibt der Budget-Abschluss
	// sichtbar. Im Planungsmodus darf dann kein ungültiger Start mehr erscheinen.
	if code, env := post(t, s, Route("task.move"), map[string]any{"task": "2", "to": "done"}); code != http.StatusOK {
		t.Fatalf("move done: %+v", env.Error)
	}
	if html = seite(t, s, "/sprint/s1"); !strings.Contains(html, `class="running-card budget-card"`) ||
		!strings.Contains(html, `aria-valuenow="100"`) {
		t.Errorf("Budget-Abschluss bei allen Endzuständen verloren: %s", html)
	}
	planning = seite(t, s, "/sprint/s1?planen=1")
	if !strings.Contains(planning, `class="planning-card"`) || strings.Contains(planning, `data-sprint-action="start"`) {
		t.Errorf("Planungsmodus bietet bei allen Endzuständen einen ungültigen Start: %s", planning)
	}
}

func TestStartseiteZeigtLaufendenSprint(t *testing.T) {
	s, root := server(t)
	if code, env := post(t, s, Route("sprint.create"), map[string]any{"name": "s1"}); code != http.StatusOK {
		t.Fatalf("create: %+v", env.Error)
	}
	sprintLock(t, root, "s1")
	html := seite(t, s, "/")
	if !strings.Contains(html, "s1") || !strings.Contains(html, "läuft") {
		t.Errorf("Startseite zeigt den laufenden Sprint nicht: %s", html)
	}
}

func TestStartseiteZeigtLetztenSprint(t *testing.T) {
	s, root := server(t)
	if code, env := post(t, s, Route("sprint.create"), map[string]any{"name": "s1"}); code != http.StatusOK {
		t.Fatalf("create: %+v", env.Error)
	}
	p, err := engine.Open(root, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	rel := []event.Rel{{Object: event.SprintObj("s1"), Qualifier: "subject"}}
	if _, err := p.Events.Append(event.TypeSprintStarted, nil, rel); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Events.Append(event.TypeSprintFinished,
		map[string]any{"reason": "fertig"}, rel); err != nil {
		t.Fatal(err)
	}
	html := seite(t, s, "/")
	if !strings.Contains(html, "s1") || !strings.Contains(html, "fertig") {
		t.Errorf("Startseite zeigt das Ergebnis nicht: %s", html)
	}
	if !strings.Contains(html, `href="/sprint/"`) || !strings.Contains(html, "Sprint planen") {
		t.Errorf("Knopf Sprint planen fehlt: %s", html)
	}
}

func TestBoardUnterBoard(t *testing.T) {
	s, _ := server(t)
	if code, env := post(t, s, Route("task.create"),
		map[string]any{"task": "7", "title": "Sichtbar"}); code != http.StatusOK {
		t.Fatalf("create: %+v", env.Error)
	}
	board := seite(t, s, "/board")
	if !strings.Contains(board, "Sichtbar") {
		t.Errorf("/board zeigt die Aufgabe nicht: %s", board)
	}
	start := seite(t, s, "/")
	if strings.Contains(start, "Sichtbar") || strings.Contains(start, "/api/task/move") {
		t.Errorf("/ zeigt noch das Board: %s", start)
	}
}

func TestSprintListeUndAnlegen(t *testing.T) {
	s, _ := server(t)
	if code, env := post(t, s, Route("sprint.create"), map[string]any{"name": "s1", "retries": "2"}); code != http.StatusOK {
		t.Fatalf("create: %+v", env.Error)
	}
	html := seite(t, s, "/sprint/")
	if !strings.Contains(html, "s1") {
		t.Errorf("Liste zeigt den Sprint nicht: %s", html)
	}
	if !strings.Contains(html, "/api/sprint/create") {
		t.Errorf("Anlege-Formular fehlt: %s", html)
	}
}

func TestSprintListeZeigtKaputteDatei(t *testing.T) {
	s, root := server(t)
	if code, env := post(t, s, Route("sprint.create"), map[string]any{"name": "s1"}); code != http.StatusOK {
		t.Fatalf("create: %+v", env.Error)
	}
	dir := filepath.Join(root, brand.Dir, "sprints")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "kaputt.json"), []byte("{kein json"), 0o644); err != nil {
		t.Fatal(err)
	}
	html := seite(t, s, "/sprint/")
	if !strings.Contains(html, ">kaputt<") {
		t.Errorf("kaputter Sprint nicht als 'kaputt' markiert: %s", html)
	}
	// Die Detailansicht eines kaputten Sprints zeigt den Fehler.
	html = seite(t, s, "/sprint/kaputt")
	if !strings.Contains(html, `class="err"`) {
		t.Errorf("Detail eines kaputten Sprints zeigt keinen Fehler: %s", html)
	}
	// Planen neben einem kaputten Fremden zeigt den Fehler statt still
	// freie Aufgaben anzubieten, die sprint add ablehnen würde.
	html = seite(t, s, "/sprint/s1")
	if !strings.Contains(html, `class="err"`) {
		t.Errorf("Planen bei kaputtem Fremden zeigt keinen Fehler: %s", html)
	}
	// Die Startseite verschweigt den kaputten Sprint nicht hinter dem
	// Hinweis „nie gestartet".
	html = seite(t, s, "/")
	if !strings.Contains(html, `class="err"`) || !strings.Contains(html, "nicht lesbar") {
		t.Errorf("Startseite zeigt den kaputten Sprint nicht als Fehler: %s", html)
	}
}

func TestSprintAnsichtStatus(t *testing.T) {
	s, root := server(t)
	for _, call := range []struct {
		route string
		body  map[string]any
	}{
		{Route("sprint.create"), map[string]any{"name": "s1"}},
		{Route("task.create"), map[string]any{"task": "1", "title": "Erste"}},
		{Route("sprint.add"), map[string]any{"name": "s1", "task": "1"}},
	} {
		if code, env := post(t, s, call.route, call.body); code != http.StatusOK {
			t.Fatalf("%s: %+v", call.route, env.Error)
		}
	}
	html := seite(t, s, "/sprint/s1")
	// bereit: Zeile mit Anker und Verweis auf die Aufgabe.
	if !strings.Contains(html, `id="aufgabe-1"`) || !strings.Contains(html, `href="/aufgabe/1"`) {
		t.Errorf("Aufgabenzeile fehlt: %s", html)
	}
	if !strings.Contains(html, `status-badge neutral`) {
		t.Errorf("Bereite Aufgabe hat keinen neutralen Status-Ton: %s", html)
	}
	// zurückgestellt: Symbol und der Knopf Erneut versuchen.
	p, err := engine.Open(root, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	rel := []event.Rel{{Object: event.TaskObj("1"), Qualifier: "subject"},
		{Object: event.SprintObj("s1"), Qualifier: "sprint"}}
	if _, err := p.Events.Append(event.TypeSprintAttempt,
		map[string]any{"task": "1", "role": "dev", "outcome": "gescheitert",
			"from": "backlog", "to": "backlog"}, rel); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Events.Append(event.TypeTaskDeferred,
		map[string]any{"sprint": "s1", "attempts": 1}, rel); err != nil {
		t.Fatal(err)
	}
	html = seite(t, s, "/sprint/s1")
	if !strings.Contains(html, "Erneut versuchen") || !strings.Contains(html, `data-sprint-action="retry"`) {
		t.Errorf("Knopf Erneut versuchen fehlt: %s", html)
	}
	if !strings.Contains(html, `status-badge danger`) {
		t.Errorf("Zurückgestellte Aufgabe hat keinen Gefahren-Ton: %s", html)
	}
}

func TestSprintPlanenNurFreieAufgaben(t *testing.T) {
	s, _ := server(t)
	for _, call := range []struct {
		route string
		body  map[string]any
	}{
		{Route("sprint.create"), map[string]any{"name": "s1"}},
		{Route("sprint.create"), map[string]any{"name": "s2"}},
		{Route("task.create"), map[string]any{"task": "1", "title": "Fertig"}},
		{Route("task.create"), map[string]any{"task": "2", "title": "Anderer Sprint"}},
		{Route("task.create"), map[string]any{"task": "3", "title": "Frei"}},
		{Route("sprint.add"), map[string]any{"name": "s2", "task": "2"}},
	} {
		if code, env := post(t, s, call.route, call.body); code != http.StatusOK {
			t.Fatalf("%s: %+v", call.route, env.Error)
		}
	}
	// Aufgabe 1 in den Endzustand bewegen (jeder Schritt eine Kante).
	for _, to := range []string{"ready", "design", "doing", "review", "done"} {
		if code, env := post(t, s, Route("task.move"), map[string]any{"task": "1", "to": to}); code != http.StatusOK {
			t.Fatalf("move nach %s: %+v", to, env.Error)
		}
	}
	html := seite(t, s, "/sprint/s1")
	// Nur Aufgabe 3 ist free: nicht im Endzustand, nicht in einem anderen
	// offenen Sprint. Die Auswahl trägt eigene Anker, keine Wert-Kollisionen.
	if !strings.Contains(html, `id="hinzu-3"`) {
		t.Errorf("freie Aufgabe fehlt in der Auswahl: %s", html)
	}
	for _, id := range []string{"hinzu-1", "hinzu-2"} {
		if strings.Contains(html, `id="`+id+`"`) {
			t.Errorf("%s darf nicht zur Auswahl stehen: %s", id, html)
		}
	}
}

func TestSprintSeitenSindLive(t *testing.T) {
	s, _ := server(t)
	if code, env := post(t, s, Route("sprint.create"), map[string]any{"name": "s1"}); code != http.StatusOK {
		t.Fatalf("create: %+v", env.Error)
	}
	for _, pfad := range []string{"/", "/sprint/", "/sprint/s1"} {
		m := mainTag(t, seite(t, s, pfad))
		if !strings.Contains(m, `hx-trigger="sse:log[darfAktualisieren()]"`) {
			t.Errorf("%s: Auslöser fehlt: %s", pfad, m)
		}
	}
}

func TestLeisteHatSprint(t *testing.T) {
	s, _ := server(t)
	html := seite(t, s, "/board")
	if !strings.Contains(html, `href="/" title="Sprint"`) {
		t.Errorf("Sprint-Punkt fehlt in der Leiste: %s", html)
	}
	if !strings.Contains(html, "▶") {
		t.Errorf("Sprint-Symbol ▶ fehlt: %s", html)
	}
	sprintIdx := strings.Index(html, `title="Sprint"`)
	boardIdx := strings.Index(html, `title="Board"`)
	if sprintIdx < 0 || boardIdx < 0 || sprintIdx > boardIdx {
		t.Errorf("▶ Sprint ist nicht der erste Punkt: %s", html)
	}
	// Aktive Markierung: auf /board ist Board an, auf / der Sprint.
	board := seite(t, s, "/board")
	if !strings.Contains(board, `punkt-nav on" href="/board" title="Board"`) {
		t.Errorf("Board nicht als aktiv markiert: %s", board)
	}
	start := seite(t, s, "/")
	if !strings.Contains(start, `punkt-nav on" href="/" title="Sprint"`) {
		t.Errorf("Sprint nicht als aktiv markiert: %s", start)
	}
}

func TestSprintGeschlossenOhneStart(t *testing.T) {
	s, _ := server(t)
	if code, env := post(t, s, Route("sprint.create"), map[string]any{"name": "s1"}); code != http.StatusOK {
		t.Fatalf("create: %+v", env.Error)
	}
	if code, env := post(t, s, Route("sprint.close"), map[string]any{"name": "s1"}); code != http.StatusOK {
		t.Fatalf("close: %+v", env.Error)
	}
	html := seite(t, s, "/sprint/s1")
	if !strings.Contains(html, "geschlossen") {
		t.Errorf("geschlossener Sprint ohne Start nicht als geschlossen bezeichnet: %s", html)
	}
	if strings.Contains(html, `<body class="pilot"`) {
		t.Errorf("Geschlossener, nicht laufender Sprint gerät fälschlich in den Pilot-Scope")
	}
	// Die Startseite unterscheidet existierende, nie gestartete Sprints.
	start := seite(t, s, "/")
	if !strings.Contains(start, "keiner wurde gestartet") {
		t.Errorf("Startseite unterscheidet nie gestartete Sprints nicht: %s", start)
	}
}
