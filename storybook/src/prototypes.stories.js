import { desktopPrototype, mobilePrototype, scope } from "./context.js";

export default { title: "Kontext / Prototypen" };

// Prototyp-Hüllen kombinieren generierte Fixtures aus den geteilten
// Go-Partials. Header, Controls und Tabs der Kontext-Shell kommen aus den
// Shell-Fixtures (kontextshell.html); als dokumentierte Übergangsrenderer
// bleiben die mobile Titelzeile, der Device-Rahmen und die
// Takeover-Interaktions-Hülle. Der frühere Takeover-Vergleich ist als
// ausdrücklich benannte TakeoverModeMatrix nach takeover.stories.js
// umgezogen.
const desktop = theme => scope(desktopPrototype(), { theme, className: "ctx-canvas" });
const mobile = theme => scope(mobilePrototype(), { theme, mobile: true, className: "ctx-canvas" });

export const Desktop = { render: () => desktop("dark") };
export const DesktopLight = { render: () => desktop("light") };
export const Mobile = { render: () => mobile("dark") };
export const MobileLight = { render: () => mobile("light") };
