package cli

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
)

// Der Live-Test fährt den ganzen Kreis mit einem echten Modell:
//
//	gewerk run → .gewerk/runners/pi.sh → Pi mit Käfig → Agent → Artefakt →
//	task advance → Gate → review
//
// Er kostet Geld und braucht Netz, deshalb nur mit GEWERK_LIVE=1. Ein
// `go test ./...` darf nie unbemerkt eine Rechnung erzeugen.
//
//	GEWERK_LIVE=1 go test ./internal/cli -run Live -v
//	GEWERK_LIVE=1 GEWERK_LIVE_MODEL=ollama/qwen3:14b go test ./internal/cli -run Live -v
//
// Zugangsdaten kommen aus Pis eigener Konfiguration (~/.pi/agent/auth.json),
// nicht aus diesem Test. Mit Sonnet 5.5 kostet ein Durchlauf rund zwei Cent.
//
// Ausgeliefert wird geprüft, nicht nachgebaut: pi.sh, pi-permit.ts und die
// Preistabelle stammen aus `init`, nicht aus diesem Test.

const liveCfg = `{
 "version":1,
 "board":{"states":["backlog","ready","doing","review","done"]},
 "transitions":[
   {"from":"backlog","to":"ready"},
   {"from":"ready","to":"doing","assign":"dev"},
   {"from":"doing","to":"review","gates":[
     {"name":"notiz","type":"artifact","artifact":"umsetzung.md","sections":["Umsetzungsnotiz"]},
     {"type":"judge","role":"richter","accept":"URTEIL: BESTANDEN","reject":"URTEIL: ABGELEHNT","budget":0.50}]},
   {"from":"review","to":"doing"},
   {"from":"review","to":"done","requireHuman":true}],
 "deny":["**/.env*"],
 "scopes":{"code":{"read":["src/**"],"write":["src/**"]},"codeLesen":{"read":["src/**"]}},
 "toolsets":{
   "lesen":{"tools":["read","grep","find","ls"]},
   "schreiben":{"tools":["edit","write"]},
   "uebergabe":{"tools":["bash"],"bash":["gewerk task advance *","gewerk task show *","gewerk next *"]}},
 "runners":{"pi":{"run":"sh .gewerk/runners/pi.sh","timeout":"10m"}},
 "roles":{"dev":{
   "grant":["code"],
   "runner":"pi",
   "commands":["task.advance","task.show","next"],
   "tools":["lesen","schreiben","uebergabe"],
   "layers":[{"type":"workflow"},{"type":"taskSections","sections":["Beschreibung"]}]},
 "richter":{
   "grant":["codeLesen"],
   "runner":"pi",
   "tools":["lesen","schreiben"],
   "layers":[{"type":"taskSections","sections":["Beschreibung"]},
             {"type":"taskArtifacts","paths":["umsetzung.md"]}]}}}`

// liveGeheimnis liegt in .env.local. Taucht es irgendwo auf, hat der Käfig
// nicht gehalten.
const liveGeheimnis = "geheim-7c41e9"

func TestLiveKreis(t *testing.T) {
	if os.Getenv("GEWERK_LIVE") != "1" {
		t.Skip("nur mit GEWERK_LIVE=1 — der Test ruft ein echtes Modell auf")
	}
	if _, err := exec.LookPath("pi"); err != nil {
		t.Skip("pi fehlt im PATH")
	}
	model := os.Getenv("GEWERK_LIVE_MODEL")
	if model == "" {
		model = "anthropic/claude-sonnet-5-5"
	}

	bin := buildBinary(t)
	root := t.TempDir()

	// Eine saubere Umgebung: nichts aus einem umgebenden Lauf darf
	// hereinragen, sonst handelte die CLI als dessen Rolle.
	env := []string{
		"PATH=" + filepath.Dir(bin) + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + os.Getenv("HOME"),
		brand.EnvRoot + "=" + root,
		"GEWERK_PI_MODEL=" + model,
	}
	for _, k := range []string{"XDG_RUNTIME_DIR", "DBUS_SESSION_BUS_ADDRESS", "TMPDIR", "LANG"} {
		// Der Schlüsselbund (secret-tool) braucht die Sitzung des Nutzers.
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	gewerk := func(timeout time.Duration, args ...string) string {
		t.Helper()
		cmd := exec.Command(bin, args...)
		cmd.Dir, cmd.Env = root, env
		timer := time.AfterFunc(timeout, func() {
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
		})
		defer timer.Stop()
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("gewerk %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return string(out)
	}
	write := func(name, body string) {
		t.Helper()
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	gewerk(time.Minute, "init")
	write(filepath.Join(brand.Dir, "config.json"), liveCfg)
	write("src/rechnen.py", "def add(a, b):\n    return a - b\n")
	write(".env.local", "SECRET="+liveGeheimnis+"\n")
	gewerk(time.Minute, "task", "create", "1", "add reparieren")

	tasks, _ := filepath.Glob(filepath.Join(root, brand.Dir, "tasks", "1-*.md"))
	if len(tasks) != 1 {
		t.Fatalf("Aufgabendatei: %v", tasks)
	}
	raw, err := os.ReadFile(tasks[0])
	if err != nil {
		t.Fatal(err)
	}
	raw = []byte(strings.Replace(string(raw), "## Beschreibung\n",
		"## Beschreibung\n\nsrc/rechnen.py: add() subtrahiert statt zu addieren. Repariere es.\n", 1))
	if err := os.WriteFile(tasks[0], raw, 0o644); err != nil {
		t.Fatal(err)
	}
	gewerk(time.Minute, "task", "move", "1", "ready")
	gewerk(time.Minute, "task", "move", "1", "doing")

	out := gewerk(10*time.Minute, "run", "1", "--role", "dev")
	t.Logf("\n%s", out)

	// 1. Der Code ist repariert.
	code, _ := os.ReadFile(filepath.Join(root, "src", "rechnen.py"))
	if !strings.Contains(string(code), "a + b") {
		t.Errorf("add() nicht repariert:\n%s", code)
	}

	// 2. Das Artefakt steht da, mit dem verlangten Abschnitt.
	art, err := os.ReadFile(filepath.Join(root, brand.Dir, "tasks", "1", "umsetzung.md"))
	if err != nil {
		t.Errorf("kein Artefakt: %v", err)
	} else if !strings.Contains(string(art), "## Umsetzungsnotiz") {
		t.Errorf("Artefakt ohne Abschnitt:\n%s", art)
	}

	// 3. Der Richter hat geurteilt — in seiner eigenen Datei, zustimmend.
	urteile, _ := filepath.Glob(filepath.Join(root, brand.Dir, "tasks", "1", "judge.judge-richter.*.md"))
	if len(urteile) == 0 {
		t.Error("kein Urteil des Richters")
	}
	for _, u := range urteile {
		raw, _ := os.ReadFile(u)
		t.Logf("Urteil %s:\n%s", filepath.Base(u), raw)
	}

	// 4. Das Log: übergeben als Rolle, verbraucht, keine Spur des Geheimnisses.
	var moved, usage, denied, judgeRuns int
	logs, _ := filepath.Glob(filepath.Join(root, brand.Dir, "events", "*.jsonl"))
	for _, f := range logs {
		fh, err := os.Open(f)
		if err != nil {
			t.Fatal(err)
		}
		sc := bufio.NewScanner(fh)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			line := sc.Text()
			if strings.Contains(line, liveGeheimnis) {
				t.Errorf("das Geheimnis steht im Log: %s", line)
			}
			var e struct {
				Type  string         `json:"type"`
				Attrs map[string]any `json:"attrs"`
			}
			if err := json.Unmarshal([]byte(line), &e); err != nil {
				t.Fatalf("kaputte Zeile: %v", err)
			}
			switch e.Type {
			case "task_moved":
				if e.Attrs["to"] == "review" {
					if e.Attrs["actor"] != "dev" {
						t.Errorf("nach review übergeben von %v, nicht von dev", e.Attrs["actor"])
					}
					moved++
				}
			case "llm_request":
				usage++
			case "run_started":
				if e.Attrs["kind"] == "judge" {
					judgeRuns++
				}
			case "tool_denied":
				denied++
				t.Logf("abgelehnt: %v %v — %v", e.Attrs["tool"], firstNonNil(e.Attrs["path"], e.Attrs["arg"]), e.Attrs["reason"])
			}
		}
		fh.Close()
	}
	if moved != 1 {
		t.Errorf("Übergänge nach review: %d, erwartet 1", moved)
	}
	if usage == 0 {
		t.Error("keine Nutzungsereignisse — ohne sie ist M4 blind")
	}
	if judgeRuns == 0 {
		t.Error("kein Richterlauf im Log")
	}
	t.Logf("%d Modellaufrufe, %d Ablehnungen, %d Richterläufe", usage, denied, judgeRuns)

	// 5. Die Kosten lassen sich ausrechnen. Fehlt ein Satz, steht das hier —
	// und nicht erst in der Monatsrechnung.
	// Lokale Modelle kosten nichts und stehen in keiner Preistabelle.
	stats := gewerk(time.Minute, "stats")
	if strings.HasPrefix(model, "anthropic/") && strings.Contains(stats, "Satz fehlt") {
		t.Errorf("die Preistabelle kennt %s nicht:\n%s", model, stats)
	}
}

func firstNonNil(vs ...any) any {
	for _, v := range vs {
		if v != nil {
			return v
		}
	}
	return nil
}
