package runner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/prompt"
)

// script legt ein Runner-Skript an und liefert die Spec dazu.
func script(t *testing.T, body string) (Spec, string) {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "runner.sh")
	if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return Spec{Name: "probe", Command: "sh " + p, Timeout: 10 * time.Second}, dir
}

func req(dir string) Request {
	return Request{
		Task: "104", Role: "dev", State: "doing", Workspace: dir,
		Context: "# Rolle: dev\n", AllowedNext: []string{"review"},
		Artifacts: []Artifact{{Path: ".gewerk/tasks/104/umsetzung.md", For: "review"}},
	}
}

func TestBerichtWirdGelesen(t *testing.T) {
	spec, dir := script(t, `cat <<'EOF'
{"usage":[{"model":"claude-opus-5","provider":"anthropic",
  "input":100,"output":20,"cache_read":5,"cache_write":3,"reasoning":7}],
 "note":"fertig"}
EOF`)
	res, err := Run(spec, req(dir))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Report.Usage) != 1 {
		t.Fatalf("Usage = %+v", res.Report.Usage)
	}
	u := res.Report.Usage[0]
	if u.Input != 100 || u.CacheRead != 5 || u.Reasoning != 7 {
		t.Fatalf("Klassen falsch gelesen: %+v", u)
	}
	if res.Report.Note != "fertig" {
		t.Fatalf("Note = %q", res.Report.Note)
	}
}

// TestUmgebungUndStdin: der Adapter muss den Bezug greifen können, ohne JSON
// zu parsen — deshalb beides.
func TestUmgebungUndStdin(t *testing.T) {
	spec, dir := script(t, `
cat > eingabe.json
test "$GEWERK_TASK" = 104
test "$GEWERK_ROLE" = dev
test "$GEWERK_ALLOWED_NEXT" = review
test "$GEWERK_ARTIFACT" = ".gewerk/tasks/104/umsetzung.md"
test -f "$GEWERK_CONTEXT_FILE" 2>/dev/null || true
echo '{}'`)
	r := req(dir)
	r.ContextFile = filepath.Join(dir, "ctx.md")
	if _, err := Run(spec, r); err != nil {
		t.Fatalf("Umgebung unvollständig: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "eingabe.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"task":"104"`, `"context"`, `"allowed_next"`, `"artifacts"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("stdin ohne %s", want)
		}
	}
}

func TestMarkdownAnfrageBleibtOhneMessageFelder(t *testing.T) {
	spec, dir := script(t, `set -eu
test -z "$GEWERK_CONTEXT_FORMAT"
cat > eingabe.json
echo '{}'`)
	if _, err := Run(spec, req(dir)); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "eingabe.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["context"]; !ok {
		t.Fatalf("Markdown-context fehlt: %s", raw)
	}
	for _, name := range []string{"context_format", "messages"} {
		if _, ok := fields[name]; ok {
			t.Errorf("Standardrequest enthält neu %q: %s", name, raw)
		}
	}
	leer := req(dir)
	leer.Context = ""
	leerRaw, err := json.Marshal(leer)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(leerRaw), `"context":""`) {
		t.Fatalf("leerer Markdown-Kontext verlor sein altes Feld: %s", leerRaw)
	}
}

func TestKontextformenWerdenAbgelehnt(t *testing.T) {
	messages := []prompt.Message{{Role: prompt.RoleUser, Content: "Aufgabe 104", Kind: prompt.KindAuftrag}}
	basis := req(t.TempDir())
	doppelt := basis
	doppelt.ContextFormat = prompt.FormatMessages
	doppelt.Messages = messages
	leer := basis
	leer.ContextFormat = prompt.FormatMessages
	leer.Context = ""
	markdownMitMessages := basis
	markdownMitMessages.Messages = messages
	unbekannt := basis
	unbekannt.ContextFormat = "yaml"
	for _, tc := range []struct {
		name string
		req  Request
	}{
		{"markdown und messages", doppelt},
		{"messages ohne liste", leer},
		{"messages im markdown-pfad", markdownMitMessages},
		{"unbekanntes format", unbekannt},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.req.Validate(); err == nil {
				t.Fatal("ungültige Kontextform angenommen")
			}
			if _, err := json.Marshal(tc.req); err == nil {
				t.Fatal("ungültige Kontextform wurde serialisiert")
			}
		})
	}
}

func TestRunStartetNichtBeiUngültigerKontextform(t *testing.T) {
	spec, dir := script(t, "touch gestartet\necho '{}'")
	anfrage := req(dir)
	anfrage.ContextFormat = prompt.FormatMessages
	anfrage.Messages = []prompt.Message{{Role: prompt.RoleUser, Content: "Aufgabe", Kind: prompt.KindAuftrag}}
	if _, err := Run(spec, anfrage); err == nil {
		t.Fatal("doppelte Kontextform angenommen")
	}
	if _, err := os.Stat(filepath.Join(dir, "gestartet")); !os.IsNotExist(err) {
		t.Fatalf("Runner wurde trotz ungültiger Anfrage gestartet: %v", err)
	}
}

// TestExitcodeIstEinDefekt: anders als bei einem `cmd`-Gate fällt ein Runner
// kein Urteil. Ein Fehlschlag ist sein eigener, nicht der der Aufgabe.
func TestExitcodeIstEinDefekt(t *testing.T) {
	spec, dir := script(t, "echo kaputt >&2; exit 3")
	_, err := Run(spec, req(dir))
	if err == nil {
		t.Fatal("Exitcode 3 wurde nicht als Defekt gemeldet")
	}
	if !strings.Contains(err.Error(), "kaputt") {
		t.Fatalf("Fehler ohne Ausgabe des Runners: %v", err)
	}
}

func TestUnlesbarerBericht(t *testing.T) {
	spec, dir := script(t, "echo 'kein json'")
	if _, err := Run(spec, req(dir)); err == nil {
		t.Fatal("unlesbare Ausgabe angenommen")
	}
}

// TestBerichtIstFreiwillig: nicht jeder Adapter kann Nutzungsdaten liefern.
// Der Lauf gilt trotzdem als geschehen.
func TestBerichtIstFreiwillig(t *testing.T) {
	spec, dir := script(t, "true")
	res, err := Run(spec, req(dir))
	if err != nil {
		t.Fatalf("Runner ohne Bericht abgelehnt: %v", err)
	}
	if len(res.Report.Usage) != 0 {
		t.Fatal("Usage aus dem Nichts")
	}
}

func TestTimeout(t *testing.T) {
	spec, dir := script(t, "sleep 30")
	spec.Timeout = 100 * time.Millisecond
	if _, err := Run(spec, req(dir)); err == nil || !strings.Contains(err.Error(), "abgebrochen") {
		t.Fatalf("Fehler = %v", err)
	}
}

// --- Pi-Adapter ---

// piStream ist ein aufgezeichneter Ausschnitt aus `pi --mode json`.
const piStream = `{"type":"session","version":3,"id":"abc","cwd":"/x"}
{"type":"agent_start"}
{"type":"turn_start"}
{"type":"message_update","usage":{"input":10,"output":1},"assistantMessageEvent":{"type":"text_delta","contentIndex":0,"delta":"Hallo"}}
{"type":"message_end","message":{"role":"assistant","provider":"anthropic","model":"claude-opus-5","usage":{"input":4210,"output":880,"cacheRead":18400,"cacheWrite":2100,"cacheWrite1h":600,"reasoning":310,"totalTokens":25890,"cost":{"input":0.31,"output":0.07,"cacheRead":0.04,"cacheWrite":0.0,"total":0.42}},"stopReason":"tool_use"}}
{"type":"compaction_start"}
{"type":"compaction_end"}
{"type":"message_end","message":{"role":"assistant","provider":"anthropic","model":"claude-opus-5","responseModel":"claude-opus-5","usage":{"input":900,"output":120,"cacheRead":21000,"cacheWrite":0,"totalTokens":22020},"stopReason":"end_turn"}}
{"type":"agent_end","messages":[]}
`

// TestPiJeNachrichtEinAufruf: das kumulative `usage` an `message_update` darf
// nicht genommen werden — es addiert sich über die Nachrichten auf. Gezählt
// wird die abgeschlossene Nachricht, die ihre eigene Nutzung trägt.
func TestPiJeNachrichtEinAufruf(t *testing.T) {
	rep, err := ParsePi(strings.NewReader(piStream), "104")
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Usage) != 2 {
		t.Fatalf("%d Aufrufe, erwartet 2: %+v", len(rep.Usage), rep.Usage)
	}
	a := rep.Usage[0]
	if a.Input != 4210 || a.Output != 880 || a.CacheRead != 18400 || a.CacheWrite != 2100 {
		t.Fatalf("Klassen falsch: %+v", a)
	}
	// Teilmengen werden getrennt geführt, nicht addiert.
	if a.Reasoning != 310 || a.CacheWrite1h != 600 {
		t.Fatalf("Teilmengen falsch: %+v", a)
	}
	if a.Model != "claude-opus-5" || a.Provider != "anthropic" {
		t.Fatalf("Herkunft falsch: %+v", a)
	}
	if len(a.Tasks) != 1 || a.Tasks[0] != "104" {
		t.Fatalf("Zuordnung fehlt: %+v", a.Tasks)
	}
}

func TestPiCompaction(t *testing.T) {
	rep, err := ParsePi(strings.NewReader(piStream), "104")
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Compactions) != 1 {
		t.Fatalf("%d Compactions, erwartet 1", len(rep.Compactions))
	}
}

// TestPiKostenAlsGegenprobe: §4.5 verbietet, *nur* einen Dollarbetrag zu
// speichern — nicht, ihn zusätzlich zu führen. Der gemeldete Betrag wird
// deshalb behalten, aber in Mikroeinheiten als ganze Zahl: das Log ist
// git-diffbar gedacht, und eine Kommazahl kann auf zwei Rechnern verschieden
// gerendert werden.
func TestPiKostenAlsGegenprobe(t *testing.T) {
	rep, err := ParsePi(strings.NewReader(piStream), "104")
	if err != nil {
		t.Fatal(err)
	}
	c := rep.Usage[0].Cost
	if c == nil {
		t.Fatal("kein gemeldeter Betrag übernommen")
	}
	// 0.31 USD auf Eingabe -> 310000 Mikroeinheiten.
	if c.Input != 310000 || c.CacheRead != 40000 || c.Total != 420000 {
		t.Fatalf("Beträge = %+v", c)
	}
	if c.Currency != "USD" {
		t.Fatalf("Währung = %q", c.Currency)
	}
	// Die Token bleiben unabhängig davon die verbindliche Angabe.
	if rep.Usage[0].Input != 4210 {
		t.Fatalf("Token verloren: %+v", rep.Usage[0])
	}
	// Und nirgends eine Kommazahl.
	if blob := dump(t, rep); strings.Contains(blob, "0.42") || strings.Contains(blob, "0.31") {
		t.Fatalf("Betrag als Kommazahl im Bericht: %s", blob)
	}
}

// TestPiOhneKosten: meldet der Anbieter nichts, wird auch nichts erfunden.
func TestPiOhneKosten(t *testing.T) {
	s := `{"type":"message_end","message":{"role":"assistant","provider":"p","model":"m","usage":{"input":10,"output":2}}}` + "\n"
	rep, err := ParsePi(strings.NewReader(s), "104")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Usage[0].Cost != nil {
		t.Fatalf("Betrag aus dem Nichts: %+v", rep.Usage[0].Cost)
	}
}

// TestPiUeberlebtSchrott: eine kaputte Zeile im Strom darf den ganzen Bericht
// nicht verwerfen — der Lauf hat stattgefunden.
func TestPiUeberlebtSchrott(t *testing.T) {
	mixed := "nicht json\n{kaputt\n" + piStream
	rep, err := ParsePi(strings.NewReader(mixed), "104")
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Usage) != 2 {
		t.Fatalf("%d Aufrufe nach beschädigten Zeilen", len(rep.Usage))
	}
}

func TestPiIgnoriertNichtAssistant(t *testing.T) {
	s := `{"type":"message_end","message":{"role":"user","usage":{"input":5}}}` + "\n"
	rep, err := ParsePi(strings.NewReader(s), "104")
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Usage) != 0 {
		t.Fatalf("Nutzerbeitrag als Provider-Aufruf gezählt: %+v", rep.Usage)
	}
}

func dump(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// TestPiFehlerTrotzExitcodeNull ist der Fall, den erst der erste echte Lauf
// zeigte: Pi endet mit null, weil aus *seiner* Sicht alles lief — der
// Modellaufruf aber scheiterte. Der Fehler steht in stopReason und
// errorMessage der Nachricht.
//
// Ohne diese Erkennung sähe ein gescheiterter Lauf im Log aus wie einer, der
// stattfand und nichts verbraucht hat. Beides ist im Log dieselbe Zeile, und
// genau das ist die schlechteste Sorte Fehler.
func TestPiFehlerTrotzExitcodeNull(t *testing.T) {
	stream := `{"type":"agent_start"}
{"type":"message_end","message":{"role":"assistant","provider":"anthropic","model":"claude-haiku-4-5","usage":{"input":0,"output":0,"cacheRead":0,"cacheWrite":0},"stopReason":"error","errorMessage":"400 invalid_request_error: Third-party apps now draw from your extra usage"}}
{"type":"agent_end"}
`
	rep, err := ParsePi(strings.NewReader(stream), "104")
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Errors) != 1 {
		t.Fatalf("Fehler = %v — ein gescheiterter Modellaufruf blieb unbemerkt", rep.Errors)
	}
	if !strings.Contains(rep.Errors[0], "extra usage") {
		t.Fatalf("die Meldung des Anbieters ging verloren: %q", rep.Errors[0])
	}
}

// TestPiFehlerOhneMeldung: auch ohne Text muss der Fehlschlag auffallen.
func TestPiFehlerOhneMeldung(t *testing.T) {
	stream := `{"type":"message_end","message":{"role":"assistant","stopReason":"error"}}` + "\n"
	rep, err := ParsePi(strings.NewReader(stream), "104")
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Errors) != 1 {
		t.Fatalf("Fehler = %v", rep.Errors)
	}
}

// TestPiOhneFehlerMeldetKeinen: ein gelungener Lauf darf nicht als
// gescheitert gelten.
func TestPiOhneFehlerMeldetKeinen(t *testing.T) {
	rep, err := ParsePi(strings.NewReader(piStream), "104")
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Errors) != 0 {
		t.Fatalf("Fehler aus dem Nichts: %v", rep.Errors)
	}
}

// TestAbschnitteStehenInDerUmgebung: ohne sie kann ein Agent die Bedingung des
// Artefakt-Gates nicht erfüllen — er erfährt erst am abgelehnten Übergang,
// dass eine Überschrift verlangt war. Genau das ist beim ersten Lauf mit einem
// echten Modell passiert: die Datei wurde geschrieben, die Überschrift fehlte.
func TestAbschnitteStehenInDerUmgebung(t *testing.T) {
	spec, dir := script(t, `
test "$GEWERK_ARTIFACT" = ".gewerk/tasks/104/umsetzung.md"
test "$GEWERK_ARTIFACT_SECTIONS" = "Umsetzungsnotiz, Offene Punkte"
echo '{}'`)
	r := req(dir)
	r.Artifacts = []Artifact{{
		Path:     ".gewerk/tasks/104/umsetzung.md",
		Sections: []string{"Umsetzungsnotiz", "Offene Punkte"},
		For:      "review",
	}}
	if _, err := Run(spec, r); err != nil {
		t.Fatalf("Abschnitte fehlen in der Umgebung: %v", err)
	}
}

// TestOhneArtefaktKeineAbschnitte: verlangt die Kante nichts, steht auch
// nichts in der Umgebung.
func TestOhneArtefaktKeineAbschnitte(t *testing.T) {
	spec, dir := script(t, `
test -z "$GEWERK_ARTIFACT"
test -z "$GEWERK_ARTIFACT_SECTIONS"
echo '{}'`)
	r := req(dir)
	r.Artifacts = nil
	if _, err := Run(spec, r); err != nil {
		t.Fatalf("leere Angaben nicht leer: %v", err)
	}
}

func TestRunnerKenntLaufverzeichnis(t *testing.T) {
	spec, dir := script(t, `printf '%s|%s' "$GEWERK_RUN_DIR" "$GEWERK_TRANSCRIPT" > "$GEWERK_RUN_DIR/env"`)
	r := req(dir)
	r.RunDir = dir
	r.Transcript = filepath.Join(dir, "transcript.jsonl")
	if _, err := Run(spec, r); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "env"))
	if string(raw) != dir+"|"+r.Transcript {
		t.Fatalf("env %q", raw)
	}
}

// piChatStream: ein kurzer Lauf mit Werkzeugaufruf, der scheitert.
const piChatStream = `{"type":"message_end","message":{"role":"user","content":"Lege Redis an","timestamp":1788000000000}}
{"type":"message_end","message":{"role":"assistant","api":"anthropic-messages","provider":"anthropic","model":"claude-sonnet-5-5","content":[{"type":"text","text":"Ich schreibe die Datei."},{"type":"toolCall","id":"c1","name":"write","arguments":{"path":"infra/redis.tf"}}],"usage":{"input":10,"output":5},"stopReason":"tool_use","timestamp":1788000001000}}
{"type":"message_end","message":{"role":"toolResult","toolCallId":"c1","toolName":"write","content":[{"type":"text","text":"blockiert: deny role.backend"}],"isError":true,"timestamp":1788000002000}}
{"type":"message_end","message":{"role":"assistant","api":"anthropic-messages","provider":"anthropic","model":"claude-sonnet-5-5","content":[{"type":"text","text":"Das ging nicht."}],"usage":{"input":20,"output":6},"stopReason":"end_turn","timestamp":1788000003000}}
`

func TestPiVerlauf(t *testing.T) {
	rep, es, err := ParsePiAll(strings.NewReader(piChatStream), "108")
	if err != nil {
		t.Fatal(err)
	}
	kinds := []string{}
	for _, e := range es {
		kinds = append(kinds, e.Kind)
	}
	want := []string{"message", "message", "tool_call", "tool_result", "message"}
	if !reflect.DeepEqual(kinds, want) {
		t.Fatalf("%v", kinds)
	}
	if es[2].Tool != "write" || es[2].CallID != "c1" || es[2].API != "anthropic-messages" || es[2].Model != "claude-sonnet-5-5" {
		t.Fatalf("%+v", es[2])
	}
	if string(es[2].Input) != `{"path":"infra/redis.tf"}` {
		t.Fatalf("Input = %s", es[2].Input)
	}
	if !es[3].Error || !strings.Contains(es[3].Text, "deny role.backend") || es[3].CallID != "c1" {
		t.Fatalf("%+v", es[3])
	}
	if es[0].Role != "user" || es[0].Text != "Lege Redis an" || es[0].At == "" {
		t.Fatalf("%+v", es[0])
	}
	if len(rep.Usage) != 2 || rep.Usage[0].API != "anthropic-messages" {
		t.Fatalf("%+v", rep.Usage)
	}
}

func TestPiVerlaufDenkenUndTeile(t *testing.T) {
	in := `{"type":"message_end","message":{"role":"user","content":[{"type":"text","text":"a"},{"type":"image"},{"type":"text","text":"b"}]}}
{"type":"message_end","message":{"role":"assistant","content":[{"type":"thinking","thinking":"hm"},{"type":"text","text":"ok"}],"usage":{}}}
`
	_, es, err := ParsePiAll(strings.NewReader(in), "1")
	if err != nil {
		t.Fatal(err)
	}
	if len(es) != 3 || es[0].Text != "a\nb" || es[1].Kind != "thinking" || es[1].Text != "hm" || es[2].Text != "ok" {
		t.Fatalf("%+v", es)
	}
}

func TestPiVerlaufFehlerNachricht(t *testing.T) {
	in := `{"type":"message_end","message":{"role":"assistant","api":"anthropic-messages","provider":"anthropic","model":"m","content":[],"usage":{},"stopReason":"error","errorMessage":"429 Drosselung"}}
{"type":"message_end","message":{"role":"assistant","model":"m","content":[],"usage":{},"stopReason":"error"}}
`
	_, es, err := ParsePiAll(strings.NewReader(in), "1")
	if err != nil {
		t.Fatal(err)
	}
	if len(es) != 2 {
		t.Fatalf("%+v", es)
	}
	e := es[0]
	if e.Kind != "message" || e.Role != "assistant" || !e.Error || e.Text != "429 Drosselung" ||
		e.Model != "m" || e.Provider != "anthropic" || e.API != "anthropic-messages" {
		t.Fatalf("%+v", e)
	}
	if es[1].Text != "Modellaufruf gescheitert, ohne Angabe" || !es[1].Error {
		t.Fatalf("%+v", es[1])
	}
}
