package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/registry"
	"github.com/meander-ai/gewerk/internal/task"
)

// kbCliCfg entspricht der Registry-Testconfig: dev darf docs/** außer
// docs/intern/**, adrleser nur docs/adr/**.
const kbCliCfg = `{
 "version":1,
 "board":{"states":["backlog","doing","done"]},
 "transitions":[{"from":"backlog","to":"doing"},{"from":"doing","to":"done"}],
 "deny":["**/.env*"],
 "scopes":{
   "docs":{"read":["docs/**"]},
   "adr":{"read":["docs/adr/**"]}
 },
 "roles":{
   "dev":{"grant":["docs"],"deny":["docs/intern/**"],
     "layers":[{"type":"kb","paths":["docs/conventions/**"]}]},
   "adrleser":{"grant":["adr"]}
 }}`

var kbCliDocs = map[string]string{
	"docs/adr/0009-anbieterkosten.md": "# Anbieterkosten\n\nGegenprobe zu OAuth und Refresh Token.\n",
	"docs/glossary/refresh-token.md":  "# Refresh Token\n\nRotation des Refresh Token bei OAuth.\n",
	"docs/conventions/api.md":         "# API-Konventionen\n\nOAuth Refresh für alle Endpunkte.\n",
	"docs/intern/geheim.md":           "# Intern\n\nOAuth Refresh intern.\n",
}

// kbCliProject richtet ein Projekt über die CLI ein — denselben Weg, den ein
// Mensch geht, statt einer parallelen Test-CLI.
func kbCliProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, root)
	if c, _, e := run(t, root, "init"); c != 0 {
		t.Fatalf("init: %s", e)
	}
	write := func(name, body string) {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(brand.Dir, "config.json"), kbCliCfg)
	for name, body := range kbCliDocs {
		write(name, body)
	}
	if c, _, e := run(t, root, "task", "create", "104", "OAuth Refresh"); c != 0 {
		t.Fatalf("task create: %s", e)
	}
	// Der Text der Aufgabe kommt dazu, wie ein Mensch ihn schriebe.
	p := filepath.Join(root, brand.Dir, "tasks", "104-oauth-refresh.md")
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("## Beschreibung\n\nOAuth Refresh mit Token-Rotation umsetzen.\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestKBSuggestRegistryEintrag prüft die Bindung des Kommandos in der
// Registry: task ist Pflicht, die Rolle ist ein optionsfähiger Slot (Default:
// der assignee der Aufgabe), Projekt nötig, nicht auf der Agentenfläche.
func TestKBSuggestRegistryEintrag(t *testing.T) {
	cmd, ok := registry.Lookup("kb.suggest")
	if !ok {
		t.Fatal("kb.suggest ist nicht registriert")
	}
	if !cmd.NeedsProject {
		t.Fatal("kb.suggest braucht ein Projekt")
	}
	if cmd.AgentVisible {
		t.Fatal("kb.suggest steht auf der Agentenfläche — §4.7 lässt nur Menschen entscheiden")
	}
	var pflicht, slots []string
	for _, a := range cmd.Positional() {
		pflicht = append(pflicht, a.Name)
	}
	for _, a := range cmd.Slots() {
		slots = append(slots, a.Name)
	}
	if strings.Join(pflicht, ",") != "task" {
		t.Fatalf("pflichtargumente = %v, erwartet [task]", pflicht)
	}
	if strings.Join(slots, ",") != "task,role" {
		t.Fatalf("slots = %v, erwartet [task role]", slots)
	}
	if u := cmd.Usage(); u != "gewerk kb suggest <task> [<role>]" {
		t.Fatalf("usage = %q", u)
	}
}

// TestKBSuggestCLIBindung prüft die Aufrufform über die echte CLI: task bleibt
// pflichtig, die Rolle ist optional (positionsfähig wie auch als Flag); ohne
// Rolle gilt der assignee der Aufgabe, fehlt auch der, ist es ein
// Rollenfehler (Exitcode 1), kein Aufruffehler mehr.
func TestKBSuggestCLIBindung(t *testing.T) {
	root := kbCliProject(t)

	for _, argv := range [][]string{
		{"kb", "suggest"},
		{"kb", "suggest", "104", "dev", "zusatz"},
	} {
		if c, _, _ := run(t, root, argv...); c != 2 {
			t.Fatalf("%v: exit = %d, erwartet 2 (Aufruffehler)", argv, c)
		}
	}
	// Ohne Rolle und ohne assignee: Rollenfehler, kein Aufruffehler.
	if c, _, e := run(t, root, "kb", "suggest", "104"); c != 1 || !strings.Contains(e, "assignee") {
		t.Fatalf("kb suggest 104 ohne assignee: exit = %d, stderr: %s", c, e)
	}
	for _, argv := range [][]string{
		{"kb", "suggest", "104", "dev"},
		{"kb", "suggest", "--task", "104", "--role", "dev"},
		{"kb", "suggest", "--task=104", "--role=dev"},
	} {
		if c, _, e := run(t, root, argv...); c != 0 {
			t.Fatalf("%v: exit = %d, stderr: %s", argv, c, e)
		}
	}
	// Mit assignee in der Aufgabe wirkt er als Default — die explizite
	// Angabe geht weiterhin vor.
	setAssignee(t, root, "104", "adrleser")
	if c, out, e := run(t, root, "kb", "suggest", "104", "--json"); c != 0 {
		t.Fatalf("kb suggest 104 mit assignee: exit = %d, stderr: %s", c, e)
	} else if !strings.Contains(out, `"role": "adrleser"`) {
		t.Fatalf("kb suggest 104 mit assignee: rolle nicht aus assignee aufgelöst: %s", out)
	}
	if c, out, e := run(t, root, "kb", "suggest", "104", "dev", "--json"); c != 0 {
		t.Fatalf("kb suggest 104 dev mit assignee: exit = %d, stderr: %s", c, e)
	} else if !strings.Contains(out, `"role": "dev"`) {
		t.Fatalf("explizite Rolle muss den assignee übersteuern: %s", out)
	}
}

// TestKBSuggestCLIHuman prüft die menschliche Ausgabe über die CLI.
func TestKBSuggestCLIHuman(t *testing.T) {
	root := kbCliProject(t)
	c, out, errb := run(t, root, "kb", "suggest", "104", "dev")
	if c != 0 {
		t.Fatalf("exit = %d, stderr: %s", c, errb)
	}
	for _, want := range []string{
		"task 104 · rolle dev · spalte backlog",
		"1. docs/glossary/refresh-token.md",
		"kb:\n  - docs/glossary/refresh-token.md\n  - docs/adr/0009-anbieterkosten.md\n",
		"docs/conventions/api.md", // als bereits im Kontext gekennzeichnet
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("stdout enthält %q nicht:\n%s", want, out)
		}
	}
	// deny gilt auch über die CLI: docs/intern/geheim.md taucht nirgends auf.
	if strings.Contains(out, "docs/intern") {
		t.Fatalf("deny ignoriert:\n%s", out)
	}
}

// kbCliEnvelope ist die strukturierte Antwort von `kb suggest --json`.
type kbCliEnvelope struct {
	OK   bool `json:"ok"`
	Data struct {
		Task        string `json:"task"`
		Role        string `json:"role"`
		State       string `json:"state"`
		Suggestions []struct {
			Path   string `json:"path"`
			Score  int    `json:"score"`
			Reason string `json:"reason"`
		} `json:"suggestions"`
		AlreadyInContext []struct {
			Path       string `json:"path"`
			ContextVia string `json:"context_via"`
		} `json:"already_in_context"`
		AlreadyReferenced []string `json:"already_referenced"`
		TakeOver          *struct {
			Mode    string   `json:"mode"`
			Entries []string `json:"entries"`
		} `json:"take_over"`
	} `json:"data"`
	Error *engine.Error `json:"error"`
}

func kbCliJSON(t *testing.T, root string, argv ...string) (int, string, kbCliEnvelope) {
	t.Helper()
	c, out, errb := run(t, root, append([]string{"--json"}, argv...)...)
	var env kbCliEnvelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("stdout ist kein Envelope: %v\n%s\nstderr: %s", err, out, errb)
	}
	return c, out, env
}

// TestKBSuggestCLIJSON prüft denselben Bericht strukturiert über den
// normalen Envelope — und dass zwei Aufrufe byte-gleich antworten.
func TestKBSuggestCLIJSON(t *testing.T) {
	root := kbCliProject(t)

	c, out1, env := kbCliJSON(t, root, "kb", "suggest", "104", "dev")
	if c != 0 || !env.OK || env.Error != nil {
		t.Fatalf("exit = %d, envelope = %+v", c, env)
	}
	if env.Data.Task != "104" || env.Data.Role != "dev" || env.Data.State != "backlog" {
		t.Fatalf("data = %+v", env.Data)
	}
	if len(env.Data.Suggestions) != 2 {
		t.Fatalf("suggestions = %+v", env.Data.Suggestions)
	}
	if env.Data.Suggestions[0].Path != "docs/glossary/refresh-token.md" || env.Data.Suggestions[0].Score <= 0 {
		t.Fatalf("erster vorschlag = %+v", env.Data.Suggestions[0])
	}
	if env.Data.Suggestions[0].Reason == "" {
		t.Fatal("vorschlag ohne begründung")
	}
	if len(env.Data.AlreadyInContext) != 1 || env.Data.AlreadyInContext[0].ContextVia != "kb" {
		t.Fatalf("already_in_context = %+v", env.Data.AlreadyInContext)
	}

	_, out2, _ := kbCliJSON(t, root, "kb", "suggest", "104", "dev")
	if out1 != out2 {
		t.Fatalf("wiederholter aufruf antwortet anders:\n%s\n---\n%s", out1, out2)
	}

	// Der Übernehmen-Block bildet sich im JSON ab: ohne vorhandenes kb neu
	// angelegt (mode=create), Einträge in Rangfolge.
	if env.Data.TakeOver == nil || env.Data.TakeOver.Mode != "create" {
		t.Fatalf("take_over = %+v, erwartet mode=create", env.Data.TakeOver)
	}
	wantEntries := []string{"docs/glossary/refresh-token.md", "docs/adr/0009-anbieterkosten.md"}
	if !reflect.DeepEqual(env.Data.TakeOver.Entries, wantEntries) {
		t.Fatalf("take_over.entries = %v, erwartet %v", env.Data.TakeOver.Entries, wantEntries)
	}
}

// TestKBSuggestCLILeererBerichtJSON: keine Treffer sind ein normaler leerer
// Bericht — ok:true mit leerer Liste, kein Fehler, kein erfundener Vorschlag.
func TestKBSuggestCLILeererBerichtJSON(t *testing.T) {
	root := kbCliProject(t)
	if c, _, e := run(t, root, "task", "create", "105", "Quantencomputing"); c != 0 {
		t.Fatalf("task create: %s", e)
	}
	p := filepath.Join(root, brand.Dir, "tasks", "105-quantencomputing.md")
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("## Beschreibung\n\nVerschränkung und Superposition.\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	c, out, env := kbCliJSON(t, root, "kb", "suggest", "105", "dev")
	if c != 0 || !env.OK {
		t.Fatalf("exit = %d, envelope = %+v", c, env)
	}
	if len(env.Data.Suggestions) != 0 {
		t.Fatalf("erwartet keine vorschläge, got %+v", env.Data.Suggestions)
	}
	if !strings.Contains(out, `"suggestions": []`) {
		t.Fatalf("leere liste muss als [] serialisieren:\n%s", out)
	}
}

// TestKBSuggestCLIFehler prüft die Fehlerhülle: unbekannte Aufgabe und Rolle
// melden sich über den Envelope mit Code, Exitcode 1.
func TestKBSuggestCLIFehler(t *testing.T) {
	root := kbCliProject(t)

	c, _, env := kbCliJSON(t, root, "kb", "suggest", "999", "dev")
	if c != 1 || env.OK || env.Error == nil || env.Error.Code != engine.CodeNoSuchTask {
		t.Fatalf("unbekannte aufgabe: exit = %d, envelope = %+v", c, env)
	}
	c, _, env = kbCliJSON(t, root, "kb", "suggest", "104", "gibtsnicht")
	if c != 1 || env.OK || env.Error == nil || env.Error.Code != engine.CodeNoSuchRole {
		t.Fatalf("unbekannte rolle: exit = %d, envelope = %+v", c, env)
	}
}

// TestKBSuggestCLIÄndertNichts prüft über die CLI, dass Task-Datei und Config
// nach dem Aufruf byte-gleich sind — das Kommando ist strikt lesend.
func TestKBSuggestCLIÄndertNichts(t *testing.T) {
	root := kbCliProject(t)
	paths := []string{
		filepath.Join(brand.Dir, "config.json"),
		filepath.Join(brand.Dir, "tasks", "104-oauth-refresh.md"),
	}
	vor := map[string]string{}
	for _, rel := range paths {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		vor[rel] = string(raw)
	}

	if c, _, e := run(t, root, "kb", "suggest", "104", "dev"); c != 0 {
		t.Fatalf("exit = %d, stderr: %s", c, e)
	}
	if c, _, e := run(t, root, "--json", "kb", "suggest", "104", "adrleser"); c != 0 {
		t.Fatalf("exit = %d, stderr: %s", c, e)
	}

	for rel, want := range vor {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		if string(raw) != want {
			t.Fatalf("%s wurde verändert", rel)
		}
	}
}

// kbCliSetKB setzt die `kb:`-Liste einer Aufgabe über das echte Task-Schema.
func kbCliSetKB(t *testing.T, root, id string, kb []string) {
	t.Helper()
	tk, err := task.Find(filepath.Join(root, brand.Dir, "tasks"), id)
	if err != nil {
		t.Fatal(err)
	}
	tk.KB = kb
	if err := tk.Save(); err != nil {
		t.Fatal(err)
	}
}

// TestKBSuggestCLIVorhandeneReferenzenSichtbar (Review-Befunde 1 und 3 auf
// CLI-Ebene, nachgeschärft): Ein Glob, der lesbare und denied Dateien
// trifft, listet in Human und JSON nur lesbare Pfade. Bei vorhandenem
// `kb:`-Schlüssel ist die Ausgabe eine Ergänzungsliste der neuen Pfade
// (mode=append) — Original-Einträge werden nicht wiederholt, darum erscheint
// auch ein explizit denied Originalverweis nirgends. Ein leerer Schlüssel
// zählt als vorhanden; ohne Schlüssel wird ein neuer Block ausgegeben
// (mode=create).
func TestKBSuggestCLIVorhandeneReferenzenSichtbar(t *testing.T) {
	root := kbCliProject(t)

	// Glob über alles: alle Dokumente referenziert, denied bleibt unsichtbar.
	kbCliSetKB(t, root, "104", []string{"docs/**"})
	c, _, env := kbCliJSON(t, root, "kb", "suggest", "104", "dev")
	if c != 0 || !env.OK {
		t.Fatalf("exit = %d, envelope = %+v", c, env)
	}
	if len(env.Data.Suggestions) != 0 {
		t.Fatalf("alles referenziert, erwartet keine vorschläge: %+v", env.Data.Suggestions)
	}
	if len(env.Data.AlreadyReferenced) == 0 {
		t.Fatal("already_referenced leer trotz kb: docs/**")
	}
	for _, p := range env.Data.AlreadyReferenced {
		if strings.HasPrefix(p, "docs/intern/") {
			t.Fatalf("json listet deny-ausgeschlossenen pfad: %s", p)
		}
	}
	if env.Data.TakeOver != nil {
		t.Fatalf("take_over ohne vorschläge: %+v", env.Data.TakeOver)
	}
	c, out, _ := run(t, root, "kb", "suggest", "104", "dev")
	if c != 0 {
		t.Fatalf("exit = %d", c)
	}
	if strings.Contains(out, "docs/intern") {
		t.Fatalf("human-ausgabe listet deny-ausgeschlossenen pfad:\n%s", out)
	}

	// Glob nur über docs/adr/**: append-Modus mit manueller Übernahme;
	// das Original und sein YAML-Stil werden nicht wiederholt oder verändert.
	kbCliSetKB(t, root, "104", []string{"docs/adr/**"})
	c, _, env = kbCliJSON(t, root, "kb", "suggest", "104", "dev")
	if c != 0 || !env.OK {
		t.Fatalf("exit = %d, envelope = %+v", c, env)
	}
	if !reflect.DeepEqual(env.Data.AlreadyReferenced, []string{"docs/adr/0009-anbieterkosten.md"}) {
		t.Fatalf("already_referenced = %v", env.Data.AlreadyReferenced)
	}
	if env.Data.TakeOver == nil || env.Data.TakeOver.Mode != "append" {
		t.Fatalf("take_over = %+v, erwartet mode=append", env.Data.TakeOver)
	}
	wantEntries := []string{"docs/glossary/refresh-token.md"}
	if !reflect.DeepEqual(env.Data.TakeOver.Entries, wantEntries) {
		t.Fatalf("take_over.entries = %v, erwartet %v", env.Data.TakeOver.Entries, wantEntries)
	}
	c, out, _ = run(t, root, "kb", "suggest", "104", "dev")
	if c != 0 {
		t.Fatalf("exit = %d", c)
	}
	if !strings.Contains(out, "manuell in die vorhandene `kb:`-liste übernehmen") {
		t.Fatalf("ausgabe ohne hinweis auf manuelle übernahme:\n%s", out)
	}
	if strings.Contains(out, "\nkb:\n") {
		t.Fatalf("zweiter kb:-schlüssel:\n%s", out)
	}
	if strings.Contains(out, "docs/adr/**") {
		t.Fatalf("original-eintrag wurde wiederholt:\n%s", out)
	}
	if strings.Contains(out, "\n  - docs/glossary/refresh-token.md\n") {
		t.Fatalf("append ausgabe enthält eine feste YAML-liste:\n%s", out)
	}

	// Explizit denied Originalverweis plus neue Treffer: der gesperrte Pfad
	// darf in Human und JSON nirgends auftauchen.
	kbCliSetKB(t, root, "104", []string{"docs/intern/geheim.md"})
	c, raw, env := kbCliJSON(t, root, "kb", "suggest", "104", "dev")
	if c != 0 || !env.OK {
		t.Fatalf("exit = %d, envelope = %+v", c, env)
	}
	if env.Data.TakeOver == nil || env.Data.TakeOver.Mode != "append" {
		t.Fatalf("take_over = %+v, erwartet mode=append", env.Data.TakeOver)
	}
	if len(env.Data.TakeOver.Entries) == 0 {
		t.Fatal("erwartet neue vorschläge trotz denied originalverweis")
	}
	if strings.Contains(raw, "docs/intern") {
		t.Fatalf("json enthält denied originalverweis:\n%s", raw)
	}
	c, out, _ = run(t, root, "kb", "suggest", "104", "dev")
	if c != 0 {
		t.Fatalf("exit = %d", c)
	}
	if strings.Contains(out, "docs/intern") {
		t.Fatalf("human-ausgabe enthält denied originalverweis:\n%s", out)
	}

	// Vorhandener, aber leerer `kb:`-Schlüssel zählt als vorhanden
	// (Front.Has, nicht len(tk.KB)).
	kbCliSetKB(t, root, "104", nil)
	p := filepath.Join(root, brand.Dir, "tasks", "104-oauth-refresh.md")
	rawFile, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	withEmpty := strings.Replace(string(rawFile), "schema:", "kb: []\nschema:", 1)
	if withEmpty == string(rawFile) {
		t.Fatal("schema:-zeile nicht gefunden")
	}
	if err := os.WriteFile(p, []byte(withEmpty), 0o644); err != nil {
		t.Fatal(err)
	}
	c, _, env = kbCliJSON(t, root, "kb", "suggest", "104", "dev")
	if c != 0 || !env.OK {
		t.Fatalf("exit = %d, envelope = %+v", c, env)
	}
	if env.Data.TakeOver == nil || env.Data.TakeOver.Mode != "append" {
		t.Fatalf("leerer schlüssel: take_over = %+v, erwartet mode=append", env.Data.TakeOver)
	}

	// Ohne Schlüssel: vollständiger neuer Block (create).
	kbCliSetKB(t, root, "104", nil)
	c, out, env = kbCliJSON(t, root, "kb", "suggest", "104", "dev")
	if c != 0 || !env.OK {
		t.Fatalf("exit = %d, envelope = %+v", c, env)
	}
	if env.Data.TakeOver == nil || env.Data.TakeOver.Mode != "create" {
		t.Fatalf("take_over = %+v, erwartet mode=create", env.Data.TakeOver)
	}
	c, out, _ = run(t, root, "kb", "suggest", "104", "dev")
	if c != 0 {
		t.Fatalf("exit = %d", c)
	}
	if !strings.Contains(out, "direkt übernehmbar in das frontmatter") ||
		!strings.Contains(out, "\nkb:\n  - docs/glossary/refresh-token.md\n") {
		t.Fatalf("ausgabe ohne vollständigen neuen block:\n%s", out)
	}
}
