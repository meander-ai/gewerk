package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/brand"
)

// Das judge-Gate mit einem Probe-Runner statt eines Modells (ADR 0024). Der
// Richter ist ein Shell-Skript, das sein Verhalten aus JUDGE_MODE liest —
// Runner erben die Umgebung.

const judgeCfg = `{
 "version":1,
 "board":{"states":["backlog","doing","review","done"]},
 "transitions":[
   {"from":"backlog","to":"doing","assign":"dev"},
   {"from":"doing","to":"review","gates":[
     {"type":"judge","role":"richter","accept":"URTEIL: JA","reject":"URTEIL: NEIN"BUDGET}]},
   {"from":"review","to":"done"}],
 "runners":{"probe":{"run":"sh .gewerk/runners/richter.sh","timeout":"1m"}},
 "roles":{
   "dev":{"commands":["task.move","task.advance","next"]},
   "richter":{"runner":"probe","commands":["next"],
     "layers":[{"type":"taskArtifacts","paths":["umsetzung.md"]}]}}}`

// richterSkript urteilt je nach JUDGE_MODE und meldet etwas Nutzung, damit
// das Budget etwas zu rechnen hat.
const richterSkript = `set -eu
case "${JUDGE_MODE:-ja}" in
  ja)      printf 'URTEIL: JA\n\nSauber umgesetzt.\n' > "$GEWERK_ARTIFACT" ;;
  nein)    printf 'URTEIL: NEIN\n\nEs fehlt ein Test.\n' > "$GEWERK_ARTIFACT" ;;
  stumm)   : ;;
  wirr)    printf 'Vielleicht.\n' > "$GEWERK_ARTIFACT" ;;
  kaputt)  exit 3 ;;
esac
printf '%s\n' "$GEWERK_KIND" > "$GEWERK_ROOT/kind.txt"
echo '{"usage":[{"model":"claude-sonnet-5-5","input":100000,"output":1000}]}'
`

func judgeProject(t *testing.T, budget string) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv(brand.EnvRoot, root)
	if c, _, e := run(t, root, "init"); c != 0 {
		t.Fatalf("init: %s", e)
	}
	cfg := strings.Replace(judgeCfg, "BUDGET", budget, 1)
	for name, body := range map[string]string{
		filepath.Join(brand.Dir, "config.json"):           cfg,
		filepath.Join(brand.Dir, "runners", "richter.sh"): richterSkript,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if c, _, e := run(t, root, "task", "create", "1", "Probe"); c != 0 {
		t.Fatalf("task create: %s", e)
	}
	if c, _, e := run(t, root, "task", "move", "1", "doing"); c != 0 {
		t.Fatalf("move: %s", e)
	}
	return root
}

func judgeState(t *testing.T, root string) string {
	t.Helper()
	_, out, _ := run(t, root, "--json", "task", "show", "1")
	var env struct {
		Data struct{ State string } `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatal(err)
	}
	return env.Data.State
}

func judgeRuns(t *testing.T, root string) int {
	t.Helper()
	n := 0
	files, _ := filepath.Glob(filepath.Join(root, brand.Dir, "events", "*.jsonl"))
	for _, f := range files {
		raw, _ := os.ReadFile(f)
		for _, l := range strings.Split(string(raw), "\n") {
			if strings.Contains(l, `"run_started"`) && strings.Contains(l, `"kind":"judge"`) {
				n++
			}
		}
	}
	return n
}

func TestJudgeStimmtZu(t *testing.T) {
	root := judgeProject(t, "")
	t.Setenv("JUDGE_MODE", "ja")
	c, out, errb := run(t, root, "task", "advance", "1")
	if c != 0 {
		t.Fatalf("advance: %s", errb)
	}
	if got := judgeState(t, root); got != "review" {
		t.Fatalf("Zustand = %q, erwartet review\n%s", got, out)
	}
	// Der Richter lief als Richter, und sein Urteil liegt in einer eigenen
	// Datei je Lauf.
	if kind, _ := os.ReadFile(filepath.Join(root, "kind.txt")); strings.TrimSpace(string(kind)) != "judge" {
		t.Errorf("GEWERK_KIND = %q", kind)
	}
	urteile, _ := filepath.Glob(filepath.Join(root, brand.Dir, "tasks", "1", "judge.judge-richter.*.md"))
	if len(urteile) != 1 {
		t.Errorf("Urteilsdateien: %v", urteile)
	}
	if judgeRuns(t, root) != 1 {
		t.Error("kein run_started mit kind judge")
	}
}

func TestJudgeLehntAb(t *testing.T) {
	root := judgeProject(t, "")
	t.Setenv("JUDGE_MODE", "nein")
	c, _, errb := run(t, root, "task", "move", "1", "review")
	if c == 0 {
		t.Fatal("Übergang trotz Ablehnung")
	}
	if !strings.Contains(errb, "GATE_FAILED") || !strings.Contains(errb, "Es fehlt ein Test") {
		t.Errorf("Ablehnung ohne Begründung:\n%s", errb)
	}
	if got := judgeState(t, root); got != "doing" {
		t.Errorf("Zustand = %q", got)
	}
}

// TestJudgeDefekte: kein Urteil, ein unlesbares Urteil und ein gescheiterter
// Runner sind Defekte des Gates — kein Urteil über die Aufgabe. Unter
// `advance` hieße eine Ablehnung „nächste Kante versuchen".
func TestJudgeDefekte(t *testing.T) {
	for _, mode := range []string{"stumm", "wirr", "kaputt"} {
		t.Run(mode, func(t *testing.T) {
			root := judgeProject(t, "")
			t.Setenv("JUDGE_MODE", mode)
			c, _, errb := run(t, root, "task", "advance", "1")
			if c == 0 {
				t.Fatal("bestanden")
			}
			if !strings.Contains(errb, "GATE_BROKEN") {
				t.Errorf("kein Defekt gemeldet:\n%s", errb)
			}
			if got := judgeState(t, root); got != "doing" {
				t.Errorf("Zustand = %q", got)
			}
		})
	}
}

// TestJudgeAltesUrteilZaehltNicht: ein Urteil aus einem früheren Lauf darf
// nicht für den jetzigen stehen.
func TestJudgeAltesUrteilZaehltNicht(t *testing.T) {
	root := judgeProject(t, "")
	dir := filepath.Join(root, brand.Dir, "tasks", "1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "judge.judge-richter.alt.md"), []byte("URTEIL: JA\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JUDGE_MODE", "stumm")
	if c, _, _ := run(t, root, "task", "advance", "1"); c == 0 {
		t.Fatal("ein altes Urteil hat den Übergang getragen")
	}
}

// TestJudgeBudget: das Budget hält den *nächsten* Lauf auf, mit eigenem Code —
// kein Defekt und keine Ablehnung, und es startet dann kein Richter mehr.
func TestJudgeBudget(t *testing.T) {
	// 100 000 Token Eingabe + 1 000 Ausgabe zu Sonnet 5.5 sind 0,21 $.
	root := judgeProject(t, `,"budget":0.30`)
	t.Setenv("JUDGE_MODE", "nein")
	run(t, root, "task", "move", "1", "review") // 0,21 — unter dem Budget
	run(t, root, "task", "move", "1", "review") // 0,42 — jetzt darüber
	if n := judgeRuns(t, root); n != 2 {
		t.Fatalf("%d Richterläufe, erwartet 2", n)
	}
	c, _, errb := run(t, root, "task", "advance", "1")
	if c == 0 {
		t.Fatal("trotz verbrauchtem Budget weiter")
	}
	if !strings.Contains(errb, "BUDGET_EXHAUSTED") {
		t.Errorf("falscher Code:\n%s", errb)
	}
	if n := judgeRuns(t, root); n != 2 {
		t.Errorf("trotz verbrauchtem Budget ein weiterer Richterlauf (%d)", n)
	}
}

// TestJudgeBudgetOhnePreis: ein Satz fehlt, der Betrag ist unbekannt — und
// unbekannt ist nicht null.
func TestJudgeBudgetOhnePreis(t *testing.T) {
	root := judgeProject(t, `,"budget":100`)
	skript := strings.Replace(richterSkript, "claude-sonnet-5-5", "modell-ohne-preis", 1)
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "runners", "richter.sh"), []byte(skript), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JUDGE_MODE", "nein")
	run(t, root, "task", "move", "1", "review")
	c, _, errb := run(t, root, "task", "move", "1", "review")
	if c == 0 || !strings.Contains(errb, "budget nicht prüfbar") {
		t.Errorf("Budget ohne Preis nicht als unprüfbar gemeldet:\n%s", errb)
	}
}

// TestJudgeLehntAbUnterAdvance: der Weg, den ein Agent nimmt. Die Begründung
// des Richters muss im Envelope stehen — sonst weiß der Agent nicht, was er
// nachbessern soll —, und die Aufgabe bleibt, wo sie ist.
func TestJudgeLehntAbUnterAdvance(t *testing.T) {
	root := judgeProject(t, "")
	t.Setenv("JUDGE_MODE", "nein")
	c, out, _ := run(t, root, "--json", "task", "advance", "1")
	if c == 0 {
		t.Fatal("advance trotz Ablehnung")
	}
	if !strings.Contains(out, "Es fehlt ein Test") {
		t.Errorf("die Begründung des Richters fehlt im Envelope:\n%s", out)
	}
	if got := judgeState(t, root); got != "doing" {
		t.Errorf("Zustand = %q", got)
	}
}

// TestJudgeFolgtDerModellKaskade: ein Richter-Lauf bekommt sein Modell aus
// derselben Kaskade wie jeder andere Lauf (ADR 0026) und loggt es.
func TestJudgeFolgtDerModellKaskade(t *testing.T) {
	root := judgeProject(t, "")
	cfgPath := filepath.Join(root, brand.Dir, "config.json")
	raw, _ := os.ReadFile(cfgPath)
	cfg := strings.Replace(string(raw), `"richter":{"runner":"probe",`, `"richter":{"runner":"probe","model":"m-richter",`, 1)
	if cfg == string(raw) {
		t.Fatal("Rolle nicht gefunden")
	}
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JUDGE_MODE", "ja")
	if c, _, errb := run(t, root, "task", "advance", "1"); c != 0 {
		t.Fatalf("advance: %s", errb)
	}
	files, _ := filepath.Glob(filepath.Join(root, brand.Dir, "events", "*.jsonl"))
	for _, f := range files {
		b, _ := os.ReadFile(f)
		for _, l := range strings.Split(string(b), "\n") {
			if strings.Contains(l, `"run_started"`) && strings.Contains(l, `"kind":"judge"`) {
				if !strings.Contains(l, `"model_planned":"m-richter"`) {
					t.Fatalf("run_started ohne model_planned:\n%s", l)
				}
				return
			}
		}
	}
	t.Fatal("kein run_started mit kind judge")
}
