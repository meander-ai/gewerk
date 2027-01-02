import { fixtureHtml, fixtureNames } from "./fixtures.js";
import { scope, themeMatrix } from "./context.js";

// Die Sprint-Detail-Hüllen (Lauf-Karte, Budget-Karte mit Kostenlimit-Hinweis,
// Planungs-Karte und der gemeinsame Metrik-Block) rendern aus den geteilten
// Go-Partialen in internal/ui/sprintcards.html (sprintRunningCard,
// sprintBudgetCard, sprintPlanningCard, sprintMetrics; Generator:
// cmd/fixtures); in JavaScript steht kein Komponentenmarkup. Das Markup ist
// gegenüber der bisherigen Inline-Form in sprints.html bytegleich (die
// Sprint-Bestands-Tests in ui_test.go bleiben grün); die Parität prüft
// TestSprintKartenFixturesErscheinenInProduktion auf Template- und
// Handler-Ebene. Die Beispieldaten spiegeln echte Handler-Szenarien
// (sprintRunningBeispielDaten/sprintBudgetBeispielDaten/
// sprintPlanningBeispielDaten in fixtures.go); „Kosten unbekannt“ ist ein
// ausdrücklich benannter Beispielstate (fehlende Preistabelle). Die
// Aufgabenzeilen in den Hüllen kommen aus dem bestehenden Partial sprintTask
// (Coverage #17–21a) und werden hier nur eingebunden, nicht dupliziert.
// Die Hüllen tragen produktive IDs (aufgabe-*, sprint-budget, hinzu-*);
// wie bei der mobilen Navigation (statische ID mobile-probleme-zahl) gibt es
// deshalb bewusst keine kombinierende Matrix- oder LightDark-Story der
// ID-tragenden Hüllen — doppelt vergebene IDs wären ein Befund, kein
// Katalogfeature. Nur die ID-freien Metriken haben eine LightDark-Story.
const kartenScope = (html, theme) => scope(`<div>${html}</div>`, { theme });

export default {
  title: "Components / Sprint-Detail",
  tags: ["autodocs"],
  parameters: {
    docs: {
      description: {
        component: "Hüllen der Sprint-Detailseite aus den geteilten Go-Partialen in internal/ui/sprintcards.html (Generator: cmd/fixtures); in JavaScript steht kein Komponentenmarkup. Lauf-Karte (sprintRunningCard) mit Fortschrittsbalken, Status-Badge, Metriken und Aufgabenliste, Budget-Karte (sprintBudgetCard) mit Kostenlimit-Hinweis (role=alert) und Budget-anpassen-Link sowie Planungs-Karte (sprintPlanningCard) mit Namensfeld, Werte-Formular (value-cards), Aktionen und Aufgaben-hinzufügen-Book. Der Metrik-Block (sprintMetrics) ist das gemeinsame Partial von Lauf- und Budget-Karte und existiert als eigenes Fixture mit bekannten und unbekannten Kosten. Die Parität mit den produktiven Seiten prüft TestSprintKartenFixturesErscheinenInProduktion (Template- und Handler-Ebene); die Sprint-Bestands-Tests pinnen dieselben Hüllen mit ihren eigenen Szenarien. Header/Live-Leiste und Leer-Zustand der Detailseite bleiben außerhalb dieser Hüllen (Coverage: Sprint-Desktop).",
      },
    },
  },
  args: { fixture: "sprint-running-card", theme: "dark" },
  argTypes: {
    fixture: { control: "select", options: fixtureNames("sprint-detail") },
    theme: { control: "radio", options: ["light", "dark"] },
  },
  render: args => kartenScope(fixtureHtml(args.fixture), args.theme),
};

export const Playground = {};

export const Laufkarte = {
  args: { fixture: "sprint-running-card" },
  parameters: { docs: { description: { story: "Lauf-Karte eines laufenden Sprints: Fortschrittsbalken (role=progressbar), RunningBadge über dsStatus mit der produktiven Zusatzklasse running-state, die drei Metrik-Karten (Kosten/Fortschritt/Läufe) aus dem gemeinsamen Partial sprintMetrics, die Aktionen Schließen/Anhalten (data-sprint-action='close'/'stop') und die Aufgabenliste über runningTasks/sprintTask im Modus running. Das Beispiel spiegelt ein echtes Handler-Szenario (Sprint über die Zustands-Sperre, ein abgeschlossener Lauf mit 1,25 USD)." } } },
};

export const BudgetkarteKostenlimit = {
  args: { fixture: "sprint-budget-card" },
  parameters: { docs: { description: { story: "Budget-Karte im Kostenlimit-Zustand: budget-alert mit role=alert und der Ausgabe-gegen-Limit-Zeile, BudgetBadge (danger, Klasse budget-status), dieselben Metriken und Running-Zeilen wie die Lauf-Karte sowie der Budget-anpassen-Link nach /sprint/s1?planen=1#sprint-budget statt Anhalten. Das Beispiel spiegelt das Budget-Szenario des Sprintzeilen-Paritätstests (sprint_finished mit Grund kostenlimit)." } } },
};

export const Planungskarte = {
  args: { fixture: "sprint-planning-card" },
  parameters: { docs: { description: { story: "Planungs-Karte: Readonly-Namensfeld über dsField, das Werte-Formular (value-cards) mit Versuche/Budget/Parallel und werte(event), die Aktionen Zur Übersicht/Schließen/Sprint starten (data-sprint-action='close'/'start'), die Planungszeilen über sprintTask im Modus planning mit Entfernen-Aktion und das Aufgaben-hinzufügen-Details mit hinzu-*-Checkboxen und hinzufügen(event). Das Beispiel spiegelt das Planungs-Setup der Bestands-Tests (Sprint s1, Aufgaben 1/2 im Sprint, 3 frei)." } } },
};

export const MetrikenKostenBekannt = {
  args: { fixture: "sprint-metriken-kosten-bekannt" },
  parameters: { docs: { description: { story: "Der gemeinsame Metrik-Block (sprintMetrics) mit bekannten Kosten: drei metric-card-Karten für Kosten (1.25 USD), Fortschritt (0 / 2) und Läufe (1). Lauf- und Budget-Karte betten dasselbe Partial ein; das Fixture erscheint bytegleich auf der produktiven Laufseite." } } },
};

export const MetrikenKostenUnbekannt = {
  args: { fixture: "sprint-metriken-kosten-unbekannt" },
  parameters: { docs: { description: { story: "Dieselbe Metrik-Karte als ausdrücklich benannter Beispielstate „fehlende Preistabelle“: Die Registry meldet bei fehlender pricing.json unbekannte Kosten (CostKnown=false, leere Währung); die Kosten-Karte zeigt „unbekannt“ statt eines Betrags. Der Go-Test prüft den State bytegleich auf einer echten Seite ohne Preistabelle." } } },
};

// Nur die ID-freien Metriken als LightDark-Matrix: Die Hüllen tragen
// produktive IDs (aufgabe-*, sprint-budget, hinzu-*), die in zwei Theme-
// Zellen doppelt vergeben wären (Vorfall wie bei der mobilen Navigation).
const metrikenMatrix = () => ["sprint-metriken-kosten-bekannt", "sprint-metriken-kosten-unbekannt"]
  .map(name => `<section class="ds-catalog-state"><h3>${name}</h3>${fixtureHtml(name)}</section>`).join("");

export const MetrikenLightDark = {
  render: () => themeMatrix(() => metrikenMatrix()),
  parameters: { docs: { description: { story: "Beide Metrik-Varianten (Kosten bekannt/unbekannt) in beiden produktiven Themes; die ID-tragenden Hüllen haben bewusst keine LightDark-Story (doppelte IDs, siehe Komponentenbeschreibung)." } } },
};
