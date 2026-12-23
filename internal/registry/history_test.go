package registry

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/config"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/pricing"
	"github.com/meander-ai/gewerk/internal/runner"
	"github.com/meander-ai/gewerk/internal/scaffold"
	"github.com/meander-ai/gewerk/internal/task"
)

const histReport = `{"usage":[{"model":"m-benutzt","provider":"p","api":"a1","input":10,"output":5}]}`

// histOpen legt ein Projekt mit der Aufgabe 1 an.
func histOpen(t *testing.T) *Ctx {
	t.Helper()
	root := t.TempDir()
	if _, err := scaffold.Init(root); err != nil {
		t.Fatal(err)
	}
	p, err := engine.Open(root, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Create("1", "Probe", engine.Human()); err != nil {
		t.Fatal(err)
	}
	return &Ctx{Root: root, Project: p, Actor: engine.Human(), Now: time.Now}
}

// histRun lässt ein Shell-Skript als Runner über die Aufgabe laufen.
func histRun(t *testing.T, c *Ctx, task, id, model, body string) error {
	t.Helper()
	script := filepath.Join(t.TempDir(), "r.sh")
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := c.Project.ExecuteRun(runner.Spec{Name: "probe", Command: "sh " + script, Timeout: 10 * time.Second},
		runner.Request{Run: id, Task: task, Role: "dev", State: c.Project.Config.Board.Start,
			Context: "# Rolle: dev\n", Model: model}, engine.Human())
	return err
}

// histOK ist ein Runner, der einen Bericht ausgibt und einen Verlauf schreibt.
const histOK = "printf '%s\\n' '{\"kind\":\"message\",\"role\":\"user\",\"text\":\"hallo\"}' > \"$GEWERK_TRANSCRIPT\"\n" +
	"printf '%s' '" + histReport + "'\n"

// histProject legt eine Aufgabe an, lässt einen Lauf über sie laufen und
// zieht sie weiter. Der Lauf meldet ein anderes Modell als vorgesehen.
func histProject(t *testing.T) (*Ctx, string) {
	t.Helper()
	c := histOpen(t)
	if err := histRun(t, c, "1", "a1", "m-vorgesehen", histOK); err != nil {
		t.Fatal(err)
	}
	next := c.Project.Config.AllowedNext(c.Project.Config.Board.Start)
	if len(next) == 0 {
		t.Fatal("kein Zug möglich")
	}
	if _, err := c.Project.Move("1", next[0], "", engine.Human()); err != nil {
		t.Fatal(err)
	}
	return c, "a1"
}

func runShowOf(t *testing.T, c *Ctx, run string) *RunView {
	t.Helper()
	v, err := runShow(c, run)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestHistoryFasstDenLaufZusammen(t *testing.T) {
	c, _ := histProject(t)
	h, err := taskHistory(c, "1")
	if err != nil {
		t.Fatal(err)
	}
	kinds := []string{}
	for _, e := range h.Entries {
		kinds = append(kinds, e.Kind)
	}
	if !reflect.DeepEqual(kinds, []string{"created", "run", "moved"}) {
		t.Fatal(kinds)
	}
	if h.Entries[1].Run == "" || h.Entries[1].Failed {
		t.Fatalf("%+v", h.Entries[1])
	}
}

func TestRunShowZeigtModellKontextUndChat(t *testing.T) {
	c, run := histProject(t)
	v := runShowOf(t, c, run)
	if v.Planned.Model != "m-vorgesehen" || len(v.Calls) != 1 || v.Calls[0].Model != "m-benutzt" || v.Calls[0].API != "a1" {
		t.Fatalf("%+v", v)
	}
	if !reflect.DeepEqual(v.Mismatch, []string{"m-benutzt"}) {
		t.Fatal(v.Mismatch)
	}
	if v.ContextState != "ok" || v.TranscriptState != "ok" || len(v.Transcript) == 0 || !v.OK {
		t.Fatalf("%+v", v)
	}
	if v.Context != "# Rolle: dev\n" || v.Task != "1" || v.Role != "dev" {
		t.Fatalf("%+v", v)
	}
}

func TestRunShowAlterLauf(t *testing.T) {
	c, run := histProject(t)
	dir, _ := engine.RunDir(c.Root, run)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	v := runShowOf(t, c, run)
	if v.ContextState != "fehlt" || v.TranscriptState != "fehlt" {
		t.Fatalf("%+v", v)
	}
}

func TestRunShowVeraenderterKontext(t *testing.T) {
	c, run := histProject(t)
	dir, _ := engine.RunDir(c.Root, run)
	if err := os.WriteFile(filepath.Join(dir, engine.ContextFileName), []byte("anders"), 0o644); err != nil {
		t.Fatal(err)
	}
	if v := runShowOf(t, c, run); v.ContextState != "verändert" {
		t.Fatal(v.ContextState)
	}
}

func TestRunShowUnbekannterLauf(t *testing.T) {
	c, _ := histProject(t)
	if _, err := runShow(c, "abcdef"); err == nil || !strings.Contains(err.Error(), "nicht im Log") {
		t.Fatal(err)
	}
}

func TestRunShowFremdeKennung(t *testing.T) {
	c, _ := histProject(t)
	if _, err := runShow(c, "../config"); err == nil || !strings.Contains(err.Error(), "ungültige Lauf-Kennung") {
		t.Fatal(err)
	}
}

func TestRunShowZeigtAblehnungenDesKaefigs(t *testing.T) {
	c, run := histProject(t)
	c.Project.LogDenied(&engine.Verdict{Tool: "write", Path: "infra/redis.tf", Role: "dev", Task: "1",
		Reasons: []string{"deny role.dev"}}, run)
	v := runShowOf(t, c, run)
	if len(v.Denied) != 1 || v.Denied[0].Path != "infra/redis.tf" {
		t.Fatal(v.Denied)
	}
	h, _ := taskHistory(c, "1")
	last := h.Entries[len(h.Entries)-1]
	if last.Kind != "denied" || !last.Failed || last.Run != run {
		t.Fatalf("%+v", last)
	}
}

func TestRunShowAbgeschnittenerVerlauf(t *testing.T) {
	c := histOpen(t)
	body := "printf '%s\\n' '{\"kind\":\"message\",\"role\":\"user\",\"text\":\"hallo\"}' > \"$GEWERK_TRANSCRIPT\"\n" +
		"printf '{\"kind\":\"mess' >> \"$GEWERK_TRANSCRIPT\"\n" +
		"printf '%s' '" + histReport + "'\n"
	if err := histRun(t, c, "1", "b1", "", body); err != nil {
		t.Fatal(err)
	}
	v := runShowOf(t, c, "b1")
	if v.TranscriptState != "unvollständig" || len(v.Transcript) != 1 {
		t.Fatalf("%s %+v", v.TranscriptState, v.Transcript)
	}
}

func TestRunShowVerlaufIstEinVerzeichnis(t *testing.T) {
	c, run := histProject(t)
	dir, _ := engine.RunDir(c.Root, run)
	tp := filepath.Join(dir, engine.TranscriptFileName)
	if err := os.Remove(tp); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(tp, 0o755); err != nil {
		t.Fatal(err)
	}
	v, err := runShow(c, run)
	if err != nil {
		t.Fatalf("Lesefehler darf den Lauf nicht kosten: %v", err)
	}
	if v.TranscriptState != "unvollständig" {
		t.Fatal(v.TranscriptState)
	}
}

func TestHistoryGescheiterterLauf(t *testing.T) {
	c := histOpen(t)
	if err := histRun(t, c, "1", "c1", "", "echo kaputt >&2\nexit 3\n"); err == nil {
		t.Fatal("Fehler erwartet")
	}
	h, _ := taskHistory(c, "1")
	var runs []HistoryEntry
	for _, e := range h.Entries {
		if e.Kind == "run" {
			runs = append(runs, e)
		}
	}
	v := runShowOf(t, c, "c1")
	if len(runs) != 1 || !runs[0].Failed || v.Error == "" ||
		!strings.Contains(runs[0].Summary, firstLineOf(v.Error)) {
		t.Fatalf("%+v / %q", runs, v.Error)
	}
}

func TestHistoryZweiLaeufeUndFremdeAufgabe(t *testing.T) {
	c := histOpen(t)
	if _, err := c.Project.Create("2", "Fremd", engine.Human()); err != nil {
		t.Fatal(err)
	}
	for _, r := range []struct{ task, id string }{{"1", "d1"}, {"2", "d9"}, {"1", "d2"}} {
		if err := histRun(t, c, r.task, r.id, "", histOK); err != nil {
			t.Fatal(err)
		}
	}
	h, _ := taskHistory(c, "1")
	var ids []string
	for _, e := range h.Entries {
		if e.Kind == "run" {
			ids = append(ids, e.Run)
		}
	}
	if !reflect.DeepEqual(ids, []string{"d1", "d2"}) || len(h.Entries) != 3 {
		t.Fatalf("%v %+v", ids, h.Entries)
	}
}

func TestRunShowPlanEbeneAusDerConfig(t *testing.T) {
	c := histOpen(t)
	if c.Project.Config.Roles == nil {
		c.Project.Config.Roles = map[string]config.Role{}
	}
	r := c.Project.Config.Roles["dev"]
	r.Model = "m-rolle"
	c.Project.Config.Roles["dev"] = r
	if err := histRun(t, c, "1", "e1", "m-rolle", histOK); err != nil {
		t.Fatal(err)
	}
	if err := histRun(t, c, "1", "e2", "m-alt", histOK); err != nil {
		t.Fatal(err)
	}
	if v := runShowOf(t, c, "e1"); v.Planned.Model != "m-rolle" || v.Planned.Level != config.LevelRole || v.Planned.From != "dev" {
		t.Fatalf("%+v", v.Planned)
	}
	// Die Config hat sich seither geändert: Ebene und Herkunft bleiben leer.
	if v := runShowOf(t, c, "e2"); v.Planned.Model != "m-alt" || v.Planned.Level != "" || v.Planned.From != "" {
		t.Fatalf("%+v", v.Planned)
	}
}

// TestRunVerdrahtetModellDerAufgabe prüft die Kette doRun → ModelFor → Log und
// run.show → ModelFor: `model` im Frontmatter der Aufgabe wird als geplant
// geschrieben und als Ebene "aufgabe" zurückgerechnet.
func TestRunVerdrahtetModellDerAufgabe(t *testing.T) {
	c := histOpen(t)
	tk, err := task.Find(c.Project.TasksDir(), "1")
	if err != nil {
		t.Fatal(err)
	}
	tk.Model = "m-aufgabe"
	if err := tk.Save(); err != nil {
		t.Fatal(err)
	}
	// Die Rolle dev läuft über ein Shell-Skript, damit doRun kein echtes
	// Agenten-Binary braucht; der Bericht nennt dasselbe Modell.
	report := `{"usage":[{"model":"m-aufgabe","provider":"p","api":"a1","input":10,"output":5}]}`
	body := "printf '%s\\n' '{\"kind\":\"message\",\"role\":\"user\",\"text\":\"hallo\"}' > \"$GEWERK_TRANSCRIPT\"\n" +
		"printf '%s' '" + report + "'\n"
	script := filepath.Join(t.TempDir(), "r.sh")
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	if c.Project.Config.Runners == nil {
		c.Project.Config.Runners = map[string]config.Runner{}
	}
	c.Project.Config.Runners["probe"] = config.Runner{Run: "sh " + script}
	if c.Project.Config.Roles == nil {
		c.Project.Config.Roles = map[string]config.Role{}
	}
	r := c.Project.Config.Roles["dev"]
	r.Runner = "probe"
	r.Commands = []string{"next"}
	c.Project.Config.Roles["dev"] = r

	cmd, _ := Lookup("run")
	if _, err := cmd.Effect(c, Args{"task": "1", "role": "dev"}); err != nil {
		t.Fatal(err)
	}
	evs := allEvents(t, c)
	var started *event.Event
	for i := range evs {
		if evs[i].Type == event.TypeRunStarted {
			started = &evs[i]
		}
	}
	if started == nil {
		t.Fatal("kein run_started im Log")
	}
	if got := attrStr(*started, "model_planned"); got != "m-aufgabe" {
		t.Fatalf("model_planned = %q, erwartet m-aufgabe von der Aufgabe", got)
	}
	var runID string
	for _, rel := range started.Rel {
		if rel.Qualifier == "subject" && strings.HasPrefix(rel.Object, "run-") {
			runID = strings.TrimPrefix(rel.Object, "run-")
		}
	}
	if runID == "" {
		t.Fatalf("keine Run-ID im Event: %+v", started.Rel)
	}
	v := runShowOf(t, c, runID)
	if v.Planned.Model != "m-aufgabe" || v.Planned.Level != config.LevelTask {
		t.Fatalf("geplant: %+v", v.Planned)
	}
	if len(v.Mismatch) != 0 {
		t.Fatalf("Abweichung obwohl dasselbe Modell: %+v", v.Mismatch)
	}
}

func TestRunShowKostenUnbekanntOhnePreissatz(t *testing.T) {
	c, run := histProject(t)
	// Ohne Preistabelle ist nichts bekannt.
	if v := runShowOf(t, c, run); v.CostKnown {
		t.Fatalf("%+v", v)
	}
	tbl := `{"version":"t","currency":"EUR","per":1000000,"models":{"m-anders":{"input":1,"output":1}}}`
	if err := os.WriteFile(pricing.Path(c.Root), []byte(tbl), 0o644); err != nil {
		t.Fatal(err)
	}
	if v := runShowOf(t, c, run); v.CostKnown {
		t.Fatalf("Modell ohne Satz: %+v", v)
	}
	tbl = `{"version":"t","currency":"EUR","per":1000000,"models":{"m-benutzt":{"input":1,"output":1}}}`
	if err := os.WriteFile(pricing.Path(c.Root), []byte(tbl), 0o644); err != nil {
		t.Fatal(err)
	}
	if v := runShowOf(t, c, run); !v.CostKnown || v.Cost <= 0 {
		t.Fatalf("mit Satz: %+v", v)
	}
}

// Ein Lauf ohne run_finished (Absturz, noch aktiv): OK=false, Finished leer;
// in der Zeitleiste nicht Failed, aber als offen gekennzeichnet.
func TestLaufOhneEndeWirdAngezeigt(t *testing.T) {
	c := histOpen(t)
	_, err := c.Project.Events.Append(event.TypeRunStarted,
		map[string]any{"role": "dev", "state": "doing", "runner": "probe", "actor": "human"},
		[]event.Rel{{Object: event.RunObj("f1"), Qualifier: "subject"},
			{Object: event.TaskObj("1"), Qualifier: "works_on"},
			{Object: event.RoleObj("dev"), Qualifier: "acting_as"}})
	if err != nil {
		t.Fatal(err)
	}
	v := runShowOf(t, c, "f1")
	if v.OK || v.Finished != "" || v.Started == "" {
		t.Fatalf("%+v", v)
	}
	h, _ := taskHistory(c, "1")
	e := h.Entries[len(h.Entries)-1]
	if e.Kind != "run" || e.Failed || !strings.Contains(e.Summary, "unterbrochen") {
		t.Fatalf("%+v", e)
	}
}

// histBericht ist ein Runner, der genau einen Aufruf von Anbieter und Modell meldet.
func histBericht(provider, model string) string {
	return "printf '%s' '{\"usage\":[{\"model\":\"" + model + "\",\"provider\":\"" + provider + "\",\"api\":\"a\",\"input\":1,\"output\":1}]}'\n"
}

// TestMismatchKenntBeideSchreibweisen: `model` steht in der Config so, wie pi.sh
// es erwartet (`anbieter/modell`); Pi meldet Anbieter und Modell getrennt.
func TestMismatchKenntBeideSchreibweisen(t *testing.T) {
	for _, tc := range []struct {
		name, planned, provider, model string
		mismatch                       []string
	}{
		{"anbieter/modell stimmt", "anthropic/m1", "anthropic", "m1", nil},
		{"nur modell stimmt", "m1", "anthropic", "m1", nil},
		{"anderes modell", "anthropic/m1", "anthropic", "m2", []string{"m2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := histOpen(t)
			if err := histRun(t, c, "1", "a1", tc.planned, histBericht(tc.provider, tc.model)); err != nil {
				t.Fatal(err)
			}
			v := runShowOf(t, c, "a1")
			if len(v.Mismatch) != len(tc.mismatch) || (len(tc.mismatch) > 0 && !reflect.DeepEqual(v.Mismatch, tc.mismatch)) {
				t.Fatalf("Mismatch = %v, will %v", v.Mismatch, tc.mismatch)
			}
		})
	}
}

// TestLaufdateienSindNurFuerDenNutzer: Verlauf und Kontext können Befunde und
// Pfade enthalten, die nicht jeder im System lesen soll.
func TestLaufdateienSindNurFuerDenNutzer(t *testing.T) {
	c, run := histProject(t)
	dir := filepath.Join(c.Root, ".gewerk", "runs", run)
	st, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o700 {
		t.Errorf("Laufverzeichnis = %o, erwartet 700", st.Mode().Perm())
	}
	st, err = os.Stat(filepath.Join(dir, engine.ContextFileName))
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("prompt.md = %o, erwartet 600", st.Mode().Perm())
	}
	tp := filepath.Join(t.TempDir(), "t.jsonl")
	if err := writeTranscript(tp, nil); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(tp); st.Mode().Perm() != 0o600 {
		t.Errorf("Verlauf = %o, erwartet 600", st.Mode().Perm())
	}
}

// TestRunShowNenntDieWaehrung: ein Betrag ohne Währung ist keine Auskunft.
func TestRunShowNenntDieWaehrung(t *testing.T) {
	c, run := histProject(t)
	tbl := `{"version":"t","currency":"EUR","per":1000000,"models":{"m-benutzt":{"input":1,"output":1}}}`
	if err := os.WriteFile(pricing.Path(c.Root), []byte(tbl), 0o644); err != nil {
		t.Fatal(err)
	}
	v := runShowOf(t, c, run)
	if v.Currency != "EUR" {
		t.Fatalf("Currency = %q", v.Currency)
	}
	if h := runShowHuman(v); !strings.Contains(h, "EUR") {
		t.Fatalf("Ausgabe ohne Währung:\n%s", h)
	}
}
