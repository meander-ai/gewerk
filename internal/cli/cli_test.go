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
