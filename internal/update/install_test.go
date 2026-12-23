package update_test

// Die Tests für scripts/install.sh liegen hier, weil Go-Testdateien in einem
// Paketverzeichnis stehen müssen; das Skript selbst liegt unter scripts/.
// Aufgerufen wird es über `sh`, wie es auch ein Nutzer täte.

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const fauxBinary = "#!/bin/sh\necho 'gewerk 9.9.9'\n"

// fauxRelease baut einen Server, der ein Release v9.9.9 ausliefert: die
// Weiterleitung von /releases/latest, das Tarball und checksums.txt. Der
// Zähler zählt Aufrufe von /releases/latest (für den Pin-Test).
func fauxRelease(t *testing.T, checksumOK bool) (*httptest.Server, *int) {
	t.Helper()
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("das Skript kennt nur linux und darwin")
	}
	asset := fmt.Sprintf("gewerk_9.9.9_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "gewerk", Mode: 0o755,
		Size: int64(len(fauxBinary)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(fauxBinary)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	summe := sha256.Sum256(buf.Bytes())
	hash := hex.EncodeToString(summe[:])
	if !checksumOK {
		hash = strings.Repeat("0", 64)
	}

	latestCalls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			latestCalls++
			http.Redirect(w, r, "/releases/tag/v9.9.9", http.StatusFound)
		case "/releases/tag/v9.9.9":
			// GitHub liefert hier die Release-Seite; curl folgt der
			// Weiterleitung und braucht eine antwortende Seite.
			fmt.Fprint(w, "<html>release</html>")
		case "/releases/download/v9.9.9/" + asset:
			w.Write(buf.Bytes())
		case "/releases/download/v9.9.9/checksums.txt":
			fmt.Fprintf(w, "%s  %s\n", hash, asset)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s, &latestCalls
}

// install ruft das Skript auf, wie ein Nutzer es täte.
func install(t *testing.T, serverURL string, args ...string) (string, error) {
	t.Helper()
	skript, err := filepath.Abs("../../scripts/install.sh")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", append([]string{skript}, args...)...)
	cmd.Env = append(os.Environ(), "GEWERK_BASE_URL="+serverURL)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestInstallSkriptInstalliertUndPrüft(t *testing.T) {
	s, _ := fauxRelease(t, true)
	dir := t.TempDir()
	out, err := install(t, s.URL, "--dir", dir)
	if err != nil {
		t.Fatalf("install.sh: %v\n%s", err, out)
	}
	b, err := os.ReadFile(filepath.Join(dir, "gewerk"))
	if err != nil {
		t.Fatalf("nichts installiert: %v\n%s", err, out)
	}
	if string(b) != fauxBinary {
		t.Fatalf("installierte Binary = %q", b)
	}
	st, _ := os.Stat(filepath.Join(dir, "gewerk"))
	if st.Mode()&0o100 == 0 {
		t.Fatal("die installierte Binary ist nicht ausführbar")
	}
	if !strings.Contains(out, "gewerk 9.9.9") {
		t.Fatalf("die Ausgabe meldet die Version nicht:\n%s", out)
	}
}

func TestInstallSkriptVerwirftFalschePrüfsumme(t *testing.T) {
	s, _ := fauxRelease(t, false)
	dir := t.TempDir()
	out, err := install(t, s.URL, "--dir", dir)
	if err == nil {
		t.Fatalf("falsche Prüfsumme akzeptiert:\n%s", out)
	}
	if !strings.Contains(out, "nichts installiert") {
		t.Fatalf("die Meldung sagt nicht, dass nichts installiert wurde:\n%s", out)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "gewerk")); statErr == nil {
		t.Fatal("trotz falscher Prüfsumme wurde installiert")
	}
}

func TestInstallSkriptPinUmgehtLatest(t *testing.T) {
	s, latestCalls := fauxRelease(t, true)
	dir := t.TempDir()
	out, err := install(t, s.URL, "--dir", dir, "--version", "9.9.9")
	if err != nil {
		t.Fatalf("install.sh --version: %v\n%s", err, out)
	}
	if *latestCalls != 0 {
		t.Fatalf("trotz Pin wurde /releases/latest %d-mal aufgerufen", *latestCalls)
	}
	if _, err := os.Stat(filepath.Join(dir, "gewerk")); err != nil {
		t.Fatalf("nichts installiert: %v", err)
	}
}
