import { fixtureHtml } from "./fixtures.js";
import { empty, errorState, loadingSichtbar, scope, themeMatrix } from "./context.js";

export default { title: "Kontext / States" };

// Der Ladeindikator aus dem Partial ctxLoading als sichtbarer State; produktiv
// startet er versteckt und wird erst vor der normalen Browsernavigation
// eingeblendet (Reload-/Navigationsindikator, kein SSR-Cold-Start).
export const Loading = {
  render: () => scope(loadingSichtbar()),
};

// Empty bleibt ein dokumentierter Übergangsrenderer ohne produktive
// Designänderung; die strukturelle Gegenprobe steht in context.test.js.
export const Empty = {
  render: () => scope(empty()),
};

// Fehlerhülle mit dem generierten ctxErrorActions-Fixture: produktiver
// Retry-Link statt funktionslosem Button.
export const Error = {
  render: () => scope(errorState("Die Registry meldet: Projektkonfiguration ungültig.")),
};

// Summary wie in der Produktion: immer ctx-mobile und Footer; Desktop und
// Mobil unterscheiden sich nur über den Scope data-mobile, nicht über Klassen.
export const Summary = {
  render: () => scope(fixtureHtml("summary-messages")),
};

export const SummaryMobile = {
  render: () => scope(fixtureHtml("summary-messages"), { mobile: true }),
};

export const LightDark = {
  render: () => themeMatrix(() => `<div class="ctx-stack">${loadingSichtbar()}${empty()}${errorState("Die Registry meldet: Projektkonfiguration ungültig.")}${fixtureHtml("summary-messages")}</div>`),
};
