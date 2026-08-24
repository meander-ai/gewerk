package proc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExitcodeIstKeinFehler(t *testing.T) {
	out, err := Run(Call{Name: "p", Command: "exit 7", Dir: t.TempDir()})
	if err != nil {
		t.Fatalf("Exitcode als Fehler behandelt: %v", err)
	}
	if out.OK() || out.ExitCode != 7 {
		t.Fatalf("Outcome = %+v", out)
	}
}

func TestStdinIstJSON(t *testing.T) {
	dir := t.TempDir()
	if _, err := Run(Call{Name: "p", Command: "cat > gesehen.json", Dir: dir,
		Stdin: map[string]any{"task": "104"}}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "gesehen.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"task":"104"`) {
		t.Fatalf("stdin = %s", raw)
	}
}

func TestUmgebungIstSortiert(t *testing.T) {
	out, err := Run(Call{Name: "p", Command: "echo $B$A", Dir: t.TempDir(),
		Env: map[string]string{"A": "1", "B": "2"}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(out.Stdout)) != "21" {
		t.Fatalf("Stdout = %q", out.Stdout)
	}
}

func TestTailNimmtBeideStroeme(t *testing.T) {
	out, err := Run(Call{Name: "p", Command: "echo aus; echo fehler >&2", Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	tail := out.Tail(10)
	if !strings.Contains(tail, "aus") || !strings.Contains(tail, "fehler") {
		t.Fatalf("Tail = %q", tail)
	}
}

// TestTimeoutToetetAuchKindeskinder ist der Fall, der die Zeitbegrenzung
// vorher wirkungslos machte: die Shell wurde beendet, ihr Kind lief weiter und
// hielt die Ausgabekanäle offen. Der Aufruf kehrte dann erst zurück, wenn das
// Kind von selbst endete — die Frist war eine Zusage ohne Deckung.
func TestTimeoutToetetAuchKindeskinder(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "s.sh")
	// `sleep` als eigenes Kind, nicht per exec ersetzt.
	if err := os.WriteFile(script, []byte("sleep 30\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	started := time.Now()
	_, err := Run(Call{Name: "p", Command: "sh " + script, Dir: dir, Timeout: 150 * time.Millisecond})
	elapsed := time.Since(started)

	if err == nil || !strings.Contains(err.Error(), "abgebrochen") {
		t.Fatalf("Fehler = %v", err)
	}
	if elapsed > 5*time.Second {
		t.Fatalf("Rückkehr erst nach %s — das Kind hat die Frist überlebt", elapsed.Round(time.Millisecond))
	}
}

func TestNichtStartbar(t *testing.T) {
	_, err := Run(Call{Name: "p", Command: "true", Dir: filepath.Join(t.TempDir(), "gibtsnicht")})
	if err == nil {
		t.Fatal("Aufruf in einem fehlenden Verzeichnis gelang")
	}
}
