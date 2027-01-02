package penpot

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var aliasPattern = regexp.MustCompile(`^\{[^{}]+\}$`)

type tokenMetadata struct {
	TokenSetOrder []string `json:"tokenSetOrder"`
	ActiveSets    []string `json:"activeSets"`
	ActiveThemes  []string `json:"activeThemes"`
}

type themeJSON struct {
	ID                string            `json:"id"`
	Name              string            `json:"name"`
	Group             string            `json:"group"`
	Description       string            `json:"description"`
	IsSource          *bool             `json:"isSource"`
	IsSourceLegacy    *bool             `json:"is-source"`
	SelectedTokenSets map[string]string `json:"selectedTokenSets"`
}

func (d *decoder) readTokens(name string, report *FileReport) error {
	var raw map[string]json.RawMessage
	if err := d.readJSON(name, &raw); err != nil {
		return err
	}
	if raw == nil {
		return fmt.Errorf("%s: Token-Bibliothek muss ein JSON-Objekt sein", name)
	}
	if len(raw) == 0 {
		return nil
	}
	_, hasThemes := raw["$themes"]
	_, hasMetadata := raw["$metadata"]
	if !hasThemes && !hasMetadata {
		// Ohne diese Marker ist die Top-level-Struktur mehrdeutig: Penpot
		// interpretiert sie als Single-Set (oder Legacy), nicht als Multi-Set.
		// Stillschweigend falsche Set-Namen zu erzeugen wäre schlimmer als
		// eine ausdrückliche Ablehnung dieses noch nicht validierten Formats.
		return fmt.Errorf("%s: Single-Set-/Legacy-Tokenformat ohne $themes und $metadata wird nicht unterstützt", name)
	}
	keys := make([]string, 0, len(raw))
	for key := range raw {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if key == "" {
			return fmt.Errorf("%s: leerer Set-Name", name)
		}
		switch key {
		case "$themes":
			var themes []themeJSON
			if err := decodeJSON(raw[key], &themes); err != nil {
				return fmt.Errorf("%s: $themes: %w", name, err)
			}
			for _, rawTheme := range themes {
				theme, key, err := makeTheme(rawTheme)
				if err != nil {
					return fmt.Errorf("%s: %w", name, err)
				}
				if _, exists := report.Themes[key]; exists {
					return fmt.Errorf("%s: Theme-Pfad %q ist doppelt vorhanden", name, key)
				}
				report.Themes[key] = theme
			}
		case "$metadata":
			var metadata tokenMetadata
			if err := decodeJSON(raw[key], &metadata); err != nil {
				return fmt.Errorf("%s: $metadata: %w", name, err)
			}
			report.TokenSetOrder = nonNilStrings(metadata.TokenSetOrder)
			report.ActiveSets = nonNilStrings(metadata.ActiveSets)
			report.ActiveThemes = nonNilStrings(metadata.ActiveThemes)
		default:
			// Penpot reserviert an dieser Ebene nur $themes und $metadata.
			// Auch ein $-präfixierter Name kann daher ein echter Set-Name sein.
			var node any
			if err := decodeJSON(raw[key], &node); err != nil {
				return fmt.Errorf("%s: Set %q: %w", name, key, err)
			}
			set := make(map[string]Token)
			if err := flattenTokenNode(node, "", "", set, key); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			report.Sets[key] = set
		}
	}
	return nil
}

func makeTheme(raw themeJSON) (Theme, string, error) {
	if raw.Name == "" {
		return Theme{}, "", fmt.Errorf("Theme ohne Namen")
	}
	isSource := false
	if raw.IsSource != nil {
		isSource = *raw.IsSource
	} else if raw.IsSourceLegacy != nil {
		isSource = *raw.IsSourceLegacy
	}
	selected := raw.SelectedTokenSets
	if selected == nil {
		selected = make(map[string]string)
	}
	enabled := make([]string, 0, len(selected))
	for set, status := range selected {
		switch status {
		case "enabled":
			enabled = append(enabled, set)
		case "disabled":
			// Der Rohstatus bleibt in SelectedTokenSets erhalten.
		default:
			// Unbekannte Stati werden nicht stillschweigend als enabled interpretiert.
		}
	}
	sort.Strings(enabled)
	theme := Theme{
		ID:                raw.ID,
		Name:              raw.Name,
		Group:             raw.Group,
		Description:       raw.Description,
		IsSource:          isSource,
		Sets:              enabled,
		SelectedTokenSets: selected,
	}
	return theme, themePath(raw.Group, raw.Name), nil
}

func themePath(group, name string) string {
	if group == "" {
		return name
	}
	return group + "/" + name
}

func flattenTokenNode(node any, prefix, inheritedType string, tokens map[string]Token, setName string) error {
	object, ok := node.(map[string]any)
	if !ok {
		return fmt.Errorf("Set %q: Token-Knoten %q ist kein Objekt", setName, prefix)
	}
	if _, hasLegacyValue := object["value"]; hasLegacyValue {
		if legacyType, ok := object["type"].(string); ok && legacyType != "" {
			if _, hasDTCGValue := object["$value"]; !hasDTCGValue {
				return fmt.Errorf("Set %q: Legacy-Tokenformat an %q wird nicht unterstützt", setName, prefix)
			}
		}
	}
	if value, exists := object["$value"]; exists {
		if prefix == "" {
			return fmt.Errorf("Set %q: Token ohne Namen", setName)
		}
		for key := range object {
			if !strings.HasPrefix(key, "$") {
				return fmt.Errorf("Set %q: Token %q hat zusätzlich Unterknoten %q", setName, prefix, key)
			}
		}
		tokenType := inheritedType
		if rawType, exists := object["$type"]; exists {
			text, ok := rawType.(string)
			if !ok || text == "" {
				return fmt.Errorf("Set %q: Token %q mit ungültigem $type", setName, prefix)
			}
			tokenType = text
		}
		if tokenType == "" {
			return fmt.Errorf("Set %q: Token %q ohne $type", setName, prefix)
		}
		description := ""
		if rawDescription, exists := object["$description"]; exists {
			text, ok := rawDescription.(string)
			if !ok {
				return fmt.Errorf("Set %q: Token %q mit ungültiger $description", setName, prefix)
			}
			description = text
		}
		if _, exists := tokens[prefix]; exists {
			return fmt.Errorf("Set %q: doppelter Tokenpfad %q", setName, prefix)
		}
		reference := false
		if text, ok := value.(string); ok && aliasPattern.MatchString(text) {
			reference = true
		}
		tokens[prefix] = Token{
			Type:        tokenType,
			Value:       value,
			Description: description,
			Reference:   reference,
		}
		return nil
	}

	localType := inheritedType
	if rawType, exists := object["$type"]; exists {
		text, ok := rawType.(string)
		if !ok || text == "" {
			return fmt.Errorf("Set %q: Gruppe %q mit ungültigem $type", setName, prefix)
		}
		localType = text
	}
	keys := make([]string, 0, len(object))
	for key := range object {
		if !strings.HasPrefix(key, "$") {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		if key == "" {
			return fmt.Errorf("Set %q: leerer Token-Gruppenname", setName)
		}
		childPrefix := key
		if prefix != "" {
			childPrefix = prefix + "." + key
		}
		if err := flattenTokenNode(object[key], childPrefix, localType, tokens, setName); err != nil {
			return err
		}
	}
	return nil
}
