package registry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/assemble"
	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/render"
	"github.com/meander-ai/gewerk/internal/scaffold"
	"github.com/meander-ai/gewerk/internal/task"
)

// kbTestCfg ist ein Projekt mit drei Rollen: dev darf docs/** lesen, aber
// nicht docs/intern/**, und hat einen kb-Layer auf docs/conventions/**.
// adrleser darf nur docs/adr/**, ohnegrant nichts.
const kbTestCfg = `{
 "version":1,
 "board":{"states":["backlog","doing","done"]},
 "transitions":[{"from":"backlog","to":"doing"},{"from":"doing","to":"done"}],
 "deny":["**/.env*"],
 "scopes":{
   "docs":{"read":["docs/**"]},
   "adr":{"read":["docs/adr/**"]},
   "eng":{"read":["docs/eng/**"]}
 },
 "roles":{
   "dev":{"grant":["docs"],"deny":["docs/intern/**"],
     "layers":[{"type":"kb","paths":["docs/conventions/**"]}]},
   "adrleser":{"grant":["adr"]},
   "ohnegrant":{}
 }}`

var kbTestDocs = map[string]string{
	"docs/adr/0009-anbieterkosten.md": "# Anbieterkosten\n\nGegenprobe zu OAuth und Refresh Token.\n",
	"docs/glossary/refresh-token.md":  "# Refresh Token\n\nRotation des Refresh Token bei OAuth.\n",
	"docs/conventions/api.md":         "# API-Konventionen\n\nOAuth Refresh für alle Endpunkte.\n",
	"docs/intern/geheim.md":           "# Intern\n\nOAuth Refresh intern.\n",
	"docs/eng/onboarding.md":          "# Onboarding\n\nOAuth Refresh für neue Entwickler.\n",
	"docs/garten/pflanzen.md":         "# Pflanzen\n\nTomaten gießen.\n",
}

const kbTestBody = "## Beschreibung\n\nOAuth Refresh mit Token-Rotation umsetzen.\n"

// kbOpen richtet ein Projekt mit der Config und den Dokumenten ein.
func kbOpen(t *testing.T, cfg string, docs map[string]string) *Ctx {
	t.Helper()
	root := t.TempDir()
	if _, err := scaffold.Init(root); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, body := range docs {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	now := func() time.Time { return time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC) }
	p, err := engine.Open(root, now)
	if err != nil {
		t.Fatal(err)
	}
	return &Ctx{Root: root, Project: p, Actor: engine.Human(), Now: now}
}

// kbTask legt die Aufgabe an und setzt Text und Frontmatter.
func kbTask(t *testing.T, c *Ctx, id, title, body string, kb, grant []string) {
	t.Helper()
	if _, err := c.Project.Create(id, title, engine.Human()); err != nil {
		t.Fatal(err)
	}
	tk, err := task.Find(c.Project.TasksDir(), id)
	if err != nil {
		t.Fatal(err)
	}
	tk.Body = body
	tk.KB = kb
	tk.Grant = grant
	if err := tk.Save(); err != nil {
		t.Fatal(err)
	}
}

func kbSuggestOf(t *testing.T, c *Ctx, id, role string) *KBSuggestView {
	t.Helper()
	v, err := kbSuggest(c, Args{"task": id, "role": role})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func kbPaths(list []KBSuggestion) []string {
	out := make([]string, 0, len(list))
	for _, s := range list {
		out = append(out, s.Path)
	}
	return out
}

// kbSnapshot liest den ganzen Baum als Pfad -> Inhalt, damit ein Test zeigen
// kann, dass ein Kommando nichts verändert hat.
func kbSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			out[rel+"/"] = "dir"
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			out[rel] = "link:" + target
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out[rel] = string(raw)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestKBSuggestRangiertDeterministisch prüft die zwei Eigenschaften, aus
// denen §4.7 die Offline-Forderung ableitet: gleiche Eingabe → gleiche
// Ausgabe, und eine Reihenfolge, die nicht von der Map-Iteration abhängt.
func TestKBSuggestRangiertDeterministisch(t *testing.T) {
	c := kbOpen(t, kbTestCfg, kbTestDocs)
	kbTask(t, c, "104", "OAuth Refresh", kbTestBody, nil, nil)

	want := kbSuggestOf(t, c, "104", "dev")
	for i := 0; i < 30; i++ {
		got := kbSuggestOf(t, c, "104", "dev")
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("durchlauf %d: ausgabe ändert sich:\n%+v\n%+v", i, got, want)
		}
	}

	// Rangfolge: die meisten und stärksten Begriffsüberschneidungen zuerst.
	got := kbPaths(want.Suggestions)
	expect := []string{
		"docs/glossary/refresh-token.md",  // refresh+token im Pfad, oauth+rotation im Text
		"docs/adr/0009-anbieterkosten.md", // oauth+refresh+token im Text
		"docs/eng/onboarding.md",          // oauth+refresh im Text
	}
	if !reflect.DeepEqual(got, expect) {
		t.Fatalf("reihenfolge = %v, erwartet %v", got, expect)
	}
	for i := 1; i < len(want.Suggestions); i++ {
		if want.Suggestions[i-1].Score < want.Suggestions[i].Score {
			t.Fatalf("scores nicht absteigend: %+v", want.Suggestions)
		}
	}
	// Jeder Treffer trägt einen nachvollziehbaren Grund.
	for _, s := range want.Suggestions {
		if !strings.HasPrefix(s.Reason, "begriffe: ") || s.Score <= 0 {
			t.Fatalf("vorschlag ohne begründung: %+v", s)
		}
	}
	if !strings.Contains(want.Suggestions[0].Reason, "refresh (pfad)") {
		t.Fatalf("begründung nennt den ort nicht: %q", want.Suggestions[0].Reason)
	}
}

// TestKBSuggestKeineTreffer: fehlender Treffer ist ein normaler leerer
// Bericht — kein Fehler, kein erfundener Vorschlag.
func TestKBSuggestKeineTreffer(t *testing.T) {
	c := kbOpen(t, kbTestCfg, kbTestDocs)
	kbTask(t, c, "105", "Quantencomputing", "## Beschreibung\n\nVerschränkung und Superposition.\n", nil, nil)

	v := kbSuggestOf(t, c, "105", "dev")
	if len(v.Suggestions) != 0 || len(v.AlreadyInContext) != 0 {
		t.Fatalf("erwartet leeren bericht, got %+v", v)
	}
	if v.Suggestions == nil {
		t.Fatal("suggestions muss [] serialisieren, nicht null")
	}
	if h := kbSuggestHuman(v); !strings.Contains(h, "keine treffer") {
		t.Fatalf("menschliche ausgabe ohne hinweis:\n%s", h)
	}
}

// TestKBSuggestVorhandeneReferenzen: was `kb:` schon referenziert, wird nicht
// doppelt vorgeschlagen — weder als einzelner Pfad (mit und ohne Endung) noch
// als Glob.
func TestKBSuggestVorhandeneReferenzen(t *testing.T) {
	c := kbOpen(t, kbTestCfg, kbTestDocs)

	// Ohne Endung greift derselbe .md-Fallback wie im taskRefs-Layer.
	kbTask(t, c, "104", "OAuth Refresh", kbTestBody, []string{"docs/glossary/refresh-token"}, nil)
	v := kbSuggestOf(t, c, "104", "dev")
	for _, s := range v.Suggestions {
		if s.Path == "docs/glossary/refresh-token.md" {
			t.Fatalf("bereits referenziertes dokument vorgeschlagen: %+v", s)
		}
	}
	if !reflect.DeepEqual(v.AlreadyReferenced, []string{"docs/glossary/refresh-token.md"}) {
		t.Fatalf("already_referenced = %v", v.AlreadyReferenced)
	}

	// Als Glob referenziert zählt jedes getroffene Dokument.
	kbTask(t, c, "107", "OAuth Refresh", kbTestBody, []string{"docs/adr/**"}, nil)
	v = kbSuggestOf(t, c, "107", "dev")
	for _, s := range v.Suggestions {
		if strings.HasPrefix(s.Path, "docs/adr/") {
			t.Fatalf("über glob referenziertes dokument vorgeschlagen: %+v", s)
		}
	}
	if !reflect.DeepEqual(v.AlreadyReferenced, []string{"docs/adr/0009-anbieterkosten.md"}) {
		t.Fatalf("already_referenced = %v", v.AlreadyReferenced)
	}
}

// TestKBSuggestSichtbarkeitUndDeny: vorgeschlagen wird nur, was die Rolle in
// dieser Spalte tatsächlich lesen darf — CanRead inklusive deny.
func TestKBSuggestSichtbarkeitUndDeny(t *testing.T) {
	c := kbOpen(t, kbTestCfg, kbTestDocs)
	kbTask(t, c, "104", "OAuth Refresh", kbTestBody, nil, nil)

	// dev: docs/intern/** ist denied, obwohl die Begriffe passen würden.
	v := kbSuggestOf(t, c, "104", "dev")
	for _, s := range append(v.Suggestions, v.AlreadyInContext...) {
		if strings.HasPrefix(s.Path, "docs/intern/") {
			t.Fatalf("deny ignoriert: %+v", s)
		}
	}

	// adrleser: der Grant reicht nur bis docs/adr/**.
	v = kbSuggestOf(t, c, "104", "adrleser")
	if got, expect := kbPaths(v.Suggestions), []string{"docs/adr/0009-anbieterkosten.md"}; !reflect.DeepEqual(got, expect) {
		t.Fatalf("adrleser sieht %v, erwartet %v", got, expect)
	}

	// ohnegrant: ohne grant bleibt jeder Layer leer — auch die Vorschläge.
	v = kbSuggestOf(t, c, "104", "ohnegrant")
	if len(v.Suggestions) != 0 || len(v.AlreadyInContext) != 0 {
		t.Fatalf("rolle ohne grant bekam vorschläge: %+v", v)
	}

	// Unbekannte Rolle ist ein Fehler mit Code, kein leerer Bericht.
	_, err := kbSuggest(c, Args{"task": "104", "role": "gibtsnicht"})
	if engine.AsError(err).Code != engine.CodeNoSuchRole {
		t.Fatalf("code = %v, erwartet NO_SUCH_ROLE", engine.AsError(err).Code)
	}
}

// TestKBSuggestTaskGrantVerengt: das `grant` aus dem Task-Frontmatter ist die
// unterste Ebene der Kaskade und verengt auch die Vorschläge.
func TestKBSuggestTaskGrantVerengt(t *testing.T) {
	c := kbOpen(t, kbTestCfg, kbTestDocs)
	kbTask(t, c, "104", "OAuth Refresh", kbTestBody, nil, []string{"eng"})

	v := kbSuggestOf(t, c, "104", "dev")
	if got, expect := kbPaths(v.Suggestions), []string{"docs/eng/onboarding.md"}; !reflect.DeepEqual(got, expect) {
		t.Fatalf("vorschläge = %v, erwartet %v (task grant verengt auf docs/eng/**)", got, expect)
	}
	// Der kb-Layer der Rolle liegt außerhalb des task grant — damit ist
	// conventions/api.md auch nicht mehr "schon im Kontext".
	if len(v.AlreadyInContext) != 0 {
		t.Fatalf("layer außerhalb des task grant als kontext gemeldet: %+v", v.AlreadyInContext)
	}
}

// TestKBSuggestKontextLayerWirdGekennzeichnet: ein Treffer, den die Rolle über
// ihre Layer ohnehin im Kontext hat, wird als solcher gemeldet statt als
// scheinbarer Mehrwert verkauft — und landet nicht im Übernehmen-Block.
func TestKBSuggestKontextLayerWirdGekennzeichnet(t *testing.T) {
	c := kbOpen(t, kbTestCfg, kbTestDocs)
	kbTask(t, c, "104", "OAuth Refresh", kbTestBody, nil, nil)

	v := kbSuggestOf(t, c, "104", "dev")
	var found *KBSuggestion
	for i := range v.AlreadyInContext {
		if v.AlreadyInContext[i].Path == "docs/conventions/api.md" {
			found = &v.AlreadyInContext[i]
		}
	}
	if found == nil {
		t.Fatalf("layer-treffer fehlt in already_in_context: %+v", v.AlreadyInContext)
	}
	if found.ContextVia != "kb" {
		t.Fatalf("context_via = %q, erwartet kb", found.ContextVia)
	}
	for _, s := range v.Suggestions {
		if s.Path == "docs/conventions/api.md" {
			t.Fatalf("layer-treffer steht in den vorschlägen: %+v", s)
		}
	}

	h := kbSuggestHuman(v)
	if !strings.Contains(h, "docs/conventions/api.md") {
		t.Fatalf("menschliche ausgabe kennzeichnet den layer-treffer nicht:\n%s", h)
	}
	// Der direkt übernehmbare Block enthält ihn nicht.
	i := strings.Index(h, "kb:\n")
	if i < 0 {
		t.Fatalf("ausgabe ohne kb:-block:\n%s", h)
	}
	block := h[i:]
	if j := strings.Index(block, "\n\n"); j >= 0 {
		block = block[:j]
	}
	if strings.Contains(block, "docs/conventions/api.md") {
		t.Fatalf("layer-treffer im übernehmen-block:\n%s", block)
	}
}

// TestKBSuggestÄndertKeineDateien: das Kommando ist strikt lesend. Der
// ganze Baum vorher und nachher muss byte-gleich sein.
func TestKBSuggestÄndertKeineDateien(t *testing.T) {
	c := kbOpen(t, kbTestCfg, kbTestDocs)
	kbTask(t, c, "104", "OAuth Refresh", kbTestBody, []string{"docs/adr/0009-anbieterkosten.md"}, nil)

	vor := kbSnapshot(t, c.Root)
	kbSuggestOf(t, c, "104", "dev")
	kbSuggestOf(t, c, "104", "adrleser")
	kbSuggestOf(t, c, "104", "ohnegrant")
	nach := kbSnapshot(t, c.Root)

	if !reflect.DeepEqual(vor, nach) {
		for k := range vor {
			if vor[k] != nach[k] {
				t.Errorf("datei verändert: %s", k)
			}
		}
		for k := range nach {
			if _, ok := vor[k]; !ok {
				t.Errorf("datei neu: %s", k)
			}
		}
		t.Fatal("kb suggest hat dateien verändert")
	}
}

// TestKBSuggestSymlinkUndGroessenlimit: Symlinks verfolgt der Baum nicht,
// und das Größenlimit des Kontexts gilt für Kandidaten ebenso.
func TestKBSuggestSymlinkUndGroessenlimit(t *testing.T) {
	c := kbOpen(t, kbTestCfg, kbTestDocs)

	// Ein Symlink auf ein passendes Dokument ist kein Kandidat.
	if err := os.Symlink("adr/0009-anbieterkosten.md", filepath.Join(c.Root, "docs", "link.md")); err != nil {
		t.Fatal(err)
	}
	// Eine zu große Datei mit vielen passenden Begriffen ebenso wenig.
	big := "# OAuth Refresh\n\n" + strings.Repeat("oauth refresh token rotation\n", assemble.MaxDocBytes/26+1)
	if err := os.WriteFile(filepath.Join(c.Root, "docs", "gross.md"), []byte(big), 0o644); err != nil {
		t.Fatal(err)
	}

	kbTask(t, c, "104", "OAuth Refresh", kbTestBody, nil, nil)
	v := kbSuggestOf(t, c, "104", "dev")
	for _, s := range append(v.Suggestions, v.AlreadyInContext...) {
		if s.Path == "docs/link.md" {
			t.Fatalf("symlink vorgeschlagen: %+v", s)
		}
		if s.Path == "docs/gross.md" {
			t.Fatalf("datei über dem Größenlimit vorgeschlagen: %+v", s)
		}
	}
}

// TestKBSuggestUnbekannteAufgabe: ohne Aufgabe im Log gibt es nichts, womit
// gerechnet werden könnte — Fehler mit Code statt leerem Bericht.
func TestKBSuggestUnbekannteAufgabe(t *testing.T) {
	c := kbOpen(t, kbTestCfg, kbTestDocs)
	_, err := kbSuggest(c, Args{"task": "999", "role": "dev"})
	if engine.AsError(err).Code != engine.CodeNoSuchTask {
		t.Fatalf("code = %v, erwartet NO_SUCH_TASK", engine.AsError(err).Code)
	}
}

// TestKBSuggestHumanForm prüft die menschlicher Ausgabe: rangierte Pfade mit
// Score und Begründung, dazu ein direkt übernehmbarer `kb:`-Block in
// Rangfolge.
func TestKBSuggestHumanForm(t *testing.T) {
	c := kbOpen(t, kbTestCfg, kbTestDocs)
	kbTask(t, c, "104", "OAuth Refresh", kbTestBody, nil, nil)

	h := kbSuggestHuman(kbSuggestOf(t, c, "104", "dev"))
	for _, want := range []string{
		"task 104 · rolle dev · spalte backlog",
		"1. docs/glossary/refresh-token.md  score 12",
		"2. docs/adr/0009-anbieterkosten.md  score 5",
		"3. docs/eng/onboarding.md  score 4",
		"begriffe: refresh (pfad)",
		"kb:\n  - docs/glossary/refresh-token.md\n  - docs/adr/0009-anbieterkosten.md\n  - docs/eng/onboarding.md\n",
	} {
		if !strings.Contains(h, want) {
			t.Fatalf("ausgabe enthält %q nicht:\n%s", want, h)
		}
	}
	// Rangfolge im Block entspricht der Rangfolge der Liste.
	if strings.Index(h, "1. docs/glossary") > strings.Index(h, "2. docs/adr") {
		t.Fatalf("rangfolge in der ausgabe stimmt nicht:\n%s", h)
	}
}

// kbTestCfgLayers ist kbTestCfg mit taskRefs-Layer in beiden Reihenfolgen:
// dev hat kb vor taskRefs, devfront taskRefs vor kb.
const kbTestCfgLayers = `{
 "version":1,
 "board":{"states":["backlog","doing","done"]},
 "transitions":[{"from":"backlog","to":"doing"},{"from":"doing","to":"done"}],
 "scopes":{"docs":{"read":["docs/**"]}},
 "roles":{
   "dev":{"grant":["docs"],"deny":["docs/intern/**"],
     "layers":[{"type":"kb","paths":["docs/conventions/**"]},{"type":"taskRefs"}]},
   "devfront":{"grant":["docs"],"deny":["docs/intern/**"],
     "layers":[{"type":"taskRefs"},{"type":"kb","paths":["docs/conventions/**"]}]}
 }}`

func kbContains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// TestKBSuggestAlreadyReferencedNurLesbare (Review-Befund 1): Ein Glob wie
// docs/** trifft lesbare und denied Dateien. Zur Entdopplung zählt jeder
// Treffer — sichtbar in Human und JSON werden aber nur Pfade, die die Rolle
// lesen darf.
func TestKBSuggestAlreadyReferencedNurLesbare(t *testing.T) {
	c := kbOpen(t, kbTestCfg, kbTestDocs)
	kbTask(t, c, "104", "OAuth Refresh", kbTestBody, []string{"docs/**"}, nil)

	v := kbSuggestOf(t, c, "104", "dev")
	if len(v.Suggestions) != 0 || len(v.AlreadyInContext) != 0 {
		t.Fatalf("alles referenziert, erwartet leere listen: %+v", v)
	}
	if len(v.AlreadyReferenced) == 0 {
		t.Fatal("already_referenced leer trotz kb: docs/**")
	}
	for _, p := range v.AlreadyReferenced {
		if strings.HasPrefix(p, "docs/intern/") {
			t.Fatalf("deny-ausgeschlossener pfad in already_referenced: %s", p)
		}
	}
	for _, want := range []string{"docs/adr/0009-anbieterkosten.md", "docs/garten/pflanzen.md", "docs/glossary/refresh-token.md"} {
		if !kbContains(v.AlreadyReferenced, want) {
			t.Fatalf("lesbare referenz %s fehlt: %v", want, v.AlreadyReferenced)
		}
	}
	if h := kbSuggestHuman(v); strings.Contains(h, "docs/intern") {
		t.Fatalf("human-ausgabe listet denied pfad:\n%s", h)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "docs/intern") {
		t.Fatalf("json listet denied pfad: %s", raw)
	}

	// adrleser darf nur docs/adr/** lesen — auch die Referenzliste folgt dem.
	v = kbSuggestOf(t, c, "104", "adrleser")
	if !reflect.DeepEqual(v.AlreadyReferenced, []string{"docs/adr/0009-anbieterkosten.md"}) {
		t.Fatalf("adrleser: already_referenced = %v", v.AlreadyReferenced)
	}
}

// TestKBSuggestLayerTrefferKbVorTaskRefs (Review-Befund 2, Fall kb vor
// taskRefs): Steht der kb-Layer vor taskRefs, ändert ein zusätzlicher Verweis
// auf ein bereits enthaltenes Dokument den Kontext nicht. Der Vergleich von
// Blöcken und Markdown muss das zeigen — der Treffer bleibt
// already_in_context.
func TestKBSuggestLayerTrefferKbVorTaskRefs(t *testing.T) {
	c := kbOpen(t, kbTestCfgLayers, kbTestDocs)
	kbTask(t, c, "104", "OAuth Refresh", kbTestBody, nil, nil)

	v := kbSuggestOf(t, c, "104", "dev")
	var found *KBSuggestion
	for i := range v.AlreadyInContext {
		if v.AlreadyInContext[i].Path == "docs/conventions/api.md" {
			found = &v.AlreadyInContext[i]
		}
	}
	if found == nil || found.ContextVia != "kb" {
		t.Fatalf("erwartet already_in_context über layer kb: %+v", v.AlreadyInContext)
	}
	for _, s := range v.Suggestions {
		if s.Path == "docs/conventions/api.md" {
			t.Fatalf("unveränderter treffer als vorschlag einsortiert: %+v", s)
		}
	}
	if v.TakeOver != nil && kbContains(v.TakeOver.Entries, "docs/conventions/api.md") {
		t.Fatalf("unveränderter treffer im übernehmen-block: %+v", v.TakeOver)
	}
	if h := kbSuggestHuman(v); !strings.Contains(h, "unverändert gerendert") {
		t.Fatalf("ausgabe ohne geprüft-hinweis:\n%s", h)
	}
}

// TestKBSuggestLayerTrefferTaskRefsVorKb (Review-Befund 2, Fall taskRefs vor
// kb): Steht taskRefs vor dem kb-Layer, verschiebt der zusätzliche Verweis
// das Dokument nach vorn — Kind/Stable und damit das Cache-Präfix ändern
// sich. Das ist eine echte Änderung und muss als Vorschlag mit Begründung
// erscheinen, nicht still als wertlos einsortiert werden.
func TestKBSuggestLayerTrefferTaskRefsVorKb(t *testing.T) {
	c := kbOpen(t, kbTestCfgLayers, kbTestDocs)
	kbTask(t, c, "104", "OAuth Refresh", kbTestBody, nil, nil)

	v := kbSuggestOf(t, c, "104", "devfront")
	var found *KBSuggestion
	for i := range v.Suggestions {
		if v.Suggestions[i].Path == "docs/conventions/api.md" {
			found = &v.Suggestions[i]
		}
	}
	if found == nil {
		t.Fatalf("verschiebender treffer fehlt in den vorschlägen: %+v", v)
	}
	if !strings.Contains(found.Reason, `von layer "kb" nach "taskRefs"`) {
		t.Fatalf("begründung ohne verschiebung: %q", found.Reason)
	}
	// Die Stable-/Präfix-Aussage muss aus dem Vergleich stammen, nicht aus
	// einer Pauschale: hier wechselt das Dokument von stable (kb) zu
	// nicht-stabil (taskRefs) und das Präfix von 1 auf 0 Blöcke.
	if !strings.Contains(found.Reason, "stable true→false") {
		t.Fatalf("begründung ohne abgeleiteten stable-fakt: %q", found.Reason)
	}
	if !strings.Contains(found.Reason, "cache-präfix 1→0") {
		t.Fatalf("begründung ohne abgeleiteten präfix-fakt: %q", found.Reason)
	}
	for _, s := range v.AlreadyInContext {
		if s.Path == "docs/conventions/api.md" {
			t.Fatalf("echte änderung als unverändert einsortiert: %+v", s)
		}
	}
	// Als Vorschlag gehört er auch in den Übernehmen-Block.
	if v.TakeOver == nil || !kbContains(v.TakeOver.Entries, "docs/conventions/api.md") {
		t.Fatalf("verschiebender treffer fehlt im übernehmen-block: %+v", v.TakeOver)
	}
	if h := kbSuggestHuman(v); !strings.Contains(h, `von layer "kb" nach "taskRefs"`) {
		t.Fatalf("human-ausgabe ohne verschiebungs-begründung:\n%s", h)
	}
}

// TestKBSuggestTakeOverBlock (Review-Befund 3, nachgeschärft): Die
// Übernahmestruktur nennt nur die neuen Vorschlagspfade. Bei vorhandenem
// `kb:`-Schlüssel ist der Modus "append" und die Human-Ausgabe verweist auf
// die manuelle Übernahme — Original-Einträge und ihr YAML-Stil bleiben
// unangetastet, kein gesperrter Verweis erscheint. Ohne Schlüssel wird ein
// vollständiger neuer Block ausgegeben ("create").
func TestKBSuggestTakeOverBlock(t *testing.T) {
	c := kbOpen(t, kbTestCfg, kbTestDocs)

	// Vorhandene Einträge (Glob + Eintrag ohne Endung): append-Modus, nur
	// die neuen Pfade in der Ausgabe, Originale nicht wiederholt.
	kbTask(t, c, "104", "OAuth Refresh", kbTestBody, []string{"docs/adr/**", "docs/glossary/refresh-token"}, nil)
	v := kbSuggestOf(t, c, "104", "dev")
	if v.TakeOver == nil || v.TakeOver.Mode != kbModeAppend {
		t.Fatalf("take_over = %+v, erwartet mode=append", v.TakeOver)
	}
	if want := []string{"docs/eng/onboarding.md"}; !reflect.DeepEqual(v.TakeOver.Entries, want) {
		t.Fatalf("entries = %v, erwartet %v (nur neue vorschläge)", v.TakeOver.Entries, want)
	}
	h := kbSuggestHuman(v)
	if !strings.Contains(h, "manuell in die vorhandene `kb:`-liste übernehmen") {
		t.Fatalf("ausgabe ohne hinweis auf manuelle übernahme:\n%s", h)
	}
	if strings.Contains(h, "\nkb:\n") {
		t.Fatalf("zweiter kb:-schlüssel in ausgabe:\n%s", h)
	}
	if strings.Contains(h, "docs/adr/**") || strings.Contains(h, "docs/glossary/refresh-token\n") {
		t.Fatalf("original-einträge wurden wiederholt:\n%s", h)
	}
	if strings.Contains(h, "\n  - docs/eng/onboarding.md\n") {
		t.Fatalf("append ausgabe enthält eine feste YAML-liste:\n%s", h)
	}

	// Explizit denied Originalverweis plus neue Treffer: der gesperrte Pfad
	// darf weder in Human noch in JSON auftauchen.
	kbTask(t, c, "105", "OAuth Refresh", kbTestBody, []string{"docs/intern/geheim.md"}, nil)
	v = kbSuggestOf(t, c, "105", "dev")
	if v.TakeOver == nil || v.TakeOver.Mode != kbModeAppend {
		t.Fatalf("take_over = %+v, erwartet mode=append", v.TakeOver)
	}
	if len(v.TakeOver.Entries) == 0 {
		t.Fatal("erwartet neue vorschläge trotz denied originalverweis")
	}
	h = kbSuggestHuman(v)
	if strings.Contains(h, "docs/intern") {
		t.Fatalf("human-ausgabe enthält denied originalverweis:\n%s", h)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "docs/intern") {
		t.Fatalf("json enthält denied originalverweis: %s", raw)
	}

	// Vorhandener, aber leerer `kb:`-Schlüssel zählt als vorhanden —
	// erkannt am Frontmatter, nicht an len(tk.KB).
	kbTaskMitLeeremKB(t, c, "106", "OAuth Refresh", kbTestBody)
	v = kbSuggestOf(t, c, "106", "dev")
	if v.TakeOver == nil || v.TakeOver.Mode != kbModeAppend {
		t.Fatalf("leerer schlüssel: take_over = %+v, erwartet mode=append", v.TakeOver)
	}

	// Ohne vorhandenen Schlüssel: vollständiger neuer Block (create).
	kbTask(t, c, "107", "OAuth Refresh", kbTestBody, nil, nil)
	v = kbSuggestOf(t, c, "107", "dev")
	if v.TakeOver == nil || v.TakeOver.Mode != kbModeCreate {
		t.Fatalf("take_over = %+v, erwartet mode=create", v.TakeOver)
	}
	if len(v.TakeOver.Entries) == 0 || v.TakeOver.Entries[0] != "docs/glossary/refresh-token.md" {
		t.Fatalf("entries = %v", v.TakeOver.Entries)
	}
	h = kbSuggestHuman(v)
	if !strings.Contains(h, "direkt übernehmbar in das frontmatter") ||
		!strings.Contains(h, "\nkb:\n  - docs/glossary/refresh-token.md\n") {
		t.Fatalf("ausgabe ohne vollständigen neuen block:\n%s", h)
	}

	// Vorhandenes kb, aber keine neuen Vorschläge: kein Block.
	kbTask(t, c, "108", "Quantencomputing", "## Beschreibung\n\nVerschränkung und Superposition.\n", []string{"docs/**"}, nil)
	v = kbSuggestOf(t, c, "108", "dev")
	if v.TakeOver != nil {
		t.Fatalf("take_over ohne vorschläge = %+v", v.TakeOver)
	}
	if len(v.AlreadyReferenced) == 0 {
		t.Fatal("already_referenced leer trotz kb: docs/**")
	}
	if h := kbSuggestHuman(v); strings.Contains(h, "\nkb:\n") {
		t.Fatalf("übernehmen-block ohne vorschläge:\n%s", h)
	}
}

// TestKBSuggestAppendBeruecksichtigtVorhandeneYAMLStile verhindert, dass die
// Human-Ausgabe bei Flow-Stil oder abweichender Einrückung eine scheinbar
// direkt einfügefertige, aber ungültige YAML-Ergänzung ausgibt.
func TestKBSuggestAppendBeruecksichtigtVorhandeneYAMLStile(t *testing.T) {
	tests := []struct {
		name  string
		id    string
		front string
	}{
		{name: "flow", id: "109", front: `kb: ["docs/adr/**"]`},
		{name: "einrueckung", id: "110", front: "kb:\n    - docs/adr/0009-anbieterkosten.md"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := kbOpen(t, kbTestCfg, kbTestDocs)
			kbTaskMitRohemKB(t, c, tc.id, "OAuth Refresh", kbTestBody, tc.front)
			v := kbSuggestOf(t, c, tc.id, "dev")
			if v.TakeOver == nil || v.TakeOver.Mode != kbModeAppend {
				t.Fatalf("take_over = %+v, erwartet mode=append", v.TakeOver)
			}
			h := kbSuggestHuman(v)
			if !strings.Contains(h, "manuell in die vorhandene `kb:`-liste übernehmen") {
				t.Fatalf("ausgabe ohne manuellen Übernahmehinweis:\n%s", h)
			}
			if strings.Contains(h, "\nkb:\n") {
				t.Fatalf("append ausgabe enthält einen neuen kb:-Block:\n%s", h)
			}
			for _, path := range v.TakeOver.Entries {
				if strings.Contains(h, "\n  - "+path+"\n") {
					t.Fatalf("append ausgabe enthält eine feste YAML-Zeile für %s:\n%s", path, h)
				}
			}
		})
	}
}

// kbTaskMitRohemKB ergänzt eine Task-Datei um einen bestimmten, zuvor mit
// task.Load validierten kb-Block. So testen Flow-Stil und Einrückung die
// tatsächliche Datei und nicht nur eine nachgebaute View.
func kbTaskMitRohemKB(t *testing.T, c *Ctx, id, title, body, front string) {
	t.Helper()
	kbTask(t, c, id, title, body, nil, nil)
	tk, err := task.Find(c.Project.TasksDir(), id)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(tk.Path)
	if err != nil {
		t.Fatal(err)
	}
	out := strings.Replace(string(raw), "schema:", front+"\nschema:", 1)
	if out == string(raw) {
		t.Fatal("schema:-zeile nicht gefunden")
	}
	if err := os.WriteFile(tk.Path, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := task.Load(tk.Path); err != nil {
		t.Fatalf("test-frontmatter ist ungültig: %v", err)
	}
}

// kbTaskMitLeeremKB legt eine Aufgabe mit vorhandenem, aber leerem
// `kb:`-Schlüssel an (`kb: []` im Frontmatter). Save() lässt leere Listen
// weg (omitempty), darum wird die Zeile von Hand ergänzt.
func kbTaskMitLeeremKB(t *testing.T, c *Ctx, id, title, body string) {
	t.Helper()
	kbTask(t, c, id, title, body, nil, nil)
	tk, err := task.Find(c.Project.TasksDir(), id)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(tk.Path)
	if err != nil {
		t.Fatal(err)
	}
	out := strings.Replace(string(raw), "schema:", "kb: []\nschema:", 1)
	if out == string(raw) {
		t.Fatal("schema:-zeile nicht gefunden")
	}
	if err := os.WriteFile(tk.Path, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
	// Gegenprobe: die Datei muss weiter laden und der Schlüssel muss da sein.
	if _, err := task.Load(tk.Path); err != nil {
		t.Fatalf("datei mit leerem kb: lädt nicht: %s", err)
	}
	front, _, err := task.LoadFront(tk.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !front.Has("kb") {
		t.Fatal("front.Has(\"kb\") ist false trotz kb: []")
	}
}

// TestKBSuggestRefWirkungFehlerPfad (Review-Befund 2): Schlägt der zweite
// assemble.Build fehl, darf der Treffer niemals als nachweislich unverändert
// gelten — der Fehler wird zurückgegeben, nicht verschluckt. Über die
// öffentliche Schnittstelle ist der Zweig nicht auslösbar (der zweite Build
// hat denselben Config- und Grant-Aufbau wie der erste, erfolgreiche), darum
// wird der Helper direkt mit einer Config getestet, in der die Rolle fehlt.
func TestKBSuggestRefWirkungFehlerPfad(t *testing.T) {
	c := kbOpen(t, kbTestCfg, kbTestDocs)
	tree, err := assemble.Walk(c.Root)
	if err != nil {
		t.Fatal(err)
	}
	res := &assemble.Result{Input: render.Input{}}
	tk := &task.Task{ID: "1", Title: "Probe"}
	changed, _, err := kbRefWirkung(c, tree, res, tk, "backlog", "gibtsnicht", nil, "docs/x.md", "kb")
	if err == nil {
		t.Fatal("fehler des zweiten builds wurde verschluckt — wäre als gleichheit gewertet worden")
	}
	if changed {
		t.Fatal("fehlerhafter vergleich als änderung gemeldet")
	}
}
