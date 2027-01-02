package cli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/registry"
	"github.com/meander-ai/gewerk/internal/version"
)

// fauxNewBinary ist die "neue Binary" der Tests: ein Shell-Skript, das die
// Envelope von `migrate [--write] --json` beantwortet und seine Aufrufe in
// $FAUX_LOG protokolliert. $FAUX_MODE steuert das Urteil: "pending" (etwas
// steht aus), "blocked" (Migration scheitert) oder leer (alles aktuell).
const fauxNewBinary = `#!/bin/sh
echo "$*" >> "$FAUX_LOG"
case "$FAUX_MODE" in
blocked)
  printf '{"ok":false,"error":{"code":"MIGRATION_BLOCKED","message":"ein Dokument lässt sich nicht migrieren","hint":"von Hand ansehen"}}\n'
  ;;
pending)
  case "$*" in
  *--write*)
    printf '{"ok":true,"data":{}}\n'
    ;;
  *)
    printf '{"ok":false,"error":{"code":"MIGRATION_PENDING","message":"1 Dokument steht auf einer älteren Schemaversion","reasons":[".gewerk/config.json  0 -> 1: version ergänzt"]}}\n'
    ;;
  esac
  ;;
*)
  printf '{"ok":true,"data":{}}\n'
  ;;
esac
`

// fauxRelease ist ein Release-Server: die API unter /releases/latest und die
// Assets unter /download/. Die Zähler machen prüfbar, was geladen wurde.
type fauxRelease struct {
	server        *httptest.Server
	latestCalls   int
	downloadCalls int
}

func fauxUpdateServer(t *testing.T, tag string, checksumOK, withAsset bool) *fauxRelease {
	t.Helper()
	asset := fmt.Sprintf("gewerk_%s_%s_%s.tar.gz", strings.TrimPrefix(tag, "v"), runtime.GOOS, runtime.GOARCH)
	tarball := buildTarball(t, map[string]string{"gewerk": fauxNewBinary})
	sum := sha256.Sum256(tarball)
	hash := hex.EncodeToString(sum[:])
	if !checksumOK {
		hash = strings.Repeat("0", 64)
	}
	fr := &fauxRelease{}
	fr.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/releases/latest":
			fr.latestCalls++
			assets := []map[string]string{
				{"name": "checksums.txt", "browser_download_url": fr.server.URL + "/download/checksums.txt"},
			}
			if withAsset {
				assets = append([]map[string]string{
					{"name": asset, "browser_download_url": fr.server.URL + "/download/" + asset},
				}, assets...)
			}
			json.NewEncoder(w).Encode(map[string]any{"tag_name": tag, "assets": assets})
		case withAsset && r.URL.Path == "/download/"+asset:
			fr.downloadCalls++
			w.Write(tarball)
		case r.URL.Path == "/download/checksums.txt":
			fr.downloadCalls++
			fmt.Fprintf(w, "%s  %s\n", hash, asset)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(fr.server.Close)
	return fr
}

func buildTarball(t *testing.T, dateien map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, inhalt := range dateien {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755,
			Size: int64(len(inhalt)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(inhalt)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// fauxExecutable legt die "installierte Binary" an (Inhalt "alt") und zeigt
// die Pfadquelle der Registry auf sie. Die Rückgabe stellt den Standard
// wieder her.
func fauxExecutable(t *testing.T) (path string, restore func()) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "gewerk")
	if err := os.WriteFile(path, []byte("alt"), 0o755); err != nil {
		t.Fatal(err)
	}
	registry.SetExecutable(func() (string, error) { return path, nil })
	return path, func() { registry.SetExecutable(os.Executable) }
}

// fauxLog richtet das Aufrufprotokoll der Faux-Binary ein und liest es.
func fauxLog(t *testing.T, mode string) (read func() string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "aufrufe.log")
	t.Setenv("FAUX_LOG", path)
	t.Setenv("FAUX_MODE", mode)
	return func() string {
		b, err := os.ReadFile(path)
		if err != nil {
			return ""
		}
		return string(b)
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// TestUpdateCheckLädtNichts: --check vergleicht nur. Der Server zählt, was
// angefragt wurde — heruntergeladen werden darf nichts.
func TestUpdateCheckLädtNichts(t *testing.T) {
	fr := fauxUpdateServer(t, "v9.9.9", true, true)
	t.Setenv(brand.EnvUpdateURL, fr.server.URL)
	root := project(t)
	c, out, errOut := run(t, root, "--json", "update", "--check")
	if c != 0 {
		t.Fatalf("exit = %d: %s\n%s", c, errOut, out)
	}
	var env Envelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("kein Envelope: %v\n%s", err, out)
	}
	data := env.Data.(map[string]any)
	if data["update_available"] != true || data["from"] != version.Number || data["to"] != "9.9.9" {
		t.Fatalf("data = %v", data)
	}
	if fr.downloadCalls != 0 {
		t.Fatalf("--check hat %d Downloads ausgelöst", fr.downloadCalls)
	}
	if fr.latestCalls != 1 {
		t.Fatalf("latestCalls = %d", fr.latestCalls)
	}
}

// TestUpdateIstAktuell: kein neueres Release — Meldung, kein Download, kein
// Ersetzen.
func TestUpdateIstAktuell(t *testing.T) {
	fr := fauxUpdateServer(t, "v"+version.Number, true, true)
	t.Setenv(brand.EnvUpdateURL, fr.server.URL)
	root := project(t)
	c, out, errOut := run(t, root, "update")
	if c != 0 {
		t.Fatalf("exit = %d: %s", c, errOut)
	}
	if !strings.Contains(out, "ist aktuell") {
		t.Fatalf("Ausgabe:\n%s", out)
	}
	if fr.downloadCalls != 0 {
		t.Fatalf("trotz Aktualität %d Downloads", fr.downloadCalls)
	}
}

// TestUpdateInstalliertUndMigriert: der ganze Pfad — laden, prüfen, ersetzt,
// dann migriert die NEUE Binary (hier: die Faux-Binary) das Projekt. Ohne
// Git-Baum wird geschrieben, aber mit Warning.
func TestUpdateInstalliertUndMigriert(t *testing.T) {
	fr := fauxUpdateServer(t, "v9.9.9", true, true)
	t.Setenv(brand.EnvUpdateURL, fr.server.URL)
	log := fauxLog(t, "pending")
	exe, restore := fauxExecutable(t)
	defer restore()
	root := project(t) // kein Git-Repo → Warning-Pfad

	c, out, errOut := run(t, root, "update")
	if c != 0 {
		t.Fatalf("exit = %d: %s\n%s", c, errOut, out)
	}
	b, err := os.ReadFile(exe)
	if err != nil || string(b) != fauxNewBinary {
		t.Fatalf("Binary nicht ersetzt: %v", err)
	}
	aufrufe := log()
	if !strings.Contains(aufrufe, "migrate --json") || !strings.Contains(aufrufe, "migrate --write --json") {
		t.Fatalf("Aufrufe der neuen Binary:\n%s", aufrufe)
	}
	for _, want := range []string{version.Number + " → 9.9.9 installiert", "0 -> 1", "nachgeführt", "Achtung"} {
		if !strings.Contains(out, want) {
			t.Errorf("Ausgabe nennt %q nicht:\n%s", want, out)
		}
	}
}

// TestUpdateÜberspringtSchmutzigenBaum: uncommittete Änderungen unter
// .gewerk/ — der Bericht erscheint, geschrieben wird nicht. Das Repo ist die
// Transaktion (ADR 0020), und das bleibt so.
func TestUpdateÜberspringtSchmutzigenBaum(t *testing.T) {
	fr := fauxUpdateServer(t, "v9.9.9", true, true)
	t.Setenv(brand.EnvUpdateURL, fr.server.URL)
	log := fauxLog(t, "pending")
	exe, restore := fauxExecutable(t)
	defer restore()
	root := project(t)
	git(t, root, "init", "-q")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "-m", "stand")
	// Eine unversionierte Datei unter .gewerk/ macht den Baum schmutzig.
	if err := os.WriteFile(filepath.Join(root, brand.Dir, "tasks", "99-neu.md"), []byte("neu"), 0o644); err != nil {
		t.Fatal(err)
	}

	c, out, errOut := run(t, root, "update")
	if c != 0 {
		t.Fatalf("exit = %d: %s\n%s", c, errOut, out)
	}
	if !strings.Contains(out, "nicht geschrieben") || !strings.Contains(out, "uncommittete") {
		t.Fatalf("Ausgabe nennt den Grund nicht:\n%s", out)
	}
	if aufrufe := log(); strings.Contains(aufrufe, "--write") {
		t.Fatalf("trotz schmutzigem Baum wurde geschrieben:\n%s", aufrufe)
	} else if !strings.Contains(aufrufe, "migrate --json") {
		t.Fatalf("der Trockenlauf fehlt:\n%s", aufrufe)
	}
	// Das Update selbst ist gelungen — ersetzt wurde trotzdem.
	if b, _ := os.ReadFile(exe); string(b) != fauxNewBinary {
		t.Fatal("Binary wurde nicht ersetzt")
	}
}

// TestUpdatePrüfsummeVerletzt: falscher Hash — Fehler, und die installierte
// Binary bleibt byte-identisch (R-G aus Plan 4).
func TestUpdatePrüfsummeVerletzt(t *testing.T) {
	fr := fauxUpdateServer(t, "v9.9.9", false, true)
	t.Setenv(brand.EnvUpdateURL, fr.server.URL)
	exe, restore := fauxExecutable(t)
	defer restore()
	root := project(t)

	c, _, errOut := run(t, root, "update")
	if c == 0 {
		t.Fatal("falsche Prüfsumme akzeptiert")
	}
	if !strings.Contains(errOut, engine.CodeUpdateFailed) || !strings.Contains(errOut, "nichts wurde installiert") {
		t.Fatalf("stderr:\n%s", errOut)
	}
	if b, _ := os.ReadFile(exe); string(b) != "alt" {
		t.Fatalf("Binary wurde angefasst: %q", b)
	}
}

// TestUpdateOhneProjekt: außerhalb eines Projekts aktualisiert das Kommando
// nur die Binary und weist auf `migrate --write` hin — kein Fehler.
func TestUpdateOhneProjekt(t *testing.T) {
	fr := fauxUpdateServer(t, "v9.9.9", true, true)
	t.Setenv(brand.EnvUpdateURL, fr.server.URL)
	t.Setenv(brand.EnvRoot, "")
	// Wie TestOhneProjekt (ADR 0036): FindRoot fällt auf das aktive
	// zentrale Projekt zurück. "Ohne Projekt" heißt hier nur so, wenn die
	// zentrale Ablage isoliert ist — sonst hinge der Test davon ab, ob auf
	// der Maschine gerade ein aktives Projekt existiert.
	t.Setenv(brand.EnvHome, t.TempDir())
	log := fauxLog(t, "pending")
	exe, restore := fauxExecutable(t)
	defer restore()
	root := t.TempDir()

	c, out, errOut := run(t, root, "update")
	if c != 0 {
		t.Fatalf("exit = %d: %s\n%s", c, errOut, out)
	}
	if !strings.Contains(out, "nicht geschrieben") || !strings.Contains(out, "in einem Projekt") {
		t.Fatalf("Ausgabe:\n%s", out)
	}
	if aufrufe := log(); aufrufe != "" {
		t.Fatalf("ohne Projekt wurde migriert:\n%s", aufrufe)
	}
	if b, _ := os.ReadFile(exe); string(b) != fauxNewBinary {
		t.Fatal("Binary wurde nicht ersetzt")
	}
}

// TestUpdateWeistRollenAb: ein Lauf darf das Werkzeug nicht unter sich
// ersetzen. Die URL zeigt ins Leere, damit ein regressiver Durchlauf lokal
// scheitert statt GitHub zu erreichen.
func TestUpdateWeistRollenAb(t *testing.T) {
	t.Setenv(brand.EnvUpdateURL, "http://127.0.0.1:1")
	t.Setenv("GEWERK_RUN", "1")
	t.Setenv("GEWERK_ROLE", "dev")
	c, _, errOut := run(t, t.TempDir(), "update")
	if c == 0 {
		t.Fatal("Rolle durfte updaten")
	}
	if !strings.Contains(errOut, engine.CodeCommandDenied) {
		t.Fatalf("stderr:\n%s", errOut)
	}
}

// TestUpdateOhnePassendesAsset: kein Asset für die Plattform — Fehler mit
// Weg aus dem Quelltext.
func TestUpdateOhnePassendesAsset(t *testing.T) {
	fr := fauxUpdateServer(t, "v9.9.9", true, false)
	t.Setenv(brand.EnvUpdateURL, fr.server.URL)
	root := project(t)
	c, _, errOut := run(t, root, "update")
	if c == 0 {
		t.Fatal("ohne Asset akzeptiert")
	}
	if !strings.Contains(errOut, engine.CodeUpdateFailed) || !strings.Contains(errOut, "Quelltext") {
		t.Fatalf("stderr:\n%s", errOut)
	}
}

// TestUpdateMigrationBlockedWirdWeitergereicht: scheitert die Migration in
// der neuen Binary, trägt der Fehler ihren Code weiter — und sagt, dass die
// Binary bereits aktuell ist.
func TestUpdateMigrationBlockedWirdWeitergereicht(t *testing.T) {
	fr := fauxUpdateServer(t, "v9.9.9", true, true)
	t.Setenv(brand.EnvUpdateURL, fr.server.URL)
	fauxLog(t, "blocked")
	exe, restore := fauxExecutable(t)
	defer restore()
	root := project(t)

	c, _, errOut := run(t, root, "update")
	if c == 0 {
		t.Fatal("blockierte Migration akzeptiert")
	}
	if !strings.Contains(errOut, engine.CodeMigrationBlocked) {
		t.Fatalf("Code fehlt:\n%s", errOut)
	}
	if !strings.Contains(errOut, "die Binary ist auf 9.9.9") {
		t.Fatalf("der Zusatz fehlt:\n%s", errOut)
	}
	if b, _ := os.ReadFile(exe); string(b) != fauxNewBinary {
		t.Fatal("Binary wurde nicht ersetzt")
	}
}
