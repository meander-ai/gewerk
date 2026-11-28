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

// Table ist die Preistabelle.
type Table struct {
	Schema   string           `json:"$schema,omitempty"`
	Version  string           `json:"version"`
	Source   string           `json:"source,omitempty"`
	Checked  string           `json:"checked,omitempty"`
	Currency string           `json:"currency"`
	Per      int              `json:"per"`
	Models   map[string]Rates `json:"models"`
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
		r := t.Models[name]
		for label, v := range map[string]*float64{
			"input": r.Input, "output": r.Output, "cache_read": r.CacheRead,
			"cache_write": r.CacheWrite, "cache_write_1h": r.CacheWrite1h,
		} {
			if v != nil && *v < 0 {
				return fmt.Errorf("modell %q: %s ist negativ", name, label)
			}
		}
	}
	return nil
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
