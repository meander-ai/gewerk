import { desktopPrototype, mobilePrototype, scope } from "./context.js";

export default { title: "Kontext / Prototypen" };

// Prototyp-Hüllen kombinieren generierte Fixtures aus den geteilten
// Go-Partials. Header, Controls und Tabs der Kontext-Shell kommen aus den
// Shell-Fixtures (kontextshell.html); Listen-Köpfe und Fußnoten seit Paket
// D2 aus den D1-Fixtures (kontextstates.html: list-heading-messages,
// exchange-footnote, takeover-readonly-note). Als dokumentierte Hüllen ohne
// eigenes Partial bleiben die mobile Titelzeile, der Device-Rahmen, die
// KB-Überschrift mit Zählern und die Takeover-Interaktions-Hülle
// (Knopf/Panel mit data-action-Haken). Der frühere Takeover-Vergleich ist
// als ausdrücklich benannte TakeoverModeMatrix nach takeover.stories.js
// umgezogen.
const desktop = theme => scope(desktopPrototype(), { theme, className: "ctx-canvas" });
const mobile = theme => scope(mobilePrototype(), { theme, mobile: true, className: "ctx-canvas" });

export const Desktop = { render: () => desktop("dark") };
export const DesktopLight = { render: () => desktop("light") };
export const Mobile = { render: () => mobile("dark") };
export const MobileLight = { render: () => mobile("light") };
