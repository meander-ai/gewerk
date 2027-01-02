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
// Die abschließende Fußnote der Matrix bleibt bewusst inline (Storybook-only,
// kein 1:1-Produktionsblock); die Modus-Fußnoten der Interaktion kommen aus
// den Fixtures takeover-mode-note-create/-append.
export const TakeoverModeMatrix = {
  render: () => scope(takeoverModeMatrix(), { className: "ctx-canvas" }),
};

// Light/Dark je genau einem Modus: Doppelmodus nur in der ausdrücklich
// benannten TakeoverModeMatrix.
export const CreateLightDark = {
  render: () => themeMatrix(() => fixtureHtml("takeover-create-initial")),
};

export const AppendLightDark = {
  render: () => themeMatrix(() => fixtureHtml("takeover-append-initial")),
};
