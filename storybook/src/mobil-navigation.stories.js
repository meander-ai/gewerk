import { fixtureHtml } from "./fixtures.js";
import { scope } from "./context.js";

export default { title: "Mobil / Navigation" };

// Die produktive mobile Navigation aus dem Partial mobileNavigation
// (chrome.html): genau ein aktiver Link mit aria-current="page" und den
// produktiven Linkzielen. Im Kontext ist „Aufgaben“ aktiv, nicht Board.
// Eine Light/Dark-Matrix gibt es hier bewusst nicht: Die statische ID
// mobile-probleme-zahl des Partials darf nicht doppelt im Dokument stehen.
const rahmen = (html, theme) => scope(`<div class="story-mobile-frame">${html}</div>`, { theme, mobile: true });

export const NavigationSprintAktiv = {
  render: () => rahmen(fixtureHtml("navigation-sprint"), "dark"),
};

export const NavigationBoardAktiv = {
  render: () => rahmen(fixtureHtml("navigation-board"), "dark"),
};

export const NavigationAufgabenAktivKontext = {
  render: () => rahmen(fixtureHtml("navigation-aufgaben"), "dark"),
};
