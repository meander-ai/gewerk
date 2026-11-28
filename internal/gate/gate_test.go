package gate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/config"
)

func req(t *testing.T) Request {
	t.Helper()
	return Request{
		Task:      map[string]any{"id": "104", "title": "OAuth"},
		From:      "doing",
		To:        "review",
		Workspace: t.TempDir(),
	}
}

func TestBestanden(t *testing.T) {
	got, err := Run(config.Gate{Name: "ok", Type: "cmd", Run: "true"}, req(t))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Pass || got.Gate != "ok" {
		t.Fatalf("Ergebnis = %+v", got)
	}
}

// TestExitcodeIstDasUrteil hält die Auslegung von `cmd` fest: anders als beim
// rohen Protokoll aus §4.3 ist ein Exitcode != 0 hier eine Antwort, kein
// Defekt. `npm test` gibt kein JSON aus, und ein fehlgeschlagener Test ist
// nicht das Versagen des Gates, sondern sein Befund.
func TestExitcodeIstDasUrteil(t *testing.T) {
	got, err := Run(config.Gate{Name: "tests", Type: "cmd", Run: "exit 3"}, req(t))
	if err != nil {
		t.Fatalf("Exitcode != 0 wurde als Defekt behandelt: %v", err)
	}
	if got.Pass {
		t.Fatal("Gate hat trotz Exitcode 3 bestanden")
	}
	if !strings.Contains(got.Reason, "3") {
		t.Fatalf("Reason nennt den Exitcode nicht: %q", got.Reason)
	}
}

// TestAusgabeWirdBeweis: die letzten Zeilen der Gate-Ausgabe landen als
// evidence im Event-Log — ohne sie ist ein fehlgeschlagenes Gate nicht
// nachvollziehbar.
func TestAusgabeWirdBeweis(t *testing.T) {
	got, err := Run(config.Gate{Name: "laut", Type: "cmd",
		Run: "echo zeile-eins; echo FEHLER-HIER >&2; exit 1"}, req(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Evidence) == 0 {
		t.Fatal("keine evidence")
	}
	if !strings.Contains(got.Evidence[0].(string), "FEHLER-HIER") {
		t.Fatalf("stderr fehlt in evidence: %v", got.Evidence)
	}
}

func TestAusgabeWirdGekuerzt(t *testing.T) {
	got, err := Run(config.Gate{Name: "geschwaetzig", Type: "cmd",
		Run: "seq 1 500; exit 1"}, req(t))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(got.Evidence[0].(string), "\n")
	if len(lines) > 20 {
		t.Fatalf("%d Zeilen in evidence — das Log soll nicht die ganze Ausgabe tragen", len(lines))
	}
	if lines[len(lines)-1] != "500" {
		t.Fatalf("gekürzt wurde am falschen Ende: %q", lines[len(lines)-1])
	}
}

// TestEingabeAufStdin prüft das Protokoll aus §4.3.
func TestEingabeAufStdin(t *testing.T) {
	r := req(t)
	out := filepath.Join(r.Workspace, "gesehen.json")
	if _, err := Run(config.Gate{Name: "spion", Type: "cmd", Run: "cat > " + out}, r); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var got Request
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("Eingabe war kein gültiges JSON: %v", err)
	}
	if got.From != "doing" || got.To != "review" {
		t.Fatalf("Eingabe = %+v", got)
	}
}

func TestUmgebung(t *testing.T) {
	r := req(t)
	g := config.Gate{Name: "umgebung", Type: "cmd",
		Run: `test "$GEWERK_TASK" = 104 && test "$GEWERK_FROM" = doing && test "$GEWERK_GATE" = umgebung`}
	got, err := Run(g, r)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Pass {
		t.Fatal("Umgebungsvariablen fehlen im Gate-Prozess")
	}
}

func TestLaeuftImWorkspace(t *testing.T) {
	r := req(t)
	if err := os.WriteFile(filepath.Join(r.Workspace, "marker"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Run(config.Gate{Name: "cwd", Type: "cmd", Run: "test -f marker"}, r)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Pass {
		t.Fatal("Gate lief nicht im Projektwurzelverzeichnis")
	}
}

// TestTimeoutIstEinDefekt: ein hängendes Gate ist kein Urteil. Es darf einen
// Übergang nicht ablehnen, sondern muss als Defekt gemeldet werden — sonst
// sieht ein Nutzer "Gate abgelehnt" und sucht den Fehler in seiner Aufgabe.
func TestTimeoutIstEinDefekt(t *testing.T) {
	old := Timeout
	Timeout = 100 * time.Millisecond
	defer func() { Timeout = old }()

	_, err := Run(config.Gate{Name: "haengt", Type: "cmd", Run: "sleep 30"}, req(t))
	if err == nil {
		t.Fatal("hängendes Gate lieferte ein Urteil statt eines Defekts")
	}
	if !strings.Contains(err.Error(), "abgebrochen") {
		t.Fatalf("Fehler = %v", err)
	}
}

// TestUnbekannterTypWirdAbgelehnt: die Typen aus §4.3, die M1 noch nicht hat,
// dürfen nicht still als bestanden gelten.
func TestUnbekannterTypWirdAbgelehnt(t *testing.T) {
	if _, err := Run(config.Gate{Name: "j", Type: "judge", Run: "x"}, req(t)); err == nil {
		t.Fatal("unbekannter Gate-Typ wurde ausgeführt")
	}
}
