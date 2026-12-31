package registry

import (
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/pricing"
)

func TestLearnHumanMeldetUebergangeneStaffeln(t *testing.T) {
	for _, tc := range []struct {
		name string
		view *LearnView
	}{
		{
			name: "ohne vorschläge",
			view: &LearnView{LearnResult: pricing.LearnResult{SkippedTiers: 2}},
		},
		{
			name: "mit vorschlag",
			view: &LearnView{LearnResult: pricing.LearnResult{
				Currency: "USD", Per: 1000000, SkippedTiers: 2,
				Proposals: []pricing.Proposal{{Model: "m", Class: "input", Rate: 1, Samples: 1, Tokens: 1000}},
			}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := learnHuman(tc.view)
			if !strings.Contains(out, "2 Aufrufe mit Staffelpreisen übergangen") {
				t.Fatalf("Übergangene Staffeln fehlen in der Ausgabe:\n%s", out)
			}
		})
	}
}
