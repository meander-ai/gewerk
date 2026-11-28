package gate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/config"
)

var quorumGate = config.Gate{
	Name: "quorum", Type: config.GateTypeQuorum,
	Artifact: "review.${role}.md",
	Require:  config.RequireAll,
	BlockOn:  config.BlockOnAnyReject,
	Reject:   "ABGELEHNT",
}

var quorumTr = config.Transition{From: "review", To: "done", Fanout: []string{"sec", "a11y", "ux"}}

// quorumReq legt ein Projekt an und schreibt die genannten Befunde.
func quorumReq(t *testing.T, befunde map[string]string) Request {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, ".gewerk", "tasks", "104")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for role, inhalt := range befunde {
		if err := os.WriteFile(filepath.Join(dir, "review."+role+".md"), []byte(inhalt), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return Request{
		Task: map[string]any{"id": "104", "artifacts": ".gewerk/tasks/104"},
		From: "review", To: "done", Workspace: root,
		Transition: quorumTr,
	}
}

// TestQuorumUnvollstaendig: §4.9 — Datei-Existenz ist der
// Koordinationsmechanismus. Fehlt eine, ist das Quorum nicht erreicht.
func TestQuorumUnvollstaendig(t *testing.T) {
	got, err := Run(quorumGate, quorumReq(t, map[string]string{
		"sec": "# Befund\n\nSieht gut aus.\n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got.Pass {
		t.Fatal("Übergang mit einem von drei Befunden zugelassen")
	}
	if !strings.Contains(got.Reason, "1 von 3") {
		t.Fatalf("Reason = %q", got.Reason)
	}
	// Der Bericht muss sagen, wer fehlt — sonst weiß niemand, worauf gewartet wird.
	for _, wer := range []string{"a11y", "ux"} {
		if !strings.Contains(got.Reason, wer) {
			t.Errorf("Reason nennt %q nicht: %q", wer, got.Reason)
		}
	}
}

func TestQuorumVollstaendig(t *testing.T) {
	got, err := Run(quorumGate, quorumReq(t, map[string]string{
		"sec": "gut", "a11y": "gut", "ux": "gut",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Pass {
		t.Fatalf("vollständiges Quorum abgelehnt: %s", got.Reason)
	}
}

// TestEineAblehnungHaeltAuf: §4.1 zeigt `require: "all"` und
// `blockOn: "any_reject"` nebeneinander. Die Zahl allein genügt nicht.
func TestEineAblehnungHaeltAuf(t *testing.T) {
	got, err := Run(quorumGate, quorumReq(t, map[string]string{
		"sec": "gut", "a11y": "Kontrastverhältnis zu niedrig. ABGELEHNT", "ux": "gut",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got.Pass {
		t.Fatal("Übergang trotz Ablehnung zugelassen")
	}
	if !strings.Contains(got.Reason, "a11y") {
		t.Fatalf("Reason nennt den Ablehnenden nicht: %q", got.Reason)
	}
	// Und der Beweis zeigt den Stand aller Perspektiven.
	ev := got.Evidence[0].(string)
	for _, want := range []string{"sec: angenommen", "a11y: abgelehnt", "ux: angenommen"} {
		if !strings.Contains(ev, want) {
			t.Errorf("Evidence ohne %q:\n%s", want, ev)
		}
	}
}

// TestSchwelleUnterAllen: `require: "2"` lässt zwei genügen.
func TestSchwelleUnterAllen(t *testing.T) {
	g := quorumGate
	g.Require = "2"
	got, err := Run(g, quorumReq(t, map[string]string{"sec": "gut", "ux": "gut"}))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Pass {
		t.Fatalf("zwei von drei bei require=2 abgelehnt: %s", got.Reason)
	}
}

// TestAblehnungSchlaegtSchwelle: auch wenn die Zahl erreicht ist.
func TestAblehnungSchlaegtSchwelle(t *testing.T) {
	g := quorumGate
	g.Require = "2"
	got, err := Run(g, quorumReq(t, map[string]string{"sec": "gut", "ux": "so nicht, ABGELEHNT"}))
	if err != nil {
		t.Fatal(err)
	}
	if got.Pass {
		t.Fatal("Schwelle erreicht, aber eine Ablehnung — trotzdem zugelassen")
	}
}

// TestLeereDateiZaehltNicht: eine angelegte, aber leere Datei ist kein Befund.
func TestLeereDateiZaehltNicht(t *testing.T) {
	got, err := Run(quorumGate, quorumReq(t, map[string]string{
		"sec": "gut", "a11y": "   \n\n", "ux": "gut",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got.Pass {
		t.Fatal("leere Datei als Befund gewertet")
	}
	if !strings.Contains(got.Reason, "a11y") {
		t.Fatalf("Reason = %q", got.Reason)
	}
}

// TestOhneBlockOnZaehltNurDieZahl.
func TestOhneBlockOnZaehltNurDieZahl(t *testing.T) {
	g := quorumGate
	g.BlockOn, g.Reject = "", ""
	got, err := Run(g, quorumReq(t, map[string]string{
		"sec": "gut", "a11y": "ABGELEHNT", "ux": "gut",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Pass {
		t.Fatalf("ohne blockOn wurde eine Ablehnung gewertet: %s", got.Reason)
	}
}

// TestTeilzustand liefert die Zahl für "2 von 3" (§4.9).
func TestTeilzustand(t *testing.T) {
	req := quorumReq(t, map[string]string{"sec": "gut", "ux": "gut"})
	vs := Tally(quorumGate, quorumTr, req.Workspace, ".gewerk/tasks/104")
	have, total := Progress(vs)
	if have != 2 || total != 3 {
		t.Fatalf("Fortschritt = %d von %d", have, total)
	}
}
