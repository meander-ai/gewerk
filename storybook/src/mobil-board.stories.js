import { fixtureHtml, fixtureNames } from "./fixtures.js";
import { scope, themeMatrix } from "./context.js";

// Das mobile Board rendert im Scope data-mobile="board" (Penpot
// „08 · Mobil Board"); scope() setzt genau diesen Scope, die produktiven
// mobile.css-Regeln greifen über die Storybook-Scope-Transformation
// (storybook/.storybook/main.js). Der Wrapper div.mobile-board spiegelt den
// produktiven Wrapper aus board.html.
const mobilScope = (html, theme) => scope(`<div class="mobile-board">${html}</div>`, { theme, mobile: "board" });

// ID-tragende Fixtures (Anlegeformular mit mobile-neu-id/mobile-neu-titel und
// das Gesamte Board, das das Formular enthält) bleiben bewusst aus den
// Matrizen draußen: keine kombinierende LightDark-Matrix über ID-tragende
// Hüllen (doppelte IDs, offener Punkt aus dem Sprint-Detail-Slice).
const matrixNamen = () => fixtureNames("mobile-board").filter(name =>
  name !== "mobile-board-anlegeformular" && name !== "mobile-board-gesamt");

export default {
  title: "Components / Mobil Board",
  tags: ["autodocs"],
  parameters: {
    docs: {
      description: {
        component: "Mobiles Board aus den geteilten Go-Partialen in internal/ui/mobileboard.html (mobileBoardNewTask, mobileBoardTask, mobileBoardColumn, mobileBoard; Generator: cmd/fixtures); in JavaScript steht kein Komponentenmarkup. Das Markup ist gegenüber der bisherigen Inline-Form in board.html bytegleich extrahiert (Render-Diff über fünf Szenarien identisch; mobile_test.go bleibt grün); die Parität prüft TestMobileBoardFixturesErscheinenInProduktion auf Template- und Handler-Ebene. Die Beispieldaten (mobileBoardBeispielDaten in fixtures.go) spiegeln das Szenario aus TestMobileBoardSpaltenUndAktionen: Aufgaben 109/107/108/104/105 mit Zügen über ready/design/doing/review/done, Züge je Aufgabe über Config.AllowedNext wie im Handler, NextID-Vorschlag 110 über den produktiven Helfer nextID. Die Karte behält die Verhaltens-Haken der Seite: Klasse task und data-task für taskOf, die move/advance-Aufrufsignaturen, die Aktionsreihenfolge (Züge vor ▸ weiter vor Kontext) und den Kontext-Link; „▸ weiter“ fehlt im Endzustand (.End).",
      },
    },
  },
  args: { fixture: "mobile-board-gesamt", theme: "dark" },
  argTypes: {
    fixture: { control: "select", options: fixtureNames("mobile-board") },
    theme: { control: "radio", options: ["light", "dark"] },
  },
  render: args => mobilScope(fixtureHtml(args.fixture), args.theme),
};

export const Playground = {};

export const GesamtesBoard = {
  args: { fixture: "mobile-board-gesamt" },
  parameters: { docs: { description: { story: "Der ganze mobile Abschnitt wie auf /board: Anlege-Formular mit NextID-Vorschlag 110 und alle sechs Spalten mit Karten in backlog, review und done sowie leeren Spalten. Das Fixture erscheint bytegleich in der produktiven Seite (Go-Test, Handler-Ebene)." } } },
};

export const Anlegeformular = {
  args: { fixture: "mobile-board-anlegeformular" },
  parameters: { docs: { description: { story: "Aufgabe-anlegen-Klappe mit Kennung (NextID-Vorschlag 110 aus nextID), Titel und secondary Submit über dsButton; onsubmit=\"anlegen(event)\" und die Formular-IDs mobile-neu-id/mobile-neu-titel sind gepinnt (mobile_test.go)." } } },
};

export const KarteBacklog = {
  args: { fixture: "mobile-board-karte-backlog" },
  parameters: { docs: { description: { story: "Karte in backlog (Aufgabe 109): Zug-Knopf „ready“ mit move-Signatur, dann „▸ weiter“, dann Kontext-Link — die gepinnte Entwurfsreihenfolge aus TestMobileBoardSpaltenUndAktionen." } } },
};

export const KarteReview = {
  args: { fixture: "mobile-board-karte-review" },
  parameters: { docs: { description: { story: "Karte in review (Aufgabe 107): Züge „doing“ und „done“ in Spaltenfolge (Config.AllowedNext), dann „▸ weiter“, dann Kontext-Link." } } },
};

export const KarteDone = {
  args: { fixture: "mobile-board-karte-done" },
  parameters: { docs: { description: { story: "Karte im Endzustand done (Aufgabe 104): kein Weiter-Knopf und keine Züge (TestKeinWeiterImEndzustand pinnt das produktiv), der Kontext-Link bleibt." } } },
};

export const SpalteBacklog = {
  args: { fixture: "mobile-board-spalte-backlog" },
  parameters: { docs: { description: { story: "Spalte backlog mit einer Karte; aria-label=\"Spalte backlog\" und der Zähler (1) sind gepinnt." } } },
};

export const SpalteLeer = {
  args: { fixture: "mobile-board-spalte-leer" },
  parameters: { docs: { description: { story: "Leere Spalte ready mit dem Leerzustand mobile-empty (—) und Zähler (0)." } } },
};

export const SpalteReview = {
  args: { fixture: "mobile-board-spalte-review" },
  parameters: { docs: { description: { story: "Spalte review mit zwei Karten (107, 108) in ID-Reihenfolge wie die Projektion sie liefert." } } },
};

export const SpalteDone = {
  args: { fixture: "mobile-board-spalte-done" },
  parameters: { docs: { description: { story: "Spalte done mit zwei Karten im Endzustand (104, 105) — ohne Weiter-Knopf." } } },
};

const matrixHtml = () => matrixNamen().map(name =>
  `<section class="ds-catalog-state"><h3>${name}</h3>${fixtureHtml(name)}</section>`).join("");

export const AlleZustaende = {
  render: () => mobilScope(matrixHtml(), "dark"),
  parameters: { docs: { description: { story: "Alle ID-freien Karten- und Spalten-Zustände in einer Matrix statt Story-Vervielfachung; das ID-tragende Anlegeformular und das Gesamte Board haben eigene Stories." } } },
};

export const LightDark = {
  render: () => themeMatrix(() => matrixHtml(), { mobile: "board" }),
  parameters: { docs: { description: { story: "Dieselbe ID-freie Zustandsmatrix in beiden produktiven Themes im mobilen Scope; bewusst keine Matrix über dem ID-tragenden Anlegeformular (doppelte IDs)." } } },
};
