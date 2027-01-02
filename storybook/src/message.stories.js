import { messages, message, scope, themeMatrix } from "./context.js";

export default { title: "Kontext / Message" };

export const SystemStable = {
  render: () => scope(message(messages.system)),
};

export const UserFluechtig = {
  render: () => scope(message(messages.user)),
};

export const RolleAuftrag = {
  render: () => scope(`<div class="ctx-stack">${message(messages.role)}${message(messages.assignment)}</div>`),
};

export const MobileVarianten = {
  render: () => scope(`<div class="ctx-stack">${message(messages.mobileSystem)}${message(messages.mobileUser)}</div>`, { mobile: true }),
};

export const LightDark = {
  render: () => themeMatrix(() => `<div class="ctx-stack">${message(messages.system)}${message(messages.user)}</div>`),
};
