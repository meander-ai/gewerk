package ui

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/pricing"
	"github.com/meander-ai/gewerk/internal/runner"
	"github.com/meander-ai/gewerk/internal/scaffold"
)

// TestDemoServe ist bewusst kein Prüftest, sondern ein Dev-Werkzeug: Er
// startet bei gesetztem GEWERK_DEMO_SERVE einen echten Server mit einem
// Demo-Projekt und blockiert, bis der Prozess endet. Die produktive
// Browser-Prüfung (storybook/src/browser/produktions-seiten.test.mjs) startet
// ihn als Kindprozess, fährt die gerenderten Seiten mit WebDriver ab und
// beendet ihn danach.
//
// Warum als Go-Test in internal/ui statt als eigenes Kommando: Die
// Demo-Inhalte entstehen über dieselben Helfer und Registry-Aufrufe wie die
// Bestands-Tests (server/post/appendUISprintRun/ExecuteRun); ein produktives
// Kommando wäre ein neuer Auslieferungspfad nur für die Prüfung. Als Test
// mit Env-Gate läuft er im normalen `go test ./internal/ui/` als Skip mit
// und schreibt nichts am Produktivcode. GEWERK_DEMO_SERVE trägt die
// Listen-Adresse (z. B. "127.0.0.1:0" für einen freien Port); der Test gibt
// die echte URL als Zeile "GEWERK_DEMO_URL=http://…" auf stdout aus.
func TestDemoServe(t *testing.T) {
	addr := strings.TrimSpace(os.Getenv("GEWERK_DEMO_SERVE"))
	if addr == "" {
		t.Skip("GEWERK_DEMO_SERVE nicht gesetzt — Demo-Server nur für die produktive Browser-Prüfung")
	}
	root := demoProjekt(t)

	// Eigener Listener statt httptest.NewServer: Die Adresse kommt aus der
	// Env-Variable, und der Server läuft als gewöhnlicher http.Server, damit
	// der Kindprozess von außen genau denselben Handler sieht wie die
	// Standalone-App (internal/desktop), nicht eine Test-Attrappe.
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("Demo-Server auf %s: %v", addr, err)
	}
	srv := &http.Server{Handler: (&Server{Root: root, Now: time.Now}).Handler()}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	fmt.Printf("GEWERK_DEMO_URL=http://%s\n", ln.Addr().String())

	// Blockieren, bis der aufrufende Prozess kündigt (SIGINT/SIGTERM) oder
	// stirbt, ohne zu kündigen. Letzteres erkennt der Test an der
	// Standardeingabe — aber nur, wenn sie eine Pipe des Elternprozesses ist:
	// `go test` reicht seine Standardeingabe nicht an den Testbinary durch
	// (dort liegt /dev/null), und ein Terminal sagt nichts über den Aufrufer
	// aus. Das Node-Skript der Browser-Prüfung startet deshalb das kompilierte
	// Testbinary direkt mit einer Pipe als Standardeingabe.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	var stdinDone chan struct{}
	if st, err := os.Stdin.Stat(); err == nil && st.Mode()&os.ModeNamedPipe != 0 {
		stdinDone = make(chan struct{})
		go func() {
			_, _ = io.Copy(io.Discard, os.Stdin)
			close(stdinDone)
		}()
	}
	select {
	case <-sig:
	case <-stdinDone: // nil-Channel blockiert für immer
	}
}

// demoProjekt baut ein Projekt mit Inhalt für alle produktiven Seiten: ein
// laufender Sprint mit Aufgaben in verschiedenen Spalten, ein am Kostenlimit
// beendeter Budget-Sprint, eine Aufgabe mit Verlauf und Kontext-Reiter,
// Läufe (einer fehlgeschlagen), Probleme und ADR-Dateien. Jeder Schritt
// spiegelt ein bestehendes Test-Szenario (verlaufProjekt,
// mobileBudgetServer, TestProblemeFragmentVerlinktDenLauf, kontextFixture-
// Server, writeADRPageFixture), damit die Seiten genau die Zustände zeigen,
// die die Go-Tests bereits pinnen.
func demoProjekt(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	// Wie server(t): Die Attrappe eines Git-Repos, damit scaffold die
	// Repo-Artefakte anlegt; scaffold führt kein git aus.
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := scaffold.Init(root); err != nil {
		t.Fatal(err)
	}
	t.Setenv(brand.EnvRoot, root)

	// Config: das Scaffold-Board mit seinen sechs Spalten plus die Rolle
	// „dev“ mit Kontext-Ebenen (workflow/kb/taskSections), damit Läufe und
	// der Kontext-Reiter Inhalt haben.
	cfg := `{
	  "version": 1,
	  "board": {
	    "states": ["backlog", "ready", "design", "doing", "review", "done"],
	    "start": "backlog",
	    "end": "done"
	  },
	  "transitions": [
	    { "from": "backlog", "to": "ready" },
	    { "from": "ready", "to": "design" },
	    { "from": "ready", "to": "doing" },
	    { "from": "design", "to": "doing" },
	    { "from": "doing", "to": "review" },
	    { "from": "review", "to": "doing" },
	    { "from": "review", "to": "done", "requireHuman": true }
	  ],
	  "scopes": {"docs": {"read": ["docs/**"]}},
	  "roles": {
	    "dev": {
	      "grant": ["docs"],
	      "commands": ["task.advance"],
	      "layers": [
	        {"type": "workflow"},
	        {"type": "kb", "paths": ["docs/conventions/**"]},
	        {"type": "taskSections", "sections": ["Beschreibung"]}
	      ]
	    }
	  }
	}`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	// ADR-Dateien (Liste und Detail unter /adr/) und eine KB-Doku, die der
	// Kontext-Reiter über die kb-Ebene findet.
	demoWrite(t, root, "docs/adr/0001-runtime.md", `# ADR 0001 — Laufzeit

- Status: akzeptiert
- Datum: 2026-08-24

## Kontext

Die Laufzeit ist Go.
`)
	demoWrite(t, root, "docs/adr/0002-config.md", `# ADR 0002 — Config

- Status: akzeptiert
- Datum: 2026-08-25
- Folgt aus: [ADR 0001](0001-runtime.md)

## Entscheidung

Die Config folgt ADR 0001.
`)
	demoWrite(t, root, "docs/conventions/api.md", "# API-Konventionen\n\nOAuth Refresh für alle Endpunkte.\n")

	// Der Aufbau läuft über denselben Handler, den der Demo-Server gleich
	// ausliefert; die Helfer post/seite erwarten ein *httptest.Server.
	s := httptest.NewServer((&Server{Root: root, Now: time.Now}).Handler())
	defer s.Close()

	// Aufgaben anlegen; Aufgabe 1 bekommt eine Beschreibung für den
	// Kontext-Reiter (taskSections-Ebene).
	for _, task := range []struct{ id, title string }{
		{"1", "Login-Formular"}, {"2", "Mail-Templates"}, {"3", "Passwort vergessen"},
		{"4", "Rate-Limit"}, {"5", "OAuth Refresh"},
	} {
		if code, env := post(t, s, Route("task.create"),
			map[string]any{"task": task.id, "title": task.title}); code != http.StatusOK {
			t.Fatalf("task.create %s: %d %+v", task.id, code, env.Error)
		}
	}
	if code, env := post(t, s, Route("task.edit"), map[string]any{
		"task": "1", "section": "Beschreibung", "text": "OAuth Refresh mit Token-Rotation umsetzen.",
	}); code != http.StatusOK {
		t.Fatalf("task.edit: %d %+v", code, env.Error)
	}

	// Sprints anlegen und Aufgaben zuordnen, solange nichts gestartet ist
	// (Muster mobileBudgetServer): „s1“ läuft gleich, „s2“ endet am
	// Kostenlimit.
	if code, env := post(t, s, Route("sprint.create"), map[string]any{"name": "s1"}); code != http.StatusOK {
		t.Fatalf("sprint.create s1: %d %+v", code, env.Error)
	}
	if code, env := post(t, s, Route("sprint.create"),
		map[string]any{"name": "s2", "budget": "5", "retries": "3", "parallel": "1"}); code != http.StatusOK {
		t.Fatalf("sprint.create s2: %d %+v", code, env.Error)
	}
	for _, add := range []struct{ sprint, task string }{
		{"s1", "1"}, {"s1", "2"}, {"s1", "3"}, {"s2", "4"}, {"s2", "5"},
	} {
		if code, env := post(t, s, Route("sprint.add"),
			map[string]any{"name": add.sprint, "task": add.task}); code != http.StatusOK {
			t.Fatalf("sprint.add %s/%s: %d %+v", add.sprint, add.task, code, env.Error)
		}
	}

	// Aufgaben in verschiedene Spalten bewegen (Muster mobileMove) — vor den
	// Läufen: Die Probleme-Projektion gilt einen Befund als beantwortet,
	// sobald sich die Aufgabe danach bewegt hat („Ein Zug ist die Antwort des
	// Menschen“); die Läufe kommen deshalb danach, damit run_failed und
	// model_mismatch auf /probleme sichtbar bleiben.
	demoMove(t, s, "1", "ready", "design", "doing")
	demoMove(t, s, "2", "ready", "design", "doing", "review")
	demoMove(t, s, "3", "ready")
	demoMove(t, s, "5", "ready", "design", "doing", "review", "done")

	// Ein Lauf mit Verlauf, der ein anderes Modell benutzt als vorgesehen
	// (→ Modell-Abweichung in den Problemen), und ein fehlgeschlagener Lauf
	// (→ Lauf-Problem) — mit dem jeweiligen aktuellen Spaltenstand, wie in
	// verlaufProjekt bzw. TestProblemeFragmentVerlinktDenLauf.
	p, err := engine.Open(root, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	demoVerlaufsLauf(t, p, "doing")
	demoFehlLauf(t, p, "review")

	// Sprint-Ereignisse (Muster mobileBudgetServer), in dieser Reihenfolge
	// angehängt: s2 gestartet mit seinem Lauf, s1 gestartet mit seinem Lauf,
	// s2 am Kostenlimit beendet. Alle Ereignisse nutzen dieselbe
	// Echtzeit-Uhr wie der Rest, damit Log-Reihenfolge und Zeitstempel
	// zusammenfallen (das Log shardiert nach Zeit). Die Sprint-Läufe sind
	// reine Log-Einträge wie in mobileBudgetServer (appendUISprintRun) — mit
	// gültigen hex-Kennungen (engine.RunDir) und auf Aufgaben ohne eigenen
	// echten Lauf, damit sie auf /aufgabe/1 nicht den Verlaufs-Lauf c0ffee
	// verdecken. Die LLM-Abrechnungen speisen die Kosten-Metriken.
	llm := func(p *engine.Project, run, task string, input int) {
		t.Helper()
		if _, err := p.Events.Append(event.TypeLLMRequest,
			map[string]any{"model": "m", "input": input, "output": 0, "cache_read": 0, "cache_write": 0},
			[]event.Rel{{Object: event.RunObj(run), Qualifier: "emitted_by"},
				{Object: event.TaskObj(task), Qualifier: "charged_to"}}); err != nil {
			t.Fatal(err)
		}
	}
	sprintRel := func(name string) []event.Rel {
		return []event.Rel{{Object: event.SprintObj(name), Qualifier: "subject"}}
	}
	if _, err := p.Events.Append(event.TypeSprintStarted, nil, sprintRel("s2")); err != nil {
		t.Fatal(err)
	}
	appendUISprintRun(t, p, "bb02", "5", "s2", true)
	llm(p, "bb02", "5", 5_000_000)
	if _, err := p.Events.Append(event.TypeSprintStarted, nil, sprintRel("s1")); err != nil {
		t.Fatal(err)
	}
	appendUISprintRun(t, p, "aa01", "3", "s1", true)
	llm(p, "aa01", "3", 2_000_000)
	if _, err := p.Events.Append(event.TypeSprintFinished,
		map[string]any{"reason": "kostenlimit"}, sprintRel("s2")); err != nil {
		t.Fatal(err)
	}

	// Eine Gate-Ablehnung als viertes Problem (Muster gateAbgelehnt).
	gateAbgelehnt(t, p, "tests", "Demo: Die Tests sind rot")

	// Preistabelle, damit Kosten als EUR-Betrag statt „unbekannt“ rendern
	// (Muster TestLaufansichtZeigtKostenMitPreissatz/mobileBudgetServer).
	tbl := `{"version":"t","currency":"EUR","per":1000000,"models":{"m":{"input":1,"output":1},"m-benutzt":{"input":1000000,"output":1000000}}}`
	if err := os.WriteFile(pricing.Path(root), []byte(tbl), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// demoWrite legt eine Datei im Demo-Projekt an.
func demoWrite(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// demoMove bewegt eine Aufgabe über die Registry-Routen durch die Spalten.
func demoMove(t *testing.T, s *httptest.Server, task string, states ...string) {
	t.Helper()
	for _, to := range states {
		if code, env := post(t, s, Route("task.move"), map[string]any{"task": task, "to": to}); code != http.StatusOK {
			t.Fatalf("task.move %s nach %s: %d %+v", task, to, code, env.Error)
		}
	}
}

// demoVerlaufsLauf spiegelt verlaufProjekt: ein Lauf über Aufgabe 1, der ein
// anderes Modell benutzt als vorgesehen und einen Verlauf mit Tool-Aufruf
// und Fehler schreibt (Lauf „c0ffee“). state ist der aktuelle Spaltenstand
// der Aufgabe.
func demoVerlaufsLauf(t *testing.T, p *engine.Project, state string) {
	t.Helper()
	script := filepath.Join(t.TempDir(), "r.sh")
	body := "cat > \"$GEWERK_TRANSCRIPT\" <<'EOF'\n" +
		`{"kind":"message","role":"user","text":"bitte bauen"}` + "\n" +
		`{"kind":"thinking","text":"ich überlege kurz"}` + "\n" +
		`{"kind":"tool_call","tool":"write","call_id":"c1","input":{"path":"infra/redis.tf"}}` + "\n" +
		`{"kind":"tool_result","tool":"write","call_id":"c1","text":"verboten","error":true}` + "\n" +
		`{"kind":"message","role":"assistant","text":"fertig"}` + "\n" +
		"EOF\n" +
		`printf '%s' '{"usage":[{"model":"m-benutzt","provider":"p1","api":"api-x","input":1,"output":1}]}'` + "\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := p.ExecuteRun(runner.Spec{Name: "probe", Command: "sh " + script, Timeout: 10 * time.Second},
		runner.Request{Run: "c0ffee", Task: "1", Role: "dev", State: state, Context: "# Rolle: dev\n",
			Model: "m-vorgesehen"}, engine.Human()); err != nil {
		t.Fatal(err)
	}
}

// demoFehlLauf spiegelt TestProblemeFragmentVerlinktDenLauf: ein Lauf über
// Aufgabe 2, der mit Exit 3 scheitert (Lauf „f1“).
func demoFehlLauf(t *testing.T, p *engine.Project, state string) {
	t.Helper()
	script := filepath.Join(t.TempDir(), "r.sh")
	if err := os.WriteFile(script, []byte("echo kaputt >&2\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := p.ExecuteRun(runner.Spec{Name: "probe", Command: "sh " + script, Timeout: 10 * time.Second},
		runner.Request{Run: "f1", Task: "2", Role: "dev", State: state,
			Context: "# Rolle: dev\n"}, engine.Human()); err == nil {
		t.Fatal("Lauf hätte scheitern müssen")
	}
}
