package registry

import (
	"fmt"
	"testing"
	"time"

	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/scaffold"
)

// BenchmarkProblems misst `problems` über ein Log mit 50 Aufgaben und 2000
// Läufen (je run_started, llm_request, run_finished; jeder zehnte scheitert).
func BenchmarkProblems(b *testing.B) {
	root := b.TempDir()
	if _, err := scaffold.Init(root); err != nil {
		b.Fatal(err)
	}
	p, err := engine.Open(root, time.Now)
	if err != nil {
		b.Fatal(err)
	}
	const aufgaben, laeufe = 50, 2000
	for i := 1; i <= aufgaben; i++ {
		if _, err := p.Create(fmt.Sprint(i), "Probe", engine.Human()); err != nil {
			b.Fatal(err)
		}
	}
	for i := 0; i < laeufe; i++ {
		task, run := fmt.Sprint(i%aufgaben+1), fmt.Sprintf("r%04d", i)
		rel := []event.Rel{{Object: event.RunObj(run), Qualifier: "subject"},
			{Object: event.TaskObj(task), Qualifier: "works_on"}}
		for _, ev := range []struct {
			typ   string
			attrs map[string]any
		}{
			{event.TypeRunStarted, map[string]any{"role": "dev", "state": "backlog", "runner": "probe",
				"actor": "human", "model_planned": "m-vorgesehen"}},
			{event.TypeLLMRequest, map[string]any{"model": "m-vorgesehen", "provider": "p", "api": "a",
				"input": 10, "output": 5}},
			{event.TypeRunFinished, map[string]any{"ok": i%10 != 0, "error": "kaputt"}},
		} {
			if _, err := p.Events.Append(ev.typ, ev.attrs, rel); err != nil {
				b.Fatal(err)
			}
		}
	}
	c := &Ctx{Root: root, Project: p, Actor: engine.Human(), Now: time.Now}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v, err := problems(c)
		if err != nil {
			b.Fatal(err)
		}
		if len(v.Problems) == 0 {
			b.Fatal("keine Probleme")
		}
	}
}
