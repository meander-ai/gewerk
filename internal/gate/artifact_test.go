package gate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/config"
)

// artReq baut eine Gate-Eingabe mit Artefaktverzeichnis.
func artReq(t *testing.T, content string) Request {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, ".gewerk", "tasks", "104")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if content != "" {
		if err := os.WriteFile(filepath.Join(dir, "design.md"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return Request{
		Task:      map[string]any{"id": "104", "artifacts": ".gewerk/tasks/104"},
		From:      "design",
		To:        "doing",
		Workspace: root,
	}
}

var artGate = config.Gate{
	Name: "design", Type: config.GateTypeArtifact,
	Artifact: "design.md", Sections: []string{"Architektur-Notiz"},
}

// TestArtefaktFehlt ist der Fall, für den §4.8 das Gate überhaupt fordert:
// ohne Ergebnis im Dokument startet der nächste Agent blind.
func TestArtefaktFehlt(t *testing.T) {
	got, err := Run(artGate, artReq(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	if got.Pass {
		t.Fatal("Übergang ohne geschriebenes Ergebnis zugelassen")
	}
	if !strings.Contains(got.Reason, "fehlt") {
		t.Fatalf("Reason = %q", got.Reason)
	}
}

func TestArtefaktVollstaendig(t *testing.T) {
	got, err := Run(artGate, artReq(t, "# Entwurf\n\n## Architektur-Notiz\n\nWir nehmen einen Adapter.\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Pass {
		t.Fatalf("vollständiges Artefakt abgelehnt: %s", got.Reason)
	}
}

// TestLeererAbschnittZaehltAlsFehlend: eine Überschrift ohne Text erfüllt
// §4.8 nicht — das Ergebnis steht dann eben nicht im Dokument.
func TestLeererAbschnittZaehltAlsFehlend(t *testing.T) {
	got, err := Run(artGate, artReq(t, "# Entwurf\n\n## Architektur-Notiz\n\n\n## Sonstiges\n\nText.\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Pass {
		t.Fatal("leerer Abschnitt wurde als geschrieben gewertet")
	}
	if !strings.Contains(got.Reason, "Architektur-Notiz") {
		t.Fatalf("Reason nennt den Abschnitt nicht: %q", got.Reason)
	}
	// Der Beweis soll zeigen, was stattdessen dasteht.
	if len(got.Evidence) == 0 || !strings.Contains(got.Evidence[0].(string), "Sonstiges") {
		t.Fatalf("Evidence = %v", got.Evidence)
	}
}

func TestLeeresArtefakt(t *testing.T) {
	got, err := Run(artGate, artReq(t, "\n\n   \n"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Pass || !strings.Contains(got.Reason, "leer") {
		t.Fatalf("Ergebnis = %+v", got)
	}
}

// TestUeberschriftsebeneIstEgal: verlangt ist ein benannter Abschnitt, keine
// Gliederungstiefe.
func TestUeberschriftsebeneIstEgal(t *testing.T) {
	got, err := Run(artGate, artReq(t, "### Architektur-Notiz\n\nText.\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Pass {
		t.Fatalf("### wurde nicht als Abschnitt erkannt: %s", got.Reason)
	}
}

func TestArtefaktOhneAbschnittsforderung(t *testing.T) {
	g := config.Gate{Name: "notiz", Type: config.GateTypeArtifact, Artifact: "design.md"}
	got, err := Run(g, artReq(t, "irgendwas\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Pass {
		t.Fatalf("ohne geforderte Abschnitte genügt Existenz: %s", got.Reason)
	}
}

// TestArtefaktOhneVerzeichnis: fehlt der Bezug in der Eingabe, ist das Gate
// selbst kaputt — kein Urteil über die Aufgabe.
func TestArtefaktOhneVerzeichnis(t *testing.T) {
	req := artReq(t, "x")
	req.Task = map[string]any{"id": "104"}
	if _, err := Run(artGate, req); err == nil {
		t.Fatal("fehlendes Artefaktverzeichnis wurde als Urteil behandelt")
	}
}
