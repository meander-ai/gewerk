import { scope, takeover, themeMatrix } from "./context.js";

export default { title: "Kontext / Takeover" };

export const Create = { render: () => scope(takeover()) };
export const Append = { render: () => scope(takeover({ append: true })) };

export const LightDark = {
  render: () => themeMatrix(() => `<div class="ctx-stack">${takeover()}${takeover({ append: true })}</div>`),
};
