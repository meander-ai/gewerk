import { fixtureHtml, fixtureNames } from "./fixtures.js";
import { scope, themeMatrix } from "./context.js";

// Die Listen-Zeilen sind <tr>-Elemente aus dem geteilten Go-Partial
// sprintListeZeile; sie werden zum Darstellen in den Tabellenkontext
// eingebettet, den die produktive Seite (sprints.html, liste) sie umgibt.
const tabellenKontext = html =>
  `<table class="ds-table"><tbody>${html}</tbody></table>`;

export default {
  title: "Components / Sprint-Liste",
  tags: ["autodocs"],
  parameters: {
    docs: {
      description: {
        component: "Zeilen der Sprint-Liste aus dem geteilten Go-Partial `sprintListeZeile` in internal/ui/sprints.html (Generator: cmd/fixtures); in JavaScript steht kein Komponentenmarkup. Die Seite /sprint/ trägt seit der Überarbeitung den Pilot-Scope (Penpot „04 Seiten“ → „Sprint-Liste · Desktop“); der Badge je Zeile kommt aus `sprintListEintrag.Badge()` (sprints.go) mit der Statusreihenfolge Fehler → geschlossen → laufend → offen → fertig. Der Fehlertext einer kaputten Sprint-Datei wandert als `title` an Name und Badge. Die `data-label`-Attribute tragen die gestapelte Tabellenansicht schmaler Breakpoints (app.css, `.ds-table`); der mobile Scope bleibt bewusst aus (TestMobileScopeNurStartUndBoard).",
      },
    },
  },
  args: { fixture: "sprint-liste-zeile-laeuft", theme: "dark" },
  argTypes: {
    fixture: { control: "select", options: fixtureNames("sprint-liste") },
    theme: { control: "radio", options: ["light", "dark"] },
  },
  render: args => scope(`<div class="ds-catalog-state ds-catalog-sprintliste">${tabellenKontext(fixtureHtml(args.fixture))}</div>`, { theme: args.theme }),
};

export const Playground = {};

export const Laeuft = {
  args: { fixture: "sprint-liste-zeile-laeuft" },
  parameters: { docs: { description: { story: "Laufender Sprint: Badge-Ton info über `sprintListEintrag.Badge()`, Kosten mit vier Nachkommastellen und Währungscode wie in der produktiven Liste." } } },
};

export const Offen = {
  args: { fixture: "sprint-liste-zeile-offen" },
  parameters: { docs: { description: { story: "Offener, nie gestarteter Sprint: Badge-Ton neutral; unbekannte Kosten erscheinen gedimmt als „unbekannt“ (`.muted`)." } } },
};

export const Fertig = {
  args: { fixture: "sprint-liste-zeile-fertig" },
  parameters: { docs: { description: { story: "Beendeter Sprint ohne Schließen: Badge-Ton success („fertig“ ist der Fallback der Statusreihenfolge, wenn weder Fehler, Schließen, Lauf noch Offenheit greift)." } } },
};

export const Geschlossen = {
  args: { fixture: "sprint-liste-zeile-geschlossen" },
  parameters: { docs: { description: { story: "Geschlossener Sprint: Badge-Ton neutral; die Statusreihenfolge prüft Schließen vor Lauf und Offenheit." } } },
};

export const Kaputt = {
  args: { fixture: "sprint-liste-zeile-kaputt" },
  parameters: { docs: { description: { story: "Nicht lesbare Sprint-Datei: Badge-Ton danger mit dem Fehlertext als `title` an Name und Badge; Fortschritt und Kosten zeigen „—“. Der Go-Test TestSprintListeZeigtKaputteDatei pinnt die sichtbare Markierung." } } },
};

const matrixHtml = () => `<div class="ds-catalog-zeilenmatrix">${fixtureNames("sprint-liste").map(name =>
  `<section class="ds-catalog-state ds-catalog-sprintliste"><h3>${name}</h3>${tabellenKontext(fixtureHtml(name))}</section>`).join("")}</div>`;

export const AlleZustaende = {
  render: () => scope(matrixHtml()),
  parameters: { docs: { description: { story: "Alle fünf Listen-Zustände in einer Matrix statt Story-Vervielfachung; die Zustände folgen der Statusreihenfolge von `sprintListEintrag.Badge()`." } } },
};

export const LightDark = {
  render: () => themeMatrix(() => matrixHtml()),
  parameters: { docs: { description: { story: "Dieselbe Zustandsmatrix in beiden produktiven Themes. Breakpoints (Desktop/Mobil mit gestapelter Tabelle) prüft die vorhandene Browserinfrastruktur für jede Story, nicht eigene benannte Stories." } } },
};
