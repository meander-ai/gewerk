import { desktopPrototype, mobilePrototype, scope } from "./context.js";

export default { title: "Kontext / Prototypen" };

// Prototyp-Hüllen kombinieren generierte Fixtures aus den geteilten
// Go-Partials. Controls und Tabs kommen seit der Partial-Migration aus den
// Fixtures der Partials ctxControls/ctxTabs, der Takeover-Bedienblock aus
// dem Controls-Fixture von ctxTakeoverControls — dieselbe Quelle wie die
// Produktion. Titelzeile und Device-Rahmen der Mobil-Hülle bleiben
// dokumentierte Übergangsrenderer ohne produktive Gegenstelle. Der frühere
// Takeover-Vergleich ist als ausdrücklich benannte TakeoverModeMatrix nach
// takeover.stories.js umgezogen.
const desktop = theme => scope(desktopPrototype(), { theme, className: "ctx-canvas" });
const mobile = theme => scope(mobilePrototype(), { theme, mobile: true, className: "ctx-canvas" });

export const Desktop = { render: () => desktop("dark") };
export const DesktopLight = { render: () => desktop("light") };
export const Mobile = { render: () => mobile("dark") };
export const MobileLight = { render: () => mobile("light") };
