package render

import (
	"fmt"

	"github.com/meander-ai/gewerk/internal/prompt"
)

// Message ist der anbieterneutrale Eintrag der Message-Listen-Serialisierung.
// Der Alias hält die bisherige render-Schnittstelle aus ADR 0032 bestehen;
// der Runner-Transport verwendet denselben Typ aus internal/prompt (ADR 0033).
type Message = prompt.Message

// Rollen und Kinds der Message-Liste.
const (
	RoleSystem = prompt.RoleSystem
	RoleUser   = prompt.RoleUser

	KindRole    = prompt.KindRole
	KindAuftrag = prompt.KindAuftrag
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
// Human-Ausgabe von `context --format messages`. Die gemeinsame
// Implementierung liegt im anbieterneutralen prompt-Paket (ADR 0033).
func MessagesJSON(messages []Message) string {
	return prompt.JSON(messages)
}
