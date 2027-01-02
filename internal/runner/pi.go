package runner

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/meander-ai/gewerk/internal/transcript"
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
	rep, _, err := ParsePiAll(r, task)
	return rep, err
}

// ParsePiAll liest denselben Strom und liefert zusätzlich den Verlauf des
// Laufs im anbieterneutralen Format (package transcript).
//
// Der Verlauf entsteht nur aus `message_end`. Die `tool_execution_*`-Ereignisse
// sagen dasselbe noch einmal und würden jeden Werkzeugaufruf doppeln.
func ParsePiAll(r io.Reader, task string) (usage.Report, []transcript.Entry, error) {
	var rep usage.Report
	var entries []transcript.Entry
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
			// Bericht zu verwerfen — der Lauf hat stattgefunden. War die
			// Zeile aber als message_end deklariert, stecken in ihr echte
			// Token, die wir nicht lesen konnten (etwa Token als Kommazahl
			// oder Cost als nackte Zahl): still fallen zu lassen würde den
			// Bericht unterzählen. Sichtbar machen statt verwerfen —
			// „unbekannt ist nicht null" (§4.5).
			var head struct {
				Type string `json:"type"`
			}
			if json.Unmarshal([]byte(raw), &head) == nil && head.Type == "message_end" {
				rep.Unparsed = append(rep.Unparsed, fmt.Sprintf("zeile %d: %v", line, err))
			}
			continue
		}
		switch ev.Type {
		case "message_end":
			// Eine abgeschlossene Assistant-Nachricht ist genau ein
			// Provider-Aufruf und trägt ihre eigene Nutzung. Das kumulative
			// `usage` an `message_update` wird bewusst nicht genommen: es
			// würde sich über die Nachrichten aufaddieren.
			m := ev.Message
			if m == nil {
				// Deklariert, aber ohne Nachricht: auch das ist ein
				// Ereignis, dessen Token nicht gezählt werden können.
				rep.Unparsed = append(rep.Unparsed, fmt.Sprintf("zeile %d: message_end ohne message", line))
				continue
			}
			entries = append(entries, m.entries()...)
			if m.Role != "assistant" {
				continue
			}
			if m.StopReason == "error" {
				// Der Fehler gehört auch in den Verlauf, sonst fehlt er dort,
				// wo man den Lauf nachliest.
				entries = append(entries, transcript.Entry{
					Kind: transcript.KindMessage, Role: "assistant", Error: true,
					Text:  pick(strings.TrimSpace(m.ErrorMessage), "Modellaufruf gescheitert, ohne Angabe"),
					Model: pick(m.ResponseModel, m.Model), Provider: m.Provider, API: m.API,
					At: m.at(),
				})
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
			if m.Usage == nil {
				// Deklariert ohne usage-Angabe: Die Token dieses Aufrufs
				// sind unbekannt. Als Datensatz mit lauter Nullen zu buchen
				// würde „unbekannt" als null verrechnen — die Sprint- und
				// Run-Kosten zeigten dann 0,0000 trotz Verbrauch. Sichtbar
				// machen statt null rechnen (§4.5).
				rep.Unparsed = append(rep.Unparsed, fmt.Sprintf("zeile %d: message_end ohne usage", line))
				continue
			}
			rep.Usage = append(rep.Usage, usage.Record{
				Model:    pick(m.ResponseModel, m.Model),
				Provider: m.Provider,
				API:      m.API,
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
		return rep, entries, fmt.Errorf("pi-strom lesen: %w", err)
	}
	return rep, entries, nil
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
	API           string  `json:"api"`
	Model         string  `json:"model"`
	ResponseModel string  `json:"responseModel"`
	Usage         *piUsage `json:"usage"`
	StopReason    string  `json:"stopReason"`
	ErrorMessage  string  `json:"errorMessage"`

	// Für den Verlauf. `content` ist bei Nutzernachrichten ein String oder
	// ein Array von Teilen, sonst immer ein Array — daher roh.
	Content    json.RawMessage `json:"content"`
	ToolCallID string          `json:"toolCallId"`
	ToolName   string          `json:"toolName"`
	IsError    bool            `json:"isError"`
	Timestamp  int64           `json:"timestamp"` // Millisekunden seit Epoche
}

// piPart ist ein Teil von `content`: Text, Denken, Bild oder Werkzeugaufruf.
type piPart struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Thinking  string          `json:"thinking"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// parts liest `content` als String (ein Textteil) oder als Array von Teilen.
func (m *piMessage) parts() []piPart {
	if len(m.Content) == 0 {
		return nil
	}
	var s string
	if json.Unmarshal(m.Content, &s) == nil {
		return []piPart{{Type: "text", Text: s}}
	}
	var ps []piPart
	if json.Unmarshal(m.Content, &ps) != nil {
		return nil
	}
	return ps
}

// at liefert den Zeitstempel als RFC 3339, leer wenn Pi keinen nannte.
func (m *piMessage) at() string {
	if m.Timestamp <= 0 {
		return ""
	}
	return time.UnixMilli(m.Timestamp).UTC().Format(time.RFC3339)
}

// entries übersetzt eine Pi-Nachricht in Verlaufseinträge.
func (m *piMessage) entries() []transcript.Entry {
	at := m.at()
	ps := m.parts()
	switch m.Role {
	case "user":
		return []transcript.Entry{{Kind: transcript.KindMessage, Role: "user", Text: joinText(ps), At: at}}
	case "toolResult":
		return []transcript.Entry{{
			Kind: transcript.KindToolResult, Tool: m.ToolName, CallID: m.ToolCallID,
			Text: joinText(ps), Error: m.IsError, At: at,
		}}
	case "assistant":
		var out []transcript.Entry
		for _, p := range ps {
			e := transcript.Entry{
				Model: pick(m.ResponseModel, m.Model), Provider: m.Provider, API: m.API, At: at,
			}
			switch p.Type {
			case "text":
				e.Kind, e.Role, e.Text = transcript.KindMessage, "assistant", p.Text
			case "thinking":
				e.Kind, e.Text = transcript.KindThinking, p.Thinking
			case "toolCall":
				e.Kind, e.Tool, e.CallID, e.Input = transcript.KindToolCall, p.Name, p.ID, p.Arguments
			default:
				continue
			}
			out = append(out, e)
		}
		return out
	}
	return nil
}

// joinText verbindet die Textteile; Bilder haben im Verlauf keinen Platz.
func joinText(ps []piPart) string {
	var texts []string
	for _, p := range ps {
		if p.Type == "text" {
			texts = append(texts, p.Text)
		}
	}
	return strings.Join(texts, "\n")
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
