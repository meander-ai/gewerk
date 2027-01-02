import { fixtureHtml } from "./fixtures.js";
import { scope, themeMatrix } from "./context.js";

export default { title: "Kontext / Message" };

// Alle Message-Stories rendern generierte Fixtures aus dem Partial ctxMessage
// (kontext.html). Wie in der Produktion trägt die Basis immer ctx-mobile;
// compact (Rolle/Auftrag) ergänzt ctx-compact ctx-mobile-compact. Mobil und
// Desktop unterscheiden sich nur über den Scope data-mobile.

export const SystemStable = {
  render: () => scope(fixtureHtml("message-system")),
};

export const UserFluechtig = {
  render: () => scope(fixtureHtml("message-user")),
};

export const RolleAuftrag = {
  render: () => scope(`<div class="ctx-stack">${fixtureHtml("message-rolle")}${fixtureHtml("message-auftrag")}</div>`),
};

export const MobileVarianten = {
  render: () => scope(`<div class="ctx-stack">${fixtureHtml("message-system")}${fixtureHtml("message-user")}</div>`, { mobile: true }),
};

export const MobileKompakt = {
  render: () => scope(`<div class="ctx-stack">${fixtureHtml("message-rolle")}${fixtureHtml("message-auftrag")}</div>`, { mobile: true }),
};

export const LightDark = {
  render: () => themeMatrix(() => `<div class="ctx-stack">${fixtureHtml("message-system")}${fixtureHtml("message-user")}</div>`),
};
