// Fixture-Namen der Sprintzeilen-Matrixstories. Die Katalog-Fixtures tragen
// die Tasks 1–12, die Light-Varianten die Tasks 13–24 mit sonst gleichen
// Daten (Generator: cmd/fixtures), damit die Theme-Zellen und die Docs-Seite
// keine doppelten IDs zeigen (wie bei den Feld- und KB-Matrix-Fixtures).
// Diese Datei ist kein Story-Modul; context.test.js prüft alle Namen gegen
// die generierten Fixtures.
export const sprintMatrix = [
  { label: "Bereit · Planung", dunkel: "sprint-zeile-bereit-planung", hell: "sprint-zeile-bereit-planung-light" },
  { label: "Bereit · Lauf/Budget", dunkel: "sprint-zeile-bereit-lauf", hell: "sprint-zeile-bereit-lauf-light" },
  { label: "Läuft · Planung", dunkel: "sprint-zeile-laeuft-planung", hell: "sprint-zeile-laeuft-planung-light" },
  { label: "Läuft · Lauf/Budget", dunkel: "sprint-zeile-laeuft-lauf", hell: "sprint-zeile-laeuft-lauf-light" },
  { label: "Fertig · Planung", dunkel: "sprint-zeile-fertig-planung", hell: "sprint-zeile-fertig-planung-light" },
  { label: "Fertig · Lauf/Budget", dunkel: "sprint-zeile-fertig-lauf", hell: "sprint-zeile-fertig-lauf-light" },
  { label: "Zurückgestellt · Planung", dunkel: "sprint-zeile-zurueckgestellt-planung", hell: "sprint-zeile-zurueckgestellt-planung-light" },
  { label: "Zurückgestellt · Lauf/Budget", dunkel: "sprint-zeile-zurueckgestellt-lauf", hell: "sprint-zeile-zurueckgestellt-lauf-light" },
  { label: "Wartet · Planung", dunkel: "sprint-zeile-wartet-planung", hell: "sprint-zeile-wartet-planung-light" },
  { label: "Wartet · Lauf/Budget", dunkel: "sprint-zeile-wartet-lauf", hell: "sprint-zeile-wartet-lauf-light" },
  { label: "Wartet auf Mensch · Planung", dunkel: "sprint-zeile-wartet-auf-mensch-planung", hell: "sprint-zeile-wartet-auf-mensch-planung-light" },
  { label: "Wartet auf Mensch · Lauf/Budget", dunkel: "sprint-zeile-wartet-auf-mensch-lauf", hell: "sprint-zeile-wartet-auf-mensch-lauf-light" },
];
