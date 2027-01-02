package registry

import (
	"errors"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/engine"
)

// piStrom fügt message_end-Zeilen zu einem Pi-Strom zusammen.
func piStrom(zeilen ...string) string {
	return strings.Join(zeilen, "\n") + "\n"
}

// piAufruf baut eine message_end-Zeile mit role assistant. model und
// responseModel dürfen leer sein; cost ist der rohe JSON-Wert des
// usage.cost-Feldes (leer heißt: Feld fehlt); stopReason und errorMessage
// steuern den Fehlerfall.
func piAufruf(model, responseModel, cost, stopReason, errorMessage string) string {
	m := `{"type":"message_end","message":{"role":"assistant","provider":"anthropic"`
	if model != "" {
		m += `,"model":"` + model + `"`
	}
	if responseModel != "" {
		m += `,"responseModel":"` + responseModel + `"`
	}
	m += `,"usage":{"input":10,"output":5`
	if cost != "" {
		m += `,"cost":` + cost
	}
	m += `}`
	if stopReason != "" {
		m += `,"stopReason":"` + stopReason + `"`
	}
	if errorMessage != "" {
		m += `,"errorMessage":"` + errorMessage + `"`
	}
	return m + `}}`
}

func testEnv(werte map[string]string) func(string) string {
	return func(k string) string { return werte[k] }
}

// TestAdvanceCheck prüft die Fail-closed-Fälle der Reihe nach: Jeder
// Ablehnungsgrund muss den Advance verweigern, und nur ein sauberer Strom
// mit passenden Angaben lässt ihn zu.
func TestAdvanceCheck(t *testing.T) {
	cost := `{"input":0.001,"output":0.002,"total":0.003}`
	for _, tc := range []struct {
		name     string
		stream   string
		env      map[string]string
		wantCode string // leer heißt: Advance erlaubt
		wantMsg  string
	}{
		{
			name:   "erlaubt ohne Soll-Modell und ohne Budget",
			stream: piStrom(piAufruf("anthropic/claude-opus-5-5", "", cost, "", "")),
			env:    map[string]string{},
		},
		{
			name:   "erlaubt mit Modell nach Normalisierung (Präfix und Großschreibung)",
			stream: piStrom(piAufruf("", "Claude-Opus-5-5", cost, "", "")),
			env:    map[string]string{"GEWERK_MODEL": "anthropic/claude-opus-5-5"},
		},
		{
			name:     "Modell-Mismatch verweigert",
			stream:   piStrom(piAufruf("", "claude-sonnet-5-5", cost, "", "")),
			env:      map[string]string{"GEWERK_MODEL": "anthropic/claude-opus-5-5"},
			wantCode: engine.CodeAdvanceDenied,
			wantMsg:  "vorgesehen",
		},
		{
			name:     "Aufruf ohne Modellangabe verweigert",
			stream:   piStrom(piAufruf("", "", cost, "", "")),
			env:      map[string]string{},
			wantCode: engine.CodeAdvanceDenied,
			wantMsg:  "ohne Modellangabe",
		},
		{
			name:     "leerer Strom verweigert",
			stream:   "",
			env:      map[string]string{},
			wantCode: engine.CodeAdvanceDenied,
			wantMsg:  "keinen Modellaufruf",
		},
		{
			name:     "nur Nutzer-Nachrichten verweigert",
			stream:   piStrom(`{"type":"message_end","message":{"role":"user","content":"hall"}}`),
			env:      map[string]string{},
			wantCode: engine.CodeAdvanceDenied,
			wantMsg:  "keinen Modellaufruf",
		},
		{
			name:     "gescheiterter Modellaufruf verweigert",
			stream:   piStrom(piAufruf("anthropic/claude-opus-5-5", "", cost, "error", "overloaded")),
			env:      map[string]string{},
			wantCode: engine.CodeAdvanceDenied,
			wantMsg:  "overloaded",
		},
		{
			name: "unlesbares message_end verweigert (Usage wäre unvollständig)",
			stream: piStrom(
				piAufruf("anthropic/claude-opus-5-5", "", cost, "", ""),
				`{"type":"message_end","message":{"role":"assistant","model":"m","usage":{"input":100,"output":10,"cost":0.001}}}`),
			env:      map[string]string{},
			wantCode: engine.CodeAdvanceDenied,
			wantMsg:  "unlesbar",
		},
		{
			name:   "kaputte Zeilen werden tolerant übersprungen",
			stream: piStrom("{kaputt", piAufruf("anthropic/claude-opus-5-5", "", cost, "", "")),
			env:    map[string]string{},
		},
		{
			name:   "Budget eingehalten",
			stream: piStrom(piAufruf("anthropic/claude-opus-5-5", "", cost, "", "")),
			env:    map[string]string{"GEWERK_BUDGET_USD": "1.0"},
		},
		{
			name:     "Budget erreicht verweigert (Gleichstand zählt als erschöpft)",
			stream:   piStrom(piAufruf("anthropic/claude-opus-5-5", "", cost, "", "")),
			env:      map[string]string{"GEWERK_BUDGET_USD": "0.003"},
			wantCode: engine.CodeBudgetExhausted,
			wantMsg:  "Budget",
		},
		{
			name: "Summe über mehrere Aufrufe erreicht das Budget",
			stream: piStrom(
				piAufruf("anthropic/claude-opus-5-5", "", cost, "", ""),
				piAufruf("anthropic/claude-opus-5-5", "", cost, "", "")),
			env:      map[string]string{"GEWERK_BUDGET_USD": "0.006"},
			wantCode: engine.CodeBudgetExhausted,
			wantMsg:  "0.006000",
		},
		{
			name:     "fehlende Cost bei gesetztem Budget verweigert",
			stream:   piStrom(piAufruf("anthropic/claude-opus-5-5", "", "", "", "")),
			env:      map[string]string{"GEWERK_BUDGET_USD": "1.0"},
			wantCode: engine.CodeAdvanceDenied,
			wantMsg:  "nicht prüfbar",
		},
		{
			name: "fehlende Cost bei nur einem von zwei Aufrufen verweigert",
			stream: piStrom(
				piAufruf("anthropic/claude-opus-5-5", "", cost, "", ""),
				piAufruf("anthropic/claude-opus-5-5", "", "", "", "")),
			env:      map[string]string{"GEWERK_BUDGET_USD": "1.0"},
			wantCode: engine.CodeAdvanceDenied,
			wantMsg:  "nicht prüfbar",
		},
		{
			name:   "ohne Budget keine Cost-Pflicht",
			stream: piStrom(piAufruf("anthropic/claude-opus-5-5", "", "", "", "")),
			env:    map[string]string{},
		},
		{
			name:     "unparsebares Budget verweigert",
			stream:   piStrom(piAufruf("anthropic/claude-opus-5-5", "", cost, "", "")),
			env:      map[string]string{"GEWERK_BUDGET_USD": "viel"},
			wantCode: engine.CodeAdvanceDenied,
			wantMsg:  "kein positiver Betrag",
		},
		{
			name:     "Budget null verweigert",
			stream:   piStrom(piAufruf("anthropic/claude-opus-5-5", "", cost, "", "")),
			env:      map[string]string{"GEWERK_BUDGET_USD": "0"},
			wantCode: engine.CodeAdvanceDenied,
			wantMsg:  "kein positiver Betrag",
		},
		{
			name:   "Summe aus den Klassen, wenn der Provider keine Total nennt",
			stream: piStrom(piAufruf("anthropic/claude-opus-5-5", "", `{"input":0.001,"output":0.002}`, "", "")),
			env:    map[string]string{"GEWERK_BUDGET_USD": "1.0"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := advanceCheckFrom(strings.NewReader(tc.stream), testEnv(tc.env))
			if tc.wantCode == "" {
				if err != nil {
					t.Fatalf("Advance verweigert, obwohl erlaubt: %v", err)
				}
				if got.Calls == 0 {
					t.Fatal("Ergebnis ohne Aufrufe")
				}
				return
			}
			if err == nil {
				t.Fatalf("Advance erlaubt, obwohl %s erwartet war", tc.wantCode)
			}
			var e *engine.Error
			if !errors.As(err, &e) {
				t.Fatalf("kein engine.Error: %v", err)
			}
			if e.Code != tc.wantCode {
				t.Errorf("Code = %q, erwartet %q (%v)", e.Code, tc.wantCode, e.Message)
			}
			if !strings.Contains(e.Message, tc.wantMsg) {
				t.Errorf("Meldung %q ohne %q", e.Message, tc.wantMsg)
			}
		})
	}
}

// TestAdvanceCheckErgebnis prüft, was ein bestandener Lauf an Zahlen
// zurückmeldet — Runner und Mensch sollen sehen, worauf die Erlaubnis
// beruhte.
func TestAdvanceCheckErgebnis(t *testing.T) {
	cost := `{"input":0.001,"output":0.002,"total":0.003}`
	stream := piStrom(
		piAufruf("anthropic/claude-opus-5-5", "", cost, "", ""),
		piAufruf("anthropic/claude-opus-5-5", "", cost, "", ""),
	)
	got, err := advanceCheckFrom(strings.NewReader(stream), testEnv(map[string]string{
		"GEWERK_MODEL":      "anthropic/claude-opus-5-5",
		"GEWERK_BUDGET_USD": "1.0",
	}))
	if err != nil {
		t.Fatalf("Advance verweigert: %v", err)
	}
	if got.Calls != 2 {
		t.Errorf("Calls = %d, erwartet 2", got.Calls)
	}
	if got.Model != "anthropic/claude-opus-5-5" {
		t.Errorf("Model = %q", got.Model)
	}
	if got.SpentUSD != 0.006 || got.BudgetUSD != 1.0 {
		t.Errorf("Spent/Budget = %v/%v, erwartet 0.006/1.0", got.SpentUSD, got.BudgetUSD)
	}
	if !strings.Contains(advanceCheckHuman(got), "advance erlaubt") {
		t.Error("Menschenform ohne Bestätigung")
	}
}
