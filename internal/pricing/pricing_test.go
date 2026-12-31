package pricing

import (
	"strings"
	"testing"
)

func tierRate(v float64) *float64 { return &v }

func TestRatesForWendetStaffelnAufsteigendAn(t *testing.T) {
	tab := &Table{Models: map[string]Rates{
		"m": {Input: tierRate(1), Output: tierRate(2), CacheRead: tierRate(0.1)},
	}}
	// Absichtlich unsortiert und mit einem fremden Modell dazwischen: Die
	// Auswahl darf weder von der JSON-Reihenfolge noch von anderen Modellen
	// abhängen. Die höhere Staffel überschreibt nur ihren gesetzten Satz.
	tab.Tiers = []Tier{
		{Model: "m", AbovePrompt: 200, Rates: Rates{Output: tierRate(20)}},
		{Model: "andere", AbovePrompt: 50, Rates: Rates{Input: tierRate(99)}},
		{Model: "m", AbovePrompt: 100, Rates: Rates{Input: tierRate(5), CacheRead: tierRate(0.5)}},
	}

	for _, tc := range []struct {
		name      string
		prompt    int64
		input     float64
		output    float64
		cacheRead float64
	}{
		{name: "schwelle ist exklusiv", prompt: 100, input: 1, output: 2, cacheRead: 0.1},
		{name: "erste staffel", prompt: 101, input: 5, output: 2, cacheRead: 0.5},
		{name: "höhere staffel überschreibt", prompt: 201, input: 5, output: 20, cacheRead: 0.5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := tab.RatesFor("m", tc.prompt)
			if !ok {
				t.Fatal("vorhandenes Modell nicht gefunden")
			}
			if *got.Input != tc.input || *got.Output != tc.output || *got.CacheRead != tc.cacheRead {
				t.Fatalf("Sätze = %v/%v/%v, erwartet %v/%v/%v",
					*got.Input, *got.Output, *got.CacheRead, tc.input, tc.output, tc.cacheRead)
			}
		})
	}
}

func TestValidateLehntUnbrauchbareStaffelnAb(t *testing.T) {
	validTier := func() Tier {
		return Tier{Model: "m", AbovePrompt: 100, Rates: Rates{Input: tierRate(5)}}
	}
	for _, tc := range []struct {
		name  string
		tiers []Tier
		want  string
	}{
		{name: "unbekanntes modell", tiers: []Tier{{Model: "fehlt", AbovePrompt: 100, Rates: Rates{Input: tierRate(5)}}}, want: "fehlt in `models`"},
		{name: "nichtpositive schwelle", tiers: []Tier{{Model: "m", AbovePrompt: 0, Rates: Rates{Input: tierRate(5)}}}, want: "above_prompt"},
		{name: "negativer satz", tiers: []Tier{{Model: "m", AbovePrompt: 100, Rates: Rates{Input: tierRate(-1)}}}, want: "negativ"},
		{name: "doppelte schwelle", tiers: []Tier{validTier(), validTier()}, want: "doppelt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tab := &Table{
				Version: "t", Currency: "USD", Per: 1000000,
				Models: map[string]Rates{"m": {Input: tierRate(1)}},
				Tiers:  tc.tiers,
			}
			err := tab.validate()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Fehler = %v, erwartet einen Hinweis auf %q", err, tc.want)
			}
		})
	}
}
