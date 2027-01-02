import { fixtureHtml } from "./fixtures.js";
import { bindKbInteractive, kbInteractive, scope, themeMatrix } from "./context.js";

export default { title: "Kontext / KB" };

// Initialzustand wie in der Produktion: ungecheckt, keine selected-Klasse,
// data-yaml als kanonischer Übernahmeswert aus dem Partial ctxKBSuggestion.
export const VorschlagInitial = {
  render: () => scope(fixtureHtml("kb-vorschlag")),
};

// Ausdrücklicher Beispielstate NACH der Interaktion (angehakt + selected);
// produktiv entsteht dieser Zustand erst durch die Auswahl.
export const SelectedBeispiel = {
  render: () => scope(fixtureHtml("kb-vorschlag-selected-beispiel")),
};

export const AlreadyInContext = {
  render: () => scope(fixtureHtml("kb-already")),
};

// Interaktion mit genau einem Modus (create) und produktivem Leerstart:
// ungecheckt, Button disabled, Panel hidden, Code leer. Karten, Takeover und
// die Modus-Fußnote kommen aus generierten Fixtures (seit Paket D2 auch
// takeover-mode-note-create); bindKbInteractive bleibt die Verhaltens-Bindung.
export const InteraktionCreate = {
  render: () => {
    const root = scope(kbInteractive());
    bindKbInteractive(root);
    return root;
  },
};

export const LightDark = {
  // Matrix-Fixtures mit eigenen HTML-IDs, damit beide Theme-Zellen und die
  // Docs-Seite keine doppelten IDs zeigen (wie bei den Feld-Fixtures).
  render: () => themeMatrix(theme => `<div class="ctx-stack">${fixtureHtml(`kb-vorschlag-matrix-${theme}`)}${fixtureHtml("kb-already")}</div>`),
};
