package scaffold

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/meander-ai/gewerk/internal/brand"
)

// Dieselbe Lage wie der Käfig-Test in internal/cli: eine Rolle, ein Scope,
// eine Sperre, eine Shell mit einem Muster.
const piPermitCfg = `{
 "version":1,
 "board":{"states":["backlog","doing","done"]},
 "transitions":[{"from":"backlog","to":"doing"},{"from":"doing","to":"done"}],
 "deny":["**/.env*"],
 "scopes":{"webCode":{"read":["src/web/**"],"write":["src/web/**"]}},
 "toolsets":{
   "lesen":{"tools":["read","grep"]},
   "schreiben":{"tools":["edit","write"]},
   "bauen":{"tools":["bash","powershell"],"bash":["go test *"]}},
 "roles":{"fe":{"grant":["webCode"],"commands":["next"],
   "tools":["lesen","schreiben","bauen"]}}}`

// TestPiPermitErweiterung fährt die ausgelieferte Pi-Erweiterung gegen das
// echte Binary. Pi selbst läuft dabei nicht — der Harness spielt seine Rolle
// bis auf `tool_call` und `exec`. Ob Pi die Datei lädt, prüft dieser Test
// nicht; das steht in ADR 0018.
func TestPiPermitErweiterung(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node fehlt")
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
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "config.json"), []byte(piPermitCfg), 0o644); err != nil {
		t.Fatal(err)
	}

	ext := filepath.Join(root, brand.Dir, "runners", "pi-permit.ts")
	cmd := exec.Command(node, "testdata/pi-permit-harness.mjs", ext, root)
	cmd.Env = append(os.Environ(),
		brand.EnvRoot+"="+root,
		"GEWERK_BIN="+bin,
		"GEWERK_ROLE=fe",
		"GEWERK_STATE=doing",
		"GEWERK_TASK=",
		"GEWERK_RUN=run-test",
		"GEWERK_WORKSPACE="+root,
	)
	out, err := cmd.CombinedOutput()
	t.Logf("\n%s", out)
	if err != nil {
		t.Fatalf("harness: %v", err)
	}
}
