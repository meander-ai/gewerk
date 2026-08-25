package ui

import (
	"encoding/json"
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
