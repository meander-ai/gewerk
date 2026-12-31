package render

import (
	"encoding/json"
	"fmt"
	"strings"
)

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

// Messages serialisiert dieselbe Blockliste wie Markdown als Message-Liste.
// Reine Funktion über Blocks(in): ein einleitender stabiler System-Eintrag
// für die Rolle, danach genau eine Message pro Block in unveränderter
// Reihenfolge (stabile Blöcke werden system, flüchtige user) und ein
// flüchtiger User-Eintrag für den Auftrag am Ende. Es wird nichts
// umsortiert, zusammengefasst oder doppelt ausgegeben; das stabile Präfix
// der Blöcke bleibt ein zusammenhängendes führendes System-Präfix.
func Messages(in Input) []Message {
	blocks := Blocks(in)
	out := make([]Message, 0, len(blocks)+2)

	// Der Kopf gehört zum stabilen Präfix: er hängt nur an der Rolle.
	out = append(out, Message{
		Role: RoleSystem, Kind: KindRole, Stable: true,
		Content: fmt.Sprintf("Rolle: %s", in.Role),
	})

	for _, blk := range blocks {
		m := Message{
			Role: RoleUser, Content: blk.Body, Kind: blk.Kind, Title: blk.Title,
		}
		if blk.Stable {
			m.Role = RoleSystem
			m.Stable = true
		}
		out = append(out, m)
	}

	// Die Aufgabenkennung steht am Ende, nicht am Anfang — wie in Markdown
	// ist sie der flüchtigste Teil und würde vorn das cachefähige Präfix
	// zerschlagen.
	out = append(out, Message{
		Role: RoleUser, Kind: KindAuftrag,
		Content: fmt.Sprintf("Aufgabe %s — %s", in.Task.ID, in.Task.Title),
	})
	return out
}

// MessagesJSON serialisiert eine Message-Liste als eingerücktes JSON — die
// Human-Ausgabe von `context --format messages`. Deterministisch: feste
// Feldreihenfolge, keine Maps, und wie der Envelope der CLI ohne
// HTML-Escaping, damit "->" lesbar bleibt.
func MessagesJSON(messages []Message) string {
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
