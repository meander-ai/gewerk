package registry

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/meander-ai/gewerk/internal/brand"
	"github.com/meander-ai/gewerk/internal/engine"
	"github.com/meander-ai/gewerk/internal/pricing"
	"github.com/meander-ai/gewerk/internal/scaffold"
)

// PricingFileStand beschreibt eine Datei vor oder nach `pricing update`.
// Status ist "aktuell", "fehlt", "abweichend" oder bei der Tabelle "ergänzen".
type PricingFileStand struct {
	Path    string `json:"path"`
	Status  string `json:"status"`
	Diff    string `json:"diff,omitempty"`
	Written bool   `json:"written,omitempty"`
	Backup  string `json:"backup,omitempty"`
}

// PricingUpdateView ist die Antwort von `pricing update`.
type PricingUpdateView struct {
	Table  PricingFileStand `json:"table"`
	Schema PricingFileStand `json:"schema"`
	Added  []pricing.Tier   `json:"added,omitempty"`
	Hints  []string         `json:"hinweise,omitempty"`
	Write  bool             `json:"write"`
}

func doPricingUpdate(c *Ctx, a Args) (any, error) {
	root := c.Project.Root
	write := a.Flag("write")
	tablePath := pricing.Path(root)
	tableRel := filepath.ToSlash(filepath.Join(brand.Dir, "pricing.json"))
	current, err := os.ReadFile(tablePath)
	if os.IsNotExist(err) {
		return nil, &engine.Error{Code: engine.CodeConfigInvalid,
			Message: "keine Preistabelle vorhanden",
			Hint:    "`gewerk init` legt .gewerk/pricing.json an"}
	}
	if err != nil {
		return nil, err
	}
	plan, err := pricing.PlanTierUpdate(current, scaffold.DefaultPricing())
	if err != nil {
		return nil, err
	}

	v := &PricingUpdateView{Write: write, Added: plan.Added, Hints: plan.Hints}
	v.Table = PricingFileStand{Path: tableRel, Status: "aktuell"}
	if plan.Raw != nil {
		v.Table.Status = "ergänzen"
		v.Table.Diff = scaffold.Diff(string(current), string(plan.Raw),
			tableRel+" (im Projekt)", tableRel+" (ergänzt)")
	}

	schemaPath := filepath.Join(root, brand.Dir, "pricing.schema.json")
	schemaRel := filepath.ToSlash(filepath.Join(brand.Dir, "pricing.schema.json"))
	defaultSchema := scaffold.PricingSchema()
	v.Schema = PricingFileStand{Path: schemaRel}
	altSchema, err := os.ReadFile(schemaPath)
	switch {
	case os.IsNotExist(err):
		v.Schema.Status = "fehlt"
	case err != nil:
		return nil, err
	case bytes.Equal(altSchema, defaultSchema):
		v.Schema.Status = "aktuell"
	default:
		v.Schema.Status = "abweichend"
		v.Schema.Diff = scaffold.Diff(string(altSchema), string(defaultSchema),
			schemaRel+" (im Projekt)", schemaRel+" (ausgeliefert)")
	}

	// Erst jetzt, nach allen Lese- und Prüfschritten, wird geschrieben.
	if write && plan.Raw != nil {
		if err := writePricingFile(tablePath, current, plan.Raw, true); err != nil {
			return nil, err
		}
		v.Table.Written = true
		v.Table.Backup = tableRel + ".alt"
	}
	if write && v.Schema.Status != "aktuell" {
		backup := v.Schema.Status == "abweichend"
		if err := writePricingFile(schemaPath, altSchema, defaultSchema, backup); err != nil {
			return nil, err
		}
		v.Schema.Written = true
		if backup {
			v.Schema.Backup = schemaRel + ".alt"
		}
	}
	return v, nil
}

func writePricingFile(path string, alt, neu []byte, backup bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if backup {
		if err := os.WriteFile(path+".alt", alt, 0o644); err != nil {
			return err
		}
	}
	return os.WriteFile(path, neu, 0o644)
}

func pricingUpdateHuman(val any) string {
	v := val.(*PricingUpdateView)
	var b strings.Builder
	for _, f := range []PricingFileStand{v.Table, v.Schema} {
		switch {
		case f.Written && f.Backup != "":
			fmt.Fprintf(&b, "aktualisiert  %s   (alte Fassung: %s)\n", f.Path, f.Backup)
		case f.Written && f.Status == "fehlt":
			fmt.Fprintf(&b, "angelegt      %s\n", f.Path)
		case f.Written:
			fmt.Fprintf(&b, "aktualisiert  %s\n", f.Path)
		default:
			fmt.Fprintf(&b, "%-13s %s\n", f.Status, f.Path)
		}
	}
	if len(v.Added) > 0 && !v.Table.Written {
		b.WriteString("\nfehlende Staffeln:\n")
		for _, tier := range v.Added {
			fmt.Fprintf(&b, "  %s über %d Prompt-Token\n", tier.Model, tier.AbovePrompt)
		}
	}
	for _, f := range []PricingFileStand{v.Table, v.Schema} {
		if f.Diff != "" && !f.Written {
			b.WriteString("\n" + f.Diff)
		}
	}
	for _, hint := range v.Hints {
		fmt.Fprintf(&b, "\nhinweis: %s\n", hint)
	}
	if !v.Write && (v.Table.Status != "aktuell" || v.Schema.Status != "aktuell") {
		b.WriteString("\n`gewerk pricing update --write` ergänzt nur fehlende Staffeln und aktualisiert das Schema;\n" +
			"vorhandene Sätze und Staffeln bleiben unverändert, alte Dateien liegen als .alt daneben.\n")
	}
	return b.String()
}
