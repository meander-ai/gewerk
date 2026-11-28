package runner

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/meander-ai/gewerk/internal/usage"
)

// ParsePi liest Pis JSON-Ereignisstrom (`pi --mode json`) und macht daraus
// einen Nutzungsbericht.
//
// Das ist die eine Stelle im Programm, die etwas über Pi weiß. §7 verlangt den
// Adapter, und ihn hier zu bündeln hält den Rest anbieterfrei: das
// Runner-Protokoll selbst kennt weder Pi noch sonst einen Agenten.
//
// §7 schreibt außerdem vor, Nutzungsdaten "zur Laufzeit selbst emittieren,
// nicht aus Sessions rekonstruieren — sonst fehlt die Task-Zuordnung". Genau
// das passiert hier: gelesen wird der Strom des Laufs, den wir selbst gestartet
// haben, und die Zuordnung kommt vom Aufrufer.
func ParsePi(r io.Reader, task string) (usage.Report, error) {
	var rep usage.Report
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)

	var compactionOpen bool
	for line := 1; sc.Scan(); line++ {
		raw := strings.TrimSpace(sc.Text())
		if raw == "" || !strings.HasPrefix(raw, "{") {
			continue
		}
		var ev piEvent
		if err := json.Unmarshal([]byte(raw), &ev); err != nil {
			// Eine unlesbare Zeile im Strom ist kein Grund, den ganzen
			// Bericht zu verwerfen — der Lauf hat stattgefunden.
			continue
		}
		switch ev.Type {
		case "message_end":
			// Eine abgeschlossene Assistant-Nachricht ist genau ein
			// Provider-Aufruf und trägt ihre eigene Nutzung. Das kumulative
			// `usage` an `message_update` wird bewusst nicht genommen: es
			// würde sich über die Nachrichten aufaddieren.
			m := ev.Message
			if m == nil || m.Role != "assistant" {
				continue
			}
			// Pi endet mit Exitcode 0, auch wenn der Modellaufruf scheitert —
			// aus Pis Sicht lief alles. Der Fehler steht in der Nachricht.
			// Ihn zu übergehen hieße, einen gescheiterten Lauf als gelungen
			// mit null Verbrauch zu verbuchen.
			if m.StopReason == "error" {
				msg := strings.TrimSpace(m.ErrorMessage)
				if msg == "" {
					msg = "Modellaufruf gescheitert, ohne Angabe"
				}
				rep.Errors = append(rep.Errors, msg)
			}
			rep.Usage = append(rep.Usage, usage.Record{
				Model:    pick(m.ResponseModel, m.Model),
				Provider: m.Provider,
				// Die Klassen einzeln, wie §4.5 verlangt. Pi dokumentiert
				// reasoning als Teilmenge von output und cacheWrite1h als
				// Teilmenge von cacheWrite — sie werden deshalb nicht
				// addiert, sondern nebeneinander geführt.
				Input:        m.Usage.Input,
				Output:       m.Usage.Output,
				CacheRead:    m.Usage.CacheRead,
				CacheWrite:   m.Usage.CacheWrite,
				CacheWrite1h: m.Usage.CacheWrite1h,
				Reasoning:    m.Usage.Reasoning,
				Tasks:        []string{task},
				// Der gemeldete Betrag als Gegenprobe, nie als Ersatz für
				// die Token. Aus ihm rechnet `pricing learn` später Sätze
				// zurück — Pi liefert die Aufteilung je Klasse, und damit
				// ist jede Klasse einzeln erschließbar.
				Cost: piCost(m.Usage.Cost),
			})
		case "compaction_start":
			compactionOpen = true
		case "compaction_end":
			if compactionOpen {
				// §4.5: Compaction bekommt einen eigenen Ereignistyp mit
				// Relation nur zum Lauf. Die Aufgabe erfährt nichts davon,
				// sonst verzerrt Kontext-Management ihre Kosten.
				rep.Compactions = append(rep.Compactions, usage.Compaction{})
				compactionOpen = false
			}
		}
	}
	if err := sc.Err(); err != nil {
		return rep, fmt.Errorf("pi-strom lesen: %w", err)
	}
	return rep, nil
}

func pick(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// piEvent ist der Ausschnitt von Pis Ereignissen, den dieser Adapter braucht.
type piEvent struct {
	Type    string     `json:"type"`
	Message *piMessage `json:"message,omitempty"`
}

type piMessage struct {
	Role          string  `json:"role"`
	Provider      string  `json:"provider"`
	Model         string  `json:"model"`
	ResponseModel string  `json:"responseModel"`
	Usage         piUsage `json:"usage"`
	StopReason    string  `json:"stopReason"`
	ErrorMessage  string  `json:"errorMessage"`
}

// piUsage spiegelt @earendil-works/pi-ai `Usage`.
func piCost(c *piCostBreakdown) *usage.Cost {
	if c == nil {
		return nil
	}
	out := &usage.Cost{
		Currency:   "USD",
		Input:      usage.Micros(c.Input),
		Output:     usage.Micros(c.Output),
		CacheRead:  usage.Micros(c.CacheRead),
		CacheWrite: usage.Micros(c.CacheWrite),
		Total:      usage.Micros(c.Total),
	}
	if out.Total == 0 && out.Input == 0 && out.Output == 0 && out.CacheRead == 0 && out.CacheWrite == 0 {
		return nil
	}
	return out
}

type piCostBreakdown struct {
	Input      float64 `json:"input"`
	Output     float64 `json:"output"`
	CacheRead  float64 `json:"cacheRead"`
	CacheWrite float64 `json:"cacheWrite"`
	Total      float64 `json:"total"`
}

type piUsage struct {
	Input        int              `json:"input"`
	Output       int              `json:"output"`
	CacheRead    int              `json:"cacheRead"`
	CacheWrite   int              `json:"cacheWrite"`
	CacheWrite1h int              `json:"cacheWrite1h"`
	Reasoning    int              `json:"reasoning"`
	Cost         *piCostBreakdown `json:"cost"`
}
