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

// EnvHome überschreibt das zentrale Verzeichnis für Projekte ohne Repo
// (ADR 0036). Ohne Angabe ist es ~/.gewerk; gesetzt wird es vor allem in
// Tests, damit diese nie die echte Ablage berühren.
const EnvHome = "GEWERK_HOME"

// EnvUpdateURL überschreibt die Basis-URL der Release-API (ADR 0029),
// damit Tests gegen einen lokalen Server laufen und nie gegen GitHub.
const EnvUpdateURL = "GEWERK_UPDATE_URL"

// DefaultUpdateURL ist die Release-API des Projekts (ADR 0029).
const DefaultUpdateURL = "https://api.github.com/repos/meander-ai/gewerk"

// EnvSprint nennt den Sprint, zu dem ein Lauf gehört. Die Schleife setzt sie
// dem Runner; ein Richterlauf, den der Agent auslöst, erbt sie (ADR 0028).
const EnvSprint = "GEWERK_SPRINT"
