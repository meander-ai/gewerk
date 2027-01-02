import { desktopPrototype, mobilePrototype, scope } from "./context.js";

export default { title: "Kontext / Prototypen" };

// Prototyp-Hüllen kombinieren generierte Fixtures aus den geteilten
// Go-Partials. Header, Controls und Tabs kommen aus kontextshell.html,
// der Takeover-Bedienblock aus ctxTakeoverControls. Mobile Titelzeile,
// story-*-Device-Rahmen und Takeover-Interaktions-Hülle bleiben
// ausdrücklich Storybook-seitige Hüllen. TakeoverModeMatrix liegt in
// takeover.stories.js.
const desktop = theme => scope(desktopPrototype(), { theme, className: "ctx-canvas" });
const mobile = theme => scope(mobilePrototype(), { theme, mobile: true, className: "ctx-canvas" });

export const Desktop = { render: () => desktop("dark") };
export const DesktopLight = { render: () => desktop("light") };
export const Mobile = { render: () => mobile("dark") };
export const MobileLight = { render: () => mobile("light") };
