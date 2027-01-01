// Package prompt enthält die anbieterneutralen Bausteine des Runner-Transports.
//
// Die Message-Liste ist eine Serialisierung des gerenderten Kontexts, kein
// Provider-Format. Das Paket kennt deshalb weder Renderer noch Runner oder ein
// bestimmtes Modell; es legt nur die gemeinsame Struktur und ihre deterministische
// JSON-Form fest (ADR 0032 und ADR 0033).
package prompt

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Die Kontextformate des Runner-Protokolls. Ein leerer Wert bedeutet Markdown
// und hält alte Requests und Configs kompatibel.
const (
	FormatMarkdown = "markdown"
	FormatMessages = "messages"
)

// ValidFormat sagt, ob ein Kontextformat vom Protokoll verstanden wird.
func ValidFormat(format string) bool {
	switch format {
	case "", FormatMarkdown, FormatMessages:
		return true
	default:
		return false
	}
}

// MarshalContext serialisiert eine Request- oder View-Struktur mit dem
// formatabhängigen context-Feld. Der Aufrufer übergibt einen Alias ohne eigene
// MarshalJSON-Methode, damit die vorhandene Feldreihenfolge erhalten bleibt.
// Markdown behält auch `"context":""`; Messages lässt das leere Feld weg.
func MarshalContext(v any, format string) ([]byte, error) {
	if !ValidFormat(format) {
		return nil, fmt.Errorf("unbekanntes context_format %q", format)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	if format != FormatMessages {
		return raw, nil
	}
	needle := []byte(`"context":""`)
	at := bytes.Index(raw, needle)
	if at < 0 {
		return nil, fmt.Errorf("leeres context-Feld im Messages-JSON nicht gefunden")
	}
	start, end := at, at+len(needle)
	if end < len(raw) && raw[end] == ',' {
		end++
	} else if start > 0 && raw[start-1] == ',' {
		start--
	}
	return append(raw[:start], raw[end:]...), nil
}

// Message ist ein Eintrag der Message-Listen-Serialisierung — die zweite
// Serialisierung der Blockliste neben Markdown (docs/adr/0005,
// docs/adr/0032-message-liste-als-zweite-serialisierung.md).
//
// Die Struktur enthält bewusst keine Maps: encoding/json schreibt Structs in
// Deklarationsreihenfolge, die Feldreihenfolge ist damit Teil der
// Schnittstelle und die JSON-Ausgabe deterministisch (Invariante 4:
// gleiche Eingabe → byte-identische Ausgabe).
type Message struct {
	// Role ist "system" für das stabile Präfix und "user" für alles
	// Flüchtige — die Rollenabbildung aus ADR 0032.
	Role string `json:"role"`
	// Content ist der Text: bei Block-Messages der Body des Blocks, sonst
	// der Kopf (Rolle) bzw. der Auftrag (Task-ID und Titel).
	Content string `json:"content"`
	// Kind benennt die Herkunft: den Layer-Typ des Blocks, dazu KindRole
	// (Kopf) und KindAuftrag (Schluss).
	Kind string `json:"kind"`
	// Title ist der Titel des Blocks. Kopf und Auftrag haben keinen, das
	// Feld entfällt dann in der JSON-Ausgabe.
	Title string `json:"title,omitempty"`
	// Stable markiert das cachefähige Präfix. Es erscheint in der
	// JSON-Ausgabe nur, wo es true ist; die Rolle trägt dieselbe
	// Information für jede Message.
	Stable bool `json:"stable,omitempty"`
}

// Rollen und Kinds der Message-Liste.
const (
	RoleSystem = "system"
	RoleUser   = "user"

	// KindRole ist der einleitende Eintrag für die Rolle, KindAuftrag der
	// abschließende Eintrag für den Auftrag.
	KindRole    = "role"
	KindAuftrag = "auftrag"
)

// JSON serialisiert eine Message-Liste als eingerücktes JSON. Deterministisch:
// feste Feldreihenfolge, keine Maps, und wie der Envelope der CLI ohne
// HTML-Escaping, damit "->" lesbar bleibt.
func JSON(messages []Message) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	// Die Struktur stammt aus unserem eigenen Code; ein
	// Serialisierungsfehler wäre ein Programmfehler und darf nicht still
	// verschwinden.
	if err := enc.Encode(messages); err != nil {
		panic(fmt.Sprintf("messages nicht serialisierbar: %v", err))
	}
	return b.String()
}
