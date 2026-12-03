// Package transcript beschreibt den Verlauf eines Agentenlaufs (Nachrichten,
// Denken, Werkzeugaufrufe und -ergebnisse) in einem anbieterneutralen Format:
// eine JSON-Zeile je Eintrag (JSONL). Runner schreiben es, die Oberfläche liest es.
package transcript

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"unicode/utf8"
)

// Art eines Eintrags.
const (
	KindMessage           = "message" // Role: system | user | assistant
	KindThinking          = "thinking"
	KindToolCall          = "tool_call"
	KindToolResult        = "tool_result"
	KindQuestion          = "question"           // Schritt 2; hier nur lesbar
	KindPermissionRequest = "permission_request" // Schritt 2; hier nur lesbar
)

// MaxText begrenzt Text je Eintrag; darüber wird gekürzt.
const MaxText = 64 << 10

// Entry ist eine Zeile des Verlaufs. Felder, die zur Art nicht passen, bleiben leer.
type Entry struct {
	Kind      string          `json:"kind"`
	Role      string          `json:"role,omitempty"`
	Text      string          `json:"text,omitempty"`
	Truncated bool            `json:"truncated,omitempty"`
	Tool      string          `json:"tool,omitempty"`
	CallID    string          `json:"call_id,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	Error     bool            `json:"error,omitempty"`
	Model     string          `json:"model,omitempty"`
	Provider  string          `json:"provider,omitempty"`
	API       string          `json:"api,omitempty"`
	At        string          `json:"at,omitempty"` // RFC 3339, falls der Runner es kennt
}

// Write schreibt je Eintrag eine JSON-Zeile. Text über MaxText wird gekürzt
// (an einer Zeichengrenze, damit kein halbes UTF-8-Zeichen entsteht) und
// mit Truncated markiert; ebenso ein Input über MaxText. Die Einträge des Aufrufers bleiben unverändert.
func Write(w io.Writer, es []Entry) error {
	enc := json.NewEncoder(w)
	// `<`, `>` und `&` bleiben lesbar: der Verlauf ist keine HTML-Ausgabe.
	enc.SetEscapeHTML(false)
	for _, e := range es {
		if len(e.Text) > MaxText {
			e.Text = e.Text[:cutAt(e.Text, MaxText)]
			e.Truncated = true
		}
		// Ein riesiger Input (etwa ein ganzer Dateiinhalt als Werkzeug-
		// argument) wird wie Text gekürzt. Abgeschnittenes JSON wäre keins
		// mehr; deshalb steht danach ein JSON-String mit dem Anfang darin.
		if len(e.Input) > MaxText {
			head := string(e.Input[:cutAt(string(e.Input), MaxText)])
			raw, err := json.Marshal(head)
			if err != nil {
				return err
			}
			e.Input = raw
			e.Truncated = true
		}
		if err := enc.Encode(e); err != nil {
			return err
		}
	}
	return nil
}

// cutAt gibt die größte Schnittstelle bis max zurück, die auf einer
// Zeichengrenze liegt.
func cutAt(s string, max int) int {
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return cut
}

// Read liest einen Verlauf. Unlesbare Zeilen (etwa eine halb geschriebene
// letzte Zeile eines noch laufenden Runs) werden übersprungen und gezählt.
func Read(r io.Reader) (es []Entry, skipped int, err error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var e Entry
		if json.Unmarshal(line, &e) != nil || e.Kind == "" {
			skipped++
			continue
		}
		es = append(es, e)
	}
	return es, skipped, sc.Err()
}

// ReadFile liest einen Verlauf aus einer Datei. Fehlt sie, kommt
// os.ErrNotExist durch (errors.Is).
func ReadFile(path string) ([]Entry, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	return Read(f)
}
