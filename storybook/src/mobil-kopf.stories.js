import { fixtureHtml } from "./fixtures.js";
import { scope, themeMatrix } from "./context.js";

export default { title: "Mobil / Kopf" };

// Der produktive mobile Kopf aus dem Partial mobileKopf (chrome.html):
// Marke als Startlink, Menü mit ADR und Einrichten. Der Rahmen ist nur
// Storybook-Chrome und positioniert den fixierten Kopf im Story-Scope.
const rahmen = (html, theme) => scope(`<div class="story-mobile-frame">${html}</div>`, { theme, mobile: true });

export const MobileKopfKontext = {
  render: () => rahmen(fixtureHtml("mobile-kopf-kontext"), "dark"),
};

export const MobileKopfBoard = {
  render: () => rahmen(fixtureHtml("mobile-kopf-board"), "dark"),
};

export const LightDark = {
  render: () => themeMatrix(() => `<div class="story-mobile-frame">${fixtureHtml("mobile-kopf-kontext")}</div>`, { mobile: true }),
};
