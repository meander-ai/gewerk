package registry

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/runner"
	"github.com/meander-ai/gewerk/internal/scaffold"
)

const histReport = `{"usage":[{"model":"m-benutzt","provider":"p","api":"a1","input":10,"output":5}]}`

// histProject legt eine Aufgabe an, lässt einen Lauf über sie laufen und
// zieht sie weiter. Der Lauf meldet ein anderes Modell als vorgesehen.
func histProject(t *testing.T) (*Ctx, string) {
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
	script := filepath.Join(t.TempDir(), "r.sh")
	body := "printf '%s\\n' '{\"kind\":\"message\",\"role\":\"user\",\"text\":\"hallo\"}' > \"$GEWERK_TRANSCRIPT\"\n" +
		"printf '%s' '" + histReport + "'\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	state := p.Config.Board.Start
	res, err := p.ExecuteRun(runner.Spec{Name: "probe", Command: "sh " + script, Timeout: 10 * time.Second},
		runner.Request{Task: "1", Role: "dev", State: state, Context: "# Rolle: dev\n", Model: "m-vorgesehen"},
		engine.Human())
	if err != nil {
		t.Fatal(err)
	}
	next := p.Config.AllowedNext(state)
	if len(next) == 0 {
		t.Fatal("kein Zug möglich")
	}
	if _, err := p.Move("1", next[0], "", engine.Human()); err != nil {
		t.Fatal(err)
	}
	return &Ctx{Root: root, Project: p, Actor: engine.Human(), Now: time.Now}, res.Run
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
