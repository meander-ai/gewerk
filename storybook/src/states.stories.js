import { empty, error, loading, scope, summary, themeMatrix } from "./context.js";

export default { title: "Kontext / States" };

export const Loading = { render: () => scope(loading()) };
export const Empty = { render: () => scope(empty()) };
export const Error = { render: () => scope(error()) };
export const Summary = { render: () => scope(summary()) };
export const SummaryMobile = { render: () => scope(summary({ mobile: true }), { mobile: true }) };

export const LightDark = {
  render: () => themeMatrix(() => `<div class="ctx-stack">${loading()}${empty()}${error()}${summary()}</div>`),
};
