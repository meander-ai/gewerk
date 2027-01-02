import { fixtureHtml } from "./fixtures.js";
import { scope, takeoverModeMatrix, themeMatrix } from "./context.js";

export default { title: "Kontext / Takeover" };

// Produktive Initialstates aus dem Partial ctxTakeover: leere Auswahl,
// Code "kb: []" beziehungsweise der leere Append-Hinweis.
export const CreateInitial = {
  render: () => scope(fixtureHtml("takeover-create-initial")),
};

export const AppendInitial = {
  render: () => scope(fixtureHtml("takeover-append-initial")),
};

// Ausdrückliche visuelle Beispielstates mit den tatsächlichen
// Registry-Suggestions des Testprojekts.
export const CreateBeispiel = {
  render: () => scope(fixtureHtml("takeover-create-beispiel")),
};

export const AppendBeispiel = {
  render: () => scope(fixtureHtml("takeover-append-beispiel")),
};

// Der einzige erlaubte Modusvergleich, ausdrücklich als Matrix benannt.
export const TakeoverModeMatrix = {
  render: () => scope(takeoverModeMatrix(), { className: "ctx-canvas" }),
};

export const LightDark = {
  render: () => themeMatrix(() => `<div class="ctx-stack">${fixtureHtml("takeover-create-initial")}${fixtureHtml("takeover-append-initial")}</div>`),
};
