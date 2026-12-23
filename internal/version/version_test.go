package version

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestInjektionPerLdflags prüft den Mechanismus, auf den der Release-Build
// sich verlässt (ADR 0029): Ein von außen injizierter Wert muss in der
// gebauten Binary ankommen. Gebaut wird genau das, was der Workflow baut —
// cmd/gewerk mit -X auf version.Number.
func TestInjektionPerLdflags(t *testing.T) {
	if testing.Short() {
		t.Skip("baut die CLI; im Kurzlauf auslassen")
	}
	out := filepath.Join(t.TempDir(), "gewerk")
	build := exec.Command("go", "build",
		"-ldflags", "-X github.com/meander-ai/gewerk/internal/version.Number=9.9.9",
		"-o", out, "./cmd/gewerk")
	// Tests laufen im Paketverzeichnis; die Wurzel liegt zwei Ebenen darüber.
	build.Dir = "../.."
	if b, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, b)
	}
	got, err := exec.Command(out, "--version").CombinedOutput()
	if err != nil {
		t.Fatalf("--version: %v\n%s", err, got)
	}
	if !strings.Contains(string(got), "9.9.9") {
		t.Fatalf("injizierte Version fehlt in der Ausgabe: %q", got)
	}
}
