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
