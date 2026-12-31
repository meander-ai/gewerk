package pricing

import "fmt"

// TierUpdate ist der Plan für fehlende Standard-Staffeln. Raw ist nur dann
// gesetzt, wenn tatsächlich eine Staffel ergänzt wird; sonst bleibt die
// Bestandsdatei auch formal unverändert. Added enthält die vollständigen
// Staffeln für Bericht und JSON-Ausgabe.
type TierUpdate struct {
	Raw   []byte
	Added []Tier
	Hints []string
}

// PlanTierUpdate ergänzt fehlende Staffeln aus der ausgelieferten Tabelle,
// ohne Bestandsdaten zu überschreiben. Modell, Sätze, Version und vorhandene
// Staffeln der Bestandsdatei bleiben unverändert. Eine abweichende vorhandene
// Staffel und ein fehlendes Modell werden als Hinweis gemeldet.
func PlanTierUpdate(currentRaw, defaultRaw []byte) (*TierUpdate, error) {
	current, err := parseTable(currentRaw)
	if err != nil {
		return nil, fmt.Errorf("bestandsdatei: %w", err)
	}
	defaults, err := parseTable(defaultRaw)
	if err != nil {
		return nil, fmt.Errorf("ausgelieferte preistabelle: %w", err)
	}

	plan := &TierUpdate{}
	for _, tier := range defaults.Tiers {
		if _, ok := current.Models[tier.Model]; !ok {
			plan.Hints = append(plan.Hints, fmt.Sprintf(
				"staffel für %s über %d Prompt-Token übersprungen: das Modell fehlt in der Bestandsdatei",
				tier.Model, tier.AbovePrompt))
			continue
		}

		vorhanden := false
		for _, alt := range current.Tiers {
			if alt.Model != tier.Model || alt.AbovePrompt != tier.AbovePrompt {
				continue
			}
			vorhanden = true
			if !sameRates(alt.Rates, tier.Rates) {
				plan.Hints = append(plan.Hints, fmt.Sprintf(
					"staffel für %s über %d Prompt-Token ist abweichend vorhanden und bleibt unverändert",
					tier.Model, tier.AbovePrompt))
			}
			break
		}
		if vorhanden {
			continue
		}
		current.Tiers = append(current.Tiers, tier)
		plan.Added = append(plan.Added, tier)
	}

	if len(plan.Added) == 0 {
		return plan, nil
	}
	plan.Raw, err = marshalTable(current)
	if err != nil {
		return nil, err
	}
	return plan, nil
}

func sameRates(a, b Rates) bool {
	return sameRate(a.Input, b.Input) && sameRate(a.Output, b.Output) &&
		sameRate(a.CacheRead, b.CacheRead) && sameRate(a.CacheWrite, b.CacheWrite) &&
		sameRate(a.CacheWrite1h, b.CacheWrite1h)
}

func sameRate(a, b *float64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
