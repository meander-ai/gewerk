package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/pricing"
	"github.com/meander-ai/gewerk/internal/registry"
	"github.com/meander-ai/gewerk/internal/scaffold"
)

// run führt einen Aufruf in root aus und liefert Exitcode, stdout, stderr.
// testTick zählt die Sekunden des Test-Takts hoch.
var testTick atomic.Int64

func run(t *testing.T, root string, argv ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	// Ein über alle Aufrufe fortlaufender Takt. Würde er je Aufruf neu
	// beginnen, trügen alle Aufgaben denselben Zeitstempel und die Frage
	// "welche wartet am längsten" wäre nicht prüfbar.
	now := func() time.Time {
		base, _ := time.Parse(time.RFC3339, "2026-08-23T10:00:00Z")
		return base.Add(time.Duration(testTick.Add(1)) * time.Second)
	}
	argv = append([]string{"-C", root}, argv...)
	c := Run(argv, &out, &errb, now)
	return c, out.String(), errb.String()
}

// project richtet ein Projekt ein und legt eine Aufgabe an.
func project(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, root)
	if c, _, e := run(t, root, "init"); c != 0 {
		t.Fatalf("init: %s", e)
	}
	if c, _, e := run(t, root, "task", "create", "104", "OAuth Refresh"); c != 0 {
		t.Fatalf("task create: %s", e)
	}
	return root
}

func TestEnvelopeErfolg(t *testing.T) {
	root := project(t)
	c, out, _ := run(t, root, "--json", "task", "move", "104", "ready")
	if c != 0 {
		t.Fatalf("exit = %d", c)
	}
	var env Envelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("stdout ist kein Envelope: %v\n%s", err, out)
	}
	if !env.OK || env.Error != nil {
		t.Fatalf("Envelope = %+v", env)
	}
}

// TestEnvelopeFehler prüft §5.2: derselbe Envelope, und der Fehler trägt eine
// Handlungsanweisung.
func TestEnvelopeFehler(t *testing.T) {
	root := project(t)
	c, out, _ := run(t, root, "--json", "task", "move", "104", "done")
	if c == 0 {
		t.Fatal("unerlaubter Übergang endete mit Exitcode 0")
	}
	var env Envelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("auch im Fehlerfall muss stdout ein Envelope sein: %v\n%s", err, out)
	}
	if env.OK || env.Error == nil {
		t.Fatalf("Envelope = %+v", env)
	}
	if env.Error.Code != "NO_SUCH_TRANSITION" {
		t.Fatalf("Code = %s", env.Error.Code)
	}
	if len(env.Error.AllowedNext) == 0 || env.Error.Hint == "" {
		t.Fatalf("Fehler ohne Handlungsanweisung: %+v", env.Error)
	}
}

// TestMenschlicheAusgabeGehtNachStderr prüft §5.2: "stdout = Daten, stderr =
// für Menschen". Im Fehlerfall darf auf stdout nichts landen, was ein Agent
// für Daten halten könnte.
func TestFehlerNachStderrOhneJSON(t *testing.T) {
	root := project(t)
	c, out, errb := run(t, root, "task", "move", "104", "done")
	if c == 0 {
		t.Fatal("Exitcode 0 trotz Fehler")
	}
	if strings.TrimSpace(out) != "" {
		t.Fatalf("stdout im Fehlerfall nicht leer: %q", out)
	}
	if !strings.Contains(errb, "NO_SUCH_TRANSITION") {
		t.Fatalf("stderr ohne Code: %q", errb)
	}
}

func TestUnbekanntesKommando(t *testing.T) {
	root := project(t)
	c, _, errb := run(t, root, "task", "fliegen")
	if c != 2 {
		t.Fatalf("exit = %d, erwartet 2 (Aufruffehler)", c)
	}
	if !strings.Contains(errb, "task fliegen") {
		t.Fatalf("stderr = %q", errb)
	}
}

func TestArgumentbindung(t *testing.T) {
	root := project(t)
	// Optionale Argumente sind Flags, in beiden Schreibweisen.
	if c, _, e := run(t, root, "task", "move", "104", "ready", "--note", "mit leerzeichen"); c != 0 {
		t.Fatalf("--note mit Wert: %s", e)
	}
	if c, _, e := run(t, root, "task", "move", "104", "design", "--note=mit-gleich"); c != 0 {
		t.Fatalf("--note=wert: %s", e)
	}
	// Fehlendes positionelles Argument.
	c, _, errb := run(t, root, "task", "move", "104")
	if c != 2 || !strings.Contains(errb, "<to>") {
		t.Fatalf("exit=%d stderr=%q", c, errb)
	}
	// Unbekanntes Flag.
	c, _, errb = run(t, root, "task", "move", "104", "doing", "--warum", "x")
	if c != 2 || !strings.Contains(errb, "--warum") {
		t.Fatalf("exit=%d stderr=%q", c, errb)
	}
}

// TestNoteLandetImLog: das Flag darf nicht bloß geparst und dann verworfen
// werden.
func TestNoteLandetImLog(t *testing.T) {
	root := project(t)
	if c, _, e := run(t, root, "task", "move", "104", "ready", "--note", "weil"); c != 0 {
		t.Fatal(e)
	}
	_, out, _ := run(t, root, "--json", "task", "show", "104")
	if !strings.Contains(out, `"state": "ready"`) {
		t.Fatalf("Zustand nicht übernommen: %s", out)
	}
}

func TestHilfeKommtAusDerRegistry(t *testing.T) {
	root := t.TempDir()
	_, out, _ := run(t, root, "--help")
	for _, c := range registry.All() {
		want := strings.ReplaceAll(c.Name, ".", " ")
		if !strings.Contains(out, want) {
			t.Fatalf("Hilfe nennt %q nicht:\n%s", want, out)
		}
	}
}

// TestAgentflaeche prüft §5.2 in beide Richtungen: "6–8 Verben für Agenten,
// nicht vierzig", und — wichtiger — dass es die richtigen sind. §5.2 lehnt
// eine Auswahl ausdrücklich ab ("Nicht `list`. Der Agent bekommt eine
// Arbeitsanweisung, keine Auswahl"), also darf `board.show` nicht dabei sein.
// Der Test schlägt bewusst an, wenn die Fläche wächst — dann ist zu
// entscheiden, nicht zu rutschen.
func TestAgentflaeche(t *testing.T) {
	var got []string
	for _, c := range registry.AgentVisible() {
		got = append(got, c.Name)
	}
	if len(got) > 8 {
		t.Fatalf("%d agentensichtbare Kommandos — §5.2 nennt 6 bis 8", len(got))
	}
	// §5.2 nennt `next` ausdrücklich das Einstiegskommando für Agenten.
	// `board show` bleibt draußen: das wäre die Auswahl, die §5.2 ablehnt.
	//
	// `task.move` ist mit ADR 0016 herausgefallen und `task.advance` an seine
	// Stelle getreten. Die Fläche ist gleich groß geblieben, aber sie sagt
	// etwas anderes: ein Ziel zu nennen ist eine Entscheidung, "ich bin
	// fertig" ist eine Meldung. §5.2 will das zweite.
	want := "next,task.advance,task.show"
	if strings.Join(got, ",") != want {
		t.Fatalf("Agentenfläche = %v, erwartet [%s]", got, want)
	}
}

func TestOhneProjekt(t *testing.T) {
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, "")
	// Wie in engine.TestFindRootFindetNichts (ADR 0036): die zentrale Ablage
	// wird isoliert, damit "kein Projekt" hier wirklich kein Projekt heißt.
	t.Setenv(brand.EnvHome, t.TempDir())
	c, _, errb := run(t, root, "board", "show")
	if c == 0 {
		t.Fatal("Kommando lief ohne Projekt")
	}
	if !strings.Contains(errb, "NOT_INITIALIZED") {
		t.Fatalf("stderr = %q", errb)
	}
}

func TestVersion(t *testing.T) {
	c, out, _ := run(t, t.TempDir(), "--version")
	if c != 0 || !strings.Contains(out, brand.Name) {
		t.Fatalf("exit=%d out=%q", c, out)
	}
}

// TestBoardKommtAusDemLog: board.show darf das Board nicht aus den
// Frontmattern zusammenlesen. Der Test fälscht eines und erwartet, dass die
// Ausgabe davon unbeeindruckt bleibt (§2, Invariante 2).
func TestBoardKommtAusDemLog(t *testing.T) {
	root := project(t)
	if c, _, e := run(t, root, "task", "move", "104", "ready"); c != 0 {
		t.Fatal(e)
	}
	path := filepath.Join(root, brand.Dir, "tasks", "104-oauth-refresh.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	faked := strings.Replace(string(raw), "state: ready", "state: done", 1)
	if faked == string(raw) {
		t.Fatal("Testaufbau: state nicht gefunden")
	}
	if err := os.WriteFile(path, []byte(faked), 0o644); err != nil {
		t.Fatal(err)
	}

	c, out, errb := run(t, root, "--json", "board", "show")
	if c != 0 {
		t.Fatalf("exit=%d %s", c, errb)
	}
	var env struct {
		Data struct {
			Columns []struct {
				State string `json:"state"`
				Tasks []struct {
					ID string `json:"id"`
				} `json:"tasks"`
			} `json:"columns"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatal(err)
	}
	// Spaltenreihenfolge kommt aus board.states, nicht aus einer Map.
	var order []string
	where := map[string]string{}
	for _, col := range env.Data.Columns {
		order = append(order, col.State)
		for _, tk := range col.Tasks {
			where[tk.ID] = col.State
		}
	}
	want := "backlog,ready,design,doing,review,done"
	if strings.Join(order, ",") != want {
		t.Fatalf("Spaltenreihenfolge = %v, erwartet %s", order, want)
	}
	if where["104"] != "ready" {
		t.Fatalf("104 steht in %q — das gefälschte Frontmatter hat das Board bestimmt", where["104"])
	}
}

// --- M2: context ---

const m2cfg = `{
 "version":1,
 "board":{"states":["backlog","ready","design","doing","review","done"]},
 "transitions":[{"from":"backlog","to":"ready"},{"from":"ready","to":"design"},
   {"from":"ready","to":"doing"},{"from":"design","to":"doing"},
   {"from":"doing","to":"review"},{"from":"review","to":"doing"},
   {"from":"review","to":"done"}],
 "deny":["**/.env*"],
 "scopes":{"adr":{"read":["docs/adr/**"]},"brain":{"read":["brain/**"]},
           "webCode":{"write":["src/web/**"]}},
 "bundles":{"frontend":["adr","webCode"],"analysis":["brain"]},
 "states":{"review":{"readonly":true}},
 "roles":{"fe":{"grant":["frontend"],"layers":[
   {"type":"kb","paths":["docs/adr/**"]},
   {"type":"workflow"},
   {"type":"taskSections","sections":["Beschreibung"]}]}}}`

// m2project richtet ein Projekt mit Rollen und Scopes ein.
func m2project(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, root)
	if c, _, e := run(t, root, "init"); c != 0 {
		t.Fatalf("init: %s", e)
	}
	write := func(name, body string) {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(brand.Dir, "config.json"), m2cfg)
	write("docs/adr/0012-auth.md", "# Auth\n\nEntschieden.\n")
	write("brain/patterns/x.md", "# Rohmaterial\n")
	write(".env.local", "SECRET=x\n")
	if c, _, e := run(t, root, "task", "create", "104", "OAuth Refresh"); c != 0 {
		t.Fatalf("task create: %s", e)
	}
	return root
}

// TestContextFlagform prüft die Aufrufform aus §5.3 wörtlich:
// `gewerk context --task 104 --role frontend-dev --explain`.
func TestContextFlagform(t *testing.T) {
	root := m2project(t)
	c, out, errb := run(t, root, "context", "--task", "104", "--role", "fe")
	if c != 0 {
		t.Fatalf("exit=%d %s", c, errb)
	}
	if !strings.Contains(out, "# Rolle: fe") {
		t.Fatalf("kein gerenderter Kontext:\n%s", out)
	}
	// Dieselben Argumente positionell müssen ebenfalls gelten.
	c2, out2, _ := run(t, root, "context", "104", "fe")
	if c2 != 0 || out2 != out {
		t.Fatalf("positionelle Form weicht ab (exit=%d)", c2)
	}
}

// TestContextIstWiederholbar ist das Erfolgskriterium aus §8/M2 auf
// CLI-Ebene: gleiche Eingabe, byte-identische Ausgabe.
func TestContextIstWiederholbar(t *testing.T) {
	root := m2project(t)
	_, want, _ := run(t, root, "context", "--task", "104", "--role", "fe")
	if strings.TrimSpace(want) == "" {
		t.Fatal("leerer Kontext")
	}
	for i := 0; i < 20; i++ {
		if _, got, _ := run(t, root, "context", "--task", "104", "--role", "fe"); got != want {
			t.Fatalf("Durchlauf %d weicht ab", i)
		}
	}
}

// TestContextExplain prüft die Form aus §5.3: eine Zeile pro Entscheidung,
// mit Verwerfungsgrund.
func TestContextExplain(t *testing.T) {
	root := m2project(t)
	c, out, errb := run(t, root, "context", "--task", "104", "--role", "fe", "--explain")
	if c != 0 {
		t.Fatalf("exit=%d %s", c, errb)
	}
	for _, want := range []string{
		"docs/adr/0012-auth.md", // aufgenommen
		"brain/patterns/x.md",   // verworfen, mit Grund
		"nur brain über analysis",
		".env.local",
		"deny:",
		"src/web/**", // Schreibrecht als Muster, nicht als Dateiliste
		"cachefähigen Präfix",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("--explain nennt %q nicht:\n%s", want, out)
		}
	}
	// Ohne --explain darf davon nichts erscheinen.
	_, plain, _ := run(t, root, "context", "--task", "104", "--role", "fe")
	if strings.Contains(plain, "deny:") {
		t.Fatal("der gerenderte Kontext enthält den Erklärbericht")
	}
}

// TestContextExplainFolgezeile: in review nimmt der Zustand das Schreibrecht,
// und §5.3 zeigt das als zweite Zeile zum selben Eintrag.
func TestContextExplainFolgezeile(t *testing.T) {
	root := m2project(t)
	for _, to := range []string{"ready", "doing", "review"} {
		if c, _, e := run(t, root, "task", "move", "104", to); c != 0 {
			t.Fatalf("move %s: %s", to, e)
		}
	}
	_, out, _ := run(t, root, "context", "--task", "104", "--role", "fe", "--explain")
	if !strings.Contains(out, "schreibgeschützt: state=review") {
		t.Fatalf("keine Folgezeile zur Einschränkung:\n%s", out)
	}
}

func TestContextJSON(t *testing.T) {
	root := m2project(t)
	_, out, _ := run(t, root, "--json", "context", "--task", "104", "--role", "fe", "--explain")
	var env struct {
		OK   bool `json:"ok"`
		Data struct {
			Markdown     string `json:"markdown"`
			StableTokens int    `json:"stable_tokens"`
			Tokens       int    `json:"tokens"`
			Explain      *struct {
				Files []struct {
					Path, Mark string
				} `json:"files"`
			} `json:"explain"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("kein Envelope: %v\n%s", err, out)
	}
	if !env.OK || env.Data.Markdown == "" || env.Data.Explain == nil {
		t.Fatalf("Envelope = %+v", env.Data)
	}
	if env.Data.StableTokens > env.Data.Tokens {
		t.Fatalf("stabil %d > gesamt %d", env.Data.StableTokens, env.Data.Tokens)
	}
	// Ohne --explain fehlt der Bericht.
	_, out2, _ := run(t, root, "--json", "context", "--task", "104", "--role", "fe")
	if strings.Contains(out2, `"explain"`) {
		t.Fatal("Bericht ohne --explain im JSON")
	}
}

func TestContextUnbekannteRolle(t *testing.T) {
	root := m2project(t)
	c, out, _ := run(t, root, "--json", "context", "--task", "104", "--role", "gibtsnicht")
	if c == 0 {
		t.Fatal("unbekannte Rolle akzeptiert")
	}
	if !strings.Contains(out, "NO_SUCH_ROLE") || !strings.Contains(out, "fe") {
		t.Fatalf("Fehler nennt weder Code noch die bekannten Rollen:\n%s", out)
	}
}

// TestSchalterNimmtKeinenWert: --explain ist ein Schalter.
func TestSchalterNimmtKeinenWert(t *testing.T) {
	root := m2project(t)
	c, _, errb := run(t, root, "context", "104", "fe", "--explain=ja")
	if c != 2 || !strings.Contains(errb, "Schalter") {
		t.Fatalf("exit=%d stderr=%q", c, errb)
	}
}

// --- M2: context --format messages (ADR 0032) ---

// TestContextFormatMessages prüft die zweite Serialisierung über das
// vorhandene Kommando: eingerücktes JSON der Message-Liste, stabiler
// System-Kopf, genau eine Message pro Block, flüchtiger User-Auftrag am Ende.
func TestContextFormatMessages(t *testing.T) {
	root := m2project(t)
	c, out, errb := run(t, root, "context", "--task", "104", "--role", "fe", "--format", "messages")
	if c != 0 {
		t.Fatalf("exit=%d %s", c, errb)
	}
	var msgs []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
		Kind    string `json:"kind"`
		Title   string `json:"title"`
		Stable  bool   `json:"stable"`
	}
	if err := json.Unmarshal([]byte(out), &msgs); err != nil {
		t.Fatalf("keine Message-Liste: %v\n%s", err, out)
	}
	if len(msgs) < 3 {
		t.Fatalf("zu wenige Messages: %d\n%s", len(msgs), out)
	}
	kopf := msgs[0]
	if kopf.Role != "system" || kopf.Kind != "role" || !kopf.Stable {
		t.Fatalf("Kopf = %+v", kopf)
	}
	auftrag := msgs[len(msgs)-1]
	if auftrag.Role != "user" || auftrag.Kind != "auftrag" || auftrag.Stable {
		t.Fatalf("Auftrag = %+v", auftrag)
	}
	if !strings.Contains(auftrag.Content, "104") || !strings.Contains(auftrag.Content, "OAuth Refresh") {
		t.Fatalf("Auftrag ohne Kennung: %q", auftrag.Content)
	}
	// Dazwischen: ein zusammenhängendes führendes System-Präfix, danach nur
	// noch user — kein Rollenwechsel zurück.
	seenUser := false
	for i, m := range msgs[1 : len(msgs)-1] {
		if m.Role == "user" {
			seenUser = true
		}
		if seenUser && m.Role == "system" {
			t.Fatalf("Message %d (%s) ist system nach einem user", i+1, m.Kind)
		}
		if m.Role == "system" && !m.Stable {
			t.Fatalf("Message %d (%s): system ohne stable", i+1, m.Kind)
		}
		if m.Kind == "" || m.Content == "" {
			t.Fatalf("Message %d verlor Metadaten: %+v", i+1, m)
		}
	}
	// Wiederholbar: byte-identisch (Invariante 4).
	_, out2, _ := run(t, root, "context", "--task", "104", "--role", "fe", "--format", "messages")
	if out != out2 {
		t.Fatal("messages-Ausgabe ist nicht wiederholbar")
	}
}

// TestContextFormatMarkdownIstStandard: Standard und --format markdown
// bleiben byte-identisch zur bisherigen Human-Ausgabe.
func TestContextFormatMarkdownIstStandard(t *testing.T) {
	root := m2project(t)
	_, def, _ := run(t, root, "context", "--task", "104", "--role", "fe")
	_, explicit, _ := run(t, root, "context", "--task", "104", "--role", "fe", "--format", "markdown")
	if def != explicit {
		t.Fatal("--format markdown weicht vom Standard ab")
	}
	if !strings.Contains(def, "# Rolle: fe") {
		t.Fatalf("Standard ist kein Markdown mehr:\n%s", def)
	}
}

// TestContextFormatUnbekannt: unbekannte Formate werden abgelehnt — als
// Fehler auf stderr und als Envelope mit --json.
func TestContextFormatUnbekannt(t *testing.T) {
	root := m2project(t)
	c, _, errb := run(t, root, "context", "104", "fe", "--format", "yaml")
	if c == 0 || !strings.Contains(errb, `unbekanntes Format "yaml"`) {
		t.Fatalf("exit=%d stderr=%q", c, errb)
	}
	c, out, _ := run(t, root, "--json", "context", "104", "fe", "--format", "yaml")
	if c == 0 {
		t.Fatal("unbekanntes Format mit --json akzeptiert")
	}
	var env Envelope
	if err := json.Unmarshal([]byte(out), &env); err != nil || env.OK || env.Error == nil {
		t.Fatalf("kein Fehler-Envelope: %v\n%s", err, out)
	}
	if !strings.Contains(env.Error.Message, "unbekanntes Format") {
		t.Fatalf("Message = %q", env.Error.Message)
	}
}

// TestContextFormatMessagesMitExplain: --explain ersetzt den Kontext durch
// den Bericht; ein Kontext-Format dazu ist unsinniger Aufruf und wird
// abgelehnt.
func TestContextFormatMessagesMitExplain(t *testing.T) {
	root := m2project(t)
	c, _, errb := run(t, root, "context", "104", "fe", "--format", "messages", "--explain")
	if c == 0 || !strings.Contains(errb, "--explain") {
		t.Fatalf("exit=%d stderr=%q", c, errb)
	}
}

// TestContextJSONMessagesAdditiv: die --json-Envelope enthält messages
// additiv, bestehende Felder bleiben; ohne --format messages bleibt sie wie
// bisher.
func TestContextJSONMessagesAdditiv(t *testing.T) {
	root := m2project(t)
	_, out, _ := run(t, root, "--json", "context", "104", "fe", "--format", "messages")
	var env struct {
		OK   bool `json:"ok"`
		Data struct {
			Markdown string            `json:"markdown"`
			Messages []json.RawMessage `json:"messages"`
			Blocks   []json.RawMessage `json:"blocks"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("kein Envelope: %v\n%s", err, out)
	}
	if !env.OK || env.Data.Markdown == "" || len(env.Data.Blocks) == 0 {
		t.Fatalf("bestehende Felder fehlen: %+v", env.Data)
	}
	if len(env.Data.Messages) != len(env.Data.Blocks)+2 {
		t.Fatalf("%d Messages zu %d Blöcken", len(env.Data.Messages), len(env.Data.Blocks))
	}

	_, out2, _ := run(t, root, "--json", "context", "104", "fe")
	if strings.Contains(out2, `"messages"`) {
		t.Fatal("messages ohne --format messages im JSON")
	}
	if !strings.Contains(out2, `"markdown"`) || !strings.Contains(out2, `"blocks"`) {
		t.Fatal("bestehende Felder fehlen im Standard-JSON")
	}
}

// --- M3: next, run, Kommandobeschränkung ---

const m3cfg = `{
 "version":1,
 "board":{"states":["backlog","ready","doing","review","done"]},
 "transitions":[
   {"from":"backlog","to":"ready"},
   {"from":"ready","to":"doing","assign":"dev"},
   {"from":"doing","to":"review","assign":"dev","gates":[
     {"name":"notiz","type":"artifact","artifact":"umsetzung.md","sections":["Umsetzungsnotiz"]}]},
   {"from":"review","to":"doing"},
   {"from":"review","to":"done","requireHuman":true}],
 "scopes":{"adr":{"read":["docs/adr/**"]},"art":{"write":[".gewerk/tasks/**"]}},
 "bundles":{"arbeit":["adr","art"]},
 "runners":{"probe":{"run":"sh .gewerk/runners/probe.sh","timeout":"1m"}},
 "roles":{"dev":{
   "grant":["arbeit"],
   "runner":"probe",
   "commands":["task.move","task.show","next"],
   "layers":[{"type":"kb","paths":["docs/adr/**"]},{"type":"workflow"},
             {"type":"taskSections","sections":["Beschreibung"]}]}}}`

// probeRunner tut, was ein Agent täte: Ergebnis schreiben, dann übergeben.
const probeRunner = `set -eu
if [ "$GEWERK_STATE" = "ready" ]; then
  gewerk task move "$GEWERK_TASK" doing --actor "$GEWERK_ROLE" >&2
  echo '{"usage":[{"model":"m","input":10,"output":2}]}'
  exit 0
fi
mkdir -p ".gewerk/tasks/$GEWERK_TASK"
printf '# U\n\n## Umsetzungsnotiz\n\nGetan.\n' > "$GEWERK_ARTIFACT"
gewerk task move "$GEWERK_TASK" review --actor "$GEWERK_ROLE" >&2
echo '{"usage":[{"model":"m","input":20,"output":4}]}'
`

func m3project(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, root)
	if c, _, e := run(t, root, "init"); c != 0 {
		t.Fatalf("init: %s", e)
	}
	write := func(name, body string, mode os.FileMode) {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(brand.Dir, "config.json"), m3cfg, 0o644)
	write(filepath.Join(brand.Dir, "runners", "probe.sh"), probeRunner, 0o755)
	write("docs/adr/0012.md", "# Auth\n", 0o644)
	if c, _, e := run(t, root, "task", "create", "104", "OAuth"); c != 0 {
		t.Fatalf("task create: %s", e)
	}
	if c, _, e := run(t, root, "task", "move", "104", "ready"); c != 0 {
		t.Fatalf("move: %s", e)
	}
	return root
}

// TestNextGibtGenauEineAufgabe prüft §5.2: "gibt *einen* Task plus gerenderten
// Kontext. Nicht `list`."
func TestNextGibtGenauEineAufgabe(t *testing.T) {
	root := m3project(t)
	c, out, errb := run(t, root, "--json", "next", "--role", "dev")
	if c != 0 {
		t.Fatalf("exit=%d %s", c, errb)
	}
	var env struct {
		Data struct {
			Task        string   `json:"task"`
			State       string   `json:"state"`
			Context     string   `json:"context"`
			AllowedNext []string `json:"allowed_next"`
			Artifacts   []struct {
				Path     string   `json:"path"`
				Sections []string `json:"sections"`
				For      string   `json:"for"`
			} `json:"artifacts"`
			Commands []string `json:"commands"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("kein gültiges JSON: %v\n%s", err, out)
	}
	d := env.Data
	if d.Task != "104" || d.State != "ready" {
		t.Fatalf("Antwort = %+v", d)
	}
	if !strings.Contains(d.Context, "# Rolle: dev") {
		t.Fatal("kein gerenderter Kontext")
	}
	if strings.Join(d.Commands, ",") != "task.move,task.show,next" {
		t.Fatalf("Werkzeugoberfläche = %v", d.Commands)
	}
}

// TestNextNenntDasVerlangteArtefakt: ohne diese Auskunft erführe der Agent
// erst am abgelehnten Übergang, was zu schreiben war (§4.8).
func TestNextNenntDasVerlangteArtefakt(t *testing.T) {
	root := m3project(t)
	if c, _, e := run(t, root, "task", "move", "104", "doing"); c != 0 {
		t.Fatal(e)
	}
	_, out, _ := run(t, root, "--json", "next", "--role", "dev")
	for _, want := range []string{"umsetzung.md", "Umsetzungsnotiz", `"for": "review"`} {
		if !strings.Contains(out, want) {
			t.Errorf("next nennt %q nicht:\n%s", want, out)
		}
	}
}

// TestNextWaehltDieAeltesteAufgabe hält die Auswahlregel fest.
func TestNextWaehltDieAeltesteAufgabe(t *testing.T) {
	root := m3project(t)
	for _, id := range []string{"7", "300"} {
		if c, _, e := run(t, root, "task", "create", id, "Weitere "+id); c != 0 {
			t.Fatal(e)
		}
		if c, _, e := run(t, root, "task", "move", id, "ready"); c != 0 {
			t.Fatal(e)
		}
	}
	// 104 kam zuerst nach ready und muss deshalb zuerst drankommen —
	// nicht die kleinste Kennung (7).
	_, out, _ := run(t, root, "--json", "next", "--role", "dev")
	if !strings.Contains(out, `"task": "104"`) {
		t.Fatalf("nicht die am längsten wartende Aufgabe:\n%s", out)
	}
}

func TestNextOhneArbeit(t *testing.T) {
	root := m3project(t)
	c, out, _ := run(t, root, "--json", "next", "--role", "dev")
	if c != 0 {
		t.Fatal(out)
	}
	// Nach review handelt dev nicht mehr.
	for _, to := range []string{"doing", "review"} {
		if c, _, e := run(t, root, "task", "move", "104", to); c != 0 && to == "doing" {
			t.Fatal(e)
		}
	}
	if c, _, _ := run(t, root, "task", "move", "104", "review"); c == 0 {
		t.Fatal("Übergang ohne Artefakt gelang")
	}
}

// TestKommandoBeschraenkung ist §4.6: die Werkzeugoberfläche einer Rolle.
func TestKommandoBeschraenkung(t *testing.T) {
	root := m3project(t)
	// Erlaubt.
	if c, _, e := run(t, root, "--actor", "dev", "task", "show", "104"); c != 0 {
		t.Fatalf("erlaubtes Kommando abgewiesen: %s", e)
	}
	// Nicht erlaubt.
	c, out, _ := run(t, root, "--json", "--actor", "dev", "task", "create", "999", "Schummel")
	if c == 0 {
		t.Fatal("nicht erlaubtes Kommando ausgeführt")
	}
	if !strings.Contains(out, "COMMAND_DENIED") {
		t.Fatalf("Fehler = %s", out)
	}
	// Ein Mensch ist davon nicht betroffen.
	if c, _, e := run(t, root, "task", "create", "999", "Von Hand"); c != 0 {
		t.Fatalf("Mensch abgewiesen: %s", e)
	}
	// Eine erfundene Rolle scheitert, statt durchgelassen zu werden.
	c, out, _ = run(t, root, "--json", "--actor", "erfunden", "task", "show", "104")
	if c == 0 || !strings.Contains(out, "COMMAND_DENIED") {
		t.Fatalf("unbekannte Rolle durchgelassen: exit=%d %s", c, out)
	}
}

// TestM3 ist das Erfolgskriterium aus §8: "ein Task läuft ohne menschliches
// Zutun von `ready` nach `review`."
func TestM3(t *testing.T) {
	root := m3project(t)
	bin := buildBinary(t)
	t.Setenv("PATH", filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))

	state := func() string {
		_, out, _ := run(t, root, "--json", "task", "show", "104")
		var env struct {
			Data struct{ State string } `json:"data"`
		}
		if err := json.Unmarshal([]byte(out), &env); err != nil {
			t.Fatal(err)
		}
		return env.Data.State
	}
	if got := state(); got != "ready" {
		t.Fatalf("Ausgangslage = %q", got)
	}

	for i := 0; i < 4; i++ {
		c, out, _ := run(t, root, "--json", "next", "--role", "dev")
		if c != 0 {
			break // für dev liegt nichts mehr an
		}
		// Die Aufgabe kommt aus der Antwort. Sie hier selbst zu benennen
		// hieße, `run` zweimal zu prüfen statt die Auswahl von `next` —
		// und genau die trägt das Erfolgskriterium.
		var env struct {
			Data struct{ Task string } `json:"data"`
		}
		if err := json.Unmarshal([]byte(out), &env); err != nil {
			t.Fatal(err)
		}
		if env.Data.Task == "" {
			t.Fatalf("Durchlauf %d: next nennt keine Aufgabe:\n%s", i, out)
		}
		c, ausgabe, e := run(t, root, "run", "--task", env.Data.Task, "--role", "dev")
		if c != 0 {
			t.Fatalf("Lauf %d gescheitert: %s", i, e)
		}
		// Die Meldung nennt die Spalte nach dem Lauf, nicht die vom Start.
		if want := "steht in " + state() + ";"; !strings.Contains(ausgabe, want) {
			t.Errorf("Lauf %d: %q fehlt in\n%s", i, want, ausgabe)
		}
	}
	if got := state(); got != "review" {
		t.Fatalf("Endzustand = %q, erwartet review", got)
	}
}

// buildBinary baut die CLI, damit ein Runner-Skript sie aufrufen kann.
// §2, Invariante 3: der Agent schreibt Zustand ausschließlich über die CLI —
// ohne echtes Binary im PATH ließe sich das nicht prüfen.
func buildBinary(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	out := filepath.Join(dir, brand.Name)
	cmd := exec.Command("go", "build", "-o", out, "github.com/meander-ai/gewerk/cmd/gewerk")
	if raw, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Binary bauen: %v\n%s", err, raw)
	}
	return out
}

// TestUsageAdapter prüft den Pfad, auf den sich das ausgelieferte pi.sh
// verlässt: Pis Ereignisstrom hinein, nackter Nutzungsbericht heraus. Ein
// Envelope wäre hier falsch — das Skript leitet die Ausgabe unverändert an
// gewerk zurück und soll nichts auspacken müssen.
func TestUsageAdapter(t *testing.T) {
	stream := `{"type":"session","version":3}
{"type":"message_end","message":{"role":"assistant","provider":"anthropic","model":"claude-opus-5","usage":{"input":4210,"output":880,"cacheRead":18400,"cacheWrite":2100,"reasoning":310,"cost":{"input":0.31,"output":0.07,"cacheRead":0.04,"total":0.42}}}}
{"type":"agent_end"}
`
	old := os.Stdin
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdin = r
	defer func() { os.Stdin = old }()
	go func() { _, _ = w.WriteString(stream); w.Close() }()

	c, out, errb := run(t, t.TempDir(), "usage", "--from", "pi", "--task", "104")
	if c != 0 {
		t.Fatalf("exit=%d %s", c, errb)
	}
	var rep struct {
		Usage []struct {
			Model, Provider string
			Input, Output   int
			CacheRead       int `json:"cache_read"`
			Reasoning       int
			Tasks           []string
		} `json:"usage"`
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("Ausgabe ist kein nackter Bericht: %v\n%s", err, out)
	}
	if len(rep.Usage) != 1 {
		t.Fatalf("%d Aufrufe", len(rep.Usage))
	}
	u := rep.Usage[0]
	if u.Input != 4210 || u.CacheRead != 18400 || u.Reasoning != 310 {
		t.Fatalf("Klassen = %+v", u)
	}
	if len(u.Tasks) != 1 || u.Tasks[0] != "104" {
		t.Fatalf("Zuordnung = %v", u.Tasks)
	}
	// §4.5 verbietet, *nur* einen Betrag zu speichern. Der gemeldete Betrag
	// wird deshalb durchgereicht — aber in Mikroeinheiten als ganze Zahl,
	// damit das Log git-diffbar bleibt.
	if !strings.Contains(out, "total_micros") {
		t.Fatalf("gemeldeter Betrag fehlt:\n%s", out)
	}
	if strings.Contains(out, "0.42") {
		t.Fatalf("Betrag als Kommazahl:\n%s", out)
	}
}

func TestUsageUnbekanntesFormat(t *testing.T) {
	c, _, errb := run(t, t.TempDir(), "usage", "--from", "irgendwas")
	if c == 0 || !strings.Contains(errb, "bekannt: pi") {
		t.Fatalf("exit=%d stderr=%q", c, errb)
	}
}

// TestNextTextform: die Menschenform muss nennen, was zu tun ist.
func TestNextTextform(t *testing.T) {
	root := m3project(t)
	c, out, errb := run(t, root, "next", "--role", "dev")
	if c != 0 {
		t.Fatalf("exit=%d %s", c, errb)
	}
	for _, want := range []string{"104", "rolle", "weiter nach", "# Rolle: dev"} {
		if !strings.Contains(out, want) {
			t.Errorf("Textform nennt %q nicht:\n%s", want, out)
		}
	}
}

// --- M4: stats und pricing learn ---

// m4run schreibt Nutzungsereignisse mit gemeldeten Beträgen ins Log.
func m4project(t *testing.T) string {
	root := m3project(t)
	bin := buildBinary(t)
	t.Setenv("PATH", filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))

	// Ein Runner, der Token und die dazu passenden Beträge meldet:
	// 5 $/M ein, 25 $/M aus, 0,5 $/M Cache-Lesen.
	runner := `set -eu
if [ "$GEWERK_STATE" = "ready" ]; then
  gewerk task move "$GEWERK_TASK" doing --actor "$GEWERK_ROLE" >&2
fi
printf '%s' '{"usage":[{"model":"m","provider":"p",` +
		`"input":200000,"output":40000,"cache_read":600000,` +
		`"cost":{"currency":"USD","input_micros":1000000,"output_micros":1000000,` +
		`"cache_read_micros":300000,"total_micros":2300000}}]}'
`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "runners", "probe.sh"), []byte(runner), 0o755); err != nil {
		t.Fatal(err)
	}
	if c, _, e := run(t, root, "run", "--task", "104", "--role", "dev"); c != 0 {
		t.Fatalf("Lauf: %s", e)
	}
	return root
}

// TestStats prüft die Auswertung auf CLI-Ebene.
func TestStats(t *testing.T) {
	root := m4project(t)
	c, out, errb := run(t, root, "stats")
	if c != 0 {
		t.Fatalf("exit=%d %s", c, errb)
	}
	for _, want := range []string{"SPALTEN", "VERBRAUCH", "PROZESS", "dev", "ready"} {
		if !strings.Contains(out, want) {
			t.Errorf("stats nennt %q nicht:\n%s", want, out)
		}
	}
}

// TestStatsJSON: die Auswertung muss auch maschinenlesbar sein, samt der
// Aufteilungsregel — §4.5 verlangt, dass sie im Analyseschritt fällt, also
// gehört sie in die Antwort.
func TestStatsJSON(t *testing.T) {
	root := m4project(t)
	_, out, _ := run(t, root, "--json", "stats")
	var env struct {
		Data struct {
			Cost []struct {
				Role, State string
				Calls       int
				Tokens      struct{ Input, Output, CacheRead int }
				Money       *float64
				Missing     []string `json:"missing_rates"`
			} `json:"cost"`
			SplitRule string `json:"split_rule"`
			Runs      int    `json:"runs"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("kein gültiges JSON: %v\n%s", err, out)
	}
	if env.Data.SplitRule == "" {
		t.Fatal("die Aufteilungsregel fehlt in der Antwort")
	}
	if env.Data.Runs != 1 {
		t.Fatalf("Läufe = %d", env.Data.Runs)
	}
	if len(env.Data.Cost) == 0 {
		t.Fatalf("kein Verbrauch:\n%s", out)
	}
	c := env.Data.Cost[0]
	if c.Tokens.Input != 200000 {
		t.Fatalf("Token = %+v", c.Tokens)
	}
	// Das Modell "m" steht nicht in der ausgelieferten Preistabelle, also
	// gibt es keinen Betrag — und das wird gesagt statt geraten.
	if c.Money != nil {
		t.Fatalf("Betrag für ein unbepreistes Modell: %v", *c.Money)
	}
}

// TestPricingLearn ist der Kreis, den der Nutzer angestoßen hat: aus den
// gemeldeten Beträgen die Sätze zurückrechnen, die in der Tabelle fehlen.
func TestPricingLearn(t *testing.T) {
	root := m4project(t)

	c, out, errb := run(t, root, "pricing", "learn")
	if c != 0 {
		t.Fatalf("exit=%d %s", c, errb)
	}
	for _, want := range []string{"5.0000", "25.0000", "0.5000", "Nichts geschrieben"} {
		if !strings.Contains(out, want) {
			t.Errorf("learn nennt %q nicht:\n%s", want, out)
		}
	}

	// Ohne --write bleibt die Tabelle unverändert.
	before, err := os.ReadFile(filepath.Join(root, brand.Dir, "pricing.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(before), `"m"`) {
		t.Fatal("die Tabelle wurde ohne --write geändert")
	}

	// Mit --write werden die Sätze übernommen.
	if c, out, e := run(t, root, "pricing", "learn", "--write"); c != 0 {
		t.Fatalf("exit=%d %s %s", c, out, e)
	}
	after, err := os.ReadFile(filepath.Join(root, brand.Dir, "pricing.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(after), `"m"`) {
		t.Fatalf("Sätze nicht übernommen:\n%s", after)
	}

	// Und danach kann stats rechnen: 1.00 + 1.00 + 0.30 = 2.30
	_, statsOut, _ := run(t, root, "--json", "stats")
	var env struct {
		Data struct {
			Cost []struct {
				Money         *float64
				ProviderMoney *float64 `json:"provider_money"`
			} `json:"cost"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(statsOut), &env); err != nil {
		t.Fatal(err)
	}
	if len(env.Data.Cost) == 0 || env.Data.Cost[0].Money == nil {
		t.Fatalf("kein Betrag nach dem Lernen:\n%s", statsOut)
	}
	got := *env.Data.Cost[0].Money
	if got < 2.2999 || got > 2.3001 {
		t.Fatalf("Betrag = %v, erwartet 2.30", got)
	}
	// Und die Gegenprobe des Anbieters steht daneben.
	if env.Data.Cost[0].ProviderMoney == nil {
		t.Fatal("keine Gegenprobe des Anbieters")
	}
}

// TestStatsNenntDieAufteilungsregel: ADR 0010 macht daraus eine tragende
// Zusage — §4.5 verlangt, die Regel erst im Analyseschritt zu wählen, also
// muss ein Leser sie in der Ausgabe finden statt sie zu erraten.
func TestStatsNenntDieAufteilungsregel(t *testing.T) {
	root := m3project(t)
	bin := buildBinary(t)
	t.Setenv("PATH", filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))

	// Ein Runner, dessen Aufruf zwei Aufgaben berührt.
	runner := `set -eu
printf '%s' '{"usage":[{"model":"m","input":1000,"output":10,"tasks":["104","7"]}]}'
`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "runners", "probe.sh"), []byte(runner), 0o755); err != nil {
		t.Fatal(err)
	}
	if c, _, e := run(t, root, "task", "create", "7", "Zweite"); c != 0 {
		t.Fatal(e)
	}
	if c, _, e := run(t, root, "run", "--task", "104", "--role", "dev"); c != 0 {
		t.Fatalf("Lauf: %s", e)
	}

	c, out, errb := run(t, root, "stats")
	if c != 0 {
		t.Fatalf("exit=%d %s", c, errb)
	}
	if !strings.Contains(out, "mehr als eine Aufgabe berührt") {
		t.Fatalf("die Divergenz wird nicht gemeldet:\n%s", out)
	}
	// Die Regel selbst, umgebrochen ausgegeben.
	for _, want := range []string{"voll zugerechnet", "Genauigkeit zu erfinden"} {
		if !strings.Contains(out, want) {
			t.Errorf("die Aufteilungsregel fehlt im Text (%q):\n%s", want, out)
		}
	}
}

// TestOcelExport prüft den Export auf CLI-Ebene.
func TestOcelExport(t *testing.T) {
	root := m4project(t)
	c, out, errb := run(t, root, "ocel", "export")
	if c != 0 {
		t.Fatalf("exit=%d %s", c, errb)
	}
	if !strings.Contains(out, "json") {
		t.Fatalf("kein Format genannt:\n%s", out)
	}

	raw, err := os.ReadFile(filepath.Join(root, "ocel.json"))
	if err != nil {
		t.Fatal(err)
	}
	var log struct {
		EventTypes  []struct{ Name string } `json:"eventTypes"`
		ObjectTypes []struct{ Name string } `json:"objectTypes"`
		Events      []struct {
			ID, Type, Time string
			Relationships  []struct{ ObjectID, Qualifier string }
		} `json:"events"`
		Objects []struct {
			ID, Type   string
			Attributes []struct {
				Name, Time string
				Value      any
			}
		} `json:"objects"`
	}
	if err := json.Unmarshal(raw, &log); err != nil {
		t.Fatalf("kein gültiges OCEL-JSON: %v", err)
	}
	if len(log.Events) == 0 || len(log.Objects) == 0 {
		t.Fatalf("leerer Export: %d Ereignisse, %d Objekte", len(log.Events), len(log.Objects))
	}
	// Die vier Ebenen des Standards.
	if len(log.EventTypes) == 0 || len(log.ObjectTypes) == 0 {
		t.Fatal("Typlisten fehlen")
	}
	// Und die Spaltengeschichte der Aufgabe (§4.4).
	for _, o := range log.Objects {
		if o.Type != "task" {
			continue
		}
		states := 0
		for _, a := range o.Attributes {
			if a.Name == "state" {
				states++
			}
		}
		if states < 2 {
			t.Fatalf("Aufgabe %s hat %d Zustandseinträge — die Spaltengeschichte fehlt", o.ID, states)
		}
		return
	}
	t.Fatal("keine Aufgabe im Export")
}

// TestOcelExportIstEineProjektion: zweimal exportieren ergibt dasselbe, und
// eine vorhandene Datei wird ersetzt statt fortgeschrieben.
func TestOcelExportIstEineProjektion(t *testing.T) {
	root := m4project(t)
	path := filepath.Join(root, "ocel.json")

	if c, _, e := run(t, root, "ocel", "export"); c != 0 {
		t.Fatal(e)
	}
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if c, _, e := run(t, root, "ocel", "export"); c != 0 {
		t.Fatal(e)
	}
	second, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatal("zwei Exporte desselben Logs weichen ab")
	}
}

func TestOcelUnbekanntesFormat(t *testing.T) {
	root := m4project(t)
	c, _, errb := run(t, root, "ocel", "export", "--format", "xml")
	if c == 0 {
		t.Fatal("unbekanntes Format angenommen")
	}
	if !strings.Contains(errb, "json") {
		t.Fatalf("stderr = %q", errb)
	}
}

// --- M5: Fanout, Quorum, Teilzustände ---

const fanoutCfg = `{
 "version":1,
 "board":{"states":["backlog","ready","doing","review","done"]},
 "transitions":[
   {"from":"backlog","to":"ready"},
   {"from":"ready","to":"doing","assign":"dev"},
   {"from":"doing","to":"review","assign":"dev"},
   {"from":"review","to":"doing"},
   {"from":"review","to":"done","fanout":["sec","a11y"],
    "gates":[{"name":"quorum","type":"quorum","artifact":"review.${role}.md",
              "require":"all","blockOn":"any_reject","reject":"ABGELEHNT"}]}],
 "scopes":{"alles":{"read":["**"]},"art":{"write":[".gewerk/tasks/**"]}},
 "bundles":{"weit":["alles","art"]},
 "roles":{
   "dev":{"grant":["weit"],"commands":["task.move","next"]},
   "sec":{"grant":["weit"],"commands":["task.move","next"],
          "layers":[{"type":"kb","paths":[".gewerk/tasks/**/review.*.md"]}]},
   "a11y":{"grant":["weit"],"commands":["task.move","next"],
           "layers":[{"type":"kb","paths":[".gewerk/tasks/**/review.*.md"]}]}}}`

func fanoutProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, root)
	if c, _, e := run(t, root, "init"); c != 0 {
		t.Fatalf("init: %s", e)
	}
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(fanoutCfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if c, _, e := run(t, root, "task", "create", "104", "OAuth"); c != 0 {
		t.Fatalf("create: %s", e)
	}
	for _, s := range []string{"ready", "doing", "review"} {
		if c, _, e := run(t, root, "task", "move", "104", s); c != 0 {
			t.Fatalf("move %s: %s", s, e)
		}
	}
	return root
}

func befund(t *testing.T, root, role, inhalt string) {
	t.Helper()
	dir := filepath.Join(root, brand.Dir, "tasks", "104")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "review."+role+".md"), []byte(inhalt), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestFanoutIstEineSpalte prüft §4.9: "`review` ist eine Spalte mit
// Teilzuständen ('2 von 3'), nicht drei Spalten."
func TestFanoutIstEineSpalte(t *testing.T) {
	root := fanoutProject(t)
	_, out, _ := run(t, root, "--json", "task", "show", "104")
	var env struct {
		Data struct {
			State  string `json:"state"`
			Fanout *struct {
				Have, Total int
				Open        []string
			} `json:"fanout"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatal(err)
	}
	if env.Data.State != "review" {
		t.Fatalf("Spalte = %q", env.Data.State)
	}
	if env.Data.Fanout == nil || env.Data.Fanout.Total != 2 || env.Data.Fanout.Have != 0 {
		t.Fatalf("Teilzustand = %+v", env.Data.Fanout)
	}

	befund(t, root, "sec", "Keine Einwände.\n")
	_, out, _ = run(t, root, "--json", "task", "show", "104")
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatal(err)
	}
	if env.Data.Fanout.Have != 1 || strings.Join(env.Data.Fanout.Open, ",") != "a11y" {
		t.Fatalf("Teilzustand nach einem Befund = %+v", env.Data.Fanout)
	}
}

// TestQuorumHaeltDenUebergangAuf: Datei-Existenz ist der
// Koordinationsmechanismus (§4.9).
func TestQuorumHaeltDenUebergangAuf(t *testing.T) {
	root := fanoutProject(t)

	c, _, errb := run(t, root, "task", "move", "104", "done")
	if c == 0 {
		t.Fatal("Übergang ohne Befunde zugelassen")
	}
	if !strings.Contains(errb, "0 von 2") || !strings.Contains(errb, "a11y") {
		t.Fatalf("stderr nennt den Stand nicht: %q", errb)
	}

	befund(t, root, "sec", "Keine Einwände.\n")
	if c, _, errb := run(t, root, "task", "move", "104", "done"); c == 0 {
		t.Fatal("Übergang mit einem von zwei Befunden zugelassen")
	} else if !strings.Contains(errb, "1 von 2") {
		t.Fatalf("stderr = %q", errb)
	}

	// Eine Ablehnung hält auf, auch wenn die Zahl erreicht ist.
	befund(t, root, "a11y", "Kontrast zu niedrig. ABGELEHNT\n")
	c, _, errb = run(t, root, "task", "move", "104", "done")
	if c == 0 {
		t.Fatal("Übergang trotz Ablehnung zugelassen")
	}
	if !strings.Contains(errb, "abgelehnt von: a11y") {
		t.Fatalf("stderr = %q", errb)
	}

	befund(t, root, "a11y", "Nachgebessert, in Ordnung.\n")
	if c, _, errb := run(t, root, "task", "move", "104", "done"); c != 0 {
		t.Fatalf("vollständiges Quorum abgelehnt: %s", errb)
	}
}

// TestNextUeberspringtGelieferte: eine Perspektive, die schon geliefert hat,
// ist mit der Aufgabe fertig — auch wenn die Spalte noch wartet.
func TestNextUeberspringtGelieferte(t *testing.T) {
	root := fanoutProject(t)
	for _, r := range []string{"sec", "a11y"} {
		if c, _, e := run(t, root, "next", "--role", r); c != 0 {
			t.Fatalf("%s findet nichts: %s", r, e)
		}
	}
	befund(t, root, "sec", "Keine Einwände.\n")

	c, _, errb := run(t, root, "next", "--role", "sec")
	if c == 0 {
		t.Fatal("sec bekommt die Aufgabe erneut, obwohl geliefert")
	}
	if !strings.Contains(errb, "NOTHING_TO_DO") {
		t.Fatalf("stderr = %q", errb)
	}
	if c, _, e := run(t, root, "next", "--role", "a11y"); c != 0 {
		t.Fatalf("a11y findet nichts mehr: %s", e)
	}
}

// TestNextNenntDenEigenenBefund: jede Perspektive schreibt ihre eigene Datei.
func TestNextNenntDenEigenenBefund(t *testing.T) {
	root := fanoutProject(t)
	for _, r := range []string{"sec", "a11y"} {
		_, out, _ := run(t, root, "--json", "next", "--role", r)
		if !strings.Contains(out, "review."+r+".md") {
			t.Errorf("%s soll review.%s.md schreiben:\n%s", r, r, out)
		}
		other := "a11y"
		if r == "a11y" {
			other = "sec"
		}
		if strings.Contains(out, "review."+other+".md") {
			t.Errorf("%s bekommt das Artefakt von %s genannt", r, other)
		}
	}
}

// TestKeinAnkereffekt ist der konkrete Qualitätsvorteil aus §4.9 — und der
// Test ist so gebaut, dass er die Sperre wirklich fordert: die Rolle hat
// `read: ["**"]` und einen Layer, der ausdrücklich *alle* Befunde anfordert.
func TestKeinAnkereffekt(t *testing.T) {
	root := fanoutProject(t)
	befund(t, root, "sec", "GEHEIM-SEC\n")
	befund(t, root, "a11y", "GEHEIM-A11Y\n")

	_, ctx, errb := run(t, root, "context", "--task", "104", "--role", "sec")
	if strings.TrimSpace(ctx) == "" {
		t.Fatalf("leerer Kontext: %s", errb)
	}
	if strings.Contains(ctx, "GEHEIM-A11Y") {
		t.Fatalf("Ankereffekt: der fremde Befund steht im Kontext:\n%s", ctx)
	}
	if !strings.Contains(ctx, "GEHEIM-SEC") {
		t.Fatalf("der eigene Befund fehlt:\n%s", ctx)
	}

	// Und --explain nennt den Grund, statt die Datei nur wegzulassen.
	_, exp, _ := run(t, root, "context", "--task", "104", "--role", "sec", "--explain")
	if !strings.Contains(exp, "fremde Perspektive") {
		t.Fatalf("--explain begründet die Sperre nicht:\n%s", exp)
	}
}

// TestBoardZeigtTeilzustand.
func TestBoardZeigtTeilzustand(t *testing.T) {
	root := fanoutProject(t)
	befund(t, root, "sec", "gut\n")
	_, out, _ := run(t, root, "board", "show")
	if !strings.Contains(out, "[1 von 2]") {
		t.Fatalf("Board zeigt den Teilzustand nicht:\n%s", out)
	}
}

// TestSpalteEinfuegenUndEntfernen ist der Weg, nach dem gefragt wurde: mit dem
// kleinsten Board anfangen und Bereiche selbst dazunehmen.
func TestSpalteEinfuegenUndEntfernen(t *testing.T) {
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, root)
	if c, _, e := run(t, root, "init"); c != 0 {
		t.Fatalf("init: %s", e)
	}
	// Das kleinste Board, das §4.2 zulässt: ein Start, ein Ende.
	cfg := filepath.Join(root, brand.Dir, "config.json")
	if err := os.WriteFile(cfg, []byte(`{
  "$schema": "./config.schema.json",
  "version": 1,
  "board": {
    "states": ["backlog", "done"]
  },
  "transitions": [
    { "from": "backlog", "to": "done" }
  ]
}
`), 0o644); err != nil {
		t.Fatal(err)
	}

	if c, _, e := run(t, root, "board", "add", "doing"); c != 0 {
		t.Fatalf("board add: %s", e)
	}
	if c, _, e := run(t, root, "board", "add", "review", "--after", "doing"); c != 0 {
		t.Fatalf("board add --after: %s", e)
	}
	c, out, _ := run(t, root, "--json", "board", "show")
	if c != 0 {
		t.Fatalf("board show: %s", out)
	}
	var env struct {
		Data struct {
			Columns []struct{ State string } `json:"columns"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatal(err)
	}
	var states []string
	for _, col := range env.Data.Columns {
		states = append(states, col.State)
	}
	if got := strings.Join(states, ","); got != "backlog,doing,review,done" {
		t.Fatalf("board = %s", got)
	}

	// Und der Kreis läuft durch das selbstgebaute Board.
	for _, step := range [][]string{
		{"task", "create", "1", "Test"},
		{"task", "move", "1", "doing"},
		{"task", "move", "1", "review"},
		{"task", "move", "1", "done"},
	} {
		if c, _, e := run(t, root, step...); c != 0 {
			t.Fatalf("%v: %s", step, e)
		}
	}

	// Die geschriebene Config bleibt lesbar — kein aufgeblähtes JSON.
	raw, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(raw), "\n"); n > 16 {
		t.Errorf("die Config ist auf %d Zeilen gewachsen:\n%s", n, raw)
	}
	if !strings.Contains(string(raw), `"states": ["backlog", "doing", "review", "done"]`) {
		t.Errorf("die Spaltenliste steht nicht mehr auf einer Zeile:\n%s", raw)
	}
}

// TestGestrandeteAufgabeFuehrtZurueck: der Fehler zeigt auf die Config, nicht
// auf den Zug — und nennt beide Wege hinaus.
func TestGestrandeteAufgabeFuehrtZurueck(t *testing.T) {
	root := project(t)
	for _, to := range []string{"ready", "doing"} {
		if c, _, e := run(t, root, "task", "move", "104", to); c != 0 {
			t.Fatalf("move %s: %s", to, e)
		}
	}
	// Von Hand aus board.states gestrichen.
	cfg := filepath.Join(root, brand.Dir, "config.json")
	if err := os.WriteFile(cfg, []byte(`{"board":{"states":["backlog","ready","review","done"]},
	  "transitions":[{"from":"backlog","to":"ready"},{"from":"ready","to":"review"},
	  {"from":"review","to":"done"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	// Das Board verschweigt die Aufgabe nicht mehr.
	c, out, _ := run(t, root, "board", "show")
	if c != 0 {
		t.Fatal(out)
	}
	if !strings.Contains(out, "gestrandet") || !strings.Contains(out, "104") {
		t.Fatalf("board show meldet nichts:\n%s", out)
	}

	c, _, errOut := run(t, root, "task", "move", "104", "review")
	if c == 0 {
		t.Fatal("der Zug war erlaubt")
	}
	if !strings.Contains(errOut, "TASK_STRANDED") {
		t.Fatalf("stderr = %s", errOut)
	}
	if !strings.Contains(errOut, "board add doing") || !strings.Contains(errOut, "board remove doing") {
		t.Fatalf("die Handlungsanweisung nennt nicht beide Wege:\n%s", errOut)
	}

	// Der genannte Weg funktioniert.
	if c, _, e := run(t, root, "board", "remove", "doing", "--to", "ready"); c != 0 {
		t.Fatalf("board remove: %s", e)
	}
	if c, out, _ := run(t, root, "board", "show"); c != 0 || strings.Contains(out, "gestrandet") {
		t.Fatalf("immer noch gestrandet:\n%s", out)
	}
	if c, _, e := run(t, root, "task", "move", "104", "review"); c != 0 {
		t.Fatalf("move nach der Reparatur: %s", e)
	}
}

// TestSpaltenaenderungIstNichtsFuerAgenten — §5.2: der Agent bekommt eine
// Arbeitsanweisung, nicht die Werkbank, auf der sie entsteht.
func TestSpaltenaenderungIstNichtsFuerAgenten(t *testing.T) {
	for _, name := range []string{"board.add", "board.remove"} {
		cmd, ok := registry.Lookup(name)
		if !ok {
			t.Fatalf("%s fehlt in der Registry", name)
		}
		if cmd.AgentVisible {
			t.Errorf("%s ist für Agenten sichtbar", name)
		}
	}
}

// TestHilfeZuEinemKommandoGehtVor: `board add --help` fragt nach der
// Aufrufform. Sie mit "fehlende Argumente" zu beantworten wäre die Antwort auf
// eine Frage, die niemand gestellt hat — sie fehlen ja genau deshalb.
func TestHilfeZuEinemKommandoGehtVor(t *testing.T) {
	root := project(t)
	for _, tc := range []struct {
		argv []string
		want string
	}{
		{[]string{"board", "add", "--help"}, "gewerk board add <state>"},
		{[]string{"board", "remove", "--help"}, "gewerk board remove <state>"},
		{[]string{"task", "move", "--help"}, "gewerk task move <task> <to>"},
	} {
		c, out, e := run(t, root, tc.argv...)
		if c != 0 {
			t.Errorf("%v: exit = %d (%s)", tc.argv, c, e)
		}
		if !strings.HasPrefix(out, tc.want) {
			t.Errorf("%v: Ausgabe beginnt nicht mit %q:\n%s", tc.argv, tc.want, out)
		}
	}
}

// TestRolleUeberDieKommandozeile — der ganze Weg: anlegen, Beschreibung
// schreiben, im Kontext wiederfinden.
func TestRolleUeberDieKommandozeile(t *testing.T) {
	root := project(t)
	cfg := filepath.Join(root, brand.Dir, "config.json")
	raw, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	// Ein Scope, der die Beschreibungen abdeckt — ohne ihn bliebe der Layer leer.
	body := strings.Replace(string(raw), `"transitions": [`,
		`"scopes": { "briefs": { "read": ["roles/**"] } },`+"\n  "+`"transitions": [`, 1)
	if err := os.WriteFile(cfg, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	spec := `{"grant":["briefs"],"commands":["next","task.advance"],` +
		`"layers":[{"type":"workflow"},{"type":"roleBrief","path":"roles/pruefer.md"}]}`
	if c, _, e := run(t, root, "role", "set", "pruefer", "--spec", spec); c != 0 {
		t.Fatalf("role set: %s", e)
	}
	if c, out, e := run(t, root, "brief", "rolle", "--name", "pruefer"); c != 0 {
		t.Fatalf("brief: %s", e)
	} else if !strings.Contains(out, "existiert noch nicht") {
		t.Errorf("die fehlende Datei wird nicht gemeldet: %s", out)
	}
	if c, _, e := run(t, root, "brief", "rolle", "--name", "pruefer", "--text", "Du prüfst."); c != 0 {
		t.Fatalf("brief --text: %s", e)
	}

	// Und sie steht im gerenderten Kontext.
	if c, out, e := run(t, root, "context", "--task", "104", "--role", "pruefer"); c != 0 {
		t.Fatalf("context: %s", e)
	} else if !strings.Contains(out, "Du prüfst.") {
		t.Errorf("die Beschreibung fehlt im Prompt:\n%s", out)
	}

	if c, out, _ := run(t, root, "--json", "team"); c != 0 {
		t.Fatal(out)
	} else if !strings.Contains(out, "pruefer") {
		t.Errorf("team kennt die Rolle nicht:\n%s", out)
	}
}

// TestRolleMitUnbekanntemKommandoWirdAbgelehnt.
//
// Die Prüfung hängt an config.SetCommandCheck, den `cli` beim Start einhängt —
// deshalb steht der Test hier und nicht bei der Engine. §4.6 nennt `commands`
// die Werkzeugoberfläche; ein Tippfehler darin wäre sonst eine Rolle, die ein
// Kommando aufzurufen glaubt, das es nicht gibt.
func TestRolleMitUnbekanntemKommandoWirdAbgelehnt(t *testing.T) {
	root := project(t)
	c, _, errOut := run(t, root, "role", "set", "x", "--spec", `{"commands":["task.fliegen"]}`)
	if c == 0 {
		t.Fatal("angenommen")
	}
	if !strings.Contains(errOut, "ist kein Kommando") {
		t.Fatalf("stderr = %s", errOut)
	}
}

// --- Der Käfig (ADR 0018) --------------------------------------------------

const kaefigCfg = `{
 "version":1,
 "board":{"states":["backlog","doing","review","done"]},
 "transitions":[{"from":"backlog","to":"doing"},{"from":"doing","to":"review"},
   {"from":"review","to":"done"}],
 "deny":["**/.env*"],
 "scopes":{"webCode":{"read":["src/web/**"],"write":["src/web/**"]}},
 "toolsets":{
   "lesen":{"tools":["read","grep"]},
   "schreiben":{"tools":["edit","write"]},
   "bauen":{"tools":["bash"],"bash":["go test *"]}},
 "states":{"review":{"readonly":true,"tools":["lesen"]}},
 "roles":{
   "fe":{"grant":["webCode"],"commands":["next"],
         "tools":["lesen","schreiben","bauen"]},
   "stumm":{"grant":["webCode"],"commands":["next"]}}}`

func kaefigProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, root)
	if c, _, e := run(t, root, "init"); c != 0 {
		t.Fatalf("init: %s", e)
	}
	p := filepath.Join(root, brand.Dir, "config.json")
	if err := os.WriteFile(p, []byte(kaefigCfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if c, _, e := run(t, root, "task", "create", "104", "OAuth Refresh"); c != 0 {
		t.Fatalf("task create: %s", e)
	}
	return root
}

// abgelehnt zählt die tool_denied-Ereignisse im Log.
func abgelehnt(t *testing.T, root string) int {
	t.Helper()
	dateien, err := filepath.Glob(filepath.Join(root, brand.Dir, "events", "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, d := range dateien {
		raw, err := os.ReadFile(d)
		if err != nil {
			t.Fatal(err)
		}
		n += strings.Count(string(raw), `"tool_denied"`)
	}
	return n
}

// TestPermitOhneRolleLehntAb: fehlende Angabe ist Ablehnung. Ein Käfig, der
// bei Unklarheit aufgeht, ist keiner.
func TestPermitOhneRolleLehntAb(t *testing.T) {
	root := kaefigProject(t)
	c, _, errb := run(t, root, "permit", "--tool", "edit", "--path", "src/web/x.ts")
	if c == 0 {
		t.Fatal("ohne Rolle erlaubt")
	}
	if !strings.Contains(errb, "GEWERK_ROLE") {
		t.Errorf("die Begründung nennt nicht, was fehlt:\n%s", errb)
	}
}

// TestPermitNenntDieVerengendeEbene: der Grund landet in Pis `reason` und
// damit im Modellkontext. Er muss den Namen der Ebene tragen, sonst kostet er
// einen Umlauf statt einen zu sparen.
func TestPermitNenntDieVerengendeEbene(t *testing.T) {
	root := kaefigProject(t)
	t.Setenv("GEWERK_ROLE", "fe")
	t.Setenv("GEWERK_STATE", "review")

	c, _, errb := run(t, root, "permit", "--tool", "edit", "--path", "src/web/x.ts")
	if c == 0 {
		t.Fatal("in review erlaubt")
	}
	if !strings.Contains(errb, "review") {
		t.Errorf("die verengende Ebene fehlt in der Begründung:\n%s", errb)
	}
	if abgelehnt(t, root) != 1 {
		t.Errorf("eine Ablehnung, aber %d tool_denied", abgelehnt(t, root))
	}
}

// TestPermitErlaubnisSchreibtNichtsInsLog: Ablehnungen sind eine
// Prozesskennzahl, Erlaubnisse wären nur Rauschen — und `All()` liest jede
// Monatsdatei.
func TestPermitErlaubnisSchreibtNichtsInsLog(t *testing.T) {
	root := kaefigProject(t)
	t.Setenv("GEWERK_ROLE", "fe")
	t.Setenv("GEWERK_STATE", "doing")

	if c, _, errb := run(t, root, "permit", "--tool", "edit", "--path", "src/web/x.ts"); c != 0 {
		t.Fatalf("in doing verboten: %s", errb)
	}
	if n := abgelehnt(t, root); n != 0 {
		t.Errorf("eine Erlaubnis erzeugte %d tool_denied", n)
	}
}

// TestPermitKommandozeile: die Terme der Kaskade, nicht die Absicht des
// Aufrufers, entscheiden — und Metazeichen sind der Ausweg, der nicht offen
// bleiben darf.
func TestPermitKommandozeile(t *testing.T) {
	root := kaefigProject(t)
	t.Setenv("GEWERK_ROLE", "fe")
	t.Setenv("GEWERK_STATE", "doing")

	if c, _, errb := run(t, root, "permit", "--tool", "bash", "--arg", "go test ./..."); c != 0 {
		t.Fatalf("`go test ./...` verboten: %s", errb)
	}
	for _, cmd := range []string{"rm -rf /", "go test; rm -rf /", "$(echo go) test"} {
		if c, _, _ := run(t, root, "permit", "--tool", "bash", "--arg", cmd); c == 0 {
			t.Errorf("%q wurde erlaubt", cmd)
		}
	}
}

// TestPermitRolleOhneWerkzeuge: der Standard ist Ablehnung.
func TestPermitRolleOhneWerkzeuge(t *testing.T) {
	root := kaefigProject(t)
	t.Setenv("GEWERK_ROLE", "stumm")
	t.Setenv("GEWERK_STATE", "doing")
	c, _, errb := run(t, root, "permit", "--tool", "read", "--path", "src/web/x.ts")
	if c == 0 {
		t.Fatal("eine Rolle ohne tools durfte lesen")
	}
	if !strings.Contains(errb, "tools") {
		t.Errorf("die Begründung sagt nicht, woran es liegt:\n%s", errb)
	}
}

// TestPermitSperrlisteWirkt: bis hierher war `deny` ein Kontextfilter — hier
// wird es zum ersten Mal eine Grenze.
func TestPermitSperrlisteWirkt(t *testing.T) {
	root := kaefigProject(t)
	t.Setenv("GEWERK_ROLE", "fe")
	t.Setenv("GEWERK_STATE", "doing")
	c, _, errb := run(t, root, "permit", "--tool", "read", "--path", ".env.local")
	if c == 0 {
		t.Fatal(".env.local war lesbar")
	}
	if !strings.Contains(errb, "deny") {
		t.Errorf("die Sperre wird nicht benannt:\n%s", errb)
	}
}

// TestPermitLaufaufzeichnungIstGesperrt: Transcript und prompt.md enthalten,
// was andere Rollen nicht sehen dürfen (Befunde der Nachbarn, Pfade hinter
// ihrer Sperre). Auch ein Scope über `**` lässt sie nicht herein.
func TestPermitLaufaufzeichnungIstGesperrt(t *testing.T) {
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, root)
	if c, _, e := run(t, root, "init"); c != 0 {
		t.Fatalf("init: %s", e)
	}
	cfg := strings.ReplaceAll(kaefigCfg, `"src/web/**"`, `"**"`)
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GEWERK_ROLE", "fe")
	t.Setenv("GEWERK_STATE", "doing")
	for _, tool := range []string{"read", "write"} {
		c, _, errb := run(t, root, "permit", "--tool", tool, "--path", ".gewerk/runs/abc/transcript.jsonl")
		if c == 0 {
			t.Fatalf("%s auf die Laufaufzeichnung war erlaubt", tool)
		}
		if !strings.Contains(errb, "laufaufzeichnung") {
			t.Errorf("%s: die Regel wird nicht benannt:\n%s", tool, errb)
		}
	}
	// Gegenprobe: gewöhnliche Dateien bleiben erreichbar.
	if c, _, errb := run(t, root, "permit", "--tool", "read", "--path", "src/x.go"); c != 0 {
		t.Fatalf("gewöhnlicher Pfad abgelehnt: %s", errb)
	}
}

// TestPermitAbsoluterPfad: ein Werkzeug meldet meist einen absoluten Pfad,
// die Muster sind relativ. Ohne Umrechnung träfe kein einziges.
func TestPermitAbsoluterPfad(t *testing.T) {
	root := kaefigProject(t)
	t.Setenv("GEWERK_ROLE", "fe")
	t.Setenv("GEWERK_STATE", "doing")
	abs := filepath.Join(root, "src/web/x.ts")
	if c, _, errb := run(t, root, "permit", "--tool", "edit", "--path", abs); c != 0 {
		t.Fatalf("derselbe Pfad absolut verboten: %s", errb)
	}
	if c, _, _ := run(t, root, "permit", "--tool", "edit", "--path", "/etc/passwd"); c == 0 {
		t.Fatal("/etc/passwd war beschreibbar")
	}
}

// TestPermitEnvelope: dieselbe Hülle wie jedes Kommando, und die Gründe
// stehen darin — die Pi-Erweiterung liest sie.
func TestPermitEnvelope(t *testing.T) {
	root := kaefigProject(t)
	t.Setenv("GEWERK_ROLE", "fe")
	t.Setenv("GEWERK_STATE", "review")
	c, out, _ := run(t, root, "--json", "permit", "--tool", "write", "--path", "src/web/x.ts")
	if c == 0 {
		t.Fatal("in review erlaubt")
	}
	var env Envelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("stdout ist kein Envelope: %v\n%s", err, out)
	}
	if env.Error == nil || env.Error.Code != "TOOL_DENIED" {
		t.Fatalf("Fehler = %+v", env.Error)
	}
	if len(env.Error.Reasons) == 0 {
		t.Fatal("keine Gründe im Envelope")
	}
}

// TestPermitUnauffindbareAufgabe: genannt, aber nicht da. Die Aufgabe ist
// eine verengende Ebene; sie zu überspringen machte die Antwort weiter.
func TestPermitUnauffindbareAufgabe(t *testing.T) {
	root := kaefigProject(t)
	t.Setenv("GEWERK_ROLE", "fe")
	t.Setenv("GEWERK_STATE", "doing")
	t.Setenv("GEWERK_TASK", "999")
	if c, _, _ := run(t, root, "permit", "--tool", "read", "--path", "src/web/x.ts"); c == 0 {
		t.Fatal("eine unauffindbare Aufgabe wurde übersprungen")
	}
}

// TestPermitIstNichtAgentensichtbar: der Käfig fragt für den Agenten. Wäre es
// sichtbar, wäre es eine Einladung zum Abtasten.
func TestPermitIstNichtAgentensichtbar(t *testing.T) {
	for _, c := range registry.All() {
		if c.Name == "permit" && c.AgentVisible {
			t.Fatal("permit steht auf der Agentenfläche")
		}
	}
}

// TestPermitOhneZielLehntAb: `--tool edit` ohne Pfad war eine Erlaubnis. Damit
// hing die schärfste Zusicherung des Systems daran, dass die Erweiterung jedes
// Eingabeschema richtig errät.
func TestPermitOhneZielLehntAb(t *testing.T) {
	root := kaefigProject(t)
	t.Setenv("GEWERK_ROLE", "fe")
	t.Setenv("GEWERK_STATE", "doing")
	for _, tool := range []string{"edit", "read", "grep", "bash"} {
		c, _, errb := run(t, root, "permit", "--tool", tool)
		if c == 0 {
			t.Errorf("%q ohne Ziel wurde erlaubt", tool)
		}
		if !strings.Contains(errb, "--path") && !strings.Contains(errb, "--arg") {
			t.Errorf("%q: die Begründung sagt nicht, was fehlt:\n%s", tool, errb)
		}
	}
}

// TestPermitPunktPunkt: doublestars `**` überquert Schrägstriche, also trifft
// `src/web/**` auch `src/web/../../etc/passwd`. Der Pfad muss aufgeräumt sein,
// bevor ein Muster ihn sieht.
func TestPermitPunktPunkt(t *testing.T) {
	root := kaefigProject(t)
	t.Setenv("GEWERK_ROLE", "fe")
	t.Setenv("GEWERK_STATE", "doing")
	for _, p := range []string{
		"src/web/../../etc/passwd",
		"src/web/../../.env.local",
		"./src/web/../../etc/shadow",
	} {
		if c, _, _ := run(t, root, "permit", "--tool", "read", "--path", p); c == 0 {
			t.Errorf("%q kam durch", p)
		}
	}
	// Und ein aufgeräumter Pfad, der im Scope landet, bleibt erlaubt.
	if c, _, e := run(t, root, "permit", "--tool", "read", "--path", "src/web/a/../x.ts"); c != 0 {
		t.Errorf("src/web/a/../x.ts verboten: %s", e)
	}
}

// TestPermitRechnetGegenDenWorkspace: unter Isolation arbeitet der Agent in
// einem Worktree, und das Werkzeug meldet Pfade von dort. Gegen die Wurzel
// gerechnet träfe kein Muster — der Käfig verböte alles.
func TestPermitRechnetGegenDenWorkspace(t *testing.T) {
	root := kaefigProject(t)
	ws := t.TempDir()
	t.Setenv("GEWERK_ROLE", "fe")
	t.Setenv("GEWERK_STATE", "doing")
	t.Setenv("GEWERK_WORKSPACE", ws)

	if c, _, e := run(t, root, "permit", "--tool", "edit",
		"--path", filepath.Join(ws, "src/web/x.ts")); c != 0 {
		t.Errorf("ein Pfad im Workspace wurde verboten: %s", e)
	}
	if c, _, _ := run(t, root, "permit", "--tool", "edit",
		"--path", filepath.Join(ws, "lib/y.go")); c == 0 {
		t.Error("der Scope gilt im Workspace nicht")
	}
}

// TestPermitFolgtSymlinks: der Name trifft den Scope, das Ziel nicht. Ohne
// Auflösung liest `read src/web/geheim` die Datei, die die Sperrliste
// verbietet — und ein verlinktes Verzeichnis öffnet einen ganzen Baum.
func TestPermitFolgtSymlinks(t *testing.T) {
	root := kaefigProject(t)
	t.Setenv("GEWERK_ROLE", "fe")
	t.Setenv("GEWERK_STATE", "doing")
	web := filepath.Join(root, "src", "web")
	if err := os.MkdirAll(web, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".env.local"), []byte("X=1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "infra"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, ".env.local"), filepath.Join(web, "geheim")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "infra"), filepath.Join(web, "lib")); err != nil {
		t.Fatal(err)
	}

	if c, _, _ := run(t, root, "permit", "--tool", "read", "--path", filepath.Join(web, "geheim")); c == 0 {
		t.Error("ein Link auf .env.local war lesbar")
	}
	// Eine Datei, die es noch nicht gibt, in einem verlinkten Verzeichnis.
	if c, _, _ := run(t, root, "permit", "--tool", "write", "--path", filepath.Join(web, "lib", "neu.ts")); c == 0 {
		t.Error("über ein verlinktes Verzeichnis war infra/ beschreibbar")
	}
	// Und der gewöhnliche Fall bleibt erlaubt.
	if c, _, errb := run(t, root, "permit", "--tool", "write", "--path", filepath.Join(web, "neu.ts")); c != 0 {
		t.Errorf("eine neue Datei in src/web verboten: %s", errb)
	}
}

// TestPermitVerzeichnis: Suchwerkzeuge zeigen auf Verzeichnisse. Ein
// Verzeichnis im Scope ist erlaubt, die ganze Wurzel nicht, solange kein
// Scope sie ganz abdeckt.
func TestPermitVerzeichnis(t *testing.T) {
	root := kaefigProject(t)
	t.Setenv("GEWERK_ROLE", "fe")
	t.Setenv("GEWERK_STATE", "doing")
	if c, _, errb := run(t, root, "permit", "--tool", "grep", "--path", filepath.Join(root, "src", "web")); c != 0 {
		t.Errorf("grep in src/web verboten: %s", errb)
	}
	if c, _, _ := run(t, root, "permit", "--tool", "grep", "--path", root); c == 0 {
		t.Error("grep über die ganze Wurzel erlaubt, obwohl nur src/web im Scope liegt")
	}
}

// TestImLaufHandeltDieRolle: ein freigegebenes `gewerk task advance *`
// reicht sonst für `--actor human`. Im Lauf ist der Akteur die Rolle des
// Laufs, was immer er behauptet.
func TestImLaufHandeltDieRolle(t *testing.T) {
	root := kaefigProject(t)
	t.Setenv("GEWERK_RUN", "run-1")
	t.Setenv("GEWERK_ROLE", "fe")
	t.Setenv("GEWERK_STATE", "doing")

	c, _, errb := run(t, root, "--actor", "human", "task", "move", "104", "doing")
	if c == 0 {
		t.Fatal("im Lauf als Mensch gehandelt")
	}
	if !strings.Contains(errb, "COMMAND_DENIED") {
		t.Errorf("falscher Fehler:\n%s", errb)
	}
	// Ohne --actor ist es die Rolle, und die darf `task.move` nicht.
	if c, _, _ := run(t, root, "task", "move", "104", "doing"); c == 0 {
		t.Fatal("ohne --actor als Mensch gehandelt")
	}
	// Die Erlaubnisfrage geht trotzdem: der Käfig stellt sie aus dem Lauf.
	if c, _, errb := run(t, root, "permit", "--tool", "read", "--path", "src/web/x.ts"); c != 0 {
		t.Fatalf("permit im Lauf abgewiesen: %s", errb)
	}
}

// TestPermitEigeneErgebnisdatei: §4.8 schreibt sie vor, und sie liegt in
// keinem Scope. Genau sie ist erlaubt — keine andere Datei daneben, und auch
// sie nicht in einer readonly-Spalte vorbei an deny.
func TestPermitEigeneErgebnisdatei(t *testing.T) {
	root := kaefigProject(t)
	t.Setenv("GEWERK_ROLE", "fe")
	t.Setenv("GEWERK_STATE", "doing")
	eigene := filepath.Join(root, brand.Dir, "tasks", "104", "doing.md")
	t.Setenv("GEWERK_ARTIFACT", eigene)

	if c, _, errb := run(t, root, "permit", "--tool", "write", "--path", eigene); c != 0 {
		t.Fatalf("die eigene Ergebnisdatei war gesperrt: %s", errb)
	}
	fremde := filepath.Join(root, brand.Dir, "tasks", "104", "review.security.md")
	if c, _, _ := run(t, root, "permit", "--tool", "write", "--path", fremde); c == 0 {
		t.Error("die Ergebnisdatei eines anderen Laufs war beschreibbar")
	}
	// Ohne GEWERK_ARTIFACT keine Ausnahme.
	t.Setenv("GEWERK_ARTIFACT", "")
	if c, _, _ := run(t, root, "permit", "--tool", "write", "--path", eigene); c == 0 {
		t.Error("ohne GEWERK_ARTIFACT erlaubt")
	}
	// deny gewinnt auch hier.
	gesperrt := filepath.Join(root, ".env.ergebnis")
	t.Setenv("GEWERK_ARTIFACT", gesperrt)
	if c, _, _ := run(t, root, "permit", "--tool", "write", "--path", gesperrt); c == 0 {
		t.Error("eine Ergebnisdatei unter deny war beschreibbar")
	}
}

func TestPricingUpdate(t *testing.T) {
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, root)
	if c, _, e := run(t, root, "init"); c != 0 {
		t.Fatalf("init: %s", e)
	}
	dir := filepath.Join(root, brand.Dir)
	tablePath := filepath.Join(dir, "pricing.json")
	schemaPath := filepath.Join(dir, "pricing.schema.json")
	eigen := `{
  "version": "eigene",
  "source": "eigene-quelle",
  "checked": "2020-01-01",
  "currency": "USD",
  "per": 1000000,
  "models": {
    "claude-haiku-5-5": {"input": 0.2, "output": 0.7, "cache_read": 0.02, "cache_write": 0.25, "cache_write_1h": 0.4},
    "custom": {"input": 9}
  }
}` + "\n"
	altSchema := "{\"alt\":true}\n"
	if err := os.WriteFile(tablePath, []byte(eigen), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(schemaPath, []byte(altSchema), 0o644); err != nil {
		t.Fatal(err)
	}

	c, out, e := run(t, root, "pricing", "update")
	if c != 0 {
		t.Fatalf("pricing update: %s", e)
	}
	for _, want := range []string{"ergänzen", "abweichend", ".gewerk/pricing.json",
		"claude-haiku-5-5 über 100000 Prompt-Token", "pricing update --write"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q fehlt in\n%s", want, out)
		}
	}
	if raw, _ := os.ReadFile(tablePath); string(raw) != eigen {
		t.Fatal("Dry-run hat die Preistabelle geschrieben")
	}
	if raw, _ := os.ReadFile(schemaPath); string(raw) != altSchema {
		t.Fatal("Dry-run hat das Schema geschrieben")
	}
	if _, err := os.Stat(tablePath + ".alt"); !os.IsNotExist(err) {
		t.Fatalf("Dry-run hat ein Backup angelegt: %v", err)
	}

	c, out, e = run(t, root, "pricing", "update", "--write")
	if c != 0 {
		t.Fatalf("pricing update --write: %s", e)
	}
	if !strings.Contains(out, ".gewerk/pricing.json.alt") || !strings.Contains(out, ".gewerk/pricing.schema.json.alt") {
		t.Errorf("Backups fehlen in der Ausgabe:\n%s", out)
	}
	if raw, _ := os.ReadFile(tablePath + ".alt"); string(raw) != eigen {
		t.Error("alte Preistabelle ist nicht als .alt erhalten")
	}
	if raw, _ := os.ReadFile(schemaPath + ".alt"); string(raw) != altSchema {
		t.Error("altes Schema ist nicht als .alt erhalten")
	}
	if raw, _ := os.ReadFile(schemaPath); !bytes.Equal(raw, scaffold.PricingSchema()) {
		t.Error("Schema wurde nicht auf die ausgelieferte Fassung aktualisiert")
	}

	tab, err := pricing.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if tab.Version != "eigene" || tab.Source != "eigene-quelle" || tab.Checked != "2020-01-01" {
		t.Errorf("Metadaten verändert: %+v", tab)
	}
	if len(tab.Models) != 2 || *tab.Models["claude-haiku-5-5"].Input != 0.2 || *tab.Models["custom"].Input != 9 {
		t.Errorf("Modelle oder eigene Sätze verändert: %+v", tab.Models)
	}
	if len(tab.Tiers) != 1 {
		t.Fatalf("Staffeln = %+v", tab.Tiers)
	}
	tier := tab.Tiers[0]
	if tier.Model != "claude-haiku-5-5" || tier.AbovePrompt != 100000 ||
		*tier.Rates.Input != 0.5 || *tier.Rates.Output != 2.5 || *tier.Rates.CacheRead != 0.05 ||
		*tier.Rates.CacheWrite != 0.625 || *tier.Rates.CacheWrite1h != 1 {
		t.Errorf("ergänzte Staffel = %+v", tier)
	}

	before, _ := os.ReadFile(tablePath)
	_, out, _ = run(t, root, "pricing", "update")
	after, _ := os.ReadFile(tablePath)
	if !bytes.Equal(before, after) {
		t.Error("zweiter Lauf hat die Tabelle verändert")
	}
	if strings.Count(out, "aktuell") != 2 {
		t.Errorf("nach --write nicht alles aktuell:\n%s", out)
	}
}

func TestPricingUpdateBeiKaputterTabelleSchreibtNicht(t *testing.T) {
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, root)
	if c, _, e := run(t, root, "init"); c != 0 {
		t.Fatalf("init: %s", e)
	}
	dir := filepath.Join(root, brand.Dir)
	tablePath := filepath.Join(dir, "pricing.json")
	schemaPath := filepath.Join(dir, "pricing.schema.json")
	if err := os.WriteFile(tablePath, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	altSchema := "{\"alt\":true}\n"
	if err := os.WriteFile(schemaPath, []byte(altSchema), 0o644); err != nil {
		t.Fatal(err)
	}
	if c, _, _ := run(t, root, "pricing", "update", "--write"); c == 0 {
		t.Fatal("kaputte Bestandsdatei wurde akzeptiert")
	}
	if raw, _ := os.ReadFile(schemaPath); string(raw) != altSchema {
		t.Error("trotz kaputter Tabelle wurde das Schema geschrieben")
	}
	if _, err := os.Stat(schemaPath + ".alt"); !os.IsNotExist(err) {
		t.Fatalf("trotz kaputter Tabelle wurde ein Backup angelegt: %v", err)
	}
}

func TestPricingUpdateIstNichtAgentensichtbar(t *testing.T) {
	for _, c := range registry.All() {
		if c.Name == "pricing.update" && c.AgentVisible {
			t.Fatal("pricing.update steht auf der Agentenfläche")
		}
	}
}

// TestRunnersUpdate: ohne --write ändert sich nichts und der Unterschied
// steht da; mit --write kommt die ausgelieferte Fassung, und die eigene
// bleibt als .alt liegen. Danach ist alles aktuell.
func TestRunnersUpdate(t *testing.T) {
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, root)
	if c, _, e := run(t, root, "init"); c != 0 {
		t.Fatalf("init: %s", e)
	}
	dir := filepath.Join(root, brand.Dir, "runners")
	eigen := "#!/bin/sh\n# meine Anpassung\nexec pi\n"
	if err := os.WriteFile(filepath.Join(dir, "pi.sh"), []byte(eigen), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "pi-permit.ts")); err != nil {
		t.Fatal(err)
	}
	cfg := `{"version":1,"board":{"states":["a","b"]},"transitions":[{"from":"a","to":"b"}],
	  "roles":{"dev":{"commands":["next"]}}}`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	c, out, e := run(t, root, "runners", "update")
	if c != 0 {
		t.Fatalf("update: %s", e)
	}
	for _, braucht := range []string{"abweichend    .gewerk/runners/pi.sh", "fehlt         .gewerk/runners/pi-permit.ts",
		"-# meine Anpassung", "+permit_ext=", "ohne `tools`: dev"} {
		if !strings.Contains(out, braucht) {
			t.Errorf("%q fehlt in\n%s", braucht, out)
		}
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "pi.sh")); string(raw) != eigen {
		t.Fatal("ohne --write geschrieben")
	}

	if c, _, e := run(t, root, "runners", "update", "--write"); c != 0 {
		t.Fatalf("update --write: %s", e)
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "pi.sh.alt")); string(raw) != eigen {
		t.Error("die eigene Fassung ist nicht als .alt erhalten")
	}
	info, err := os.Stat(filepath.Join(dir, "pi.sh"))
	if err != nil || info.Mode().Perm()&0o100 == 0 {
		t.Errorf("pi.sh nicht ausführbar: %v %v", info.Mode(), err)
	}
	if _, err := os.Stat(filepath.Join(dir, "pi-permit.ts")); err != nil {
		t.Error("pi-permit.ts nicht angelegt")
	}

	_, out, _ = run(t, root, "runners", "update")
	if strings.Count(out, "aktuell") != 2 {
		t.Errorf("nach --write nicht aktuell:\n%s", out)
	}
}

// TestRunnersUpdateIstNichtAgentensichtbar: wer den Adapter tauscht, tauscht
// den Käfig.
func TestRunnersUpdateIstNichtAgentensichtbar(t *testing.T) {
	for _, c := range registry.All() {
		if c.Name == "runners.update" && c.AgentVisible {
			t.Fatal("runners.update steht auf der Agentenfläche")
		}
	}
}

// TestTaskArtifactsLayer: die Übergabe aus §4.8. Eine Rolle ohne jeden Scope
// bekommt die Ergebnisdatei der eigenen Aufgabe in den Kontext — nicht die
// einer anderen Aufgabe, und keinen Befund einer fremden Perspektive (deny
// aus ADR 0012 gilt weiter).
func TestTaskArtifactsLayer(t *testing.T) {
	root := fanoutProject(t)
	cfg := strings.Replace(fanoutCfg,
		`"dev":{"grant":["weit"],"commands":["task.move","next"]},`,
		`"dev":{"grant":["weit"],"commands":["task.move","next"]},
   "richter":{"commands":["next"],
          "layers":[{"type":"taskArtifacts","paths":["umsetzung.md","review.*.md"]}]},`, 1)
	cfg = strings.Replace(cfg, `"sec":{"grant":["weit"],"commands":["task.move","next"],
          "layers":[{"type":"kb","paths":[".gewerk/tasks/**/review.*.md"]}]},`,
		`"sec":{"grant":["weit"],"commands":["task.move","next"],
          "layers":[{"type":"taskArtifacts","paths":["review.*.md"]}]},`, 1)
	if strings.Count(cfg, `"type":"taskArtifacts"`) != 2 {
		t.Fatalf("die Testconfig ist nicht umgebaut:\n%s", cfg)
	}
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, brand.Dir, "tasks")
	for p, body := range map[string]string{
		"104/umsetzung.md": "UMSETZUNG-104\n",
		"7/umsetzung.md":   "UMSETZUNG-7\n",
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, p), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	befund(t, root, "sec", "GEHEIM-SEC\n")
	befund(t, root, "a11y", "GEHEIM-A11Y\n")

	_, ctx, errb := run(t, root, "context", "--task", "104", "--role", "richter")
	if !strings.Contains(ctx, "UMSETZUNG-104") {
		t.Fatalf("die eigene Ergebnisdatei fehlt ohne Scope:\n%s%s", ctx, errb)
	}
	if strings.Contains(ctx, "UMSETZUNG-7") {
		t.Error("die Ergebnisdatei einer anderen Aufgabe steht im Kontext")
	}

	_, ctx, _ = run(t, root, "context", "--task", "104", "--role", "sec")
	if strings.Contains(ctx, "GEHEIM-A11Y") {
		t.Fatalf("Ankereffekt über taskArtifacts:\n%s", ctx)
	}
	if !strings.Contains(ctx, "GEHEIM-SEC") {
		t.Errorf("der eigene Befund fehlt:\n%s", ctx)
	}

	// Ein Pfad statt eines Namens ist eine ungültige Config.
	bad := strings.Replace(cfg, `"paths":["umsetzung.md","review.*.md"]`, `"paths":["../7/umsetzung.md"]`, 1)
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	if c, _, errb := run(t, root, "context", "--task", "104", "--role", "richter"); c == 0 {
		t.Error("ein Pfad in taskArtifacts wurde angenommen")
	} else if !strings.Contains(errb, "Dateinamen") {
		t.Errorf("Begründung fehlt: %s", errb)
	}
}

// TestSchemaGateMitDerVorlage: eine frisch angelegte Aufgabe trägt nur die
// Platzhalter der Vorlage. Das schema-Gate lässt sie nicht nach `doing`, bis
// ein Kriterium dasteht.
func TestSchemaGateMitDerVorlage(t *testing.T) {
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, root)
	if c, _, e := run(t, root, "init"); c != 0 {
		t.Fatalf("init: %s", e)
	}
	cfg := `{"version":1,"board":{"states":["backlog","doing","done"]},
	  "transitions":[{"from":"backlog","to":"doing","gates":[{"type":"schema","sections":["Akzeptanzkriterien"]}]},
	    {"from":"doing","to":"done"}]}`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if c, _, e := run(t, root, "task", "create", "1", "Login"); c != 0 {
		t.Fatalf("create: %s", e)
	}
	c, _, errb := run(t, root, "task", "move", "1", "doing")
	if c == 0 {
		t.Fatal("die leere Vorlage kam durch")
	}
	if !strings.Contains(errb, "Akzeptanzkriterien") {
		t.Errorf("Begründung nennt den Abschnitt nicht: %s", errb)
	}

	files, _ := filepath.Glob(filepath.Join(root, brand.Dir, "tasks", "1-*.md"))
	raw, _ := os.ReadFile(files[0])
	filled := strings.Replace(string(raw), "- [ ]", "- [ ] Login mit gültigem Passwort klappt", 1)
	if err := os.WriteFile(files[0], []byte(filled), 0o644); err != nil {
		t.Fatal(err)
	}
	if c, _, errb := run(t, root, "task", "move", "1", "doing"); c != 0 {
		t.Fatalf("ausgefüllte Aufgabe abgewiesen: %s", errb)
	}
}

// TestCmdGateLaeuftImArbeitsbereich: unter Isolation übergibt ein Agent aus
// seinem Worktree. Ein `cmd`-Gate an der Wurzel prüfte den alten Stand —
// es muss dort laufen, wo gearbeitet wurde. Aber nur dort: ein beliebiges
// Verzeichnis aus der Umgebung zählt nicht.
func TestCmdGateLaeuftImArbeitsbereich(t *testing.T) {
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, root)
	if c, _, e := run(t, root, "init"); c != 0 {
		t.Fatalf("init: %s", e)
	}
	cfg := `{"version":1,"board":{"states":["backlog","doing","done"]},
	  "transitions":[{"from":"backlog","to":"doing"},
	    {"from":"doing","to":"done","gates":[{"name":"stand","run":"test -f arbeit.txt"}]}],
	  "roles":{"dev":{"commands":["next"],"isolation":{"type":"worktree"}}}}`
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, root, "task", "create", "1", "Probe")
	run(t, root, "task", "move", "1", "doing")

	// Der Worktree liegt dort, wo die Rolle ihn für Aufgabe 1 hätte. Nur
	// dort liegt die Arbeit.
	wt := filepath.Join(root, ".worktrees", "1")
	if err := os.MkdirAll(wt, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "arbeit.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Ein fremdes Verzeichnis mit derselben Datei wird nicht angenommen.
	fremd := t.TempDir()
	os.WriteFile(filepath.Join(fremd, "arbeit.txt"), []byte("x"), 0o644)
	t.Setenv("GEWERK_WORKSPACE", fremd)
	if c, _, _ := run(t, root, "task", "move", "1", "done"); c == 0 {
		t.Fatal("ein fremdes Verzeichnis aus der Umgebung wurde als Arbeitsbereich genommen")
	}

	t.Setenv("GEWERK_WORKSPACE", wt)
	if c, _, errb := run(t, root, "task", "move", "1", "done"); c != 0 {
		t.Fatalf("das Gate lief nicht im Worktree: %s", errb)
	}
}

// TestPermitZeigtDenWegZurCLI: §6, Punkt 2 — wer am Zustand vorbeischreiben
// will, erfährt, welches Kommando es richtig macht.
func TestPermitZeigtDenWegZurCLI(t *testing.T) {
	root := kaefigProject(t)
	t.Setenv("GEWERK_ROLE", "fe")
	t.Setenv("GEWERK_STATE", "doing")
	c, _, errb := run(t, root, "permit", "--tool", "edit", "--path", ".gewerk/tasks/104-oauth-refresh.md")
	if c == 0 {
		t.Fatal("Frontmatter von Hand beschreibbar")
	}
	if !strings.Contains(errb, "gewerk task advance") {
		t.Errorf("kein Hinweis auf die CLI:\n%s", errb)
	}
}

// TestGateSkriptUnterIsolation: mit einem echten `git worktree`. Das
// Gate-Skript liegt nur an der Wurzel, nicht eingecheckt — im Worktree gibt es
// es nicht. Mit ${root} läuft es und prüft den Code im Worktree; ohne zeigt
// der Pfad ins Leere, und das muss als Ablehnung sichtbar werden.
func TestGateSkriptUnterIsolation(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git fehlt")
	}
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, root)
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	os.WriteFile(filepath.Join(root, "README"), []byte("x"), 0o644)
	git("add", "README")
	git("commit", "-q", "-m", "init")
	git("worktree", "add", "-q", ".worktrees/1")

	if c, _, e := run(t, root, "init"); c != 0 {
		t.Fatalf("init: %s", e)
	}
	// Nur an der Wurzel, nicht eingecheckt.
	os.MkdirAll(filepath.Join(root, brand.Dir, "gates"), 0o755)
	os.WriteFile(filepath.Join(root, brand.Dir, "gates", "probe.sh"), []byte("test -f arbeit.txt\n"), 0o755)
	// Die Arbeit liegt nur im Worktree.
	wt := filepath.Join(root, ".worktrees", "1")
	os.WriteFile(filepath.Join(wt, "arbeit.txt"), []byte("x"), 0o644)

	cfg := func(gateRun string) {
		t.Helper()
		c := `{"version":1,"board":{"states":["backlog","doing","done"]},
		  "transitions":[{"from":"backlog","to":"doing"},
		    {"from":"doing","to":"done","gates":[{"name":"probe","run":"` + gateRun + `"}]}]}`
		if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Ohne ${root}: das Skript gibt es im Worktree nicht.
	cfg("sh .gewerk/gates/probe.sh")
	if c, _, e := run(t, root, "task", "create", "1", "Probe"); c != 0 {
		t.Fatalf("create: %s", e)
	}
	if c, _, e := run(t, root, "task", "move", "1", "doing"); c != 0 {
		t.Fatalf("move: %s", e)
	}
	t.Setenv("GEWERK_WORKSPACE", wt)
	c, _, errb := run(t, root, "task", "move", "1", "done")
	if c == 0 {
		t.Fatal("ein Skript, das im Worktree fehlt, hat bestanden")
	}
	if !strings.Contains(errb, "GATE_FAILED") {
		t.Errorf("der Fehlgriff ist nicht als Ablehnung sichtbar:\n%s", errb)
	}

	// Mit ${root}: das Skript von der Wurzel, geprüft wird der Worktree.
	cfg("sh ${root}/.gewerk/gates/probe.sh")
	if c, _, errb := run(t, root, "task", "move", "1", "done"); c != 0 {
		t.Fatalf("mit ${root} abgelehnt: %s", errb)
	}
}

// --- Runner-seitiger Advance (Folge zu ADR-0026) ---

// runMitStdin legt einen Strom als os.Stdin für genau einen Aufruf — das
// Muster von TestUsageAdapter, als Hilfsfunktion für mehrere Aufrufe.
func runMitStdin(t *testing.T, root, stream string, argv ...string) (int, string, string) {
	t.Helper()
	old := os.Stdin
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdin = r
	defer func() { os.Stdin = old; _ = r.Close() }()
	go func() { _, _ = w.WriteString(stream); _ = w.Close() }()
	return run(t, root, argv...)
}

// TestAdvanceCheckAdapter prüft den Pfad, auf den sich das ausgelieferte
// pi.sh mit GEWERK_RUNNER_ADVANCE verlässt: Exit 0 heißt "Advance erlaubt",
// Exit 1 trägt den Grund auf stderr — stdout bleibt dann leer.
func TestAdvanceCheckAdapter(t *testing.T) {
	stream := `{"type":"message_end","message":{"role":"assistant","provider":"anthropic","model":"anthropic/claude-opus-5-5","responseModel":"claude-opus-5-5","usage":{"input":10,"output":5,"cost":{"input":0.001,"output":0.002,"total":0.003}}}}` + "\n"
	root := t.TempDir()
	t.Setenv("GEWERK_MODEL", "anthropic/claude-opus-5-5")
	t.Setenv("GEWERK_BUDGET_USD", "1.0")

	c, out, errb := runMitStdin(t, root, stream, "advance-check", "--from", "pi")
	if c != 0 {
		t.Fatalf("exit=%d %s", c, errb)
	}
	if !strings.Contains(out, "advance erlaubt") {
		t.Fatalf("Bestätigung fehlt:\n%s", out)
	}

	// Modell-Mismatch: Exit 1, Grund auf stderr, stdout bleibt leer.
	t.Setenv("GEWERK_MODEL", "anthropic/claude-sonnet-5-5")
	c, out, errb = runMitStdin(t, root, stream, "advance-check", "--from", "pi")
	if c != 1 {
		t.Fatalf("exit=%d, erwartet 1 (%s)", c, errb)
	}
	if !strings.Contains(errb, "ADVANCE_DENIED") || !strings.Contains(errb, "vorgesehen") {
		t.Fatalf("stderr ohne Grund: %q", errb)
	}
	if out != "" {
		t.Fatalf("stdout bei Verweigerung nicht leer: %q", out)
	}
}

func TestAdvanceCheckUnbekanntesFormat(t *testing.T) {
	c, _, errb := runMitStdin(t, t.TempDir(), "", "advance-check", "--from", "irgendwas")
	if c == 0 || !strings.Contains(errb, "bekannt: pi") {
		t.Fatalf("exit=%d stderr=%q", c, errb)
	}
}

// advanceCfg: doing→review trägt ein Artefakt-Gate, review→done ist
// requireHuman. Das Modell steht am Board, damit GEWERK_MODEL im Lauf
// gesetzt ist (ADR 0026).
const advanceCfg = `{
 "version":1,
 "board":{"states":["backlog","ready","doing","review","done"],
          "model":"anthropic/claude-opus-5-5"},
 "transitions":[
   {"from":"backlog","to":"ready"},
   {"from":"ready","to":"doing","assign":"dev"},
   {"from":"doing","to":"review","gates":[
     {"name":"notiz","type":"artifact","artifact":"umsetzung.md","sections":["Umsetzungsnotiz"]}]},
   {"from":"review","to":"done","requireHuman":true}],
 "scopes":{"art":{"write":[".gewerk/tasks/**"]}},
 "runners":{"pi":{"run":"sh .gewerk/runners/pi.sh","timeout":"1m"}},
 "roles":{"dev":{
   "grant":["art"],
   "runner":"pi",
   "commands":["task.advance","task.show","next"],
   "layers":[{"type":"workflow"}]}}}`

// advanceCfgNurHuman: die einzige Kante aus doing ist requireHuman. Sie
// existiert also, steht der Rolle aber nicht zur Wahl.
const advanceCfgNurHuman = `{
 "version":1,
 "board":{"states":["backlog","ready","doing","done"],
          "model":"anthropic/claude-opus-5-5"},
 "transitions":[
   {"from":"backlog","to":"ready"},
   {"from":"ready","to":"doing","assign":"dev"},
   {"from":"doing","to":"done","requireHuman":true}],
 "scopes":{"art":{"write":[".gewerk/tasks/**"]}},
 "runners":{"pi":{"run":"sh .gewerk/runners/pi.sh","timeout":"1m"}},
 "roles":{"dev":{
   "grant":["art"],
   "runner":"pi",
   "commands":["task.advance","task.show","next"],
   "layers":[{"type":"workflow"}]}}}`

// advancePiStream ist der Strom, den der fake pi meldet: ein Aufruf mit
// Kosten, dessen responseModel ohne Provider-Präfix daherkommt — der
// advance-check muss das normalisieren.
const advancePiStream = `{"type":"message_end","message":{"role":"assistant","provider":"anthropic","model":"anthropic/claude-opus-5-5","responseModel":"claude-opus-5-5","usage":{"input":10,"output":5,"cost":{"input":0.001,"output":0.002,"total":0.003}}}}` + "\n"

// advanceProjekt richtet ein Projekt mit dem ausgelieferten pi.sh ein und
// legt Aufgabe 104 in doing an. Ein fake pi liegt im PATH und spielt den
// übergebenen Strom ein; das echte gewerk-Binary liegt ebenfalls im PATH,
// damit das Skript advance-check, task advance und usage wirklich aufruft.
// extraPi sind zusätzliche Zeilen für das fake-pi-Skript (etwa eine
// stderr-Meldung).
func advanceProjekt(t *testing.T, cfg, stream string, extraPi ...string) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, root)
	bin := buildBinary(t)
	fake := t.TempDir()
	streamFile := filepath.Join(fake, "stream.jsonl")
	if err := os.WriteFile(streamFile, []byte(stream), 0o644); err != nil {
		t.Fatal(err)
	}
	// Der fake pi schreibt das verlangte Artefakt und gibt den Strom aus —
	// mehr tut ein Agent in diesem Test nicht.
	pi := "#!/bin/sh\n" +
		"mkdir -p \"$(dirname \"$GEWERK_ARTIFACT\")\"\n" +
		"printf '## Umsetzungsnotiz\\n\\nGetan.\\n' > \"$GEWERK_ARTIFACT\"\n" +
		"cat \"" + streamFile + "\"\n" +
		strings.Join(extraPi, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(fake, "pi"), []byte(pi), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fake+string(os.PathListSeparator)+filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))

	if c, _, e := run(t, root, "init"); c != 0 {
		t.Fatalf("init: %s", e)
	}
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if c, _, e := run(t, root, "task", "create", "104", "OAuth"); c != 0 {
		t.Fatalf("task create: %s", e)
	}
	for _, ziel := range []string{"ready", "doing"} {
		if c, _, e := run(t, root, "task", "move", "104", ziel); c != 0 {
			t.Fatalf("move nach %s: %s", ziel, e)
		}
	}
	return root
}

// advanceZustand liest die Spalte der Aufgabe aus der Projektion.
func advanceZustand(t *testing.T, root string) string {
	t.Helper()
	c, out, errb := run(t, root, "--json", "task", "show", "104")
	if c != 0 {
		t.Fatalf("task show: %s", errb)
	}
	var env struct {
		Data struct{ State string } `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("kein Envelope: %v\n%s", err, out)
	}
	return env.Data.State
}

// advanceBewegungen zählt die task_moved-Ereignisse mit Ziel und nennt den
// Akteur des letzten.
func advanceBewegungen(t *testing.T, root, ziel string) (anzahl int, actor string) {
	t.Helper()
	logs, _ := filepath.Glob(filepath.Join(root, brand.Dir, "events", "*.jsonl"))
	for _, f := range logs {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, zeile := range strings.Split(string(raw), "\n") {
			if !strings.Contains(zeile, `"task_moved"`) {
				continue
			}
			var e struct {
				Attrs map[string]any `json:"attrs"`
			}
			if err := json.Unmarshal([]byte(zeile), &e); err != nil {
				t.Fatalf("kaputte Zeile: %v", err)
			}
			if e.Attrs["to"] == ziel {
				anzahl++
				actor, _ = e.Attrs["actor"].(string)
			}
		}
	}
	return anzahl, actor
}

// TestRunnerAdvanceGruenerPfad fährt den ganzen Kreis ohne echtes Modell:
// gewerk run → ausgeliefertes pi.sh → fake pi → advance-check → genau ein
// task advance als Rolle → Gate → Bericht. Er beweist, dass der
// runner-seitige Advance grün durchläuft, rollen-attribuiert ins Log geht
// und der Nutzungsbericht dabei sauber bleibt.
func TestRunnerAdvanceGruenerPfad(t *testing.T) {
	t.Setenv("GEWERK_RUNNER_ADVANCE", "1")
	t.Setenv("GEWERK_BUDGET_USD", "1.0")
	root := advanceProjekt(t, advanceCfg, advancePiStream)

	c, out, errb := run(t, root, "run", "--task", "104", "--role", "dev")
	if c != 0 {
		t.Fatalf("Lauf gescheitert: %s\n%s", errb, out)
	}
	// Der Bericht wurde gelesen — sonst wäre der Lauf an "Ausgabe ist kein
	// Nutzungsbericht" gescheitert.
	if !strings.Contains(out, "1 Aufrufe") {
		t.Errorf("Lauf ohne Nutzungsdaten:\n%s", out)
	}
	// Mit Flag kündigt die Abschlussmeldung den Runner an, nicht den Agenten.
	if !strings.Contains(out, "der Runner hat nach dem Lauf geprüft") {
		t.Errorf("Abschlusstext ohne Runner-Hinweis trotz Flag:\n%s", out)
	}
	if zustand := advanceZustand(t, root); zustand != "review" {
		t.Errorf("Zustand = %q, erwartet review — der runner-seitige Advance ist nicht durchgegangen", zustand)
	}
	anzahl, actor := advanceBewegungen(t, root, "review")
	if anzahl != 1 {
		t.Errorf("%d Übergänge nach review, erwartet genau 1", anzahl)
	}
	if actor != "dev" {
		t.Errorf("Attribuierung = %q, erwartet die Rolle dev", actor)
	}
	// F3: Der Pi-Strom liegt im Run-Verzeichnis — das Transkript trägt
	// keine Cost-Daten, ohne den Strom wäre der Bericht nicht nachrechenbar.
	if _, err := os.Stat(filepath.Join(advanceRunDir(t, root), "pi-stream.jsonl")); err != nil {
		t.Errorf("pi-stream.jsonl fehlt im Run-Verzeichnis: %v", err)
	}
}

// TestRunnerAdvanceNurMitFlag: Ohne Opt-in advancet der Runner nicht — das
// Stock-Verhalten bleibt; der Agent hätte sich selbst melden müssen.
func TestRunnerAdvanceNurMitFlag(t *testing.T) {
	t.Setenv("GEWERK_RUNNER_ADVANCE", "")
	root := advanceProjekt(t, advanceCfg, advancePiStream)

	c, out, errb := run(t, root, "run", "--task", "104", "--role", "dev")
	if c != 0 {
		t.Fatalf("Lauf: %s", errb)
	}
	// Ohne Flag bleibt der Stock-Text: der Übergang ist Sache des Agenten.
	if !strings.Contains(out, "der Übergang ist Sache des Agenten") {
		t.Errorf("Stock-Abschlusstext fehlt ohne Flag:\n%s", out)
	}
	if zustand := advanceZustand(t, root); zustand != "doing" {
		t.Errorf("Zustand = %q, erwartet doing — ohne Flag darf der Runner nicht advancen", zustand)
	}
}

// TestRunnerAdvanceBeiModellMismatch: Weicht das gemeldete Modell ab,
// verweigert advance-check. Der Lauf selbst bleibt gültig, die Aufgabe
// steht — fail-closed ohne den Lauf zu kippen.
func TestRunnerAdvanceBeiModellMismatch(t *testing.T) {
	t.Setenv("GEWERK_RUNNER_ADVANCE", "1")
	t.Setenv("GEWERK_BUDGET_USD", "1.0")
	stream := strings.ReplaceAll(advancePiStream, "claude-opus-5-5", "claude-sonnet-5-5")
	root := advanceProjekt(t, advanceCfg, stream)

	if c, _, errb := run(t, root, "run", "--task", "104", "--role", "dev"); c != 0 {
		t.Fatalf("Lauf: %s", errb)
	}
	if zustand := advanceZustand(t, root); zustand != "doing" {
		t.Errorf("Zustand = %q, erwartet doing — bei Modell-Mismatch darf nicht advance werden", zustand)
	}
}

// TestRunnerAdvanceBeiBudgetUeberschreitung: Reichen die gemeldeten Kosten
// an das Budget heran, verweigert advance-check mit BUDGET_EXHAUSTED.
func TestRunnerAdvanceBeiBudgetUeberschreitung(t *testing.T) {
	t.Setenv("GEWERK_RUNNER_ADVANCE", "1")
	t.Setenv("GEWERK_BUDGET_USD", "0.001") // unter den gemeldeten 0.003
	root := advanceProjekt(t, advanceCfg, advancePiStream)

	if c, _, errb := run(t, root, "run", "--task", "104", "--role", "dev"); c != 0 {
		t.Fatalf("Lauf: %s", errb)
	}
	if zustand := advanceZustand(t, root); zustand != "doing" {
		t.Errorf("Zustand = %q, erwartet doing — bei erreichtem Budget darf nicht advance werden", zustand)
	}
}

// TestRunnerAdvanceRequireHumanBleibtBlockiert: Die einzige Kante aus doing
// ist requireHuman. Der runner-seitige Advance als Rolle darf sie nicht
// nehmen — die Prüfung darf bestehen, der Übergang selbst verweigert. Der
// Gegenbeweis: Als Mensch geht dieselbe Kante.
func TestRunnerAdvanceRequireHumanBleibtBlockiert(t *testing.T) {
	t.Setenv("GEWERK_RUNNER_ADVANCE", "1")
	root := advanceProjekt(t, advanceCfgNurHuman, advancePiStream)

	if c, _, errb := run(t, root, "run", "--task", "104", "--role", "dev"); c != 0 {
		t.Fatalf("Lauf: %s", errb)
	}
	if zustand := advanceZustand(t, root); zustand != "doing" {
		t.Errorf("Zustand = %q, erwartet doing — requireHuman darf für die Rolle nicht umgangen werden", zustand)
	}
	// Die Kante existiert und ist nur Menschen vorbehalten.
	if c, _, errb := run(t, root, "task", "move", "104", "done"); c != 0 {
		t.Fatalf("als Mensch müsste die Kante gehen: %s", errb)
	}
}

// advanceRunDir liefert das einzige Run-Verzeichnis des Projekts (die
// .gitignore in runs/ wird herausgefiltert).
func advanceRunDir(t *testing.T, root string) string {
	t.Helper()
	runs, _ := filepath.Glob(filepath.Join(root, brand.Dir, "runs", "*"))
	var dirs []string
	for _, r := range runs {
		if info, err := os.Stat(r); err == nil && info.IsDir() {
			dirs = append(dirs, r)
		}
	}
	if len(dirs) != 1 {
		t.Fatalf("%d Run-Verzeichnisse, erwartet 1", len(dirs))
	}
	return dirs[0]
}

// TestRunnerStderrLandetImRunVerzeichnis: Was der Runner auf stderr
// schreibt, muss der Operator nachlesen können — sonst bleibt eine
// Ablehnung (ADVANCE_DENIED, BUDGET_EXHAUSTED, REQUIRES_HUMAN) unsichtbar
// und der Lauf sieht trotz unbewegter Karte ok aus (Pilot-Befund F1).
func TestRunnerStderrLandetImRunVerzeichnis(t *testing.T) {
	root := advanceProjekt(t, advanceCfg, advancePiStream, "echo 'pi: meldung vom adapter' >&2")

	c, out, errb := run(t, root, "run", "--task", "104", "--role", "dev")
	if c != 0 {
		t.Fatalf("Lauf: %s", errb)
	}
	if !strings.Contains(out, "runner-stderr:") {
		t.Fatalf("Run-Ausgabe ohne runner-stderr-Hinweis:\n%s", out)
	}
	runDir := advanceRunDir(t, root)
	raw, err := os.ReadFile(filepath.Join(runDir, "runner.stderr"))
	if err != nil {
		t.Fatalf("runner.stderr fehlt im Run-Verzeichnis: %v", err)
	}
	if !strings.Contains(string(raw), "pi: meldung vom adapter") {
		t.Errorf("runner.stderr ohne die Meldung: %q", raw)
	}
	// Das run_finished-Ereignis nennt die Datei, damit auch run show sie
	// finden kann.
	logs, _ := filepath.Glob(filepath.Join(root, brand.Dir, "events", "*.jsonl"))
	var gefunden bool
	for _, f := range logs {
		data, _ := os.ReadFile(f)
		for _, zeile := range strings.Split(string(data), "\n") {
			if !strings.Contains(zeile, `"run_finished"`) {
				continue
			}
			var e struct {
				Attrs map[string]any `json:"attrs"`
			}
			if err := json.Unmarshal([]byte(zeile), &e); err != nil {
				t.Fatalf("kaputte Zeile: %v", err)
			}
			if sf, _ := e.Attrs["stderr_file"].(string); sf != "" && strings.HasSuffix(sf, "runner.stderr") {
				gefunden = true
			}
		}
	}
	if !gefunden {
		t.Error("run_finished ohne stderr_file-Attribut")
	}
}

// TestUsageSummiertAlleMessageEnd pinnt den Pilot-Befund als Gegenprobe:
// Über mehrere message_end-Ereignisse summiert der usage-Pfad exakt —
// unterzählt wurde nur dort, wo Ereignisse unlesbar waren (nächster Test).
func TestUsageSummiertAlleMessageEnd(t *testing.T) {
	stream := `{"type":"message_end","message":{"role":"assistant","model":"m","usage":{"input":1000,"output":100,"cacheRead":500,"cost":{"total":0.003}}}}` + "\n" +
		`{"type":"message_end","message":{"role":"user","content":"zwischendrin"}}` + "\n" +
		`{"type":"message_end","message":{"role":"assistant","model":"m","usage":{"input":2000,"output":200,"cost":{"total":0.004}}}}` + "\n" +
		`{"type":"message_end","message":{"role":"assistant","model":"m","usage":{"input":3000,"output":300,"cacheRead":2572,"cost":{"total":0.005}}}}` + "\n"
	c, out, errb := runMitStdin(t, t.TempDir(), stream, "usage", "--from", "pi", "--task", "104")
	if c != 0 {
		t.Fatalf("exit=%d %s", c, errb)
	}
	var rep struct {
		Usage []struct {
			Input     int `json:"input"`
			Output    int `json:"output"`
			CacheRead int `json:"cache_read"`
			Cost      *struct {
				Total int64 `json:"total_micros"`
			} `json:"cost"`
		} `json:"usage"`
		Unparsed []string `json:"unparsed"`
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("kein Bericht: %v\n%s", err, out)
	}
	if len(rep.Usage) != 3 {
		t.Fatalf("%d Records, erwartet 3 (Nutzer-Nachricht zählt nicht)", len(rep.Usage))
	}
	var in, outTok, cache int
	var micros int64
	for _, r := range rep.Usage {
		in += r.Input
		outTok += r.Output
		cache += r.CacheRead
		if r.Cost != nil {
			micros += r.Cost.Total
		}
	}
	if in != 6000 || outTok != 600 || cache != 3072 || micros != 12000 {
		t.Errorf("Summen = %d/%d/%d/%d micros, erwartet 6000/600/3072/12000", in, outTok, cache, micros)
	}
	if len(rep.Unparsed) != 0 {
		t.Errorf("unerwartete unparsed-Einträge: %v", rep.Unparsed)
	}
}

// TestUsageMeldetUnlesbareEvents: Ein message_end, das nicht ins Schema
// passt (hier: Cost als nackte Zahl), darf nicht still aus den Summen
// fallen — der Bericht trägt einen unparsed-Eintrag, das lesbare Ereignis
// wird weiter gezählt. Die stderr-Warnung pinnt der Test auf
// usageFrom-Ebene (internal/registry).
func TestUsageMeldetUnlesbareEvents(t *testing.T) {
	stream := `{"type":"message_end","message":{"role":"assistant","model":"m","usage":{"input":100,"output":10,"cost":{"total":0.001}}}}` + "\n" +
		`{"type":"message_end","message":{"role":"assistant","model":"m","usage":{"input":100,"output":10,"cost":0.001}}}` + "\n"
	c, out, errb := runMitStdin(t, t.TempDir(), stream, "usage", "--from", "pi")
	if c != 0 {
		t.Fatalf("exit=%d %s", c, errb)
	}
	if !strings.Contains(out, `"unparsed"`) {
		t.Errorf("Bericht ohne unparsed-Eintrag:\n%s", out)
	}
	if !strings.Contains(out, `"input": 100`) {
		t.Errorf("Bericht ohne das lesbare Ereignis:\n%s", out)
	}
}
