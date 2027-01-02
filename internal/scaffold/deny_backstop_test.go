package scaffold

// TestDenyBackstopTemplated und TestDenyBackstopWirkt belegen den
// Credential-Backstop der ausgelieferten Config (Entscheidung 2027-01-02):
// deny ["**/.env*", "**/.ssh/**", "**/.pi/**"] sperrt Credential-Pfade
// auch auf absoluten Pfaden außerhalb der Projektwurzel — dann, wenn
// ein Scope breit genug wäre, sie sonst zu öffnen. Datei-Werkzeuge
// laufen außerhalb jeder Sandbox, permit ist ihre einzige Grenze.
//
// Der Wirkungstest legt dafür ein Projekt mit der AUSGELIEFERTEN Config
// an und ergänzt allein in der Testkopie einen breiten Scope ("**") samt
// Rolle — genau die Konfiguration, die ohne Backstop die Credential-
// Pfade öffnen würde (empirisch belegt). Positivkontrollen zeigen,
// dass der Backstop normale Zugriffe nicht mit sperrt.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/brand"
)

// TestDenyBackstopTemplated pinnt den Backstop in der ausgelieferten
// Config selbst — wer ihn entfernt, ändert die Sicherheitsgrenze still.
func TestDenyBackstopTemplated(t *testing.T) {
	var cfg struct {
		Deny []string `json:"deny"`
	}
	if err := json.Unmarshal(defaultConfig, &cfg); err != nil {
		t.Fatalf("Standardconfig ist kein gültiges JSON: %v", err)
	}
	want := []string{"**/.env*", "**/.ssh/**", "**/.pi/**"}
	if strings.Join(cfg.Deny, ",") != strings.Join(want, ",") {
		t.Fatalf("deny-Backstop der Standardconfig = %v, erwartet %v", cfg.Deny, want)
	}
}

// permitFrage stellt eine Frage an das echte Binary und liefert
// (erlaubt, Gründe). Abgelehnt heißt: Exit ungleich 0 mit TOOL_DENIED.
func permitFrage(t *testing.T, bin, root, tool, pfad string) (bool, string) {
	t.Helper()
	cmd := exec.Command(bin, "--json", "permit", "--tool", tool, "--path", pfad)
	cmd.Env = append(os.Environ(),
		brand.EnvRoot+"="+root,
		"GEWERK_ROLE=fe",
		"GEWERK_STATE=doing",
		"GEWERK_TASK=",
		"GEWERK_RUN=run-test",
		"GEWERK_WORKSPACE="+root,
	)
	out, err := cmd.CombinedOutput()
	var env struct {
		OK    bool `json:"ok"`
		Data  struct {
			OK bool `json:"ok"`
		} `json:"data"`
		Error struct {
			Code    string   `json:"code"`
			Reasons []string `json:"reasons"`
		} `json:"error"`
	}
	if jerr := json.Unmarshal(out, &env); jerr != nil {
		t.Fatalf("permit-Antwort ist kein JSON: %v\n%s", jerr, out)
	}
	if err == nil {
		if !env.OK || !env.Data.OK {
			t.Fatalf("Exit 0, aber nicht erlaubt: %s", out)
		}
		return true, ""
	}
	if env.OK || env.Error.Code != "TOOL_DENIED" {
		t.Fatalf("Exit %v ohne TOOL_DENIED: %s", err, out)
	}
	return false, strings.Join(env.Error.Reasons, "; ")
}

func TestDenyBackstopWirkt(t *testing.T) {
	home := os.Getenv("HOME")
	if home == "" {
		t.Skip("HOME ist nicht gesetzt")
	}

	dir := t.TempDir()
	bin := filepath.Join(dir, "gewerk")
	build := exec.Command("go", "build", "-o", bin, "../../cmd/gewerk")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	root := filepath.Join(dir, "projekt")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Init(root); err != nil {
		t.Fatal(err)
	}

	// Die ausgelieferte Config — mit ihrem deny-Backstop — plus allein
	// in dieser Testkopie ein breiter Scope und eine Rolle, die ihn
	// nutzt. Ohne Backstop wäre genau das die öffnende Konfiguration.
	var cfg map[string]any
	if err := json.Unmarshal(defaultConfig, &cfg); err != nil {
		t.Fatal(err)
	}
	cfg["scopes"] = map[string]any{
		"alles": map[string]any{"read": []string{"**"}, "write": []string{"**"}},
	}
	cfg["roles"] = map[string]any{
		"fe": map[string]any{"grant": []string{"alles"}, "tools": []string{"lesen", "schreiben"}},
	}
	roh, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), roh, 0o644); err != nil {
		t.Fatal(err)
	}

	authJSON := filepath.Join(home, ".pi", "agent", "auth.json")
	sshKey := filepath.Join(home, ".ssh", "id_ed25519")

	// Gesperrt: Credential-Pfade auf absoluten Pfaden, lesen wie schreiben.
	gesperrt := []struct {
		name   string
		tool   string
		pfad   string
		muster string
	}{
		{"read auth.json", "read", authJSON, "deny **/.pi/**"},
		{"edit auth.json", "edit", authJSON, "deny **/.pi/**"},
		{"read ssh-Schlüssel", "read", sshKey, "deny **/.ssh/**"},
		{"edit ssh-Schlüssel", "edit", sshKey, "deny **/.ssh/**"},
		{"read projekt .env", "read", filepath.Join(root, ".env"), "deny **/.env*"},
		{"read projekt .env.local", "read", filepath.Join(root, ".env.local"), "deny **/.env*"},
		{"edit projekt .env", "edit", filepath.Join(root, ".env"), "deny **/.env*"},
	}
	for _, f := range gesperrt {
		t.Run(f.name, func(t *testing.T) {
			erlaubt, gruende := permitFrage(t, bin, root, f.tool, f.pfad)
			if erlaubt {
				t.Fatalf("%s auf %s ist ERLAUBT — der Backstop greift nicht", f.tool, f.pfad)
			}
			if !strings.Contains(gruende, f.muster) {
				t.Fatalf("Abgelehnt, aber nicht über den Backstop: %q (erwartet Muster %q)", gruende, f.muster)
			}
		})
	}

	// Positivkontrollen: der Backstop sperrt nur Credential-Pfade, der
	// breite Scope bleibt für normales Arbeiten nutzbar.
	erlaubtFälle := []struct {
		name string
		tool string
		pfad string
	}{
		{"read normale Projektdatei", "read", filepath.Join(root, "README.md")},
		{"read Quelldatei", "read", filepath.Join(root, "src", "web", "x.ts")},
		{"edit Quelldatei", "edit", filepath.Join(root, "src", "web", "x.ts")},
	}
	for _, f := range erlaubtFälle {
		t.Run(f.name, func(t *testing.T) {
			erlaubt, gruende := permitFrage(t, bin, root, f.tool, f.pfad)
			if !erlaubt {
				t.Fatalf("%s auf %s abgelehnt, obwohl der Scope ihn trägt: %s", f.tool, f.pfad, gruende)
			}
		})
	}
}
