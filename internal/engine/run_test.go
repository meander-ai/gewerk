package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/prompt"
	"github.com/meander-ai/gewerk/internal/runner"
)

func runnerScript(t *testing.T, body string) runner.Spec {
	t.Helper()
	p := filepath.Join(t.TempDir(), "r.sh")
	if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return runner.Spec{Name: "probe", Command: "sh " + p, Timeout: 10 * time.Second}
}

func events(t *testing.T, p *Project, typ string) []event.Event {
	t.Helper()
	all, err := p.Events.All()
	if err != nil {
		t.Fatal(err)
	}
	var out []event.Event
	for _, e := range all {
		if e.Type == typ {
			out = append(out, e)
		}
	}
	return out
}

// num liest eine Zahl aus einem Attribut. Aus dem Log gelesen sind Zahlen
// float64, frisch geschrieben int — geprüft wird der Wert, nicht die
// Darstellung.
func num(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	}
	return -1
}

func quals(e event.Event) map[string]string {
	m := map[string]string{}
	for _, r := range e.Rel {
		m[r.Qualifier] = r.Object
	}
	return m
}

const report = `{"usage":[{"model":"claude-opus-5","provider":"anthropic","api":"anthropic-messages",
  "input":4210,"output":880,"cache_read":18400,"cache_write":2100,
  "cache_write_1h":600,"reasoning":310,"latency_ms":7300}],
 "compactions":[{"tokens_before":120000,"tokens_after":31000}],
 "note":"fertig"}`

// reportScript gibt den Beispielbericht aus.
var reportScript = "printf '%s' '" + report + "'"

func execRun(t *testing.T, p *Project, body string) (*RunResult, error) {
	t.Helper()
	return p.ExecuteRun(runnerScript(t, body),
		runner.Request{Task: "1", Role: "dev", State: "doing", Context: "# Rolle: dev\n"},
		Actor{Name: "human"})
}

// TestLaufSchreibtNutzungsereignisse prüft §4.4 und §4.5 zusammen.
func TestLaufSchreibtNutzungsereignisse(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("1", "Probe", Human()); err != nil {
		t.Fatal(err)
	}
	res, err := execRun(t, p, reportScript)
	if err != nil {
		t.Fatal(err)
	}
	if res.Usage.Calls != 1 || res.Usage.Input != 4210 {
		t.Fatalf("Summen = %+v", res.Usage)
	}

	llm := events(t, p, event.TypeLLMRequest)
	if len(llm) != 1 {
		t.Fatalf("%d llm_request-Ereignisse", len(llm))
	}
	a := llm[0].Attrs
	// §4.5: Token-Klassen einzeln.
	for k, want := range map[string]int{
		"input": 4210, "output": 880, "cache_read": 18400,
		"cache_write": 2100, "cache_write_1h": 600, "reasoning": 310,
	} {
		if got := num(a[k]); got != want {
			t.Errorf("attrs[%q] = %v, erwartet %d", k, a[k], want)
		}
	}
	// Die API-Familie steht im Log, damit sich Läufe nach ihr unterscheiden lassen.
	if a["api"] != "anthropic-messages" {
		t.Errorf("attrs[api] = %v", a["api"])
	}
	// §4.4: die Relationen aus dem Beispiel.
	q := quals(llm[0])
	if !strings.HasPrefix(q["emitted_by"], "run-") {
		t.Errorf("emitted_by = %q", q["emitted_by"])
	}
	if q["charged_to"] != "task-1" {
		t.Errorf("charged_to = %q", q["charged_to"])
	}
	if q["acting_as"] != "role-dev" {
		t.Errorf("acting_as = %q", q["acting_as"])
	}
}

// TestGeldNurBenanntUndGanzzahlig hält die Auslegung von §4.5 fest:
// "Niemals *nur* einen Dollarbetrag speichern." Der Betrag des Anbieters darf
// mit ins Log — aber unter einem Namen, der ihn als anbietergemeldet
// ausweist, und als ganze Mikroeinheit, damit das Log git-diffbar bleibt.
// Verbindlich sind die Token darüber.
func TestGeldNurBenanntUndGanzzahlig(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("1", "Probe", Human()); err != nil {
		t.Fatal(err)
	}
	script := "printf '%s' '" + `{"usage":[{"model":"claude-opus-5","input":4210,"output":880,` +
		`"cost":{"currency":"USD","input_micros":21050,"total_micros":43050}}]}` + "'"
	if _, err := execRun(t, p, script); err != nil {
		t.Fatal(err)
	}
	llm := events(t, p, event.TypeLLMRequest)
	if len(llm) != 1 {
		t.Fatalf("%d Ereignisse", len(llm))
	}
	a := llm[0].Attrs

	// Jeder Betrag trägt seine Herkunft im Namen.
	found := 0
	for k, v := range a {
		if !strings.Contains(k, "cost") && !strings.Contains(k, "micros") {
			continue
		}
		found++
		if !strings.HasPrefix(k, "provider_cost_") {
			t.Errorf("Betrag unter unbenanntem Schlüssel %q — er wäre von einer eigenen Rechnung nicht zu unterscheiden", k)
		}
		_ = v
	}
	if found == 0 {
		t.Fatal("kein gemeldeter Betrag im Log")
	}
	if num(a["provider_cost_total_micros"]) != 43050 {
		t.Fatalf("Betrag = %v", a["provider_cost_total_micros"])
	}
	// Die Token bleiben die verbindliche Angabe.
	if num(a["input"]) != 4210 {
		t.Fatalf("Token verloren: %v", a)
	}
	// Und die Preisversion, mit der später gerechnet wird.
	if a["pricing_version"] == nil {
		t.Fatal("keine Preisversion — später ist nicht mehr rekonstruierbar, welche Sätze galten")
	}

	// Entscheidend ist der geschriebene Text, nicht der gelesene Wert: beim
	// Zurücklesen macht JSON aus jeder Zahl eine Kommazahl. Git sieht die
	// Datei.
	raw, err := os.ReadFile(filepath.Join(p.Dir("events"), "2026-08.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	microFields := regexp.MustCompile(`"provider_cost_[a-z_]*micros":([^,}]+)`).FindAllStringSubmatch(string(raw), -1)
	if len(microFields) == 0 {
		t.Fatal("kein Betrag im geschriebenen Log — die Prüfung liefe ins Leere")
	}
	for _, m := range microFields {
		if strings.ContainsAny(m[1], ".eE") {
			t.Errorf("Betrag im Log als Kommazahl geschrieben: %s", m[0])
		}
	}
}

// TestCompactionKenntNurDenLauf ist §4.5: "Compaction ist ein eigener
// Event-Typ mit Relation nur zum `run`, nie zum Task. Sonst verzerrt
// Kontext-Management die Task-Kosten."
func TestCompactionKenntNurDenLauf(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("1", "Probe", Human()); err != nil {
		t.Fatal(err)
	}
	if _, err := execRun(t, p, reportScript); err != nil {
		t.Fatal(err)
	}
	comp := events(t, p, event.TypeCompaction)
	if len(comp) != 1 {
		t.Fatalf("%d compaction-Ereignisse", len(comp))
	}
	for _, r := range comp[0].Rel {
		if !strings.HasPrefix(r.Object, "run-") {
			t.Fatalf("compaction hat eine Relation zu %q — nur der Lauf ist erlaubt", r.Object)
		}
	}
}

// TestDivergenzBleibtStehen: ein Aufruf, der mehrere Aufgaben berührt, trägt
// alle Relationen. §4.5: "Divergenz nicht beim Schreiben auflösen."
func TestDivergenzBleibtStehen(t *testing.T) {
	p := setup(t, "")
	for _, id := range []string{"1", "2"} {
		if _, err := p.Create(id, "Probe "+id, Human()); err != nil {
			t.Fatal(err)
		}
	}
	body := `cat <<'EOF'
{"usage":[{"model":"m","input":10,"output":2,"tasks":["1","2"]}]}
EOF`
	if _, err := execRun(t, p, body); err != nil {
		t.Fatal(err)
	}
	llm := events(t, p, event.TypeLLMRequest)
	var charged []string
	for _, r := range llm[0].Rel {
		if r.Qualifier == "charged_to" {
			charged = append(charged, r.Object)
		}
	}
	if strings.Join(charged, ",") != "task-1,task-2" {
		t.Fatalf("charged_to = %v — die Aufteilung gehört in den Analyseschritt, nicht ins Log", charged)
	}
}

// TestLaufBewegtNichts: §4.8 — es gibt keinen Orchestrator. Der Lauf zeichnet
// auf, der Übergang ist Sache des Agenten.
func TestLaufBewegtNichts(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("1", "Probe", Human()); err != nil {
		t.Fatal(err)
	}
	before := mustState(t, p, "1")
	if _, err := execRun(t, p, "echo '{}'"); err != nil {
		t.Fatal(err)
	}
	if after := mustState(t, p, "1"); after != before {
		t.Fatalf("der Lauf hat die Aufgabe von %q nach %q bewegt", before, after)
	}
}

// TestKaputterRunnerWirdProtokolliert: auch ein gescheiterter Lauf hinterlässt
// Anfang und Ende im Log — sonst wäre nicht auswertbar, wie oft Läufe
// scheitern.
func TestKaputterRunnerWirdProtokolliert(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("1", "Probe", Human()); err != nil {
		t.Fatal(err)
	}
	_, err := execRun(t, p, "echo kaputt >&2; exit 4")
	if err == nil {
		t.Fatal("gescheiterter Runner wurde nicht gemeldet")
	}
	if code(t, err) != CodeRunFailed {
		t.Fatalf("Code = %s", code(t, err))
	}
	if n := len(events(t, p, event.TypeRunStarted)); n != 1 {
		t.Fatalf("%d run_started", n)
	}
	fin := events(t, p, event.TypeRunFinished)
	if len(fin) != 1 {
		t.Fatalf("%d run_finished", len(fin))
	}
	if fin[0].Attrs["ok"] != false {
		t.Fatalf("Abschluss = %v", fin[0].Attrs)
	}
}

// TestKontextdateiLiegtImLaufverzeichnis: der Runner bekommt den Pfad der
// festgehaltenen Kontextdatei, und sie bleibt nach dem Lauf liegen (ADR 0025).
func TestKontextdateiLiegtImLaufverzeichnis(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("1", "Probe", Human()); err != nil {
		t.Fatal(err)
	}
	res, err := execRun(t, p, `printf '{"note":"%s"}' "$GEWERK_CONTEXT_FILE"`)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := RunDir(p.Root, res.Run)
	if err != nil {
		t.Fatal(err)
	}
	if res.Note != filepath.Join(dir, ContextFileName) {
		t.Fatalf("Pfad = %q", res.Note)
	}
	if _, err := os.Stat(res.Note); err != nil {
		t.Fatalf("Kontextdatei fehlt nach dem Lauf: %v", err)
	}
}

// TestGescheiterterLaufBehaeltSeineNutzung: §4.5 — Token sind Fakten. Ein
// Lauf, der auf halber Strecke scheitert, hat trotzdem gekostet, und diese
// Kosten gehören ins Log. Sonst sähe ein misslungener Lauf aus wie einer, der
// nichts verbraucht hat.
func TestGescheiterterLaufBehaeltSeineNutzung(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("1", "Probe", Human()); err != nil {
		t.Fatal(err)
	}
	body := "printf '%s' '" + `{"usage":[{"model":"m","input":900,"output":40}]}` + "'\n" +
		"echo abgebrochen >&2\nexit 5\n"
	if _, err := execRun(t, p, body); err == nil {
		t.Fatal("Fehlschlag nicht gemeldet")
	}
	llm := events(t, p, event.TypeLLMRequest)
	if len(llm) != 1 {
		t.Fatalf("%d Nutzungsereignisse — die Kosten des Fehlschlags fehlen im Log", len(llm))
	}
	if num(llm[0].Attrs["input"]) != 900 {
		t.Fatalf("attrs = %v", llm[0].Attrs)
	}
}

// TestRolleNurAlsRelation: §4.4 führt die Rolle als Relation. Sie zusätzlich
// als Attribut zu schreiben ließe eine Auswertung nach Attribut und eine nach
// Relation nach einer Umbenennung auseinanderlaufen.
func TestRolleNurAlsRelation(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("1", "Probe", Human()); err != nil {
		t.Fatal(err)
	}
	if _, err := execRun(t, p, reportScript); err != nil {
		t.Fatal(err)
	}
	llm := events(t, p, event.TypeLLMRequest)
	for k := range llm[0].Attrs {
		if strings.Contains(k, "role") {
			t.Fatalf("Rolle steht als Attribut %q im Log, nicht nur als Relation", k)
		}
	}
	if quals(llm[0])["acting_as"] != "role-dev" {
		t.Fatal("Rolle fehlt als Relation")
	}
}

// TestGemeldeteModellfehlerLassenDenLaufScheitern: der Runner-Prozess kann
// fehlerfrei enden und trotzdem melden, dass die Modellaufrufe scheiterten.
// Beides ist ein Fehlschlag, aber aus verschiedenen Gründen — und der zweite
// wäre sonst unsichtbar.
func TestGemeldeteModellfehlerLassenDenLaufScheitern(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("1", "Probe", Human()); err != nil {
		t.Fatal(err)
	}
	script := "printf '%s' '" +
		`{"usage":[{"model":"m","input":0,"output":0}],"errors":["400 invalid_request_error"]}` + "'"
	_, err := execRun(t, p, script)
	if err == nil {
		t.Fatal("gemeldete Modellfehler blieben folgenlos")
	}
	if code(t, err) != CodeRunFailed {
		t.Fatalf("Code = %s", code(t, err))
	}
	if !strings.Contains(err.Error(), "invalid_request_error") {
		t.Fatalf("die Meldung des Anbieters ging verloren: %v", err)
	}
	// Und das Log hält den Fehlschlag fest.
	fin := events(t, p, event.TypeRunFinished)
	if len(fin) != 1 || fin[0].Attrs["ok"] != false {
		t.Fatalf("Abschluss = %+v", fin)
	}
	// Der Hinweis muss die beiden Fehlschläge auseinanderhalten: beim einen
	// ist der Adapter zu prüfen, beim anderen der Anbieter.
	var e *Error
	if !errors.As(err, &e) {
		t.Fatal(err)
	}
	if !strings.Contains(e.Hint, "Anbieter") {
		t.Fatalf("Hinweis verwechselt Runner und Modell: %q", e.Hint)
	}

	// Gegenprobe: ein kaputter Runner bekommt den anderen Hinweis.
	if _, err := execRun(t, p, "exit 9"); err != nil {
		var e2 *Error
		if errors.As(err, &e2) && strings.Contains(e2.Hint, "Anbieter") {
			t.Fatalf("kaputter Runner bekommt den Modell-Hinweis: %q", e2.Hint)
		}
	}
}

// gitProject macht aus einem Projekt ein Git-Repository mit einem Commit.
func gitProject(t *testing.T, p *Project) {
	t.Helper()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"}, {"config", "user.email", "t@t"},
		{"config", "user.name", "t"}, {"add", "-A"}, {"commit", "-qm", "erst"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = p.Root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Skipf("git nicht verfügbar: %v\n%s", err, out)
		}
	}
}

const isoCfg = `{
 "version":1,
 "board":{"states":["a","b"]},
 "transitions":[{"from":"a","to":"b","assign":"dev"}],
 "scopes":{"code":{"write":["src/**"]}},
 "bundles":{"w":["code"]},
 "runners":{"probe":{"run":"sh ${root}/.gewerk/runners/probe.sh"}},
 "roles":{"dev":{"grant":["w"],"runner":"probe","commands":["task.move"],
   "isolation":{"type":"worktree","base":"main"}}}}`

// TestIsolationTrenntCodeVonZustand ist die tragende Entscheidung bei
// Worktrees (§4.9, ADR 0013): der *Code* wandert mit, der *Zustand* nicht.
// Läge das Event-Log im Worktree, gäbe es zwei Logs, die nichts voneinander
// wissen — und Invariante 2 wäre nicht mehr haltbar.
func TestIsolationTrenntCodeVonZustand(t *testing.T) {
	p := setup(t, isoCfg)
	if err := os.MkdirAll(filepath.Join(p.Root, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.Root, "src", "a.txt"), []byte("alt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(p.Dir("runners"), 0o755); err != nil {
		t.Fatal(err)
	}
	script := "set -eu\n" +
		"echo neu > src/a.txt\n" +
		"printf '%s' \"{\\\"note\\\":\\\"$GEWERK_WORKSPACE|$GEWERK_ROOT\\\"}\"\n"
	if err := os.WriteFile(filepath.Join(p.Dir("runners"), "probe.sh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	gitProject(t, p)
	if _, err := p.Create("42", "Isoliert", Human()); err != nil {
		t.Fatal(err)
	}

	res, err := p.ExecuteRun(
		runner.Spec{Name: "probe", Command: "sh ${root}/.gewerk/runners/probe.sh", Timeout: time.Minute},
		runner.Request{Task: "42", Role: "dev", State: "a"}, Human())
	if err != nil {
		t.Fatalf("Lauf: %v", err)
	}
	if res.Worktree == "" || res.Branch != "task/42" {
		t.Fatalf("kein Worktree gemeldet: %+v", res)
	}

	// Der Agent hat im Worktree gearbeitet, nicht an der Wurzel.
	ws, root, _ := strings.Cut(res.Note, "|")
	if !strings.Contains(ws, ".worktrees/42") {
		t.Fatalf("Arbeitsverzeichnis = %q", ws)
	}
	if root != p.Root {
		t.Fatalf("GEWERK_ROOT = %q, erwartet %q", root, p.Root)
	}

	// Der Code der Wurzel ist unverändert.
	raw, err := os.ReadFile(filepath.Join(p.Root, "src", "a.txt"))
	if err != nil || strings.TrimSpace(string(raw)) != "alt" {
		t.Fatalf("die Wurzel wurde mitverändert: %q", raw)
	}
	// Im Worktree schon.
	raw, err = os.ReadFile(filepath.Join(p.Root, ".worktrees", "42", "src", "a.txt"))
	if err != nil || strings.TrimSpace(string(raw)) != "neu" {
		t.Fatalf("der Worktree wurde nicht verändert: %q", raw)
	}

	// Und das Log liegt weiterhin nur an der Wurzel.
	if _, err := os.Stat(filepath.Join(p.Root, ".worktrees", "42", ".gewerk", "events")); err == nil {
		entries, _ := os.ReadDir(filepath.Join(p.Root, ".worktrees", "42", ".gewerk", "events"))
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".jsonl") {
				t.Fatalf("im Worktree liegt ein Event-Log: %s", e.Name())
			}
		}
	}
	// Der Lauf steht im Log der Wurzel.
	started := events(t, p, event.TypeRunStarted)
	if len(started) != 1 {
		t.Fatalf("%d run_started an der Wurzel", len(started))
	}
	if started[0].Attrs["branch"] != "task/42" {
		t.Fatalf("der Zweig fehlt im Log: %v", started[0].Attrs)
	}
}

// TestOhneIsolationBleibtAllesAnDerWurzel: der Standard ist keine Isolation
// (§4.9: "Default ist readonly()").
func TestOhneIsolationBleibtAllesAnDerWurzel(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("1", "Probe", Human()); err != nil {
		t.Fatal(err)
	}
	res, err := execRun(t, p, `printf '%s' "{\"note\":\"$GEWERK_WORKSPACE\"}"`)
	if err != nil {
		t.Fatal(err)
	}
	if res.Worktree != "" {
		t.Fatalf("Worktree ohne Isolation: %q", res.Worktree)
	}
	if res.Note != p.Root {
		t.Fatalf("Arbeitsverzeichnis = %q, erwartet die Wurzel", res.Note)
	}
}

func TestLaufHaeltKontextFest(t *testing.T) {
	p := setup(t, "")
	res, err := execRun(t, p, reportScript)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := RunDir(p.Root, res.Run)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, ContextFileName))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "# Rolle: dev\n" {
		t.Fatalf("kontext %q", raw)
	}
	st := events(t, p, event.TypeRunStarted)[0]
	sum := sha256.Sum256(raw)
	if st.Attrs["context_sha256"] != hex.EncodeToString(sum[:]) {
		t.Fatalf("hash %v", st.Attrs)
	}
	if st.Attrs["run_dir"] != ".gewerk/runs/"+res.Run {
		t.Fatalf("run_dir %v", st.Attrs["run_dir"])
	}
}

func TestLaufMitExplizitemMarkdownFormat(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("1", "Probe", Human()); err != nil {
		t.Fatal(err)
	}
	res, err := p.ExecuteRun(runnerScript(t, reportScript), runner.Request{
		Task: "1", Role: "dev", State: "doing", Context: "# Rolle: dev\n",
		ContextFormat: prompt.FormatMarkdown,
	}, Human())
	if err != nil {
		t.Fatal(err)
	}
	dir, err := RunDir(p.Root, res.Run)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, ContextFileName))
	if err != nil || string(raw) != "# Rolle: dev\n" {
		t.Fatalf("prompt.md = %q, %v", raw, err)
	}
	if _, err := os.Stat(filepath.Join(dir, MessagesFileName)); !os.IsNotExist(err) {
		t.Fatalf("Markdown-Lauf schrieb messages.json: %v", err)
	}
	started := events(t, p, event.TypeRunStarted)[0]
	if started.Attrs["context_format"] != prompt.FormatMarkdown {
		t.Fatalf("context_format = %v", started.Attrs["context_format"])
	}
}

func TestLaufKennungDarfKontextformatNichtWechseln(t *testing.T) {
	for _, first := range []string{prompt.FormatMarkdown, prompt.FormatMessages} {
		t.Run(first, func(t *testing.T) {
			p := setup(t, "")
			if _, err := p.Create("1", "Probe", Human()); err != nil {
				t.Fatal(err)
			}
			req := runner.Request{Run: "a1", Task: "1", Role: "dev", State: "doing"}
			selected, other := ContextFileName, MessagesFileName
			if first == prompt.FormatMessages {
				req.ContextFormat = prompt.FormatMessages
				req.Messages = []prompt.Message{{Role: prompt.RoleUser, Content: "Aufgabe 1", Kind: prompt.KindAuftrag}}
				selected, other = other, selected
			} else {
				req.ContextFormat = prompt.FormatMarkdown
				req.Context = "# Rolle: dev\n"
			}
			if _, err := p.ExecuteRun(runnerScript(t, reportScript), req, Human()); err != nil {
				t.Fatal(err)
			}
			dir, err := RunDir(p.Root, req.Run)
			if err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(filepath.Join(dir, selected))
			if err != nil {
				t.Fatal(err)
			}

			second := req
			if first == prompt.FormatMessages {
				second.ContextFormat = prompt.FormatMarkdown
				second.Context = "# Rolle: dev\n"
				second.Messages = nil
			} else {
				second.ContextFormat = prompt.FormatMessages
				second.Context = ""
				second.Messages = []prompt.Message{{Role: prompt.RoleUser, Content: "Aufgabe 1", Kind: prompt.KindAuftrag}}
			}
			if _, err := p.ExecuteRun(runnerScript(t, reportScript), second, Human()); err == nil {
				t.Fatal("Formatwechsel mit derselben Lauf-Kennung angenommen")
			} else if got := code(t, err); got != CodeConfigInvalid {
				t.Fatalf("Fehlercode = %s, erwartet %s", got, CodeConfigInvalid)
			}
			after, err := os.ReadFile(filepath.Join(dir, selected))
			if err != nil || string(after) != string(before) {
				t.Fatalf("altes Artefakt verändert: %q, %v", after, err)
			}
			if _, err := os.Stat(filepath.Join(dir, other)); !os.IsNotExist(err) {
				t.Fatalf("zweites Kontextartefakt entstanden: %v", err)
			}
			if n := len(events(t, p, event.TypeRunStarted)); n != 1 {
				t.Fatalf("%d run_started nach abgelehntem Wechsel", n)
			}
		})
	}
}

func TestLaufKennungIstEindeutigOhneVorhandenesArtefakt(t *testing.T) {
	for _, tc := range []struct {
		name           string
		context        string
		deleteArtifact bool
		deleteDir      bool
		secondFormat   string
	}{
		{name: "leerer Kontext und gleiches Format", context: "", secondFormat: prompt.FormatMarkdown},
		{name: "gelöschtes Artefakt", context: "# Rolle: dev\n", deleteArtifact: true, secondFormat: prompt.FormatMessages},
		{name: "gelöschtes Laufverzeichnis", context: "# Rolle: dev\n", deleteDir: true, secondFormat: prompt.FormatMessages},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := setup(t, "")
			if _, err := p.Create("1", "Probe", Human()); err != nil {
				t.Fatal(err)
			}
			req := runner.Request{Run: "b1", Task: "1", Role: "dev", State: "doing",
				Context: tc.context, ContextFormat: prompt.FormatMarkdown}
			if _, err := p.ExecuteRun(runnerScript(t, reportScript), req, Human()); err != nil {
				t.Fatal(err)
			}
			dir, err := RunDir(p.Root, req.Run)
			if err != nil {
				t.Fatal(err)
			}
			if tc.deleteDir {
				if err := os.RemoveAll(dir); err != nil {
					t.Fatal(err)
				}
			} else if tc.deleteArtifact {
				if err := os.Remove(filepath.Join(dir, ContextFileName)); err != nil {
					t.Fatal(err)
				}
			}
			second := req
			second.ContextFormat = tc.secondFormat
			if tc.secondFormat == prompt.FormatMessages {
				second.Context = ""
				second.Messages = []prompt.Message{{Role: prompt.RoleUser, Content: "Aufgabe 1", Kind: prompt.KindAuftrag}}
			}
			if _, err := p.ExecuteRun(runnerScript(t, reportScript), second, Human()); err == nil {
				t.Fatal("wiederverwendete Lauf-Kennung angenommen")
			} else if got := code(t, err); got != CodeConfigInvalid {
				t.Fatalf("Fehlercode = %s, erwartet %s", got, CodeConfigInvalid)
			}
			if tc.deleteDir {
				if _, err := os.Stat(dir); !os.IsNotExist(err) {
					t.Fatalf("Verzeichnis wurde trotz Log-Treffer neu angelegt: %v", err)
				}
			}
			if n := len(events(t, p, event.TypeRunStarted)); n != 1 {
				t.Fatalf("%d run_started nach Wiederverwendung", n)
			}
		})
	}
}

func TestLaufKennungIstBeiParallelstartEindeutig(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("1", "Probe", Human()); err != nil {
		t.Fatal(err)
	}
	spec := runnerScript(t, reportScript)
	req := runner.Request{Run: "c1", Task: "1", Role: "dev", State: "doing", Context: "# Rolle: dev\n"}
	start := make(chan struct{})
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			<-start
			_, err := p.ExecuteRun(spec, req, Human())
			results <- err
		}()
	}
	close(start)
	var succeeded, rejected int
	for i := 0; i < 2; i++ {
		err := <-results
		switch {
		case err == nil:
			succeeded++
		case code(t, err) == CodeConfigInvalid:
			rejected++
		default:
			t.Fatalf("unerwarteter Fehler: %v", err)
		}
	}
	if succeeded != 1 || rejected != 1 {
		t.Fatalf("Erfolge %d, Ablehnungen %d", succeeded, rejected)
	}
	if n := len(events(t, p, event.TypeRunStarted)); n != 1 {
		t.Fatalf("%d run_started nach parallelem Start", n)
	}
}

func TestLaufReservierungWirdVorRunStartedAufgeräumt(t *testing.T) {
	p := setup(t, "")
	pricingPath := p.Dir("pricing.json")
	validPricing, err := os.ReadFile(pricingPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pricingPath, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	req := runner.Request{Run: "e1", Task: "1", Role: "dev", State: "doing", Context: "# Rolle: dev\n"}
	if _, err := p.ExecuteRun(runnerScript(t, reportScript), req, Human()); err == nil {
		t.Fatal("kaputte Preistabelle wurde akzeptiert")
	}
	dir, err := RunDir(p.Root, req.Run)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("Reservierung nach Vorabfehler noch vorhanden: %v", err)
	}
	if n := len(events(t, p, event.TypeRunStarted)); n != 0 {
		t.Fatalf("%d run_started vor dem Fehler", n)
	}

	// Dieselbe Kennung ist nach dem Cleanup wieder frei; ein begonnener Lauf
	// hätte sie dagegen behalten müssen.
	if err := os.WriteFile(pricingPath, validPricing, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := p.ExecuteRun(runnerScript(t, reportScript), req, Human()); err != nil {
		t.Fatalf("Wiederholung nach Cleanup: %v", err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("Verzeichnis des begonnenen Laufs fehlt: %v", err)
	}
}

func isolatedDuplicateProject(t *testing.T) (*Project, runner.Spec) {
	t.Helper()
	p := setup(t, isoCfg)
	if err := os.MkdirAll(p.Dir("runners"), 0o755); err != nil {
		t.Fatal(err)
	}
	script := `printf '%s' '{"note":"ok"}'`
	if err := os.WriteFile(p.Dir("runners", "probe.sh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	gitProject(t, p)
	for _, id := range []string{"1", "2"} {
		if _, err := p.Create(id, "Isoliert "+id, Human()); err != nil {
			t.Fatal(err)
		}
	}
	return p, runner.Spec{Name: "probe", Command: "sh ${root}/.gewerk/runners/probe.sh", Timeout: time.Minute}
}

func TestDoppelteKennungVorIsolationAbgelehnt(t *testing.T) {
	p, spec := isolatedDuplicateProject(t)
	first := runner.Request{Run: "d1", Task: "1", Role: "dev", State: "a", Context: "# Rolle: dev\n"}
	if _, err := p.ExecuteRun(spec, first, Human()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(p.Root, ".worktrees", "1")); err != nil {
		t.Fatalf("erster Worktree fehlt: %v", err)
	}
	second := first
	second.Task = "2"
	if _, err := p.ExecuteRun(spec, second, Human()); err == nil {
		t.Fatal("doppelte Kennung wurde isoliert akzeptiert")
	} else if got := code(t, err); got != CodeConfigInvalid {
		t.Fatalf("Fehlercode = %s, erwartet %s", got, CodeConfigInvalid)
	}
	if _, err := os.Stat(filepath.Join(p.Root, ".worktrees", "2")); !os.IsNotExist(err) {
		t.Fatalf("zweiter Worktree trotz früher Ablehnung: %v", err)
	}
	cmd := exec.Command("git", "show-ref", "--verify", "--quiet", "refs/heads/task/2")
	cmd.Dir = p.Root
	if err := cmd.Run(); err == nil {
		t.Fatal("zweiter Branch trotz früher Ablehnung angelegt")
	}
	if n := len(events(t, p, event.TypeRunStarted)); n != 1 {
		t.Fatalf("%d run_started nach isoliertem Duplikat", n)
	}
}

func TestDoppelteKennungVorParallelerIsolationAbgelehnt(t *testing.T) {
	p, spec := isolatedDuplicateProject(t)
	requests := []runner.Request{
		{Run: "f1", Task: "1", Role: "dev", State: "a", Context: "# Rolle: dev\n"},
		{Run: "f1", Task: "2", Role: "dev", State: "a", Context: "# Rolle: dev\n"},
	}
	start := make(chan struct{})
	results := make(chan error, len(requests))
	for _, req := range requests {
		go func() {
			<-start
			_, err := p.ExecuteRun(spec, req, Human())
			results <- err
		}()
	}
	close(start)
	var succeeded, rejected int
	for range requests {
		err := <-results
		switch {
		case err == nil:
			succeeded++
		case code(t, err) == CodeConfigInvalid:
			rejected++
		default:
			t.Fatalf("unerwarteter Fehler: %v", err)
		}
	}
	if succeeded != 1 || rejected != 1 {
		t.Fatalf("Erfolge %d, Ablehnungen %d", succeeded, rejected)
	}
	var worktrees int
	for _, id := range []string{"1", "2"} {
		if _, err := os.Stat(filepath.Join(p.Root, ".worktrees", id)); err == nil {
			worktrees++
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	if worktrees != 1 {
		t.Fatalf("%d Worktrees nach parallelem Duplikat", worktrees)
	}
	if n := len(events(t, p, event.TypeRunStarted)); n != 1 {
		t.Fatalf("%d run_started nach paralleler Isolation", n)
	}
}

func TestLaufverzeichnisIstNichtInGit(t *testing.T) {
	p := setup(t, "")
	if _, err := execRun(t, p, reportScript); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(p.Root, ".gewerk", "runs", ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "*\n" {
		t.Fatalf(".gitignore %q", raw)
	}
}

func TestEntfernteGitignoreBleibtEntfernt(t *testing.T) {
	// Wer Verläufe in Git will, löscht die Datei; der nächste Lauf legt sie nicht neu an.
	p := setup(t, "")
	if _, err := execRun(t, p, reportScript); err != nil {
		t.Fatal(err)
	}
	gi := filepath.Join(p.Root, ".gewerk", "runs", ".gitignore")
	if err := os.Remove(gi); err != nil {
		t.Fatal(err)
	}
	if _, err := execRun(t, p, reportScript); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(gi); !os.IsNotExist(err) {
		t.Fatal(".gitignore wurde neu angelegt")
	}
}

func TestRunDirWeistFremdeKennungenAb(t *testing.T) {
	for _, bad := range []string{"", "../x", "a/b", "ABC", strings.Repeat("a", 65)} {
		if _, err := RunDir("/p", bad); err == nil {
			t.Errorf("%q angenommen", bad)
		}
	}
}

// TestLaufKenntDasVorgeseheneModell: das Modell kommt aus der Config, gewerk
// reicht es als GEWERK_MODEL durch und hält es im Log fest.
func TestLaufKenntDasVorgeseheneModell(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("1", "Probe", Human()); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "model")
	_, err := p.ExecuteRun(runnerScript(t, `printf '%s' "$GEWERK_MODEL" > `+out),
		runner.Request{Task: "1", Role: "dev", State: "doing", Context: "# Rolle: dev\n", Model: "m-rolle"},
		Actor{Name: "human"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(out)
	if err != nil || string(got) != "m-rolle" {
		t.Fatalf("GEWERK_MODEL = %q, %v", got, err)
	}
	started := events(t, p, "run_started")
	if len(started) != 1 || started[0].Attrs["model_planned"] != "m-rolle" {
		t.Fatalf("run_started: %+v", started)
	}
}

// TestSchleifenlaufVerwirftVeraltetenStart sichert die atomare Start-Prüfung
// in ExecuteRun: ein Schleifenlauf (Sprint gesetzt, kein Richter) wird unter
// der Zustands-Sperre nur gestartet, wenn die Aufgabe noch in req.State steht
// und die Rolle dort arbeitet. Andernfalls CODE_STATE_CHANGED ohne run_started.
func TestSchleifenlaufVerwirftVeraltetenStart(t *testing.T) {
	p := setup(t, `{
      "version": 1,
      "board": {"states": ["backlog", "doing", "review", "done"]},
      "transitions": [
        {"from": "backlog", "to": "doing", "assign": "dev"},
        {"from": "doing", "to": "review", "assign": "dev"},
        {"from": "review", "to": "done", "assign": "rev"}
      ],
      "runners": {"probe": {"run": "true"}},
      "roles": {
        "dev": {"runner": "probe", "commands": ["task.advance"]},
        "rev": {"runner": "probe", "commands": ["task.advance"]}
      }}`)
	if _, err := p.Create("1", "Race", Human()); err != nil {
		t.Fatal(err)
	}
	// Die Aufgabe steht in backlog, der Lauf erwartet doing.
	_, err := p.ExecuteRun(runnerScript(t, "true"), runner.Request{
		Task: "1", Role: "dev", State: "doing", Sprint: "s1",
	}, Human())
	if c := code(t, err); c != CodeStateChanged {
		t.Fatalf("Code = %s, erwartet %s (err=%v)", c, CodeStateChanged, err)
	}
	if n := len(events(t, p, event.TypeRunStarted)); n != 0 {
		t.Fatalf("%d run_started-Events, erwartet 0", n)
	}
	// Die Rolle arbeitet nicht in der Spalte: rev in backlog.
	_, err = p.ExecuteRun(runnerScript(t, "true"), runner.Request{
		Task: "1", Role: "rev", State: "backlog", Sprint: "s1",
	}, Human())
	if c := code(t, err); c != CodeStateChanged {
		t.Fatalf("Rollenprüfung: Code = %s, erwartet %s (err=%v)", c, CodeStateChanged, err)
	}
	if n := len(events(t, p, event.TypeRunStarted)); n != 0 {
		t.Fatalf("%d run_started-Events, erwartet 0", n)
	}
	// Ein gültiger Schleifenlauf startet weiterhin.
	res, err := p.ExecuteRun(runnerScript(t, reportScript), runner.Request{
		Task: "1", Role: "dev", State: "backlog", Sprint: "s1",
	}, Human())
	if err != nil {
		t.Fatalf("gültiger Schleifenlauf scheiterte: %v", err)
	}
	if res.Run == "" {
		t.Fatal("gültiger Schleifenlauf ohne Run-Kennung")
	}
	if n := len(events(t, p, event.TypeRunStarted)); n != 1 {
		t.Fatalf("%d run_started-Events, erwartet 1", n)
	}
}

// TestSchleifenlaufVerwirftBereitsGelieferteRolle sichert den Fanout-Stand in
// der atomaren Start-Prüfung: hat eine Perspektive schon geliefert (ihr
// Artefakt liegt vor), ist sie nicht mehr die arbeitetende Rolle — ein
// Schleifenlauf für sie wird ohne run_started verworfen.
func TestSchleifenlaufVerwirftBereitsGelieferteRolle(t *testing.T) {
	p := setup(t, `{
      "version": 1,
      "board": {"states": ["backlog", "review", "done"]},
      "transitions": [
        {"from": "backlog", "to": "review", "assign": "dev"},
        {"from": "review", "to": "done", "fanout": ["sec", "a11y"],
         "gates": [{"name": "quorum", "type": "quorum", "artifact": "review.${role}.md",
                    "require": "all", "blockOn": "any_reject", "reject": "ABGELEHNT"}]}
      ],
      "runners": {"probe": {"run": "true"}},
      "roles": {
        "dev": {"runner": "probe", "commands": ["task.advance"]},
        "sec": {"runner": "probe", "commands": ["task.advance"]},
        "a11y": {"runner": "probe", "commands": ["task.advance"]}
      }}`)
	if _, err := p.Create("1", "Fanout", Human()); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Move("1", "review", "", Human()); err != nil {
		t.Fatal(err)
	}
	dir := ArtifactDir(p.TasksDir(), "1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// a11y hat geliefert. Damit ist sec die arbeitetende Rolle.
	if err := os.WriteFile(filepath.Join(dir, "review.a11y.md"), []byte("fertig\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := p.ExecuteRun(runnerScript(t, reportScript), runner.Request{
		Task: "1", Role: "sec", State: "review", Sprint: "s1",
	}, Human())
	if err != nil {
		t.Fatalf("gültiger Fanout-Lauf scheiterte: %v", err)
	}
	if res.Run == "" {
		t.Fatal("gültiger Fanout-Lauf ohne Run-Kennung")
	}
	// sec liefert ebenfalls. Nun hat keine Perspektive offene Arbeit mehr;
	// ein weiterer Lauf für sec muss verworfen werden.
	if err := os.WriteFile(filepath.Join(dir, "review.sec.md"), []byte("fertig\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = p.ExecuteRun(runnerScript(t, "true"), runner.Request{
		Task: "1", Role: "sec", State: "review", Sprint: "s1",
	}, Human())
	if c := code(t, err); c != CodeStateChanged {
		t.Fatalf("Code = %s, erwartet %s (err=%v)", c, CodeStateChanged, err)
	}
	if n := len(events(t, p, event.TypeRunStarted)); n != 1 {
		t.Fatalf("%d run_started-Events, erwartet 1", n)
	}
}
