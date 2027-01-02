package scaffold

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakePi tut so, als wäre es Pi: Es merkt sich den Prompt (das letzte
// Argument) und gibt den Strom aus, den der Test unter $CAP/stream
// bereitlegt. Der Exitcode kommt aus PI_RC.
const fakePi = `#!/bin/sh
for last; do :; done
printf '%s' "$last" > "$CAP/prompt"
cat "$CAP/stream"
exit "${PI_RC:-0}"
`

// fakeGewerk protokolliert jeden Aufruf nach $CAP/calls und spielt die
// Antworten, die der Test über Exitcodes vorgibt. usage schreibt den
// nackten Bericht auf stdout — genau das, was ExecuteRun als JSON liest.
const fakeGewerk = `#!/bin/sh
printf '%s\n' "$*" >> "$CAP/calls"
case "$1" in
  usage)
    printf '{"usage":[]}\n'
    ;;
  advance-check)
    printf 'check-ok\n'
    exit "${CHECK_RC:-0}"
    ;;
  task)
    printf 'advanced\n'
    exit "${ADVANCE_RC:-0}"
    ;;
esac
exit 0
`

// adapterLauf ist die Beobachtung eines Adapter-Durchlaufs.
type adapterLauf struct {
	stdout string
	stderr string
	rc     int
	prompt string
	calls  []string
}

// betreibeAdapter führt den ausgelieferten pi.sh mit Attrappen für pi und
// gewerk aus. Die Umgebung wird vollständig von Hand gebaut — nichts aus
// einem umgebenden Lauf darf hineinragen.
func betreibeAdapter(t *testing.T, zusatzEnv map[string]string) adapterLauf {
	t.Helper()
	dir := t.TempDir()
	capture := t.TempDir()

	skript := filepath.Join(dir, "pi.sh")
	if err := os.WriteFile(skript, piRunner, 0o755); err != nil {
		t.Fatal(err)
	}
	// Der Käfig muss danebenstehen; sein Inhalt interessiert die Attrappe
	// nicht.
	if err := os.WriteFile(filepath.Join(dir, "pi-permit.ts"), []byte("// Attrappe\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"pi": fakePi, "gewerk": fakeGewerk} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	stream := `{"type":"message_end","message":{"role":"assistant","model":"m","usage":{"input":1,"output":1}}}` + "\n"
	if err := os.WriteFile(filepath.Join(capture, "stream"), []byte(stream), 0o644); err != nil {
		t.Fatal(err)
	}

	env := []string{
		"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + dir,
		"CAP=" + capture,
		"GEWERK_TASK=104",
		"GEWERK_ROLE=dev",
		"GEWERK_STATE=doing",
		"GEWERK_CONTEXT_FILE=/feste/kontext.md",
		"GEWERK_ARTIFACT=/feste/art.md",
		"GEWERK_ARTIFACT_SECTIONS=Umsetzungsnotiz",
	}
	for k, v := range zusatzEnv {
		env = append(env, k+"="+v)
	}

	cmd := exec.Command("sh", skript)
	cmd.Env = env
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	rc := 0
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		rc = exit.ExitCode()
	default:
		t.Fatalf("Adapter startete nicht: %v", err)
	}

	prompt, _ := os.ReadFile(filepath.Join(capture, "prompt"))
	callsRaw, _ := os.ReadFile(filepath.Join(capture, "calls"))
	var calls []string
	if trimmed := strings.TrimSpace(string(callsRaw)); trimmed != "" {
		calls = strings.Split(trimmed, "\n")
	}
	return adapterLauf{
		stdout: out.String(), stderr: errb.String(), rc: rc,
		prompt: string(prompt), calls: calls,
	}
}

// derBericht ist, was ein Adapter-Durchlauf auf stdout hinterlassen darf:
// genau der Nutzungsbericht, nichts anderes.
const derBericht = "{\"usage\":[]}\n"

// TestPiAdapterStockPromptUnveraendert pinnt den Pfad ohne Opt-in: Der
// Prompt muss bytegleich dem alten Wortlaut sein, und der einzige
// gewerk-Aufruf bleibt der Nutzungsbericht. Andere Konsumenten bekommen
// über `runners update --write` genau dieses Verhalten.
func TestPiAdapterStockPromptUnveraendert(t *testing.T) {
	l := betreibeAdapter(t, nil)
	want := `Du arbeitest an Aufgabe 104 in der Rolle dev.
Die Aufgabe steht in der Spalte doing.

Wenn du fertig bist:
1. Schreibe dein Ergebnis nach /feste/art.md.
   Die Datei ist Markdown und muss diese Abschnitte als Überschriften
   enthalten, jeweils mit Text darunter: Umsetzungsnotiz
   Eine Überschrift schreibt man als: ## Name
   Ohne diese Datei lehnt das Gate den Übergang ab, und der nächste Lauf
   startet blind.
2. Melde dich fertig mit: gewerk task advance 104 --actor dev
   Wohin die Aufgabe danach geht, entscheiden Router und Gates, nicht du.

Ändere nichts unter .gewerk/ von Hand. Zustand wird ausschließlich über die
CLI geschrieben.`
	if l.prompt != want {
		t.Errorf("Stock-Prompt abweichend:\n--- bekommen ---\n%s\n--- erwartet ---\n%s", l.prompt, want)
	}
	if len(l.calls) != 1 || l.calls[0] != "usage --from pi --task 104" {
		t.Errorf("Aufrufe ohne Flag = %v, erwartet nur den Nutzungsbericht", l.calls)
	}
	if l.stdout != derBericht {
		t.Errorf("stdout = %q, erwartet nur den Bericht", l.stdout)
	}
	if l.rc != 0 {
		t.Errorf("rc = %d", l.rc)
	}
}

// TestPiAdapterRunnerAdvancePfad pinnt den Opt-in-Pfad: Der Prompt sagt
// ausdrücklich, nicht selbst zu advancen, und nach dem Lauf folgen
// advance-check, genau ein task advance als Rolle und dann der Bericht —
// dessen stdout sauber bleibt, weil beide Ausgaben nach stderr gehen.
func TestPiAdapterRunnerAdvancePfad(t *testing.T) {
	l := betreibeAdapter(t, map[string]string{"GEWERK_RUNNER_ADVANCE": "1"})
	for _, want := range []string{"Übergib die Aufgabe nicht selbst", "Rufe gewerk task advance nicht auf"} {
		if !strings.Contains(l.prompt, want) {
			t.Errorf("Prompt ohne %q:\n%s", want, l.prompt)
		}
	}
	if strings.Contains(l.prompt, "Melde dich fertig mit") {
		t.Errorf("Prompt enthält den Stock-Satz trotz Flag:\n%s", l.prompt)
	}
	wantCalls := []string{"advance-check --from pi", "task advance 104 --actor dev", "usage --from pi --task 104"}
	if strings.Join(l.calls, "|") != strings.Join(wantCalls, "|") {
		t.Errorf("Aufrufe = %v, erwartet %v", l.calls, wantCalls)
	}
	if l.stdout != derBericht {
		t.Errorf("stdout = %q, erwartet nur den Bericht — Advance-Ausgaben gehören nach stderr", l.stdout)
	}
	for _, want := range []string{"check-ok", "advanced"} {
		if !strings.Contains(l.stderr, want) {
			t.Errorf("stderr ohne %q: %s", want, l.stderr)
		}
	}
	if l.rc != 0 {
		t.Errorf("rc = %d", l.rc)
	}
}

// TestPiAdapterFlagNurBeiExplizitenWerten pinnt die Opt-in-Werte: Nur die
// genannten Wörter schalten den runner-seitigen Advance ein, alles andere
// lässt das Stock-Verhalten stehen.
func TestPiAdapterFlagNurBeiExplizitenWerten(t *testing.T) {
	for _, tc := range []struct {
		wert  string
		aktiv bool
	}{
		{"1", true}, {"on", true}, {"true", true}, {"ja", true}, {"yes", true},
		{"YES", true}, {"True", true},
		{"0", false}, {"false", false}, {"no", false}, {"", false}, {"vielleicht", false},
	} {
		t.Run(tc.wert, func(t *testing.T) {
			l := betreibeAdapter(t, map[string]string{"GEWERK_RUNNER_ADVANCE": tc.wert})
			aktiv := len(l.calls) > 0 && l.calls[0] == "advance-check --from pi"
			if aktiv != tc.aktiv {
				t.Errorf("Flag %q: advance-check aufgerufen = %v, erwartet %v (Aufrufe: %v)", tc.wert, aktiv, tc.aktiv, l.calls)
			}
		})
	}
}

// TestPiAdapterKeinRunnerAdvanceBeiJudge: Ein Richterlauf übergibt nicht —
// auch nicht mit gesetztem Flag. Der Richter-Prompt bleibt unangetastet.
func TestPiAdapterKeinRunnerAdvanceBeiJudge(t *testing.T) {
	l := betreibeAdapter(t, map[string]string{
		"GEWERK_RUNNER_ADVANCE": "1",
		"GEWERK_KIND":           "judge",
		"GEWERK_JUDGE_ACCEPT":   "URTEIL: BESTANDEN",
		"GEWERK_JUDGE_REJECT":   "URTEIL: ABGELEHNT",
	})
	if !strings.HasPrefix(l.prompt, "Du urteilst als dev") {
		t.Errorf("kein Richter-Prompt:\n%s", l.prompt)
	}
	if len(l.calls) != 1 || l.calls[0] != "usage --from pi --task 104" {
		t.Errorf("Aufrufe im Richterlauf = %v, erwartet nur den Nutzungsbericht", l.calls)
	}
}

// TestPiAdapterAdvanceCheckVerweigerung: Verweigert die Prüfung, folgt kein
// Advance — aber der Nutzungsbericht und der Exitcode des Laufs bleiben.
func TestPiAdapterAdvanceCheckVerweigerung(t *testing.T) {
	l := betreibeAdapter(t, map[string]string{
		"GEWERK_RUNNER_ADVANCE": "1",
		"CHECK_RC":              "1",
	})
	want := []string{"advance-check --from pi", "usage --from pi --task 104"}
	if strings.Join(l.calls, "|") != strings.Join(want, "|") {
		t.Errorf("Aufrufe = %v, erwartet %v (kein task advance)", l.calls, want)
	}
	if l.stdout != derBericht {
		t.Errorf("stdout = %q, erwartet nur den Bericht", l.stdout)
	}
	if l.rc != 0 {
		t.Errorf("rc = %d — die Verweigerung des Advance darf den Lauf nicht kippen", l.rc)
	}
}

// TestPiAdapterKeinAdvanceNachGescheitertemPi: Ein gescheiterter Pi-Lauf
// wird niemals runner-seitig advance — fail-closed auch über den Exitcode.
// Bericht und Exitcode werden trotzdem durchgereicht.
func TestPiAdapterKeinAdvanceNachGescheitertemPi(t *testing.T) {
	l := betreibeAdapter(t, map[string]string{
		"GEWERK_RUNNER_ADVANCE": "1",
		"PI_RC":                 "3",
	})
	if len(l.calls) != 1 || l.calls[0] != "usage --from pi --task 104" {
		t.Errorf("Aufrufe = %v, erwartet nur den Nutzungsbericht (kein advance-check)", l.calls)
	}
	if l.stdout != derBericht {
		t.Errorf("stdout = %q, erwartet nur den Bericht", l.stdout)
	}
	if l.rc != 3 {
		t.Errorf("rc = %d, erwartet 3 — der Exitcode des Laufs muss durchgereicht werden", l.rc)
	}
}

// TestPiAdapterAdvanceAbgelehnt: Lehnt der Übergang selbst ab (Gate,
// requireHuman, Permit), ist das kein Skriptfehler — der Lauf endet mit
// seinem eigenen Exitcode und einem sauberen Bericht.
func TestPiAdapterAdvanceAbgelehnt(t *testing.T) {
	l := betreibeAdapter(t, map[string]string{
		"GEWERK_RUNNER_ADVANCE": "1",
		"ADVANCE_RC":            "1",
	})
	want := []string{"advance-check --from pi", "task advance 104 --actor dev", "usage --from pi --task 104"}
	if strings.Join(l.calls, "|") != strings.Join(want, "|") {
		t.Errorf("Aufrufe = %v, erwartet %v", l.calls, want)
	}
	if !strings.Contains(l.stderr, "runner-seitiger Advance abgelehnt") {
		t.Errorf("stderr ohne Hinweis auf die Ablehnung: %s", l.stderr)
	}
	if l.stdout != derBericht {
		t.Errorf("stdout = %q, erwartet nur den Bericht", l.stdout)
	}
	if l.rc != 0 {
		t.Errorf("rc = %d", l.rc)
	}
}

// TestPiAdapterBewahrtDenStrom: Mit genanntem Run-Verzeichnis liegt der
// Strom danach als pi-stream.jsonl dort. Das Transkript (ADR 0025) trägt
// keine Cost-Daten — ohne den Strom ließe sich ein Usage-Bericht nicht
// nachrechnen und eine Ablehnung nicht nachvollziehen. Bericht und
// Exitcode bleiben unberührt, und ohne GEWERK_RUN_DIR ändert sich nichts
// (das pinnen die übrigen Tests, die die Variable nicht setzen).
func TestPiAdapterBewahrtDenStrom(t *testing.T) {
	runDir := t.TempDir()
	l := betreibeAdapter(t, map[string]string{"GEWERK_RUN_DIR": runDir})
	raw, err := os.ReadFile(filepath.Join(runDir, "pi-stream.jsonl"))
	if err != nil {
		t.Fatalf("pi-stream.jsonl fehlt im Run-Verzeichnis: %v", err)
	}
	if !strings.Contains(string(raw), `"type":"message_end"`) {
		t.Errorf("aufbewahrter Strom ohne Inhalt: %q", raw)
	}
	if l.stdout != derBericht {
		t.Errorf("stdout = %q, erwartet nur den Bericht", l.stdout)
	}
	if l.rc != 0 {
		t.Errorf("rc = %d", l.rc)
	}
}
