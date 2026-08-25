package engine

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/easyt1ger/gewerk/internal/event"
	"github.com/easyt1ger/gewerk/internal/runner"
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

const report = `{"usage":[{"model":"claude-opus-5","provider":"anthropic",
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

// TestKontextdateiVerschwindet: der Kontext liegt außerhalb des Projekts und
// wird nicht zurückgelassen. Rekonstruierbar ist er ohnehin, weil das Rendern
// rein ist (Invariante 4).
func TestKontextdateiVerschwindet(t *testing.T) {
	p := setup(t, "")
	if _, err := p.Create("1", "Probe", Human()); err != nil {
		t.Fatal(err)
	}
	res, err := execRun(t, p, `printf '{"note":"%s"}' "$GEWERK_CONTEXT_FILE"`)
	if err != nil {
		t.Fatal(err)
	}
	if res.Note == "" {
		t.Fatal("kein Pfad gemeldet")
	}
	if _, err := os.Stat(res.Note); err == nil {
		t.Fatalf("Kontextdatei %s liegt noch herum", res.Note)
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
