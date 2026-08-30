package config

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Die Abschnitte, deren Einträge sich einzeln setzen lassen.
//
// Alle vier sind Karten von Namen auf eine Beschreibung, und alle vier werden
// von derselben Prüfung erfasst. Ein eigenes Kommando je Abschnitt wären vier
// fast gleiche Kommandos; ein Abschnittsname als Argument ist ehrlicher und
// bleibt an der Config, die er meint.
//
// `board`, `transitions` und `roles` fehlen mit Absicht: die haben eigene
// Kommandos, weil sie mehr brauchen als Ersetzen — Kanten verdrahten, Rollen
// gegen ihre Verwendung prüfen.
const (
	SectionScopes  = "scopes"
	SectionBundles = "bundles"
	SectionRunners = "runners"
	SectionRouters = "routers"
	// SectionStates ist die dritte Achse aus §4.6 — was in einer Spalte gilt,
	// unabhängig davon, wer dort arbeitet.
	SectionStates = "states"
	// SectionGewerke sind die Agentengruppen (ADR 0017).
	SectionGewerke = "gewerke"
	// SectionToolsets sind die Werkzeugmengen (ADR 0018).
	SectionToolsets = "toolsets"
)

// Sections nennt die setzbaren Abschnitte, sortiert.
func Sections() []string {
	return []string{SectionBundles, SectionGewerke, SectionRouters, SectionRunners,
		SectionScopes, SectionStates, SectionToolsets}
}

// WithEntry setzt einen Eintrag in einem Abschnitt.
//
// Ersetzend wie bei den Rollen: was im JSON fehlt, fehlt danach. Ein Scope,
// der sein `write` verliert, weil jemand es weggelassen hat, ist die Absicht
// dieses Aufrufs und kein Versehen — und ein zusammengeführter Rest wäre
// später nicht mehr zu erklären.
func (c *Config) WithEntry(section, name, spec string) (*Config, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("kein Name angegeben")
	}
	next := c.clone()
	switch section {
	case SectionScopes:
		var v Scope
		if err := decodeStrict(spec, &v); err != nil {
			return nil, err
		}
		next.Scopes = copyMap(c.Scopes)
		next.Scopes[name] = v
	case SectionBundles:
		var v []string
		if err := decodeStrict(spec, &v); err != nil {
			return nil, err
		}
		next.Bundles = copyMap(c.Bundles)
		next.Bundles[name] = v
	case SectionRunners:
		var v Runner
		if err := decodeStrict(spec, &v); err != nil {
			return nil, err
		}
		next.Runners = copyMap(c.Runners)
		next.Runners[name] = v
	case SectionRouters:
		var v Router
		if err := decodeStrict(spec, &v); err != nil {
			return nil, err
		}
		next.Routers = copyMap(c.Routers)
		next.Routers[name] = v
	case SectionStates:
		var v StateScope
		if err := decodeStrict(spec, &v); err != nil {
			return nil, err
		}
		next.States = copyMap(c.States)
		next.States[name] = v
	case SectionGewerke:
		var v Gewerk
		if err := decodeStrict(spec, &v); err != nil {
			return nil, err
		}
		next.Gewerke = copyMap(c.Gewerke)
		next.Gewerke[name] = v
	case SectionToolsets:
		var v Toolset
		if err := decodeStrict(spec, &v); err != nil {
			return nil, err
		}
		next.Toolsets = copyMap(c.Toolsets)
		next.Toolsets[name] = v
	default:
		return nil, unknownSection(section)
	}
	if err := next.normalizeAndValidate(); err != nil {
		return nil, err
	}
	return next, nil
}

// WithoutEntry entfernt einen Eintrag.
//
// Abgelehnt wird, solange etwas darauf zeigt. Die Prüfung beim Laden fände das
// auch, aber sie zeigte auf die Rolle, die den Scope nennt, statt auf den
// Scope, den man gerade entfernt — richtig und trotzdem am falschen Ende.
func (c *Config) WithoutEntry(section, name string) (*Config, error) {
	next := c.clone()
	switch section {
	case SectionScopes:
		if _, ok := c.Scopes[name]; !ok {
			return nil, notFound(section, name, sortedKeys(c.Scopes))
		}
		if used := c.scopeUsers(name); len(used) > 0 {
			return nil, stillUsed(name, used)
		}
		next.Scopes = copyMap(c.Scopes)
		delete(next.Scopes, name)
		next.Scopes = emptyToNil(next.Scopes)
	case SectionBundles:
		if _, ok := c.Bundles[name]; !ok {
			return nil, notFound(section, name, sortedKeys(c.Bundles))
		}
		if used := c.grantUsers(name); len(used) > 0 {
			return nil, stillUsed(name, used)
		}
		next.Bundles = copyMap(c.Bundles)
		delete(next.Bundles, name)
		next.Bundles = emptyToNil(next.Bundles)
	case SectionRunners:
		if _, ok := c.Runners[name]; !ok {
			return nil, notFound(section, name, sortedKeys(c.Runners))
		}
		var used []string
		for _, r := range c.RoleNames() {
			if c.Roles[r].Runner == name {
				used = append(used, "rolle "+r)
			}
		}
		if len(used) > 0 {
			return nil, stillUsed(name, used)
		}
		next.Runners = copyMap(c.Runners)
		delete(next.Runners, name)
		next.Runners = emptyToNil(next.Runners)
	case SectionRouters:
		if _, ok := c.Routers[name]; !ok {
			return nil, notFound(section, name, sortedKeys(c.Routers))
		}
		next.Routers = copyMap(c.Routers)
		delete(next.Routers, name)
		next.Routers = emptyToNil(next.Routers)
	case SectionToolsets:
		if _, ok := c.Toolsets[name]; !ok {
			return nil, notFound(section, name, sortedKeys(c.Toolsets))
		}
		if used := c.toolsetUsers(name); len(used) > 0 {
			return nil, stillUsed(name, used)
		}
		next.Toolsets = copyMap(c.Toolsets)
		delete(next.Toolsets, name)
		next.Toolsets = emptyToNil(next.Toolsets)
	case SectionGewerke:
		if _, ok := c.Gewerke[name]; !ok {
			return nil, notFound(section, name, sortedKeys(c.Gewerke))
		}
		// Auf ein Gewerk zeigt nichts: es nennt Rollen und Spalten, nicht
		// umgekehrt. Es wegzunehmen löst eine Gruppe auf, es bricht nichts.
		next.Gewerke = copyMap(c.Gewerke)
		delete(next.Gewerke, name)
		next.Gewerke = emptyToNil(next.Gewerke)
	case SectionStates:
		if _, ok := c.States[name]; !ok {
			return nil, notFound(section, name, sortedKeys(c.States))
		}
		// Auf einen `states`-Block zeigt nichts; er ist eine Einschränkung,
		// keine Zusage. Ihn wegzunehmen weitet, statt zu brechen.
		next.States = copyMap(c.States)
		delete(next.States, name)
		next.States = emptyToNil(next.States)
	default:
		return nil, unknownSection(section)
	}
	if err := next.normalizeAndValidate(); err != nil {
		return nil, err
	}
	return next, nil
}

// toolsetUsers nennt die Ebenen, die ein Toolset führen.
func (c *Config) toolsetUsers(name string) []string {
	var out []string
	nennt := func(namen []string, wer string) {
		for _, n := range namen {
			if n == name {
				out = append(out, wer)
			}
		}
	}
	nennt(c.Board.Tools, "das Board")
	for _, g := range sortedKeys(c.Gewerke) {
		nennt(c.Gewerke[g].Tools, "gewerk "+g)
	}
	for _, s := range sortedKeys(c.States) {
		nennt(c.States[s].Tools, "spalte "+s)
	}
	for _, r := range c.RoleNames() {
		nennt(c.Roles[r].Tools, "rolle "+r)
	}
	return out
}

// scopeUsers nennt, was einen Scope beim Namen nennt — direkt oder über ein
// Bundle.
func (c *Config) scopeUsers(name string) []string {
	var out []string
	for _, b := range sortedKeys(c.Bundles) {
		for _, m := range c.Bundles[b] {
			if m == name {
				out = append(out, "bundle "+b)
			}
		}
	}
	out = append(out, c.grantUsers(name)...)
	return out
}

// grantUsers nennt Rollen und Zustände, die einen Namen in `grant` führen.
func (c *Config) grantUsers(name string) []string {
	var out []string
	for _, r := range c.RoleNames() {
		for _, g := range c.Roles[r].Grant {
			if g == name {
				out = append(out, "rolle "+r)
			}
		}
	}
	for _, s := range sortedKeys(c.States) {
		for _, g := range c.States[s].Grant {
			if g == name {
				out = append(out, "spalte "+s)
			}
		}
	}
	return out
}

func decodeStrict(raw string, v any) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fmt.Errorf("keine Beschreibung angegeben")
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("die Beschreibung ist kein gültiges JSON: %w", err)
	}
	return nil
}

func unknownSection(s string) error {
	return fmt.Errorf("%q ist kein setzbarer Abschnitt (bekannt: %s)", s, strings.Join(Sections(), ", "))
}

func notFound(section, name string, known []string) error {
	if len(known) == 0 {
		return fmt.Errorf("%s: %q gibt es nicht (es gibt noch keine)", section, name)
	}
	return fmt.Errorf("%s: %q gibt es nicht (bekannt: %s)", section, name, strings.Join(known, ", "))
}

func stillUsed(name string, by []string) error {
	return fmt.Errorf("%q wird noch von %s benutzt — erst dort entfernen", name, strings.Join(by, ", "))
}

func copyMap[V any](m map[string]V) map[string]V {
	out := make(map[string]V, len(m)+1)
	for k, v := range m {
		out[k] = v
	}
	return out
}

func emptyToNil[V any](m map[string]V) map[string]V {
	if len(m) == 0 {
		return nil
	}
	return m
}
