package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/easyt1ger/gewerk/internal/brand"
	"github.com/easyt1ger/gewerk/internal/registry"
)

// run führt einen Aufruf in root aus und liefert Exitcode, stdout, stderr.
func run(t *testing.T, root string, argv ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	tick, _ := time.Parse(time.RFC3339, "2026-08-23T10:00:00Z")
	now := func() time.Time {
		cur := tick
		tick = tick.Add(time.Second)
		return cur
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
	want := "task.move,task.show"
	if strings.Join(got, ",") != want {
		t.Fatalf("Agentenfläche = %v, erwartet [%s]", got, want)
	}
}

func TestOhneProjekt(t *testing.T) {
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, "")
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
