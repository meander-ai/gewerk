package assemble

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/easyt1ger/gewerk/internal/config"
	"github.com/easyt1ger/gewerk/internal/event"
	"github.com/easyt1ger/gewerk/internal/task"
)

// fixture legt ein kleines Projekt auf der Platte an.
func fixture(t *testing.T, cfg string, files map[string]string) (*Tree, *config.Config) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".gewerk"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".gewerk", "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c, err := config.Load(root)
	if err != nil {
		t.Fatalf("Config: %v", err)
	}
	tree, err := Walk(root)
	if err != nil {
		t.Fatal(err)
	}
	return tree, c
}

const cfgFull = `{
 "version":1,
 "board":{"states":["backlog","doing","review","done"]},
 "transitions":[{"from":"backlog","to":"doing"},{"from":"doing","to":"review"},
                {"from":"review","to":"doing"},{"from":"review","to":"done"}],
 "deny":["**/.env*"],
 "scopes":{
   "glossary":{"read":["docs/glossary/**"]},
   "adr":{"read":["docs/adr/**"]},
   "brain":{"read":["brain/**"]},
   "webCode":{"write":["src/web/**"]}},
 "bundles":{"frontend":["glossary","adr","webCode"],"analysis":["brain"]},
 "states":{"review":{"readonly":true}},
 "roles":{"fe":{
   "grant":["frontend"],
   "layers":[
     {"type":"kb","paths":["docs/glossary/**"]},
     {"type":"workflow"},
     {"type":"taskSections","sections":["Beschreibung"]},
     {"type":"taskRefs"},
     {"type":"lastRejection"}]}}}`

var files = map[string]string{
	"docs/glossary/Token.md": "# Token\nKurz.\n",
	"docs/adr/0012-auth.md":  "# Auth\nEntschieden.\n",
	"brain/patterns/x.md":    "# Rohmaterial\n",
	"src/web/app.ts":         "export const a = 1\n",
	".env.local":             "SECRET=x\n",
}

func newTask(id, body string, kb []string) *task.Task {
	return &task.Task{ID: id, Title: "Probe", State: "doing", KB: kb, Body: body}
}

func build(t *testing.T, tk *task.Task, state string, evs []event.Event) *Result {
	t.Helper()
	tree, c := fixture(t, cfgFull, files)
	res, err := Build(Request{Tree: tree, Config: c, Task: tk, State: state, Role: "fe", Events: evs})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func docPaths(res *Result, layer string) []string {
	for _, l := range res.Input.Layers {
		if l.Type == layer {
			var out []string
			for _, d := range l.Docs {
				out = append(out, d.Path)
			}
			return out
		}
	}
	return nil
}

func entry(res *Result, path string) (Entry, bool) {
	for _, e := range append(append([]Entry{}, res.Explain.Files...), res.Explain.Denied...) {
		if e.Path == path {
			return e, true
		}
	}
	return Entry{}, false
}

// TestNurWasImScopeIst: ein Layer kann nichts hereinholen, was die Rechte
// nicht hergeben. §2, Invariante 5 — keine Ebene kann etwas zurückholen.
func TestNurWasImScopeIst(t *testing.T) {
	tk := newTask("1", "## Beschreibung\n\nText.\n",
		[]string{"docs/adr/0012-auth", "brain/patterns/x.md", ".env.local"})
	res := build(t, tk, "doing", nil)

	got := strings.Join(docPaths(res, "taskRefs"), ",")
	if got != "docs/adr/0012-auth.md" {
		t.Fatalf("taskRefs = %q — erwartet nur den erlaubten Verweis", got)
	}

	// Und beide Ablehnungen müssen erklärt sein, nicht bloß fehlen.
	e, ok := entry(res, "brain/patterns/x.md")
	if !ok || e.Mark != MarkOut {
		t.Fatalf("brain fehlt im Bericht: %+v", e)
	}
	if !strings.Contains(e.Reason, "brain") || !strings.Contains(e.Reason, "analysis") {
		t.Fatalf("Grund nennt nicht den Scope, der gereicht hätte: %q", e.Reason)
	}
	e, ok = entry(res, ".env.local")
	if !ok || !strings.HasPrefix(e.Reason, "deny:") {
		t.Fatalf(".env.local ohne deny-Grund: %+v", e)
	}
}

// TestVerweisOhneEndung: `docs/adr/0012-auth` genügt.
func TestVerweisOhneEndung(t *testing.T) {
	res := build(t, newTask("1", "", []string{"docs/adr/0012-auth"}), "doing", nil)
	if got := docPaths(res, "taskRefs"); len(got) != 1 {
		t.Fatalf("taskRefs = %v", got)
	}
}

// TestSchreibmusterMitFolgezeile ist die Zeile aus §5.3, die zeigt, dass zwei
// Regeln zu einem Eintrag gesprochen haben.
func TestSchreibmusterMitFolgezeile(t *testing.T) {
	doing := build(t, newTask("1", "", nil), "doing", nil)
	if len(doing.Explain.Writes) != 1 {
		t.Fatalf("Writes = %+v", doing.Explain.Writes)
	}
	if len(doing.Explain.Writes[0].Cont) != 0 {
		t.Fatal("in doing gibt es keine Einschränkung zu melden")
	}

	review := build(t, newTask("1", "", nil), "review", nil)
	w := review.Explain.Writes[0]
	if w.Path != "src/web/**" || w.Mark != MarkIn {
		t.Fatalf("Schreibmuster verschwunden: %+v", w)
	}
	if len(w.Cont) != 1 || w.Cont[0].Mark != MarkWarn {
		t.Fatalf("keine Folgezeile zur Einschränkung: %+v", w.Cont)
	}
	if !strings.Contains(w.Cont[0].Reason, "state=review") {
		t.Fatalf("Folgezeile nennt den Zustand nicht: %q", w.Cont[0].Reason)
	}
	if !strings.Contains(review.Explain.Text(), "schreibgeschützt") {
		t.Fatal("die Textausgabe zeigt die Folgezeile nicht")
	}
}

// TestRueckweisung: nur ein Rückwärtsschritt zählt (§4.7).
func TestRueckweisung(t *testing.T) {
	sub := []event.Rel{{Object: event.TaskObj("1"), Qualifier: "subject"}}
	vorwaerts := []event.Event{
		{Type: event.TypeTaskMoved, Attrs: map[string]any{"from": "backlog", "to": "doing"}, Rel: sub},
	}
	rueckwaerts := append(vorwaerts, event.Event{
		Type:  event.TypeTaskMoved,
		Attrs: map[string]any{"from": "review", "to": "doing", "note": "Fehlerfall fehlt"},
		Rel:   sub,
	})

	if r := layerRejection(build(t, newTask("1", "", nil), "doing", vorwaerts)); r != nil {
		t.Fatalf("Vorwärtsschritt als Rückweisung gewertet: %+v", r)
	}
	r := layerRejection(build(t, newTask("1", "", nil), "doing", rueckwaerts))
	if r == nil {
		t.Fatal("Rückwärtsschritt nicht als Rückweisung erkannt")
	}
	if r.From != "review" || r.Note != "Fehlerfall fehlt" {
		t.Fatalf("Rückweisung = %+v", r)
	}
}

func layerRejection(res *Result) *struct {
	From, To, Note string
} {
	for _, l := range res.Input.Layers {
		if l.Type == "lastRejection" && l.Rejection != nil {
			return &struct{ From, To, Note string }{l.Rejection.From, l.Rejection.To, l.Rejection.Note}
		}
	}
	return nil
}

// TestZuGrosseDateiWirdAbgelehnt: eine versehentlich erfasste Protokolldatei
// darf den Prompt nicht sprengen — und die Ablehnung muss erklärt sein.
func TestZuGrosseDateiWirdAbgelehnt(t *testing.T) {
	big := map[string]string{"docs/glossary/riesig.md": strings.Repeat("x", MaxDocBytes+1)}
	for k, v := range files {
		big[k] = v
	}
	tree, c := fixture(t, cfgFull, big)
	res, err := Build(Request{Tree: tree, Config: c, Task: newTask("1", "", nil), State: "doing", Role: "fe"})
	if err != nil {
		t.Fatal(err)
	}
	e, ok := entry(res, "docs/glossary/riesig.md")
	if !ok || e.Mark != MarkOut || !strings.Contains(e.Reason, "zu groß") {
		t.Fatalf("große Datei: %+v", e)
	}
	for _, p := range docPaths(res, "kb") {
		if p == "docs/glossary/riesig.md" {
			t.Fatal("die zu große Datei ist trotzdem im Kontext")
		}
	}
}

// TestWalkIstSortiert: die Reihenfolge des Dateibaums bestimmt jede weitere
// Reihenfolge. Ist sie nicht stabil, ist die Ausgabe es auch nicht.
func TestWalkIstSortiert(t *testing.T) {
	tree, _ := fixture(t, cfgFull, files)
	for i := 1; i < len(tree.Files); i++ {
		if tree.Files[i-1] >= tree.Files[i] {
			t.Fatalf("unsortiert bei %q / %q", tree.Files[i-1], tree.Files[i])
		}
	}
	for i := 0; i < 10; i++ {
		again, _ := Walk(tree.Root)
		if strings.Join(again.Files, ",") != strings.Join(tree.Files, ",") {
			t.Fatal("zwei Durchläufe liefern verschiedene Reihenfolgen")
		}
	}
}

func TestSections(t *testing.T) {
	got := Sections("Vorspann\n\n## Beschreibung\n\nText.\n\n## Notiz\n\n- a\n")
	if len(got) != 2 {
		t.Fatalf("%d Abschnitte: %+v", len(got), got)
	}
	if got[0].Name != "Beschreibung" || !strings.Contains(got[0].Body, "Text.") {
		t.Fatalf("erster Abschnitt = %+v", got[0])
	}
	if got[1].Name != "Notiz" {
		t.Fatalf("zweiter Abschnitt = %+v", got[1])
	}
	if len(Sections("gar keine Überschrift")) != 0 {
		t.Fatal("Abschnitte ohne Überschrift erkannt")
	}
}

// TestSummenSindKonsistent: der stabile Anteil kann nicht größer sein als das
// Ganze. Beide Zahlen müssen aus derselben Quelle stammen.
func TestSummenSindKonsistent(t *testing.T) {
	res := build(t, newTask("1", "## Beschreibung\n\nText.\n", []string{"docs/adr/0012-auth"}), "doing", nil)
	r := res.Explain
	if r.Tokens <= 0 {
		t.Fatal("nichts gerendert")
	}
	if r.StableTokens > r.Tokens {
		t.Fatalf("stabil ~%d > gesamt ~%d", r.StableTokens, r.Tokens)
	}
}

func TestUnbekannteRolle(t *testing.T) {
	tree, c := fixture(t, cfgFull, files)
	_, err := Build(Request{Tree: tree, Config: c, Task: newTask("1", "", nil), State: "doing", Role: "gibtsnicht"})
	if err == nil || !strings.Contains(err.Error(), "nicht definiert") {
		t.Fatalf("Fehler = %v", err)
	}
}
