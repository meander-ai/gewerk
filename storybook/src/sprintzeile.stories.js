import { fixtureHtml, fixtureNames } from "./fixtures.js";
import { scope, themeMatrix } from "./context.js";
import { sprintMatrix } from "./sprintzeile-matrix.js";

export default {
  title: "Components / Sprintzeile",
  tags: ["autodocs"],
  parameters: {
    docs: {
      description: {
        component: "Sprintzeile aus dem geteilten Go-Partial `sprintTask` in internal/ui/sprints.html (Generator: cmd/fixtures); in JavaScript steht kein Komponentenkmarkup. Fachlicher Kanon ist `registry.SprintTaskView`; `Mode=planning|running` ist die explizite darstellerische Variante — Planung und Lauf/Budget rendern dasselbe Partial je Zeile (Coverage #17–21). Klassen und responsive Grids beider Varianten bleiben bestehen. „Entfernen“ gibt es nur in der Planung (die Registry lehnt das Entfernen während eines Laufs ab); „Erneut versuchen“ steht in beiden Modi nur bei „zurückgestellt“. Das Kostenformat ist eine bewusste Modusvariante (Planung `%.4f` und „Kosten unbekannt“, Lauf/Budget `%.2f` und „—“), die das Designreview am 2027-01-02 bestätigt hat; beide Formen bleiben je Modus visuelle Wahrheit (Coverage #17–21). `bereit` ist nur der Fallback für eine unveränderte Aufgabe — es gibt keinen globalen produktiven Sprint-Initialstate; die übrigen States sind Registry-basierte visuelle States und als solche benannt.",
      },
    },
  },
  args: { fixture: "sprint-zeile-bereit-planung", theme: "dark" },
  argTypes: {
    fixture: { control: "select", options: fixtureNames("sprintzeile") },
    theme: { control: "radio", options: ["light", "dark"] },
  },
  render: args => scope(`<div class="ds-catalog-state ds-catalog-sprintzeile">${fixtureHtml(args.fixture)}</div>`, { theme: args.theme }),
};

export const Playground = {};

export const Bereit = {
  args: { fixture: "sprint-zeile-bereit-planung" },
  parameters: { docs: { description: { story: "Coverage #17. `bereit` ist nur der Fallback für eine unveränderte Aufgabe, kein globaler produktiver Initialstate. Planungsvariante mit Status-Partial `dsStatus` und Entfernen-Aktion; der Go-Test prüft das Fixture bytegleich in der produktiven Planungsseite." } } },
};

export const Laeuft = {
  args: { fixture: "sprint-zeile-laeuft-lauf" },
  parameters: { docs: { description: { story: "Coverage #18. Registry-basierter visueller State in der Laufvariante: eigene `running-status`-Klasse mit Ton statt Status-Partial, Kostenformat `%.2f`." } } },
};

export const Fertig = {
  args: { fixture: "sprint-zeile-fertig-planung" },
  parameters: { docs: { description: { story: "Coverage #19. Registry-basierter visueller State; die Planungsvariante zeigt den Endzustand mit Status-Partial und Entfernen-Aktion." } } },
};

export const Wartet = {
  args: { fixture: "sprint-zeile-wartet-planung" },
  parameters: { docs: { description: { story: "Coverage #21. Registry-basierter visueller State. Das Fixture trägt unbekannte Kosten und zeigt so die Planungsform „Kosten unbekannt“ der dokumentierten Kosten-Modusvariante (Lauf/Budget: „—“)." } } },
};

export const WartetAufMensch = {
  args: { fixture: "sprint-zeile-wartet-auf-mensch-planung" },
  parameters: { docs: { description: { story: "Separater produktiver Status neben `wartet` (sechster Status; taskStatus/onlyHumanAhead in internal/registry/sprintstart.go): Die Aufgabe wartet auf einen menschenvorbehaltenen Zug. Eigene Coverage-Zeile, eigener Ton warning wie `wartet`." } } },
};

export const ZurueckgestelltPlanung = {
  args: { fixture: "sprint-zeile-zurueckgestellt-planung" },
  parameters: { docs: { description: { story: "Coverage #20, Planungsvariante: „Erneut versuchen“ und „Entfernen“. Entfernen gibt es nur in der Planung — die Registry lehnt das Entfernen während eines Laufs ab (sprintRemove, CodeSprintRunning)." } } },
};

export const ZurueckgestelltLauf = {
  args: { fixture: "sprint-zeile-zurueckgestellt-lauf" },
  parameters: { docs: { description: { story: "Coverage #20, Laufvariante: „Erneut versuchen“ ohne „Entfernen“. Der Go-Test prüft das Fixture bytegleich auf der Lauf- und der Budgetseite (Budget nutzt dasselbe Running-Partial)." } } },
};

// Kompakte Planungs-/Lauf-Matrix über alle sechs fachlichen States statt
// Story-Vervielfachung; die Light-Zelle nutzt die Matrix-Fixtures mit eigenen
// Task-IDs, damit keine doppelten IDs entstehen. Einspaltig in voller Breite:
// Das mehrspaltige Katalog-Grid ließe die produktiven Grid-Mindestbreiten
// der Zeilen überlaufen.
const matrixHtml = light => `<div class="ds-catalog-zeilenmatrix">${sprintMatrix.map(zelle =>
  `<section class="ds-catalog-state ds-catalog-sprintzeile"><h3>${zelle.label}</h3>${fixtureHtml(light ? zelle.hell : zelle.dunkel)}</section>`).join("")}</div>`;

export const ModusMatrix = {
  render: () => scope(matrixHtml(false)),
  parameters: { docs: { description: { story: "Alle sechs States in beiden Modi (Planung und Lauf/Budget). Macht die Kosten-Modusvariante (`%.4f` gegen `%.2f`, „Kosten unbekannt“ gegen „—“) und die modusabhängigen Aktionen sichtbar; weitere States werden hier geprüft statt als eigene Stories vervielfacht." } } },
};

export const LightDark = {
  render: () => themeMatrix(theme => matrixHtml(theme === "light")),
  parameters: { docs: { description: { story: "Dieselbe Modusmatrix in beiden produktiven Themes. Breakpoints (Desktop/Mobil) prüft die vorhandene Browserinfrastruktur für jede Story, nicht eigene benannte Stories." } } },
};
