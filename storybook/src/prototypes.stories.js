import { desktopPrototype, mobilePrototype, scope, takeoverPrototype } from "./context.js";

export default { title: "Kontext / Prototypen" };

const desktop = theme => scope(desktopPrototype(), { theme, className: "ctx-canvas" });
const mobile = theme => scope(mobilePrototype(), { theme, mobile: true, className: "ctx-canvas" });
const takeover = theme => scope(takeoverPrototype(), { theme, className: "ctx-canvas" });

export const Desktop = { render: () => desktop("dark") };
export const DesktopLight = { render: () => desktop("light") };
export const Mobile = { render: () => mobile("dark") };
export const MobileLight = { render: () => mobile("light") };
export const Takeover = { render: () => takeover("dark") };
export const TakeoverLight = { render: () => takeover("light") };
