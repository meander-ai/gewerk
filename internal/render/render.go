// Package render baut den Kontext eines Laufs.
//
// HANDOVER.md §2, Invariante 4: "Kontext-Rendering ist eine reine Funktion:
// render(task, state, role, kb). Gleiche Eingabe → byte-identischer Prompt.
// Keine Suche, keine LLM-Aufrufe, keine Zeitabhängigkeit im Rendering."
//
// Deshalb liest dieses Paket keine Dateien, kennt keine Uhr und fragt kein
// Event-Log. Alles, was von außen kommt, steht bereits in Input — das Sammeln
// erledigt der Aufrufer. Nur so lässt sich die Zusage aus §8/M2 mit
// Golden-Files prüfen, ohne dafür ein Verzeichnis auf der Platte zu brauchen.
package render

import (
	"fmt"
	"strings"
)

// TokenDivisor schätzt Token aus Zeichen.
//
// Ausdrücklich eine Schätzung für die Budgetplanung, kein Tokenizer. §4.5
// verlangt für Nutzungsdaten "Token sind Fakten" — das hier ist eine andere
// Zahl und wird deshalb auch anders dargestellt, nämlich mit vorangestellter
// Tilde.
const TokenDivisor = 4

// EstimateTokens schätzt den Umfang eines Textes.
func EstimateTokens(s string) int { return (len([]rune(s)) + TokenDivisor - 1) / TokenDivisor }

// Doc ist ein bereits gelesenes Dokument.
type Doc struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// Section ist ein Abschnitt der Task-Datei (§4.8).
type Section struct {
	Name string `json:"name"`
	Body string `json:"body"`
}

// Task ist die Aufgabe, so weit der Renderer sie braucht.
type Task struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Sections []Section `json:"sections"`
}

// Workflow ist das, was §4.7 unter `workflow()` versteht: Zustände, erlaubte
// Übergänge, Definition of Done.
type Workflow struct {
	States      []string `json:"states"`
	Current     string   `json:"current"`
	AllowedNext []string `json:"allowed_next"`
	Gates       []string `json:"gates,omitempty"`
}

// Rejection ist die letzte Rückweisung, falls die Aufgabe aus einer späteren
// Spalte zurückkam (§4.7: `lastRejection()`).
type Rejection struct {
	From string `json:"from"`
	To   string `json:"to"`
	Note string `json:"note,omitempty"`
}

// Layer ist ein aufgelöster Baustein. Type entspricht den Typen aus §4.7; die
// jeweils passenden Felder sind gefüllt, die übrigen leer.
type Layer struct {
	Type      string     `json:"type"`
	Docs      []Doc      `json:"docs,omitempty"`
	Sections  []string   `json:"sections,omitempty"`
	Rejection *Rejection `json:"rejection,omitempty"`
}

// Input ist die vollständige Eingabe. Was hier nicht steht, kann das Ergebnis
// nicht beeinflussen.
type Input struct {
	Role     string   `json:"role"`
	Task     Task     `json:"task"`
	Workflow Workflow `json:"workflow"`
	Layers   []Layer  `json:"layers"`
}

// Block ist ein gerenderter Abschnitt des Kontexts.
//
// Die Blockliste ist die stabile Schnittstelle, nicht der Markdown-Text. §9
// lässt offen, ob am Ende ein Markdown-Block oder eine strukturierte
// Message-Liste steht; beides ist eine Serialisierung dieser Liste. Siehe
// docs/adr/0005.
type Block struct {
	// Kind ist der Layer-Typ, aus dem der Block entstand.
	Kind string `json:"kind"`
	// Stable markiert Blöcke, die über Läufe hinweg gleich bleiben. §4.7:
	// "Layer-Reihenfolge ist stabil → flüchtig ... identisches Präfix über
	// viele Läufe lässt den Prompt-Cache greifen."
	Stable bool   `json:"stable"`
	Title  string `json:"title"`
	Body   string `json:"body"`
}

// Tokens schätzt den Umfang eines Blocks.
func (b Block) Tokens() int { return EstimateTokens(b.Title) + EstimateTokens(b.Body) }

// stableKinds sind die Layer, deren Inhalt nicht von der einzelnen Aufgabe
// abhängt und die deshalb das cachefähige Präfix bilden.
var stableKinds = map[string]bool{
	"kb":            true,
	"workflow":      true,
	"roleBrief":     true,
	KindBoardBrief:  true,
	KindGewerkBrief: true,
	KindStateBrief:  true,
}

// Die Blockarten der Kaskade (ADR 0017). Sie stehen vor den Layern der Rolle
// und sind alle stabil: was ein Board, ein Gewerk oder eine Spalte sagt,
// ändert sich seltener als eine Aufgabe.
const (
	KindBoardBrief  = "boardBrief"
	KindGewerkBrief = "gewerkBrief"
	KindStateBrief  = "stateBrief"
)

// Blocks baut die Blockliste. Reine Funktion.

func Blocks(in Input) []Block {
	var out []Block
	// Ein Dokument, das schon in einem früheren Layer steht, wird nicht
	// wiederholt. Früher gewinnt: die frühen Layer sind die stabilen, und ein
	// Dokument dort zu halten hält das cachefähige Präfix größer.
	seen := map[string]bool{}

	for _, l := range in.Layers {
		switch l.Type {
		case "kb", "roleBrief", "taskRefs", "taskArtifacts", KindBoardBrief, KindGewerkBrief, KindStateBrief:
			for _, d := range l.Docs {
				if seen[d.Path] {
					continue
				}
				seen[d.Path] = true
				out = append(out, Block{
					Kind:   l.Type,
					Stable: stableKinds[l.Type],
					Title:  d.Path,
					Body:   strings.TrimRight(d.Content, "\n"),
				})
			}
		case "workflow":
			out = append(out, Block{
				Kind: l.Type, Stable: true,
				Title: "Workflow", Body: workflowBody(in.Workflow),
			})
		case "taskSections":
			for _, name := range l.Sections {
				body, ok := sectionBody(in.Task, name)
				if !ok {
					// Ein angeforderter, aber noch nicht geschriebener
					// Abschnitt wird als leer ausgewiesen statt weggelassen.
					// Der Agent soll sehen, dass er ihn füllen soll — §4.8
					// lässt die Datei abschnittsweise wachsen.
					body = "(noch nicht geschrieben)"
				}
				out = append(out, Block{
					Kind: l.Type, Title: name, Body: body,
				})
			}
		case "lastRejection":
			if l.Rejection == nil {
				continue
			}
			out = append(out, Block{
				Kind: l.Type, Title: "Letzte Rückweisung",
				Body: rejectionBody(*l.Rejection),
			})
		}
	}
	return out
}

func sectionBody(t Task, name string) (string, bool) {
	for _, s := range t.Sections {
		if s.Name == name {
			body := strings.TrimSpace(s.Body)
			return body, body != ""
		}
	}
	return "", false
}

func workflowBody(w Workflow) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Spalten: %s\n", strings.Join(w.States, " -> "))
	fmt.Fprintf(&b, "Aktuelle Spalte: %s\n", w.Current)
	if len(w.AllowedNext) > 0 {
		fmt.Fprintf(&b, "Erlaubte nächste Spalten: %s\n", strings.Join(w.AllowedNext, ", "))
	} else {
		b.WriteString("Erlaubte nächste Spalten: keine\n")
	}
	if len(w.Gates) > 0 {
		fmt.Fprintf(&b, "Bedingungen für den Übergang: %s\n", strings.Join(w.Gates, ", "))
	}
	return strings.TrimRight(b.String(), "\n")
}

func rejectionBody(r Rejection) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Zurückgesetzt von %s nach %s.", r.From, r.To)
	if r.Note != "" {
		fmt.Fprintf(&b, "\nBegründung: %s", r.Note)
	}
	return b.String()
}

// Markdown serialisiert die Blöcke.
//
// Eine von mehreren möglichen Serialisierungen — siehe Block und
// docs/adr/0005. Die Reihenfolge stammt aus den Blöcken, es wird hier nichts
// umsortiert.
func Markdown(in Input) string {
	blocks := Blocks(in)
	var b strings.Builder

	// Der Kopf gehört zum stabilen Präfix: er hängt nur an der Rolle.
	fmt.Fprintf(&b, "# Rolle: %s\n", in.Role)

	lastKind := ""
	for _, blk := range blocks {
		if blk.Kind != lastKind {
			fmt.Fprintf(&b, "\n## %s\n", kindHeading(blk.Kind))
			lastKind = blk.Kind
		}
		if titledItems(blk.Kind) {
			fmt.Fprintf(&b, "\n### %s\n", blk.Title)
		}
		fmt.Fprintf(&b, "\n%s\n", blk.Body)
	}

	// Die Aufgabenkennung steht am Ende, nicht am Anfang: sie ist der
	// flüchtigste Teil und würde vorn das cachefähige Präfix zerschlagen.
	fmt.Fprintf(&b, "\n## Auftrag\n\nAufgabe %s — %s\n", in.Task.ID, in.Task.Title)
	return b.String()
}

// titledItems sagt, ob ein Layer aus mehreren benannten Einzelstücken besteht
// (jedes bekommt eine eigene Überschrift) oder aus genau einem Abschnitt (die
// Überschrift des Layers genügt, eine zweite wäre eine Doppelung).
func titledItems(kind string) bool {
	switch kind {
	case "workflow", "lastRejection":
		return false
	}
	return true
}

func kindHeading(kind string) string {
	switch kind {
	case KindBoardBrief:
		return "Das Projekt"
	case KindGewerkBrief:
		return "Das Gewerk"
	case KindStateBrief:
		return "In dieser Spalte"
	case "kb":
		return "Wissensbasis"
	case "roleBrief":
		return "Rollenbeschreibung"
	case "workflow":
		return "Workflow"
	case "taskSections":
		return "Aufgabe"
	case "taskRefs":
		return "Verweise aus der Aufgabe"
	case "lastRejection":
		return "Rückweisung"
	case "taskArtifacts":
		return "Ergebnisse früherer Läufe"
	}
	return kind
}

// StablePrefix liefert die Länge des cachefähigen Präfixes in Blöcken — die
// Anzahl führender Blöcke, die nicht von der einzelnen Aufgabe abhängen.
//
// §4.7 nennt das den "größten einzelnen Kostenhebel im System". Sichtbar zu
// machen, wie groß es tatsächlich ist, gehört deshalb zur Ausgabe von
// `context --explain`.
func StablePrefix(blocks []Block) int {
	n := 0
	for _, b := range blocks {
		if !b.Stable {
			break
		}
		n++
	}
	return n
}
