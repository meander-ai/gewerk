import { fixtureData, fixtureHtml, fixtureNames } from "./fixtures.js";
import { scope, themeMatrix } from "./context.js";

const section = (title, content) => `<section class="ds-catalog-state">
  <h3>${title}</h3>${content}
</section>`;

// Die fachlichen States in Matrix-Reihenfolge; Texte und Töne stehen in den
// Fixture-Daten (produktiver Statustext, Ton aus statusTone beziehungsweise
// mobileSprintStatus für Kostenlimit).
const matrixStates = [
  "status-bereit",
  "status-laeuft",
  "status-fertig",
  "status-wartet",
  "status-wartet-auf-mensch",
  "status-zurueckgestellt",
  "status-kostenlimit",
];

export default {
  title: "Components / Status",
  tags: ["autodocs"],
  parameters: {
    docs: {
      description: {
        component: "Semantischer Status mit Text und Punkt nach Penpot `01 Components`. Alle Stories rendern ausschließlich Fixtures aus dem geteilten Partial `dsStatus` in internal/ui/components.html (Generator: cmd/fixtures); in JavaScript steht kein Komponentenkmarkup mehr. Der Text bleibt immer sichtbar; die Farbe ist nie die einzige Information. Die Fixtures tragen den produktiven Statustext; der Ton kommt aus derselben Abbildung wie in der Produktion (Coverage #11–16).",
      },
    },
  },
  args: { fixture: "status-bereit", theme: "dark" },
  argTypes: {
    fixture: { control: "select", options: fixtureNames("status") },
    theme: { control: "radio", options: ["light", "dark"] },
  },
  render: args => scope(`<div class="ds-catalog-state">${fixtureHtml(args.fixture)}</div>`, { theme: args.theme }),
};

export const Playground = {};

export const Bereit = {
  args: { fixture: "status-bereit" },
  parameters: { docs: { description: { story: "Coverage #11. Fachlicher Default beziehungsweise `bereit` wird auf den neutralen Ton abgebildet; der Go-Test prüft das Fixture-Markup bytegleich in der produktiven Planungszeile." } } },
};

export const Laeuft = {
  args: { fixture: "status-laeuft" },
  parameters: { docs: { description: { story: "Coverage #12. Entspricht `statusTone(\"läuft\") = info`; Text und Ton kommen aus den Fixture-Daten." } } },
};

export const Fertig = {
  args: { fixture: "status-fertig" },
  parameters: { docs: { description: { story: "Coverage #13. Entspricht `statusTone(\"fertig\") = success`." } } },
};

export const Wartet = {
  args: { fixture: "status-wartet" },
  parameters: { docs: { description: { story: "Coverage #14. Gilt auch für den produktiven Text `wartet auf Mensch`, der als eigenes Fixture in Playground und Matrix wählbar ist." } } },
};

export const Zurueckgestellt = {
  args: { fixture: "status-zurueckgestellt" },
  parameters: { docs: { description: { story: "Coverage #15. Entspricht `statusTone(\"zurückgestellt\") = danger`." } } },
};

export const Kostenlimit = {
  args: { fixture: "status-kostenlimit" },
  parameters: { docs: { description: { story: "Coverage #16. Ton und Text leitet das Fixture über denselben produktiven Pfad wie die mobile Startkarte ab (mobileSprintStatus, nicht statusTone); der Go-Test prüft die Bytegleichheit auf der Startseite. Die Budgetansicht trägt zusätzlich die Klasse `budget-status` am selben Partial." } } },
};

export const LightDark = {
  render: () => themeMatrix(() => `<div class="ds-catalog-grid">
    ${matrixStates.map(name => section(fixtureData(name).label, fixtureHtml(name))).join("")}
  </div>`),
  parameters: { docs: { description: { story: "Alle sieben fachlichen States in beiden produktiven Themes; Beschriftungen stammen aus den Fixture-Daten." } } },
};
