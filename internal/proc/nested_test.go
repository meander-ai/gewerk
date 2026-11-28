package proc

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestHelperNested ist kein Test, sondern der innere Prozess für
// TestVerschachtelteGruppeStirbtMit: er startet über Run einen Schläfer mit
// langer Zeitgrenze — wie ein Richter aus dem Lauf eines Agenten heraus.
func TestHelperNested(t *testing.T) {
	if os.Getenv("GEWERK_HELPER_NESTED") != "1" {
		t.Skip("nur als Kindprozess")
	}
	pidfile := os.Getenv("GEWERK_HELPER_PIDFILE")
	Run(Call{Name: "innen", Command: "echo $$ > " + pidfile + "; exec sleep 60", Timeout: time.Hour})
}

// TestVerschachtelteGruppeStirbtMit: der äußere Prozess wird nach kurzer
// Zeit abgebrochen. Der innere Schläfer läuft in seiner eigenen Gruppe und
// träfe der Kill des Äußeren nicht — er muss trotzdem enden (ADR 0024).
func TestVerschachtelteGruppeStirbtMit(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	pidfile := filepath.Join(t.TempDir(), "pid")
	t.Setenv("GEWERK_HELPER_NESTED", "1")
	t.Setenv("GEWERK_HELPER_PIDFILE", pidfile)

	_, err = Run(Call{
		Name:    "außen",
		Command: exe + " -test.run=TestHelperNested",
		Timeout: 2 * time.Second,
	})
	if err == nil || !strings.Contains(err.Error(), "abgebrochen") {
		t.Fatalf("der äußere Prozess wurde nicht abgebrochen: %v", err)
	}

	raw, err := os.ReadFile(pidfile)
	if err != nil {
		t.Fatalf("der innere Prozess hat nicht gestartet: %v", err)
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	// Einen Moment Zeit für das Signal.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if syscall.Kill(pid, 0) != nil {
			return // weg
		}
		time.Sleep(50 * time.Millisecond)
	}
	syscall.Kill(-pid, syscall.SIGKILL)
	t.Fatalf("der innere Prozess %d lebt nach dem Abbruch des äußeren weiter", pid)
}
