import { fixtureHtml, fixtureNames } from "./fixtures.js";
import { scope, themeMatrix } from "./context.js";

// Die mobilen Startkarten rendern im Scope data-mobile="start" (Penpot
// „02 Prototype“ → „07 · Mobil Startseite“); scope() setzt genau diesen
// Scope, die produktiven mobile.css-Regeln greifen über die Storybook-
// Scope-Transformation (storybook/.storybook/main.js). Die Add-Karte trägt
// die produktive Checkbox-ID mobile-hinzu-*; wie beim Sprint-Detail-Slice
// und beim Mobil Board gibt es deshalb bewusst keine kombinierende Matrix-
// oder LightDark-Story über ihr — doppelt vergebene IDs wären ein Befund,
// kein Katalogfeature.
const mobilScope = (html, theme) => scope(`<div class="mobile-start">${html}</div>`, { theme, mobile: "start" });

export default {
  title: "Components / Mobile Startkarte",
  tags: ["autodocs"],
  parameters: {
    docs: {
      description: {
        component: "Karten der mobilen Sprint-Startseite aus den geteilten Go-Partialen in internal/ui/mobilecards.html (Generator: cmd/fixtures); in JavaScript steht kein Komponentenmarkup. Das Markup ist gegenüber der bisherigen Inline-Form unverändert (mobile_test.go bleibt grün); die Parität prüft TestMobileKartenFixturesErscheinenInProduktion. Das Beispiel-Szenario ist ein beendeter Sprint mit Kostenlimit (mobileBeispielDaten in fixtures.go, abgeleitet über mobileSprintStatus wie in der Produktion).",
      },
    },
  },
  args: { fixture: "mobile-sprint-card-kostenlimit", theme: "dark" },
  argTypes: {
    fixture: { control: "select", options: fixtureNames("mobile-start") },
    theme: { control: "radio", options: ["light", "dark"] },
  },
  render: args => mobilScope(fixtureHtml(args.fixture), args.theme),
};

export const Playground = {};

export const SprintkarteKostenlimit = {
  args: { fixture: "mobile-sprint-card-kostenlimit" },
  parameters: { docs: { description: { story: "Sprint-Karte im Kostenlimit-Zustand: Status-Badge danger über dsStatus, Meta aus mobileSprintStatus, Fortschrittsbalken, Zusammenfassung mit mobileGeld (5,00 € von 5,00 €) und der Budget-anpassen-Link statt Starten/Anhalten." } } },
};

export const AufgabenHinzufuegen = {
  args: { fixture: "mobile-add-card" },
  parameters: { docs: { description: { story: "Karte „Aufgaben hinzufügen“ mit Checkbox-Zeilen (IDs mobile-hinzu-*) und secondary Submit über dsButton; erscheint produktiv nur bei offenem, nicht laufendem Sprint." } } },
};

export const WerteFormular = {
  args: { fixture: "mobile-values-card" },
  parameters: { docs: { description: { story: "Werte-Formular (Versuche/Budget/Parallel) mit drei kompakten Feldern und secondary Submit; leere Budget-Anzeige über placeholder „keins“." } } },
};

export const ProblemeLink = {
  args: { fixture: "mobile-problems-link" },
  parameters: { docs: { description: { story: "Probleme-Zusammenfassung als Link nach /probleme mit Zähler (2 Probleme) und Pfeil; ohne bekannte Zahl zeigt sie nur „Probleme“." } } },
};

// Die ID-tragende Add-Karte (mobile-hinzu-*) bleibt bewusst aus den Matrizen
// draußen; sie hat eine eigene Story (AufgabenHinzufuegen). Matrix und
// LightDark zeigen die ID-freien Karten.
const matrixNamen = () => fixtureNames("mobile-start").filter(name => name !== "mobile-add-card");

const matrixHtml = () => matrixNamen().map(name =>
  `<section class="ds-catalog-state"><h3>${name}</h3>${fixtureHtml(name)}</section>`).join("");

export const AlleKarten = {
  render: () => mobilScope(matrixHtml(), "dark"),
  parameters: { docs: { description: { story: "Alle ID-freien Karten des mobilen Starts in einer Matrix statt Story-Vervielfachung; die ID-tragende Add-Karte hat eine eigene Story." } } },
};

export const LightDark = {
  render: () => themeMatrix(theme => matrixHtml(), { mobile: "start" }),
  parameters: { docs: { description: { story: "Dieselbe ID-freie Kartenmatrix in beiden produktiven Themes im mobilen Scope; bewusst keine Matrix über der ID-tragenden Add-Karte (doppelte IDs mobile-hinzu-*)." } } },
};
