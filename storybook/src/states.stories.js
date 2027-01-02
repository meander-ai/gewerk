import { fixtureHtml } from "./fixtures.js";
import { empty, errorState, loadingSichtbar, scope, themeMatrix } from "./context.js";

export default { title: "Kontext / States" };

// Der Ladeindikator aus dem Partial ctxLoading als sichtbarer State; produktiv
// startet er versteckt und wird erst vor der normalen Browsernavigation
// eingeblendet (Reload-/Navigationsindikator, kein SSR-Cold-Start).
export const Loading = {
  render: () => scope(loadingSichtbar()),
};

// Empty rendert seit Paket D2 das generierte Fixture kb-empty (Partial
// ctxKbEmpty in kontextstates.html) statt einer Hand-Kopie; die strukturelle
// Gegenprobe steht in context.test.js.
export const Empty = {
  render: () => scope(empty()),
};

// Fehlerhülle seit Paket D2 aus dem Fixture state-error (Partial ctxStateError)
// mit parametrisierter Meldung und dem generierten error-actions-Fixture:
// produktiver Retry-Link statt funktionslosem Button.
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

// Paket D3: die neun seit D1 ohne Story-Nutzung gebliebenen D1-Fixtures
// (kontextstates.html) bekommen genau eine benannte Zustandsmatrix. Alle
// neun sind verifiziert ID-frei — weder das generierte HTML noch die
// Defines in internal/ui/kontextstates.html tragen id-Attribute (auch keine
// template-generierten) —, deshalb genügt eine einzelne Dark-Matrix: Ein
// zusätzliches LightDark wäre technisch zulässig, brächte aber keine neue
// Theme-Abdeckung, die die bestehende LightDark-Story oben mit ihren
// visuellen Baselines (kontext-states-light/-dark) nicht schon lieferte;
// die Matrix dient dem Katalog-Nachweis der neun Fixtures, nicht neuer
// Theme-Prüfung. Die Namen stehen ausdrücklich als Liste, weil die Fixtures
// über die Komponenten kontext-state/kontext-inhalt/kb/takeover verstreut
// sind (kein gemeinsamer fixtureNames()-Aufruf).
const d3FixtureNamen = [
  "state-no-role",
  "explain-report",
  "list-heading-blocks",
  "markdown-block",
  "tokens-footnote-messages",
  "tokens-footnote-markdown",
  "kb-error",
  "takeover-mode-note-append",
  "takeover-none-note",
];

const matrixHtml = () => d3FixtureNamen.map(name =>
  `<section class="ds-catalog-state ds-catalog-zustandsmatrix"><h3>${name}</h3>${fixtureHtml(name)}</section>`).join("");

export const ZustaendeMatrix = {
  render: () => scope(matrixHtml()),
  parameters: { docs: { description: { story: "Die neun seit D1 ohne Story-Nutzung gebliebenen D1-Fixtures aus kontextstates.html in einer benannten Matrix statt Story-Vervielfachung: Zustands-Hülle ohne Rolle, Explain-Bericht, Block-Listen-Kopf, Markdown-Block, beide Token-Fußnoten, KB-Fehlerhülle und die Takeover-Fußnoten append/ohne Modus. Alle neun sind ID-frei (generated-HTML und Defines geprüft), deshalb eine einzelne Dark-Matrix ohne LightDark — die Theme-Darstellung dieser Blocktypen deckt die LightDark-Story oben bereits ab. Markup ausschließlich aus den generierten Fixtures (fixtureHtml), kein Hand-Markup; jsdom-Gegenprobe in context.test.js." } } },
};
