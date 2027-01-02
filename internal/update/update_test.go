package update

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
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/engine"
)

func TestCompare(t *testing.T) {
	fälle := []struct {
		a, b string
		want int
	}{
		{"0.25.0", "v0.26.0", -1},
		{"v0.26.0", "0.26.0", 0},
		{"0.26.0", "0.25.9", 1},
		{"0.9.0", "0.10.0", -1},      // numerisch, nicht lexikografisch
		{"0.26", "0.26.0", 0},        // fehlende Stellen zählen als 0
		{"0.26.0-rc1", "0.26.0", -1}, // der Kandidat verliert gegen das Release
		{"0.26.0", "0.26.0-rc1", 1},
		{"0.26.0-rc1", "0.26.0-rc2", -1},
		{"0.25.0", "0.25.0", 0},
	}
	for _, f := range fälle {
		if got := Compare(f.a, f.b); got != f.want {
			t.Errorf("Compare(%q, %q) = %d, erwartet %d", f.a, f.b, got, f.want)
		}
	}
}

// releaseServer baut einen Testserver, der die Release-API antwortet.
func releaseServer(t *testing.T, body string, status int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/releases/latest" {
			http.NotFound(w, r)
			return
		}
		if r.UserAgent() == "" {
			t.Error("die API verlangt einen User-Agent")
		}
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
}

func TestLatestLiestTagUndAssets(t *testing.T) {
	s := releaseServer(t, `{"tag_name":"v0.26.0","assets":[
		{"name":"gewerk_0.26.0_linux_amd64.tar.gz","browser_download_url":"http://x/a"},
		{"name":"checksums.txt","browser_download_url":"http://x/c"}]}`, http.StatusOK)
	defer s.Close()
	r, err := Latest(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	if r.Tag != "v0.26.0" || r.Version() != "0.26.0" {
		t.Fatalf("Tag = %q, Version = %q", r.Tag, r.Version())
	}
	if len(r.Assets) != 2 {
		t.Fatalf("Assets = %d", len(r.Assets))
	}
}

func TestLatestFehlerTragenHandlungsanweisung(t *testing.T) {
	for name, s := range map[string]*httptest.Server{
		"status":  releaseServer(t, "kaputt", http.StatusInternalServerError),
		"json":    releaseServer(t, "kein json", http.StatusOK),
		"keintag": releaseServer(t, `{"assets":[]}`, http.StatusOK),
	} {
		defer s.Close()
		_, err := Latest(s.URL)
		e, ok := err.(*engine.Error)
		if !ok {
			t.Fatalf("%s: Fehler ist kein engine.Error: %v", name, err)
		}
		if e.Code != engine.CodeUpdateFailed || e.Hint == "" {
			t.Errorf("%s: Code = %q, Hint = %q", name, e.Code, e.Hint)
		}
	}
}

func TestAssetWähltPlattform(t *testing.T) {
	r := &Release{Tag: "v0.26.0", Assets: []Asset{
		{Name: "gewerk_0.26.0_linux_amd64.tar.gz", URL: "u1"},
		{Name: "gewerk_0.26.0_linux_arm64.tar.gz", URL: "u2"},
		{Name: "gewerk_0.26.0_darwin_arm64.tar.gz", URL: "u3"},
		{Name: "checksums.txt", URL: "u4"},
	}}
	if a := r.Asset("linux", "arm64", "0.26.0"); a == nil || a.URL != "u2" {
		t.Fatalf("linux/arm64 = %+v", a)
	}
	// Ein führendes "v" in der Versionsangabe wird entfernt.
	if a := r.Asset("darwin", "arm64", "v0.26.0"); a == nil || a.URL != "u3" {
		t.Fatalf("darwin/arm64 = %+v", a)
	}
	if a := r.Asset("windows", "amd64", "0.26.0"); a != nil {
		t.Fatalf("windows darf kein Asset finden: %+v", a)
	}
	if c := r.Checksums(); c == nil || c.URL != "u4" {
		t.Fatalf("Checksums = %+v", c)
	}
}

func TestFetchUndLimit(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, strings.Repeat("x", 100))
	}))
	defer s.Close()
	dest := filepath.Join(t.TempDir(), "datei")
	if err := Fetch(s.URL, dest, 200); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dest); len(b) != 100 {
		t.Fatalf("geladen = %d Bytes", len(b))
	}
	if err := Fetch(s.URL, dest, 50); err == nil {
		t.Fatal("über dem Limit wurde nicht abgebrochen")
	} else if e := err.(*engine.Error); e.Code != engine.CodeUpdateFailed {
		t.Fatalf("Code = %q", e.Code)
	}
}

func sha256Hex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func TestVerify(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "gewerk_0.26.0_linux_amd64.tar.gz")
	inhalt := []byte("binary-inhalt")
	if err := os.WriteFile(path, inhalt, 0o644); err != nil {
		t.Fatal(err)
	}
	name := filepath.Base(path)
	gut := fmt.Sprintf("%s  %s\n", sha256Hex(inhalt), name)

	if err := Verify(path, []byte(gut), name); err != nil {
		t.Fatalf("passende Prüfsumme abgelehnt: %v", err)
	}
	// Der Binärmode von sha256sum markiert die Datei mit "*".
	if err := Verify(path, []byte(fmt.Sprintf("%s *%s\n", sha256Hex(inhalt), name)), name); err != nil {
		t.Fatalf("Binärmode abgelehnt: %v", err)
	}
	böser := fmt.Sprintf("%s  %s\n", strings.Repeat("0", 64), name)
	if err := Verify(path, []byte(böser), name); err == nil {
		t.Fatal("falsche Prüfsumme akzeptiert")
	} else if e := err.(*engine.Error); !strings.Contains(e.Hint, "nichts wurde installiert") {
		t.Fatalf("Hint sagt nicht, dass nichts installiert wurde: %q", e.Hint)
	}
	if err := Verify(path, []byte(gut), "anderer-name.tar.gz"); err == nil {
		t.Fatal("fehlender Eintrag akzeptiert")
	}
}

// tarball baut ein Tarball im Speicher aus benannten Dateien.
func tarball(t *testing.T, dateien map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, inhalt := range dateien {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(inhalt)), Typeflag: tar.TypeReg}); err != nil {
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

func schreibeTarball(t *testing.T, inhalt []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "asset.tar.gz")
	if err := os.WriteFile(path, inhalt, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestExtractGenauEineBinary(t *testing.T) {
	dir := t.TempDir()
	pfad := schreibeTarball(t, tarball(t, map[string]string{"gewerk": "#!/bin/sh\necho neu\n"}))
	out, err := Extract(pfad, dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil || !strings.Contains(string(b), "echo neu") {
		t.Fatalf("entpackt = %q, %v", b, err)
	}
	st, _ := os.Stat(out)
	if st.Mode()&0o100 == 0 {
		t.Fatal("die entpackte Binary ist nicht ausführbar")
	}
}

func TestExtractLehntAb(t *testing.T) {
	for name, dateien := range map[string]map[string]string{
		"zwei dateien":  {"gewerk": "a", "liesmich": "b"},
		"falscher name": {"programm": "a"},
		"leer":          {},
	} {
		dir := t.TempDir()
		pfad := schreibeTarball(t, tarball(t, dateien))
		if _, err := Extract(pfad, dir); err == nil {
			t.Errorf("%s: akzeptiert", name)
		} else if e := err.(*engine.Error); e.Code != engine.CodeUpdateFailed {
			t.Errorf("%s: Code = %q", name, e.Code)
		}
	}
}

func TestReplaceErsetztAtomar(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "gewerk")
	if err := os.WriteFile(exe, []byte("alt"), 0o755); err != nil {
		t.Fatal(err)
	}
	neu := filepath.Join(t.TempDir(), "neu")
	if err := os.WriteFile(neu, []byte("neu"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Replace(exe, neu); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(exe)
	if string(b) != "neu" {
		t.Fatalf("Binary = %q", b)
	}
	st, _ := os.Stat(exe)
	if st.Mode()&0o100 == 0 {
		t.Fatal("die ersetzte Binary ist nicht ausführbar")
	}
	// Von der Temp-Datei bleibt nichts übrig.
	reste, _ := filepath.Glob(filepath.Join(dir, ".gewerk-update-*"))
	if len(reste) > 0 {
		t.Fatalf("Temp-Reste: %v", reste)
	}
}

func TestAssetForWähltFamilie(t *testing.T) {
	r := &Release{Tag: "v0.27.2", Assets: []Asset{
		{Name: "gewerk_0.27.2_linux_amd64.tar.gz", URL: "cli"},
		{Name: "gewerk-desktop_0.27.2_linux_amd64.tar.gz", URL: "desk"},
	}}
	if a := r.AssetFor("gewerk-desktop", "linux", "amd64", "0.27.2"); a == nil || a.URL != "desk" {
		t.Fatalf("Desktop-Asset = %+v", a)
	}
	// Die CLI findet weiterhin ihr eigenes Tarball.
	if a := r.Asset("linux", "amd64", "0.27.2"); a == nil || a.URL != "cli" {
		t.Fatalf("CLI-Asset = %+v", a)
	}
	if a := r.AssetFor("gewerk-desktop", "darwin", "arm64", "0.27.2"); a != nil {
		t.Fatalf("fremde Plattform darf nicht finden: %+v", a)
	}
}

func TestExtractAsBenenntDieBinary(t *testing.T) {
	dir := t.TempDir()
	pfad := schreibeTarball(t, tarball(t, map[string]string{"gewerk-desktop": "#!/bin/sh\necho app\n"}))
	out, err := ExtractAs(pfad, dir, "gewerk-desktop")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(out) != "gewerk-desktop" {
		t.Fatalf("entpackt nach %q", out)
	}
	// Die CLI-Sicht lehnt das Desktop-Tarball ab.
	if _, err := Extract(pfad, t.TempDir()); err == nil {
		t.Fatal("Extract akzeptierte das Desktop-Tarball")
	}
}

// fauxReleaseAPI baut einen Release-Server mit genau einem Binary-Asset der
// Familie binaryName plus checksums.txt — so, wie der Release-Workflow sie
// ablegt.
func fauxReleaseAPI(t *testing.T, version, binaryName, binaryInhalt string) *httptest.Server {
	t.Helper()
	asset := fmt.Sprintf("%s_%s_%s_%s.tar.gz", binaryName, version, runtime.GOOS, runtime.GOARCH)
	inhalt := tarball(t, map[string]string{binaryName: binaryInhalt})
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			fmt.Fprintf(w, `{"tag_name":"v%s","assets":[`+
				`{"name":%q,"browser_download_url":%q},`+
				`{"name":"checksums.txt","browser_download_url":%q}]}`,
				version, asset, srv.URL+"/assets/"+asset, srv.URL+"/assets/checksums.txt")
		case "/assets/" + asset:
			w.Write(inhalt)
		case "/assets/checksums.txt":
			fmt.Fprintf(w, "%s  %s\n", sha256Hex(inhalt), asset)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestCheckMeldetVerfügbarkeitUndAktualität(t *testing.T) {
	srv := fauxReleaseAPI(t, "9.9.9", "gewerk-desktop", "#!/bin/sh\necho neu\n")
	r, err := Check(srv.URL, "0.0.1", "gewerk-desktop")
	if err != nil {
		t.Fatal(err)
	}
	if !r.Available || r.UpToDate || r.To != "9.9.9" || r.From != "0.0.1" {
		t.Fatalf("Check = %+v", r)
	}
	r, err = Check(srv.URL, "9.9.9", "gewerk-desktop")
	if err != nil {
		t.Fatal(err)
	}
	if !r.UpToDate || r.Available {
		t.Fatalf("Check aktuell = %+v", r)
	}
	// Eine Familie ohne Asset am Release ist ein Befund mit Hinweis.
	if _, err := Check(srv.URL, "0.0.1", "gibtsnicht"); err == nil {
		t.Fatal("Check ohne passendes Asset akzeptiert")
	}
}

func TestInstallErsetztDieBinary(t *testing.T) {
	srv := fauxReleaseAPI(t, "9.9.9", "gewerk-desktop", "#!/bin/sh\necho neu\n")
	exe := filepath.Join(t.TempDir(), "gewerk-desktop")
	if err := os.WriteFile(exe, []byte("alt"), 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := Install(srv.URL, "0.0.1", "gewerk-desktop", exe)
	if err != nil {
		t.Fatal(err)
	}
	if r.From != "0.0.1" || r.To != "9.9.9" || r.Asset == "" {
		t.Fatalf("Install = %+v", r)
	}
	b, err := os.ReadFile(exe)
	if err != nil || !strings.Contains(string(b), "echo neu") {
		t.Fatalf("Binary nach Install = %q, %v", b, err)
	}
	// Kein neueres Release: nichts wird angefasst.
	if r, err := Install(srv.URL, "9.9.9", "gewerk-desktop", exe); err != nil || !r.UpToDate {
		t.Fatalf("Install aktuell = %+v, %v", r, err)
	}
}
