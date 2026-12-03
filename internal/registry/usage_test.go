package registry

import (
	"bytes"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/transcript"
	"github.com/meander-ai/gewerk/internal/usage"
)

const usageStream = `{"type":"message_end","message":{"role":"user","content":"hallo"}}
{"type":"message_end","message":{"role":"assistant","model":"m","content":[{"type":"text","text":"ok"}],"usage":{"input":3,"output":1},"stopReason":"end_turn"}}
`

func TestUsageSchreibtVerlauf(t *testing.T) {
	path := filepath.Join(t.TempDir(), "transcript.jsonl")
	var errw bytes.Buffer
	val, err := usageFrom(strings.NewReader(usageStream), &errw, Args{"from": "pi", "task": "1", "transcript": path})
	if err != nil {
		t.Fatal(err)
	}
	if rep := val.(usage.Report); len(rep.Usage) != 1 || rep.Usage[0].Input != 3 {
		t.Fatalf("%+v", rep)
	}
	es, _, err := transcript.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	kinds := []string{}
	for _, e := range es {
		kinds = append(kinds, e.Kind+"/"+e.Role)
	}
	if want := []string{"message/user", "message/assistant"}; !reflect.DeepEqual(kinds, want) {
		t.Fatalf("%v", kinds)
	}
	if errw.Len() != 0 {
		t.Fatalf("stderr: %s", errw.String())
	}
}

// Token sind Tatsachen; ein nicht schreibbarer Verlauf darf den Bericht nicht kosten.
func TestUsageVerlaufFehlerKostetKeinenBericht(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fehlt", "transcript.jsonl")
	var errw bytes.Buffer
	val, err := usageFrom(strings.NewReader(usageStream), &errw, Args{"from": "pi", "task": "1", "transcript": path})
	if err != nil {
		t.Fatalf("Fehler trotz Bericht: %v", err)
	}
	if rep := val.(usage.Report); len(rep.Usage) != 1 {
		t.Fatalf("%+v", rep)
	}
	if !strings.Contains(errw.String(), "warnung: verlauf nicht geschrieben") {
		t.Fatalf("stderr: %q", errw.String())
	}
}
