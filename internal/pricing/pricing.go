// Package pricing liest die Preistabelle.
//
// HANDOVER.md §4.5: "Token sind Fakten, Geld ist abgeleitet. Niemals nur einen
// Dollarbetrag speichern. Preistabelle versioniert im Repo, Umrechnung beim
// Auswerten."
//
// M3 braucht davon nur die Version: sie wird in jedes llm_request-Event
// gestempelt, damit später nachvollziehbar ist, welche Sätze galten. Die
// Umrechnung selbst gehört zu M4 und steht hier bewusst noch nicht (§10.2).
package pricing

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/meander-ai/gewerk/internal/brand"
)

// Rates sind die Sätze eines Modells je Bezugsmenge.
//
// Zeiger, damit "nicht nachgeschlagen" (null) von "kostenlos" (0)
// unterscheidbar bleibt. Eine Auswertung, die über ein null hinwegrechnet,
// liefert eine Zahl, die niemand prüfen kann.
type Rates struct {
	Input        *float64 `json:"input"`
	Output       *float64 `json:"output"`
	CacheRead    *float64 `json:"cache_read"`
	CacheWrite   *float64 `json:"cache_write"`
	CacheWrite1h *float64 `json:"cache_write_1h"`
}

// Tier ist eine Preisstaffel für einen Modellaufruf. AbovePrompt ist eine
// ausschließliche Schwelle: Erst ein größerer Prompt erreicht die Staffel.
// Gesetzte Sätze in Rates überschreiben beim Anwenden die bisherigen Sätze.
// Source und Checked dokumentieren eine abweichend geprüfte Staffel getrennt
// von den Grundpreisen der Tabelle.
type Tier struct {
	Model       string `json:"model"`
	AbovePrompt int64  `json:"above_prompt"`
	Source      string `json:"source,omitempty"`
	Checked     string `json:"checked,omitempty"`
	Rates       Rates  `json:"rates"`
}

// Table ist die Preistabelle.
type Table struct {
	Schema   string           `json:"$schema,omitempty"`
	Version  string           `json:"version"`
	Source   string           `json:"source,omitempty"`
	Checked  string           `json:"checked,omitempty"`
	Currency string           `json:"currency"`
	Per      int              `json:"per"`
	Models   map[string]Rates `json:"models"`
	Tiers    []Tier           `json:"tiers,omitempty"`
}

// Path ist der Ort der Tabelle im Projekt.
func Path(root string) string { return filepath.Join(root, brand.Dir, "pricing.json") }

// Load liest die Tabelle. Fehlt sie, ist das kein Fehler: Läufe sollen nicht
// daran scheitern, dass niemand Preise gepflegt hat. Die Version ist dann
// leer, und die Auswertung in M4 kann das melden.
func Load(root string) (*Table, error) {
	raw, err := os.ReadFile(Path(root))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("preistabelle lesen: %w", err)
	}
	return parseTable(raw)
}

func parseTable(raw []byte) (*Table, error) {
	var t Table
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&t); err != nil {
		return nil, fmt.Errorf("preistabelle lesen (pricing.json): %w", err)
	}
	if err := t.validate(); err != nil {
		return nil, fmt.Errorf("preistabelle ungültig (pricing.json): %w", err)
	}
	return &t, nil
}

func (t *Table) validate() error {
	if strings.TrimSpace(t.Version) == "" {
		return fmt.Errorf("`version` fehlt — sie wird in jedes Nutzungsereignis gestempelt")
	}
	if t.Per <= 0 {
		return fmt.Errorf("`per` muss positiv sein")
	}
	if strings.TrimSpace(t.Currency) == "" {
		return fmt.Errorf("`currency` fehlt")
	}
	for _, name := range t.ModelNames() {
		if err := validateRates(fmt.Sprintf("modell %q", name), t.Models[name]); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for i, tier := range t.Tiers {
		if strings.TrimSpace(tier.Model) == "" {
			return fmt.Errorf("staffel %d: `model` fehlt", i)
		}
		if _, ok := t.Models[tier.Model]; !ok {
			return fmt.Errorf("staffel %d: modell %q fehlt in `models`", i, tier.Model)
		}
		if tier.AbovePrompt <= 0 {
			return fmt.Errorf("staffel für modell %q: `above_prompt` muss positiv sein", tier.Model)
		}
		key := fmt.Sprintf("%s\x00%d", tier.Model, tier.AbovePrompt)
		if seen[key] {
			return fmt.Errorf("staffel für modell %q über %d Prompt-Token ist doppelt", tier.Model, tier.AbovePrompt)
		}
		seen[key] = true
		owner := fmt.Sprintf("staffel für modell %q über %d Prompt-Token", tier.Model, tier.AbovePrompt)
		if err := validateRates(owner, tier.Rates); err != nil {
			return err
		}
	}
	return nil
}

func validateRates(owner string, r Rates) error {
	for _, class := range []struct {
		name string
		rate *float64
	}{
		{"input", r.Input}, {"output", r.Output}, {"cache_read", r.CacheRead},
		{"cache_write", r.CacheWrite}, {"cache_write_1h", r.CacheWrite1h},
	} {
		if class.rate != nil && *class.rate < 0 {
			return fmt.Errorf("%s: %s ist negativ", owner, class.name)
		}
	}
	return nil
}

// RatesFor wählt die Sätze für einen Aufruf. Erreichte Staffeln werden in
// aufsteigender Schwellenreihenfolge angewendet; höhere Staffeln überschreiben
// niedrigere. Nicht gesetzte Sätze bleiben aus der bisherigen Stufe erhalten.
func (t *Table) RatesFor(model string, promptTokens int64) (Rates, bool) {
	if t == nil {
		return Rates{}, false
	}
	selected, ok := t.Models[model]
	if !ok {
		return Rates{}, false
	}
	tiers := append([]Tier(nil), t.Tiers...)
	sort.Slice(tiers, func(i, j int) bool { return tiers[i].AbovePrompt < tiers[j].AbovePrompt })
	for _, tier := range tiers {
		if tier.Model == model && promptTokens > tier.AbovePrompt {
			selected = overlayRates(selected, tier.Rates)
		}
	}
	return selected, true
}

func overlayRates(base, override Rates) Rates {
	out := base
	if override.Input != nil {
		out.Input = override.Input
	}
	if override.Output != nil {
		out.Output = override.Output
	}
	if override.CacheRead != nil {
		out.CacheRead = override.CacheRead
	}
	if override.CacheWrite != nil {
		out.CacheWrite = override.CacheWrite
	}
	if override.CacheWrite1h != nil {
		out.CacheWrite1h = override.CacheWrite1h
	}
	return out
}

func (t *Table) hasTiers(model string) bool {
	if t == nil {
		return false
	}
	for _, tier := range t.Tiers {
		if tier.Model == model {
			return true
		}
	}
	return false
}

// ModelNames liefert die Modelle, sortiert.
func (t *Table) ModelNames() []string {
	out := make([]string, 0, len(t.Models))
	for n := range t.Models {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// VersionOf gibt die Version zurück, auch wenn keine Tabelle vorliegt.
func VersionOf(t *Table) string {
	if t == nil {
		return ""
	}
	return t.Version
}

func marshalTable(t *Table) ([]byte, error) {
	raw, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("preistabelle serialisieren: %w", err)
	}
	return append(raw, '\n'), nil
}

func writeFile(path string, raw []byte) error {
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return fmt.Errorf("preistabelle schreiben: %w", err)
	}
	return nil
}
