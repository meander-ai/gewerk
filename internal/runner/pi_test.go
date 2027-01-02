package runner

import (
	"strings"
	"testing"
)

// TestParsePiAllSummiertJedesMessageEnd pinnt die Summenbildung über mehrere
// message_end-Ereignisse: jedes assistant-message_end ist genau ein
// Provider-Aufruf mit eigener Nutzung; Nutzer-Nachrichten und kaputte Zeilen
// zählen nicht, Compactions werden separat geführt.
func TestParsePiAllSummiertJedesMessageEnd(t *testing.T) {
	strom := `{"type":"message_end","message":{"role":"assistant","model":"m","usage":{"input":1000,"output":100,"cacheRead":500,"reasoning":40,"cost":{"input":0.001,"output":0.002,"total":0.003}}}}`
	strom += "\n" + `{"type":"message_end","message":{"role":"user","content":"zwischendrin"}}`
	strom += "\n" + `{kaputte zeile`
	strom += "\n" + `{"type":"message_end","message":{"role":"assistant","model":"m","usage":{"input":2000,"output":200,"cacheWrite":300,"cost":{"total":0.004}}}}`
	strom += "\n" + `{"type":"compaction_start"}`
	strom += "\n" + `{"type":"compaction_end"}`
	strom += "\n" + `{"type":"message_end","message":{"role":"assistant","model":"m","usage":{"input":3000,"output":300,"cost":{"total":0.005}}}}`
	strom += "\n"

	rep, _, err := ParsePiAll(strings.NewReader(strom), "104")
	if err != nil {
		t.Fatalf("ParsePiAll: %v", err)
	}
	if len(rep.Usage) != 3 {
		t.Fatalf("%d Records, erwartet 3 (jedes assistant-message_end eines)", len(rep.Usage))
	}
	var in, out, cacheRead, cacheWrite, reasoning int
	var micros int64
	for _, r := range rep.Usage {
		in += r.Input
		out += r.Output
		cacheRead += r.CacheRead
		cacheWrite += r.CacheWrite
		reasoning += r.Reasoning
		if r.Cost != nil {
			micros += r.Cost.Total
		}
	}
	if in != 6000 || out != 600 || cacheRead != 500 || cacheWrite != 300 || reasoning != 40 {
		t.Errorf("Summen = in %d out %d cacheRead %d cacheWrite %d reasoning %d, erwartet 6000/600/500/300/40",
			in, out, cacheRead, cacheWrite, reasoning)
	}
	if micros != 12000 {
		t.Errorf("Cost-Summe = %d micros, erwartet 12000", micros)
	}
	if len(rep.Compactions) != 1 {
		t.Errorf("%d Compactions, erwartet 1", len(rep.Compactions))
	}
	if len(rep.Unparsed) != 0 {
		t.Errorf("unerwartete unparsed-Einträge: %v", rep.Unparsed)
	}
}

// TestParsePiAllMachtUnlesbareEventsSichtbar pinnt den Befund aus dem Pilot:
// Ein message_end, dessen JSON nicht ins Schema passt (hier: Cost als nackte
// Zahl, Token als Kommazahl), darf nicht still aus dem Bericht fallen —
// „unbekannt ist nicht null". Er landet in Unparsed mit Zeile und Grund,
// während die lesbaren Ereignisse weiter gezählt werden.
func TestParsePiAllMachtUnlesbareEventsSichtbar(t *testing.T) {
	for _, tc := range []struct {
		name  string
		zeile string
	}{
		{"cost als Zahl", `{"type":"message_end","message":{"role":"assistant","model":"m","usage":{"input":100,"output":10,"cost":0.001}}}`},
		{"token als Kommazahl", `{"type":"message_end","message":{"role":"assistant","model":"m","usage":{"input":100.5,"output":10}}}`},
		{"timestamp als String", `{"type":"message_end","message":{"role":"assistant","model":"m","timestamp":"2027-01-02T10:00:00Z","usage":{"input":100,"output":10}}}`},
		{"message als String", `{"type":"message_end","message":"kaputt"}`},
		{"message_end ohne message", `{"type":"message_end"}`},
		{"message_end ohne usage", `{"type":"message_end","message":{"role":"assistant","model":"m"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			strom := `{"type":"message_end","message":{"role":"assistant","model":"m","usage":{"input":100,"output":10,"cost":{"total":0.001}}}}` + "\n" +
				tc.zeile + "\n"
			rep, _, err := ParsePiAll(strings.NewReader(strom), "104")
			if err != nil {
				t.Fatalf("ParsePiAll: %v", err)
			}
			if len(rep.Usage) != 1 {
				t.Errorf("%d Records, erwartet 1 (nur das lesbare Event)", len(rep.Usage))
			}
			if len(rep.Unparsed) != 1 {
				t.Fatalf("%d unparsed-Einträge, erwartet 1: %v", len(rep.Unparsed), rep.Unparsed)
			}
			if !strings.Contains(rep.Unparsed[0], "zeile 2") {
				t.Errorf("unparsed-Eintrag ohne Zeilennummer: %q", rep.Unparsed[0])
			}
		})
	}
}

// TestParsePiAllToleriertWeiterhinKaputteZeilen: Eine Zeile, die weder JSON
// noch als message_end deklariert ist, bleibt eine tolerant übersprungene
// Zeile — der Lauf hat stattgefunden, und genau dafür ist die Toleranz da.
// Sichtbar gemacht wird nur, was als Ereignis deklariert war.
func TestParsePiAllToleriertWeiterhinKaputteZeilen(t *testing.T) {
	strom := "{kaputt\n" +
		`{"type":"message_end","message":{"role":"assistant","model":"m","usage":{"input":100,"output":10}}}` + "\n" +
		"kein json\n"
	rep, _, err := ParsePiAll(strings.NewReader(strom), "104")
	if err != nil {
		t.Fatalf("ParsePiAll: %v", err)
	}
	if len(rep.Usage) != 1 {
		t.Errorf("%d Records, erwartet 1", len(rep.Usage))
	}
	if len(rep.Unparsed) != 0 {
		t.Errorf("kaputte Zeilen ohne message_end-Deklaration dürfen nicht in unparsed landen: %v", rep.Unparsed)
	}
}
