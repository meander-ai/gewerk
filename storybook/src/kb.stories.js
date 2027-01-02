import { bindKbInteractive, kb, kbInteractive, kbSuggestion, scope, themeMatrix } from "./context.js";

export default { title: "Kontext / KB" };

export const Default = {
  render: () => scope(kbSuggestion(kb.default)),
};

export const Selected = {
  render: () => scope(kbSuggestion(kb.selected)),
};

export const AlreadyInContext = {
  render: () => scope(kbSuggestion(kb.already)),
};

export const Interactive = {
  render: () => {
    const root = scope(kbInteractive());
    bindKbInteractive(root);
    return root;
  },
};

export const LightDark = {
  render: () => themeMatrix(() => `<div class="ctx-stack">${kbSuggestion(kb.default)}${kbSuggestion(kb.selected)}${kbSuggestion(kb.already)}</div>`),
};
