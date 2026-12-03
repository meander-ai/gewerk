package transcript

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestHinUndZurueck(t *testing.T) {
	in := []Entry{
		{Kind: KindMessage, Role: "user", Text: "Bitte Tests reparieren"},
		{Kind: KindToolCall, Tool: "read", CallID: "c1", Input: json.RawMessage(`{"path":"a.go"}`), Model: "m", Provider: "p", API: "anthropic-messages"},
		{Kind: KindToolResult, Tool: "read", CallID: "c1", Text: "blockiert", Error: true},
	}
	var b bytes.Buffer
	if err := Write(&b, in); err != nil {
		t.Fatal(err)
	}
	out, skipped, err := Read(&b)
	if err != nil || skipped != 0 {
		t.Fatal(err, skipped)
	}
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("%+v", out)
	}
}

func TestHalbeLetzteZeileWirdUebersprungen(t *testing.T) {
	src := `{"kind":"message","role":"assistant","text":"a"}` + "\n" + `{"kind":"mess`
	out, skipped, err := Read(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || skipped != 1 {
		t.Fatalf("%d einträge, %d übersprungen", len(out), skipped)
	}
}

func TestLangerTextWirdGekuerzt(t *testing.T) {
	var b bytes.Buffer
	_ = Write(&b, []Entry{{Kind: KindToolResult, Text: strings.Repeat("x", MaxText+10)}})
	out, _, _ := Read(&b)
	if len(out[0].Text) != MaxText || !out[0].Truncated {
		t.Fatalf("len %d truncated %v", len(out[0].Text), out[0].Truncated)
	}
}

func TestKuerzenZerreisstKeinZeichen(t *testing.T) {
	// "ä" belegt zwei Bytes; die Grenze fällt mitten hinein.
	text := strings.Repeat("x", MaxText-1) + "ä"
	var b bytes.Buffer
	_ = Write(&b, []Entry{{Kind: KindMessage, Text: text}})
	out, _, _ := Read(&b)
	if len(out[0].Text) != MaxText-1 || !out[0].Truncated {
		t.Fatalf("len %d truncated %v", len(out[0].Text), out[0].Truncated)
	}
}

func TestFehlendeDatei(t *testing.T) {
	_, _, err := ReadFile(filepath.Join(t.TempDir(), "nix.jsonl"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

// TestWriteKuerztGrossenInput: wie Text wird auch ein riesiger Input
// begrenzt, an einer Zeichengrenze, und HTML-Zeichen bleiben lesbar.
func TestWriteKuerztGrossenInput(t *testing.T) {
	big := `{"cmd":"` + strings.Repeat("ä", MaxText) + `"}`
	in := []Entry{
		{Kind: KindToolCall, Tool: "bash", Input: json.RawMessage(big)},
		{Kind: KindToolCall, Tool: "bash", Input: json.RawMessage(`{"a":"<b>&"}`)},
	}
	var b bytes.Buffer
	if err := Write(&b, in); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), `\u003c`) || !strings.Contains(b.String(), `<b>&`) {
		t.Errorf("HTML-Zeichen maskiert:\n%s", b.String()[b.Len()-80:])
	}
	out, skipped, err := Read(&b)
	if err != nil || skipped != 0 || len(out) != 2 {
		t.Fatalf("%v %d %d", err, skipped, len(out))
	}
	if !out[0].Truncated {
		t.Error("Truncated fehlt")
	}
	var s string
	if err := json.Unmarshal(out[0].Input, &s); err != nil {
		t.Fatalf("Input ist kein JSON-String: %v", err)
	}
	if len(s) > MaxText || !utf8.ValidString(s) || strings.ContainsRune(s, '�') {
		t.Errorf("Input: %d Bytes, gültig=%v", len(s), utf8.ValidString(s))
	}
	if out[1].Truncated || string(out[1].Input) != `{"a":"<b>&"}` {
		t.Errorf("kleiner Input verändert: %+v", out[1])
	}
	if len(in[0].Input) != len(big) {
		t.Error("Eintrag des Aufrufers verändert")
	}
}
