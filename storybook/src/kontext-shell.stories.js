import { fixtureHtml, fixtureNames } from "./fixtures.js";
import { scope, themeMatrix } from "./context.js";

// Die Kontext-Shell (Header mit Eyebrow/Titel/Subtitle, Controls-Formular,
// Tabs-Navigation) rendert aus den geteilten Go-Partialen in
// internal/ui/kontextshell.html (ctxShellHeader, ctxControls, ctxTabs;
// Generator: cmd/fixtures); in JavaScript steht kein Komponentenmarkup.
// Das Markup ist gegenüber der bisherigen Inline-Form in kontext.html
// bytegleich (kontext_test.go bleibt grün); die Parität prüft
// TestKontextShellFixturesErscheinenInProduktion. Die Beispieldaten spiegeln
// das Kontext-Testprojekt (kontextShellBeispielDaten in fixtures.go:
// Aufgabe 104 „OAuth Refresh“, Rolle dev, Spalte backlog); die URLs entstehen
// über denselben Helfer wie in der Produktion (kontextURL). Der Wrapper
// div.ctx-desktop ist nur die Scope-Hülle wie in der Produktion, kein
// Komponentenmarkup.
const shellScope = (html, theme) => scope(`<div class="ctx-desktop">${html}</div>`, { theme });

export default {
  title: "Kontext / Shell",
  tags: ["autodocs"],
  parameters: {
    docs: {
      description: {
        component: "Shell der Kontextseite aus den geteilten Go-Partialen in internal/ui/kontextshell.html (Generator: cmd/fixtures); in JavaScript steht kein Komponentenmarkup. Header (ctxShellHeader) mit Eyebrow „AUFGABE / KONTEXT“, Titel und Subtitle, Controls-Formular (ctxControls) als GET-Formular mit Rollen-/Format-/Sicht-Selects (onchange-Submit), Desktop-Link über kontextURL und noscript-Knopf hinter dem Roles-Guard, sowie die Tabs-Navigation (ctxTabs) mit aktivem Kontext-Link (class ‚on‘, aria-current=\"page\"). Die Zustände decken mit/ohne Roles, Explain an/aus und den Desktop-Zustand ab; die Parität mit der Produktivseite prüft TestKontextShellFixturesErscheinenInProduktion.",
      },
    },
  },
  args: { fixture: "kontext-shell-header", theme: "dark" },
  argTypes: {
    fixture: { control: "select", options: fixtureNames("kontext-shell") },
    theme: { control: "radio", options: ["light", "dark"] },
  },
  render: args => shellScope(fixtureHtml(args.fixture), args.theme),
};

export const Playground = {};

export const ShellHeader = {
  args: { fixture: "kontext-shell-header" },
  parameters: { docs: { description: { story: "Header mit Roles: Eyebrow, Titel #104 · OAuth Refresh, Subtitle (Spalte backlog · Rolle dev · serielle Message-Liste) und das Controls-Formular mit gewählter Rolle dev, Format Messages und Sicht Prompt." } } },
};

export const ShellHeaderOhneRollen = {
  args: { fixture: "kontext-shell-header-ohne-rollen" },
  parameters: { docs: { description: { story: "Header ohne Roles: Der Roles-Guard lässt das Controls-Formular weg; Eyebrow, Titel und Subtitle bleiben (produktiv der Fall „Keine Rolle definiert“)." } } },
};

export const ControlsPrompt = {
  args: { fixture: "kontext-shell-controls" },
  parameters: { docs: { description: { story: "Controls-Formular im Prompt-Zustand: GET-Formular nach /aufgabe/104 mit hidden tab=kontext, Rollen-/Format-/Sicht-Selects mit onchange-Submit, Desktop-Link über kontextURL (forceDesktop) und noscript-Knopf „Anzeigen“." } } },
};

export const ControlsExplain = {
  args: { fixture: "kontext-shell-controls-explain" },
  parameters: { docs: { description: { story: "Controls im Explain-Zustand: Sicht „Warum“ gewählt, Format auf Markdown normalisiert (wie die Produktions-Normalisierung in loadKontext); der onchange-Handler des Sicht-Selects schaltet das Format beim Wechsel auf Markdown." } } },
};

export const ControlsDesktop = {
  args: { fixture: "kontext-shell-controls-desktop" },
  parameters: { docs: { description: { story: "Controls im Desktop-Zustand (desktop=1): zusätzliches hidden-Feld desktop=1 und Desktop-Link, dessen URL den View-State einschließlich desktop=1 erhält (kontextURL)." } } },
};

export const TabsKontextAktiv = {
  args: { fixture: "kontext-shell-tabs" },
  parameters: { docs: { description: { story: "Tabs-Navigation „Aufgabenbereiche“ mit Verlauf, Beschreibung und dem aktiven Kontext-Link (class ‚on‘, aria-current=\"page\"); die Kontext-URL erhält den View-State über kontextURL." } } },
};

const matrixHtml = () => fixtureNames("kontext-shell").map(name =>
  `<section class="ds-catalog-state"><h3>${name}</h3>${fixtureHtml(name)}</section>`).join("");

export const AlleZustaende = {
  render: () => shellScope(matrixHtml(), "dark"),
  parameters: { docs: { description: { story: "Alle sechs Shell-Fixtures in einer Matrix statt Story-Vervielfachung." } } },
};

export const LightDark = {
  render: () => themeMatrix(() => `<div class="ctx-desktop">${matrixHtml()}</div>`),
  parameters: { docs: { description: { story: "Dieselbe Shell-Matrix in beiden produktiven Themes." } } },
};
