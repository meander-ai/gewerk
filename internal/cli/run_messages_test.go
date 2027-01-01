package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/prompt"
	"github.com/meander-ai/gewerk/internal/runner"
)

const messageRunnerHelperEnv = "GEWERK_TEST_MESSAGE_RUNNER"

// TestMessageRunnerHelper ist der Fake-Runner der Messages-Tests. Der Parent
// startet genau diesen Test im eigenen Testbinary als Prozess. Er liest den
// echten Runner-Request, vergleicht Struktur und Datei und leitet seine Antwort
// aus der letzten Message ab. Ohne die Helper-Umgebung ist er ein normaler,
// leerer Test; im Kind beendet er sich vor der PASS-Ausgabe des Testframeworks.
func TestMessageRunnerHelper(t *testing.T) {
	if os.Getenv(messageRunnerHelperEnv) != "1" {
		return
	}
	fail := func(format string, args ...any) {
		fmt.Fprintf(os.Stderr, "message-runner: "+format+"\n", args...)
		os.Exit(90)
	}
	raw, err := io.ReadAll(os.Stdin)
	if err != nil {
		fail("stdin lesen: %v", err)
	}
	var req runner.Request
	if err := json.Unmarshal(raw, &req); err != nil {
		fail("request lesen: %v", err)
	}
	if err := req.Validate(); err != nil {
		fail("request ablehnen müsste der Parent: %v", err)
	}
	if req.ContextFormat != prompt.FormatMessages || req.Context != "" {
		fail("Format = %q, Context = %q", req.ContextFormat, req.Context)
	}
	if len(req.Messages) < 2 || req.Messages[0].Kind != prompt.KindRole ||
		req.Messages[len(req.Messages)-1].Kind != prompt.KindAuftrag {
		fail("Message-Rahmen fehlt: %+v", req.Messages)
	}
	if os.Getenv("GEWERK_CONTEXT_FORMAT") != prompt.FormatMessages {
		fail("GEWERK_CONTEXT_FORMAT = %q", os.Getenv("GEWERK_CONTEXT_FORMAT"))
	}
	artifact, err := os.ReadFile(req.ContextFile)
	if err != nil {
		fail("Kontextdatei lesen: %v", err)
	}
	if !bytes.Equal(artifact, []byte(prompt.JSON(req.Messages))) {
		fail("Datei und strukturierte Messages unterscheiden sich")
	}
	if err := os.WriteFile(filepath.Join(req.Root, "capture-"+req.Run+".json"), raw, 0o600); err != nil {
		fail("Request festhalten: %v", err)
	}

	last := req.Messages[len(req.Messages)-1]
	note := fmt.Sprintf("%d:%s", len(req.Messages), last.Content)
	if req.Kind == runner.KindJudge {
		verdict := os.Getenv("GEWERK_ARTIFACT")
		accept := os.Getenv("GEWERK_JUDGE_ACCEPT")
		if verdict == "" || accept == "" {
			fail("Judge-Umgebung unvollständig")
		}
		if err := os.WriteFile(verdict, []byte(accept+"\n\nVom Fake-Runner geprüft.\n"), 0o600); err != nil {
			fail("Urteil schreiben: %v", err)
		}
		if err := os.WriteFile(filepath.Join(req.Root, "judge-run-id"), []byte(req.Run), 0o600); err != nil {
			fail("Judge-Kennung festhalten: %v", err)
		}
	}
	if err := json.NewEncoder(os.Stdout).Encode(struct {
		Note string `json:"note"`
	}{Note: note}); err != nil {
		fail("Bericht schreiben: %v", err)
	}
	os.Exit(0)
}

const messageRunnerConfig = `{
 "version":1,
 "board":{"states":["backlog","doing","review","done"]},
 "transitions":[
   {"from":"backlog","to":"doing","assign":"dev"},
   {"from":"doing","to":"review","gates":[
     {"type":"judge","role":"richter","accept":"URTEIL: JA","reject":"URTEIL: NEIN"}]},
   {"from":"review","to":"done"}],
 "runners":{"structured":{"run":%s,"timeout":"1m","context_format":"messages"}},
 "roles":{
   "dev":{"runner":"structured","commands":["next","task.move","task.advance"],
     "layers":[{"type":"workflow"},{"type":"taskSections","sections":["Beschreibung"]}]},
   "richter":{"runner":"structured","commands":["next"],
     "layers":[{"type":"workflow"}]}}}
`

func messageProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, root)
	t.Setenv(messageRunnerHelperEnv, "1")
	if c, _, errb := run(t, root, "init"); c != 0 {
		t.Fatalf("init: %s", errb)
	}
	command := strconv.Quote(os.Args[0]) + " -test.run=^TestMessageRunnerHelper$ --"
	commandJSON, err := json.Marshal(command)
	if err != nil {
		t.Fatal(err)
	}
	cfg := fmt.Sprintf(messageRunnerConfig, commandJSON)
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if c, _, errb := run(t, root, "task", "create", "1", "Probe"); c != 0 {
		t.Fatalf("task create: %s", errb)
	}
	return root
}

func messageData(t *testing.T, root string, argv ...string) json.RawMessage {
	t.Helper()
	argv = append([]string{"--json"}, argv...)
	c, out, errb := run(t, root, argv...)
	if c != 0 {
		t.Fatalf("%v: exit %d\nstdout: %s\nstderr: %s", argv, c, out, errb)
	}
	var env struct {
		OK    bool            `json:"ok"`
		Data  json.RawMessage `json:"data"`
		Error json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("Envelope lesen: %v\n%s", err, out)
	}
	if !env.OK || len(env.Error) != 0 && string(env.Error) != "null" {
		t.Fatalf("Envelope nicht ok: %s", out)
	}
	return env.Data
}

func TestMessageRunnerNextUndRunEndToEnd(t *testing.T) {
	root := messageProject(t)
	data := messageData(t, root, "next", "--role", "dev")
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["context"]; ok {
		t.Fatalf("next sendet Markdown neben Messages: %s", data)
	}
	var next struct {
		ContextFormat string           `json:"context_format"`
		Messages      []prompt.Message `json:"messages"`
	}
	if err := json.Unmarshal(data, &next); err != nil {
		t.Fatal(err)
	}
	if next.ContextFormat != prompt.FormatMessages || len(next.Messages) != 4 {
		t.Fatalf("next = %+v", next)
	}
	var roles, kinds []string
	for _, m := range next.Messages {
		roles = append(roles, m.Role)
		kinds = append(kinds, m.Kind)
	}
	if !reflect.DeepEqual(roles, []string{"system", "system", "user", "user"}) ||
		!reflect.DeepEqual(kinds, []string{"role", "workflow", "taskSections", "auftrag"}) {
		t.Fatalf("Rollen %v, Kinds %v", roles, kinds)
	}
	last := next.Messages[len(next.Messages)-1].Content
	if last != "Aufgabe 1 — Probe" {
		t.Fatalf("Auftrag = %q", last)
	}

	// Auch die Human-Ausgabe benutzt im Opt-in dieselbe strukturierte Form.
	if c, out, errb := run(t, root, "next", "--role", "dev"); c != 0 ||
		!strings.Contains(out+errb, `"role": "system"`) || strings.Contains(out+errb, "# Rolle:") {
		t.Fatalf("Human-next: exit %d\n%s\n%s", c, out, errb)
	}

	data = messageData(t, root, "run", "--task", "1", "--role", "dev")
	var result struct {
		Run  string `json:"run"`
		Note string `json:"note"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if result.Run == "" || result.Note != fmt.Sprintf("4:%s", last) {
		t.Fatalf("Laufantwort = %+v, erwartet Note 4:%s", result, last)
	}

	// Der Fake-Runner hat den Rohrequest festgehalten. Darin darf keine zweite
	// Kontextrepräsentation stehen; die strukturierte Liste muss mit next
	// übereinstimmen.
	capture, err := os.ReadFile(filepath.Join(root, "capture-"+result.Run+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var requestFields map[string]json.RawMessage
	if err := json.Unmarshal(capture, &requestFields); err != nil {
		t.Fatal(err)
	}
	if _, ok := requestFields["context"]; ok {
		t.Fatalf("Runner-Request enthält context neben messages: %s", capture)
	}
	var captured runner.Request
	if err := json.Unmarshal(capture, &captured); err != nil {
		t.Fatal(err)
	}
	if captured.ContextFormat != prompt.FormatMessages || !reflect.DeepEqual(captured.Messages, next.Messages) {
		t.Fatalf("Runner-Messages weichen ab: %+v", captured)
	}
	if !strings.HasSuffix(captured.ContextFile, engine.MessagesFileName) {
		t.Fatalf("Kontextdatei = %q", captured.ContextFile)
	}

	dir, err := engine.RunDir(root, result.Run)
	if err != nil {
		t.Fatal(err)
	}
	messagesPath := filepath.Join(dir, engine.MessagesFileName)
	artifact, err := os.ReadFile(messagesPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(artifact) != prompt.JSON(next.Messages) {
		t.Fatalf("messages.json weicht von next ab")
	}
	st, err := os.Stat(messagesPath)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("messages.json Modus = %o", st.Mode().Perm())
	}
	if _, err := os.Stat(filepath.Join(dir, engine.ContextFileName)); !os.IsNotExist(err) {
		t.Fatalf("Messages-Lauf schrieb zusätzlich prompt.md: %v", err)
	}

	// run show wählt messages.json anhand des Logs, prüft den Hash und liefert
	// dieselbe Liste strukturiert zurück. Die Task-History bleibt lesbar.
	data = messageData(t, root, "run", "show", result.Run)
	var show struct {
		Context       string           `json:"context"`
		ContextFormat string           `json:"context_format"`
		ContextState  string           `json:"context_state"`
		Messages      []prompt.Message `json:"messages"`
	}
	if err := json.Unmarshal(data, &show); err != nil {
		t.Fatal(err)
	}
	if show.ContextState != "ok" || show.ContextFormat != prompt.FormatMessages ||
		show.Context != prompt.JSON(next.Messages) || !reflect.DeepEqual(show.Messages, next.Messages) {
		t.Fatalf("run show = %+v", show)
	}
	data = messageData(t, root, "task", "history", "1")
	if !strings.Contains(string(data), result.Run) {
		t.Fatalf("History ohne Lauf %s: %s", result.Run, data)
	}

	// Auch eine gültige, nicht leere manipulierte Liste darf nicht als
	// verifizierter strukturierter Kontext zurückkommen.
	tampered := []prompt.Message{{Role: prompt.RoleUser, Content: "manipuliert", Kind: prompt.KindAuftrag}}
	if err := os.WriteFile(messagesPath, []byte(prompt.JSON(tampered)), 0o600); err != nil {
		t.Fatal(err)
	}
	data = messageData(t, root, "run", "show", result.Run)
	var changed struct {
		ContextState string           `json:"context_state"`
		Messages     []prompt.Message `json:"messages"`
	}
	if err := json.Unmarshal(data, &changed); err != nil {
		t.Fatal(err)
	}
	if changed.ContextState != "verändert" || len(changed.Messages) != 0 {
		t.Fatalf("veränderter Kontext = %+v", changed)
	}
}

func TestMessageRunnerJudgeEndToEnd(t *testing.T) {
	root := messageProject(t)
	if c, out, errb := run(t, root, "task", "move", "1", "doing"); c != 0 {
		t.Fatalf("move: %d\n%s\n%s", c, out, errb)
	}
	if c, out, errb := run(t, root, "--json", "task", "advance", "1"); c != 0 {
		t.Fatalf("advance mit Fake-Judge: %d\n%s\n%s", c, out, errb)
	}
	id, err := os.ReadFile(filepath.Join(root, "judge-run-id"))
	if err != nil {
		t.Fatal(err)
	}
	runID := string(id)
	capture, err := os.ReadFile(filepath.Join(root, "capture-"+runID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(capture, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["context"]; ok {
		t.Fatalf("Judge-Request enthält Markdown neben Messages: %s", capture)
	}
	var req runner.Request
	if err := json.Unmarshal(capture, &req); err != nil {
		t.Fatal(err)
	}
	if req.Kind != runner.KindJudge || req.ContextFormat != prompt.FormatMessages || len(req.Messages) != 3 {
		t.Fatalf("Judge-Request = %+v", req)
	}

	data := messageData(t, root, "run", "show", runID)
	var show struct {
		ContextState  string           `json:"context_state"`
		ContextFormat string           `json:"context_format"`
		Messages      []prompt.Message `json:"messages"`
	}
	if err := json.Unmarshal(data, &show); err != nil {
		t.Fatal(err)
	}
	if show.ContextState != "ok" || show.ContextFormat != prompt.FormatMessages ||
		!reflect.DeepEqual(show.Messages, req.Messages) {
		t.Fatalf("Judge-run-show = %+v", show)
	}
	data = messageData(t, root, "task", "show", "1")
	var task struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal(data, &task); err != nil {
		t.Fatal(err)
	}
	if task.State != "review" {
		t.Fatalf("Task nach Judge = %q", task.State)
	}
}
