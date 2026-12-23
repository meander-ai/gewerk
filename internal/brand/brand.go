// Package brand hält den Projektnamen an genau einer Stelle.
//
// HANDOVER.md §1: "Arbeitstitel. Umbenennen: Suche/Ersetze `gewerk` global."
// Damit das billig bleibt, konstruiert der Rest des Codes jeden sichtbaren
// Namen aus diesen Konstanten statt ihn zu wiederholen.
package brand

// Name ist der CLI-Name und der Name des Werkzeugs in Meldungen.
const Name = "gewerk"

// Dir ist das Verzeichnis im Zielprojekt (HANDOVER.md §3).
const Dir = "." + Name

// EnvRoot überschreibt die Wurzelsuche, vor allem für Tests.
const EnvRoot = "GEWERK_ROOT"

// EnvSprint nennt den Sprint, zu dem ein Lauf gehört. Die Schleife setzt sie
// dem Runner; ein Richterlauf, den der Agent auslöst, erbt sie (ADR 0028).
const EnvSprint = "GEWERK_SPRINT"
