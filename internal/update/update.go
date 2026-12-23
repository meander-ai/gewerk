// Package update lädt, prüft und ersetzt die Binary selbst (ADR 0029).
//
// Das Kommando `gewerk update` steht in der Registry; dieses Paket hält die
// Schritte, die ohne Projekt und ohne Registry prüfbar sein müssen: das
// neueste Release lesen, Versionen vergleichen, das passende Asset laden,
// seine sha256 gegen checksums.txt verifizieren, das Tarball entpacken und
// die Binary atomar ersetzen.
//
// Die Basis-URL kommt von außen (brand.EnvUpdateURL), damit jeder Test gegen
// einen lokalen Server läuft und nie gegen die echte Release-Seite.
package update

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/version"
)

// Asset ist eine Datei an einem Release.
type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

// Release ist die Antwort der Release-API auf `releases/latest`.
type Release struct {
	Tag    string  `json:"tag_name"`
	Assets []Asset `json:"assets"`
}

// client ist der eine HTTP-Client des Pakets. Ein Update ist ein einzelner
// ausdrücklicher Befehl; ein hanging Request würde ihn aufhalten.
var client = &http.Client{Timeout: 30 * time.Second}

// MaxAssetBytes begrenzt einen Download. Die Binary liegt bei ~12 MB; das
// Limit fängt einen vertippten oder bösartigen Asset ab, bevor die Platte
// vollläuft.
const MaxAssetBytes = 256 << 20

// Latest liest das neueste Release von der API. baseURL ist die Basis ohne
// Pfad, etwa brand.DefaultUpdateURL; angefragt wird <base>/releases/latest.
func Latest(baseURL string) (*Release, error) {
	url := strings.TrimSuffix(baseURL, "/") + "/releases/latest"
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, updateError("die Release-API ist nicht erreichbar", err,
			"Netz prüfen; ein Update braucht genau einmal eine Verbindung")
	}
	// GitHub weist Requests ohne User-Agent ab.
	req.Header.Set("User-Agent", brand.Name+"/"+version.Number)
	resp, err := client.Do(req)
	if err != nil {
		return nil, updateError("die Release-API ist nicht erreichbar", err,
			"Netz prüfen; ein Update braucht genau einmal eine Verbindung")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, updateError(fmt.Sprintf("die Release-API antwortet mit Status %d", resp.StatusCode),
			nil, "später erneut versuchen; bleibt der Fehler, liegt kein Release bereit")
	}
	var r Release
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, updateError("die Antwort der Release-API ist kein JSON", err,
			"später erneut versuchen")
	}
	if r.Tag == "" {
		return nil, updateError("die Antwort der Release-API nennt keinen Tag", nil,
			"später erneut versuchen; bleibt der Fehler, liegt kein Release bereit")
	}
	return &r, nil
}

// Version zum Tag: das führende "v" gehört zum Tag, nicht zur Version.
func (r *Release) Version() string { return strings.TrimPrefix(r.Tag, "v") }

// Asset findet das Tarball für die genannte Plattform. Die Version wird
// ohne führendes "v" erwartet; eines wird zur Sicherheit entfernt.
func (r *Release) Asset(goos, goarch, version string) *Asset {
	want := fmt.Sprintf("gewerk_%s_%s_%s.tar.gz",
		strings.TrimPrefix(version, "v"), goos, goarch)
	for i := range r.Assets {
		if r.Assets[i].Name == want {
			return &r.Assets[i]
		}
	}
	return nil
}

// Checksums findet die Prüfsummendatei am Release.
func (r *Release) Checksums() *Asset {
	for i := range r.Assets {
		if r.Assets[i].Name == "checksums.txt" {
			return &r.Assets[i]
		}
	}
	return nil
}

// Compare vergleicht zwei Versionsangaben und liefert -1, 0 oder +1.
//
// Ein führendes "v" ist egal, fehlende Stellen zählen als 0, und ein Suffix
// (etwa -rc1) verliert gegen die bloße Release-Nummer: Wer auf einen
// Kandidaten aktualisiert hat, soll das Release danach bekommen.
func Compare(a, b string) int {
	ca, sa := split(a)
	cb, sb := split(b)
	for i := 0; i < 3; i++ {
		na, nb := 0, 0
		if i < len(ca) {
			na, _ = strconv.Atoi(ca[i])
		}
		if i < len(cb) {
			nb, _ = strconv.Atoi(cb[i])
		}
		if na != nb {
			if na < nb {
				return -1
			}
			return 1
		}
	}
	// Gleiche Nummer: das Release schlägt seinen Kandidaten.
	switch {
	case sa == "" && sb != "":
		return 1
	case sa != "" && sb == "":
		return -1
	case sa < sb:
		return -1
	case sa > sb:
		return 1
	}
	return 0
}

// split zerlegt eine Versionsangabe in Nummern und Suffix.
func split(v string) (nums []string, suffix string) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		suffix, v = v[i+1:], v[:i]
	}
	return strings.Split(v, "."), suffix
}

// Fetch lädt url nach dest und bricht ab, wenn mehr als maxBytes kommen.
func Fetch(url, dest string, maxBytes int64) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return updateError("der Download ist nicht aufrufbar", err, "später erneut versuchen")
	}
	req.Header.Set("User-Agent", brand.Name+"/"+version.Number)
	resp, err := client.Do(req)
	if err != nil {
		return updateError("der Download ist nicht erreichbar", err,
			"Netz prüfen und später erneut versuchen")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return updateError(fmt.Sprintf("der Download antwortet mit Status %d", resp.StatusCode),
			nil, "später erneut versuchen; bleibt der Fehler, fehlt das Asset am Release")
	}
	f, err := os.Create(dest)
	if err != nil {
		return updateError("die Zieldatei lässt sich nicht anlegen", err, "Schreibrechte prüfen")
	}
	defer f.Close()
	// Ein Byte mehr als erlaubt, um das Überschreiten zu erkennen.
	n, err := io.Copy(f, io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return updateError("der Download bricht ab", err, "später erneut versuchen")
	}
	if n > maxBytes {
		return updateError(fmt.Sprintf("der Download überschreitet %d Bytes", maxBytes),
			nil, "das Asset am Release prüfen")
	}
	return nil
}

// Verify prüft die Datei path gegen den Eintrag name in checksums (dem
// Inhalt einer checksums.txt im Format von sha256sum).
func Verify(path string, checksums []byte, name string) error {
	var want string
	for _, line := range strings.Split(string(checksums), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		// sha256sum markiert Binärmode mit einem führenden "*".
		if strings.TrimPrefix(fields[1], "*") == name {
			want = fields[0]
			break
		}
	}
	if want == "" {
		return updateError(fmt.Sprintf("checksums.txt enthält keinen Eintrag für %s", name),
			nil, "das Release prüfen; dort müssen Tarball und checksums.txt zusammengehören")
	}
	f, err := os.Open(path)
	if err != nil {
		return updateError("die geladene Datei lässt sich nicht lesen", err, "erneut herunterladen")
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return updateError("die geladene Datei lässt sich nicht lesen", err, "erneut herunterladen")
	}
	got := hex.EncodeToString(h.Sum(nil))
	if got != want {
		return updateError(fmt.Sprintf("die Prüfsumme von %s passt nicht zu checksums.txt", name),
			nil, "den Download wiederholen; bleibt der Fehler, stimmt das Release nicht — nichts wurde installiert")
	}
	return nil
}

// Extract entpackt das Tarball nach destDir. Nach R-B des Plans enthält es
// genau eine Datei, die Binary `gewerk`; alles andere ist ein Befund.
func Extract(tarball, destDir string) (string, error) {
	f, err := os.Open(tarball)
	if err != nil {
		return "", updateError("das Tarball lässt sich nicht öffnen", err, "erneut herunterladen")
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return "", updateError("das Tarball ist kein gzip", err, "erneut herunterladen")
	}
	defer gz.Close()
	tr := tar.NewReader(gz)

	dest := filepath.Join(destDir, brand.Name)
	found := false
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", updateError("das Tarball ist beschädigt", err, "erneut herunterladen")
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		// "./gewerk" und "gewerk" sind dieselbe Datei.
		name := strings.TrimPrefix(hdr.Name, "./")
		if name != brand.Name {
			return "", updateError(fmt.Sprintf("das Tarball enthält %q statt genau der Binary %q", hdr.Name, brand.Name),
				nil, "das Release prüfen; das Tarball enthält genau eine Datei")
		}
		if found {
			return "", updateError("das Tarball enthält die Binary doppelt", nil,
				"das Release prüfen; das Tarball enthält genau eine Datei")
		}
		found = true
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			return "", updateError("die Binary lässt sich nicht schreiben", err, "Schreibrechte prüfen")
		}
		if _, err := io.Copy(out, tr); err != nil {
			out.Close()
			return "", updateError("das Tarball ist beschädigt", err, "erneut herunterladen")
		}
		if err := out.Close(); err != nil {
			return "", updateError("die Binary lässt sich nicht schreiben", err, "Schreibrechte prüfen")
		}
	}
	if !found {
		return "", updateError(fmt.Sprintf("das Tarball enthält die Binary %q nicht", brand.Name),
			nil, "das Release prüfen; das Tarball enthält genau eine Datei")
	}
	return dest, nil
}

// Replace ersetzt exePath atomar durch newBinary: in eine Temp-Datei im
// selben Verzeichnis schreiben, dann umbenennen. Ein rename auf demselben
// Dateisystem ist atomar — ein abbrechender Lauf hinterlässt entweder die
// alte oder die neue Binary, nie eine halbe.
func Replace(exePath, newBinary string) error {
	dir := filepath.Dir(exePath)
	in, err := os.Open(newBinary)
	if err != nil {
		return updateError("die neue Binary lässt sich nicht lesen", err, "erneut herunterladen")
	}
	defer in.Close()
	tmp, err := os.CreateTemp(dir, "."+brand.Name+"-update-*")
	if err != nil {
		return updateError("im Verzeichnis der Binary lässt sich keine Temp-Datei anlegen", err,
			"Schreibrechte des Installationsverzeichnisses prüfen")
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, in); err != nil {
		tmp.Close()
		return updateError("die neue Binary lässt sich nicht schreiben", err, "Platz und Schreibrechte prüfen")
	}
	if err := tmp.Chmod(0o755); err != nil {
		tmp.Close()
		return updateError("die neue Binary lässt sich nicht ausführbar machen", err, "Schreibrechte prüfen")
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return updateError("die neue Binary lässt sich nicht schreiben", err, "Platz prüfen")
	}
	if err := tmp.Close(); err != nil {
		return updateError("die neue Binary lässt sich nicht schreiben", err, "Platz prüfen")
	}
	if err := os.Rename(tmp.Name(), exePath); err != nil {
		return updateError("die Binary lässt sich nicht ersetzen", err,
			"Schreibrechte des Installationsverzeichnisses prüfen; die alte Binary ist noch da")
	}
	return nil
}

// updateError baut den Fehler mit Handlungsanweisung (§5.2).
func updateError(msg string, cause error, hint string) *engine.Error {
	if cause != nil {
		msg = fmt.Sprintf("%s: %v", msg, cause)
	}
	return &engine.Error{Code: engine.CodeUpdateFailed, Message: msg, Hint: hint}
}
