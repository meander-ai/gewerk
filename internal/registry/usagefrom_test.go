package registry

import (
	"bytes"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/usage"
)

// TestUsageFromWarntBeiUnlesbarenEvents pinnt die Warnung am Nahtstelle,
// die dafür vorgesehen ist: usageFrom nimmt den Fehlerstrom als Parameter,
// damit sich der Weg prüfen lässt. Ein message_end, das nicht ins Schema
// passt, darf nicht still aus den Summen fallen.
func TestUsageFromWarntBeiUnlesbarenEvents(t *testing.T) {
	strom := `{"type":"message_end","message":{"role":"assistant","model":"m","usage":{"input":100,"output":10,"cost":{"total":0.001}}}}` + "\n" +
		`{"type":"message_end","message":{"role":"assistant","model":"m","usage":{"input":100,"output":10,"cost":0.001}}}` + "\n"
	var errb bytes.Buffer
	val, err := usageFrom(strings.NewReader(strom), &errb, Args{"from": "pi"})
	if err != nil {
		t.Fatalf("usageFrom: %v", err)
	}
	if !strings.Contains(errb.String(), "warnung") || !strings.Contains(errb.String(), "unlesbar") {
		t.Errorf("Fehlerstrom ohne Warnung: %q", errb.String())
	}
	rep := val.(usage.Report)
	if len(rep.Unparsed) != 1 {
		t.Errorf("%d unparsed-Einträge, erwartet 1: %v", len(rep.Unparsed), rep.Unparsed)
	}
	if len(rep.Usage) != 1 {
		t.Errorf("%d Records, erwartet 1 (nur das lesbare Ereignis)", len(rep.Usage))
	}
}

// TestUsageFromOhneUnlesbaresBleibtStill: Ein sauberer Strom erzeugt keine
// Warnung — der Normalfall soll nicht rauschen.
func TestUsageFromOhneUnlesbaresBleibtStill(t *testing.T) {
	strom := `{"type":"message_end","message":{"role":"assistant","model":"m","usage":{"input":100,"output":10}}}` + "\n"
	var errb bytes.Buffer
	if _, err := usageFrom(strings.NewReader(strom), &errb, Args{"from": "pi"}); err != nil {
		t.Fatalf("usageFrom: %v", err)
	}
	if errb.Len() != 0 {
		t.Errorf("unerwartete Warnung bei sauberem Strom: %q", errb.String())
	}
}
