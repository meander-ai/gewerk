import { fixtureHtml } from "./fixtures.js";
import { loadingSichtbar, scope, themeMatrix } from "./context.js";

export default { title: "Kontext / States" };

// Der Ladeindikator aus dem Partial ctxLoading als sichtbarer State; produktiv
// startet er versteckt und wird erst vor der normalen Browsernavigation
// eingeblendet (Reload-/Navigationsindikator, kein SSR-Cold-Start).
export const Loading = {
  render: () => scope(loadingSichtbar()),
};

// Der KB-Leerzustand aus dem Partial ctxEmpty (Fixture kb-leer) mit den
// produktiven Texten aus kontext.go.
export const Empty = {
  render: () => scope(fixtureHtml("kb-leer")),
};

// Die Kontext-Fehlerhülle aus dem Partial ctxError (Fixture error-kontext):
// produktiver Titel und Retry-Link aus ctxErrorActions; die Meldung ist der
// deterministische Beispieltext des Fixtures.
export const Error = {
  render: () => scope(fixtureHtml("error-kontext")),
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
  render: () => themeMatrix(() => `<div class="ctx-stack">${loadingSichtbar()}${fixtureHtml("kb-leer")}${fixtureHtml("error-kontext")}${fixtureHtml("summary-messages")}</div>`),
};
