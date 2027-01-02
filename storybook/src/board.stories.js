import { fixtureHtml, fixtureNames } from "./fixtures.js";
import { scope, themeMatrix } from "./context.js";

export default {
  title: "Components / Board",
  tags: ["autodocs"],
  parameters: {
    docs: {
      description: {
        component: "Aufgabenkarten der Desktop-Spalten aus dem geteilten Go-Partial `boardTask` in internal/ui/boardtask.html (Generator: cmd/fixtures); in JavaScript steht kein Komponentenmarkup. Die Seite /board trägt seit der Überarbeitung den Pilot-Scope (Penpot „04 Seiten“ → „Board · Desktop“/„Board · Recovery“); der mobile Scope „board“ und sein Markup bleiben unverändert (TestMobileScopeNurStartUndBoard, TestMobileBoardSpaltenUndAktionen). Die Karte behält die Verhaltens-Haken der Seite: Klasse `task` und `data-task` für `taskOf` im Seiten-JS, die `move`/`advance`-Aufrufsignaturen und den Kontext-Link. „▸ weiter“ fehlt im Endzustand (.End); die Spalten behalten ihre abgeleitete Staatsfarbe als obere Kante (farbe in pages.go).",
      },
    },
  },
  args: { fixture: "board-task-backlog", theme: "dark" },
  argTypes: {
    fixture: { control: "select", options: fixtureNames("board") },
    theme: { control: "radio", options: ["light", "dark"] },
  },
  render: args => scope(`<div class="ds-catalog-state ds-catalog-boardtask" style="max-width:220px">${fixtureHtml(args.fixture)}</div>`, { theme: args.theme }),
};

export const Playground = {};

export const Backlog = {
  args: { fixture: "board-task-backlog" },
  parameters: { docs: { description: { story: "Karte in backlog mit Zug-Knopf „ready“, Weiter-Knopf und Kontext-Link. Der Go-Test TestBoardTaskFixturesErscheinenInProduktion prüft das Fixture bytegleich auf der echten Seite /board." } } },
};

export const Endzustand = {
  args: { fixture: "board-task-end" },
  parameters: { docs: { description: { story: "Karte im Endzustand done: kein Weiter-Knopf (TestKeinWeiterImEndzustand pinnt das produktiv), keine Zug-Knöpfe, Kontext-Link bleibt." } } },
};

export const Fanout = {
  args: { fixture: "board-task-fanout" },
  parameters: { docs: { description: { story: "Karte mit Perspektiven-Zeile (FanoutView: haben/gesamt und offene Perspektiven) und zwei Zug-Knöpfen in Deklarationsreihenfolge." } } },
};

const matrixHtml = () => `<div class="ds-catalog-zeilenmatrix">${fixtureNames("board").map(name =>
  `<section class="ds-catalog-state ds-catalog-boardtask" style="max-width:220px"><h3>${name}</h3>${fixtureHtml(name)}</section>`).join("")}</div>`;

export const AlleZustaende = {
  render: () => scope(matrixHtml()),
  parameters: { docs: { description: { story: "Alle drei Karten-Zustände in einer Matrix statt Story-Vervielfachung." } } },
};

export const LightDark = {
  render: () => themeMatrix(() => matrixHtml()),
  parameters: { docs: { description: { story: "Dieselbe Zustandsmatrix in beiden produktiven Themes. Breakpoints prüft die vorhandene Browserinfrastruktur für jede Story, nicht eigene benannte Stories." } } },
};
