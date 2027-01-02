package scaffold

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Der ausgelieferte Pi-Adapter darf eine Message-JSON-Datei nicht still als
// Markdown-Systemprompt verwenden. Die Ablehnung passiert vor permit_ext und
// vor einem Pi-Aufruf; dafür braucht der Test weder Pi noch Zugangsdaten.
func TestPiAdapterLehntMessagesAusdrücklichAb(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pi.sh")
	if err := os.WriteFile(path, piRunner, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		format string
		want   string
	}{
		{"messages", "unterstützt nur context_format=markdown"},
		{"yaml", "unbekanntes GEWERK_CONTEXT_FORMAT"},
	} {
		t.Run(tc.format, func(t *testing.T) {
			cmd := exec.Command("sh", path)
			cmd.Env = append(os.Environ(), "GEWERK_CONTEXT_FORMAT="+tc.format)
			out, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 2 {
				t.Fatalf("Fehler = %v, Ausgabe: %s", err, out)
			}
			if !strings.Contains(string(out), tc.want) {
				t.Fatalf("Ausgabe ohne %q: %s", tc.want, out)
			}
		})
	}
}
