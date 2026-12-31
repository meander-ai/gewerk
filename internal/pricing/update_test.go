package pricing

import (
	"strings"
	"testing"
)

func TestPlanTierUpdateErgaenztNurFehlendeStaffeln(t *testing.T) {
	current := []byte(`{
  "version": "eigene",
  "source": "eigene-quelle",
  "checked": "2020-01-01",
  "currency": "USD",
  "per": 1000000,
  "models": {
    "m": {"input": 0.2, "output": 0.7},
    "custom": {"input": 9}
  },
  "tiers": [
    {"model": "m", "above_prompt": 100, "rates": {"input": 0.3}}
  ]
}`)
	defaults := []byte(`{
  "version": "standard",
  "currency": "USD",
  "per": 1000000,
  "models": {
    "m": {"input": 0.1, "output": 0.5},
    "neu": {"input": 1}
  },
  "tiers": [
    {"model": "m", "above_prompt": 100, "rates": {"input": 0.5}},
    {"model": "m", "above_prompt": 200, "rates": {"output": 2.5}},
    {"model": "neu", "above_prompt": 100, "rates": {"input": 1}}
  ]
}`)

	plan, err := PlanTierUpdate(current, defaults)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Added) != 1 || plan.Added[0].Model != "m" || plan.Added[0].AbovePrompt != 200 {
		t.Fatalf("ergänzte Staffeln = %+v", plan.Added)
	}
	if len(plan.Hints) != 2 {
		t.Fatalf("Hinweise = %v, erwartet Abweichung und fehlendes Modell", plan.Hints)
	}
	if len(plan.Raw) == 0 {
		t.Fatal("trotz neuer Staffel kein aktualisierter Stand")
	}

	got, err := parseTable(plan.Raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != "eigene" || got.Source != "eigene-quelle" || got.Checked != "2020-01-01" {
		t.Errorf("Metadaten verändert: %+v", got)
	}
	if len(got.Models) != 2 || *got.Models["m"].Input != 0.2 || *got.Models["custom"].Input != 9 {
		t.Errorf("Modelle oder eigene Sätze verändert: %+v", got.Models)
	}
	if len(got.Tiers) != 2 || *got.Tiers[0].Rates.Input != 0.3 || *got.Tiers[1].Rates.Output != 2.5 {
		t.Errorf("Staffeln verändert: %+v", got.Tiers)
	}

	// Der zweite Lauf soll trotz der weiterhin gemeldeten Bestandsabweichungen
	// nichts mehr schreiben und auch keine Formatierung verändern.
	again, err := PlanTierUpdate(plan.Raw, defaults)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Added) != 0 || again.Raw != nil {
		t.Fatalf("zweiter Lauf ist nicht idempotent: %+v", again)
	}
}

func TestPlanTierUpdateLehntKaputteBestandsdateiAb(t *testing.T) {
	_, err := PlanTierUpdate([]byte(`{"version":"kaputt"}`), []byte(`{}`))
	if err == nil || !strings.Contains(err.Error(), "bestandsdatei") {
		t.Fatalf("Fehler = %v", err)
	}
}
