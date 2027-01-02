import { field } from "./components.js";
import { scope, themeMatrix } from "./context.js";

const example = (id, options = {}) => field({
  id,
  label: "Sprint-Kennung",
  value: "oauth-refresh",
  help: "Eindeutige Kennung der Sprint-Datei.",
  ...options,
});

const state = (title, content) => `<section class="ds-catalog-state">
  <h3>${title}</h3><div class="ds-catalog-field">${content}</div>
</section>`;

export default {
  title: "Components / Feld",
  tags: ["autodocs"],
  parameters: {
    docs: {
      description: {
        component: "Feld mit Label, Input und Hilfe nach Penpot `01 Components`. Default, Focus, Error und Disabled verwenden produktive Tokens. Readonly ist ein eigener produktiver Anwendungsfall und wird nicht als Disabled dargestellt (Coverage #7–10).",
      },
    },
  },
  args: {
    id: "ds-field-playground",
    label: "Sprint-Kennung",
    value: "oauth-refresh",
    help: "Eindeutige Kennung der Sprint-Datei.",
    state: "default",
    readonly: false,
    theme: "dark",
  },
  argTypes: {
    state: { control: "radio", options: ["default", "error", "disabled"] },
    theme: { control: "radio", options: ["light", "dark"] },
    readonly: { control: "boolean" },
    id: { control: "text" },
    label: { control: "text" },
    value: { control: "text" },
    help: { control: "text" },
  },
  render: args => scope(`<div class="ds-catalog-field">${field(args)}</div>`, { theme: args.theme }),
};

export const Playground = {};

export const Default = {
  args: { id: "ds-field-default" },
  parameters: { docs: { description: { story: "Coverage #7. Label, Mono-Input und Hilfe entsprechen den Penpot-Token-Bindungen." } } },
};

export const Focus = {
  args: { id: "ds-field-focus" },
  play: async ({ canvasElement }) => {
    canvasElement.querySelector("input").focus();
  },
  parameters: { docs: { description: { story: "Coverage #8. Der echte Input-Fokus zeigt den zweipixeligen Focus-Rahmen." } } },
};

export const Error = {
  args: {
    id: "ds-field-error",
    state: "error",
    help: "Diese Kennung wird bereits verwendet.",
  },
  parameters: { docs: { description: { story: "Coverage #9. `aria-invalid` und `aria-describedby` verbinden Input und Fehlerhilfe." } } },
};

export const Disabled = {
  args: {
    id: "ds-field-disabled",
    state: "disabled",
    help: "Dieses Feld ist derzeit nicht verfügbar.",
  },
  parameters: { docs: { description: { story: "Coverage #10. Verwendet das native `disabled`-Attribut." } } },
};

export const Readonly = {
  args: {
    id: "ds-field-readonly",
    readonly: true,
    help: "Kennung der Sprint-Datei; das Umbenennen bleibt der CLI vorbehalten.",
  },
  parameters: { docs: { description: { story: "Produktiver Sonderfall aus `sprints.html`: readonly bleibt fokussierbar und ist nicht disabled." } } },
};

export const LightDark = {
  render: () => themeMatrix(theme => `<div class="ds-catalog-grid">
    ${state("Default", example(`ds-field-${theme}-default`))}
    ${state("Error", example(`ds-field-${theme}-error`, { state: "error", help: "Diese Kennung wird bereits verwendet." }))}
    ${state("Disabled", example(`ds-field-${theme}-disabled`, { state: "disabled", help: "Dieses Feld ist derzeit nicht verfügbar." }))}
  </div>`),
  parameters: { docs: { description: { story: "Dieselbe Feldmatrix in beiden produktiven Themes; alle HTML-IDs sind eindeutig." } } },
};
