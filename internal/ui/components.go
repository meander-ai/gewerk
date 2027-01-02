package ui

import (
	_ "embed"
)

//go:embed components.html
var componentsHTML string

// Die Daten der geteilten Partials aus components.html. Produktion und
// Fixture-Generator (cmd/fixtures) speisen dieselben Structs, damit beide
// dasselbe Markup rendern.

// buttonDaten speist das Partial dsButton. Knöpfe mit Verhalten (onclick,
// data-action) oder Link-Form bleiben bewusst außerhalb: html/template
// maskiert Eventhandler-Attribute, und ein Partial darf keine zweite
// Markup-Wahrheit erzeugen.
type buttonDaten struct {
	Type     string `json:"type"`
	Variant  string `json:"variant"`
	Label    string `json:"label"`
	Disabled bool   `json:"disabled"`
	Loading  bool   `json:"loading"`
}

// dsKnopf baut die Daten des Button-Partials für konstante Knöpfe direkt im
// Template, damit die Aufrufstellen keine eigenen Datenfelder brauchen.
func dsKnopf(typ, variante, label string) buttonDaten {
	return buttonDaten{Type: typ, Variant: variante, Label: label}
}

// feldDaten speist das Partial dsField. State ist "", "error" oder
// "disabled"; Readonly ist ein eigener produktiver Zustand und kein
// Disabled (Coverage #10).
type feldDaten struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Value    string `json:"value"`
	Help     string `json:"help"`
	State    string `json:"state"`
	Readonly bool   `json:"readonly"`
}

// statusBadge speist das Partial dsStatus. Class ist eine optionale
// Zusatzklasse produktiver Sonderformen (running-state, budget-status);
// Title trägt ein optionales title-Attribut (etwa den Fehlertext einer
// kaputten Sprint-Datei). Ton und Text bleiben immer sichtbar, die Farbe
// ist nie die einzige Information.
type statusBadge struct {
	Tone  string `json:"tone"`
	Label string `json:"label"`
	Class string `json:"class,omitempty"`
	Title string `json:"title,omitempty"`
}
