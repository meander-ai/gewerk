import { button } from "./components.js";
import { scope, themeMatrix } from "./context.js";

const state = (title, content, note = "") => `<section class="ds-catalog-state">
  <h3>${title}</h3>${content}${note ? `<p>${note}</p>` : ""}
</section>`;

export default {
  title: "Components / Button",
  tags: ["autodocs"],
  parameters: {
    docs: {
      description: {
        component: "Button-Varianten nach Penpot `01 Components`. Primary, Secondary und Danger verwenden die produktiven CSS-Tokens. Hover wird im Browser gegengeprüft; Focus wird in der eigenen Story tatsächlich fokussiert. Loading ist design-first und hat noch keinen produktiven Anwendungsfall (Coverage #4).",
      },
    },
  },
  args: {
    label: "Sprint starten",
    variant: "primary",
    disabled: false,
    loading: false,
    theme: "dark",
  },
  argTypes: {
    variant: { control: "radio", options: ["primary", "secondary", "danger"] },
    theme: { control: "radio", options: ["light", "dark"] },
    disabled: { control: "boolean" },
    loading: { control: "boolean" },
    label: { control: "text" },
  },
  render: args => scope(`<div class="ds-catalog-state">${button(args)}</div>`, { theme: args.theme }),
};

export const Playground = {};

export const PrimaryDefault = {
  parameters: { docs: { description: { story: "Coverage #1. Entspricht `.button.primary` in der produktiven CSS." } } },
};

export const SecondaryDefault = {
  args: { label: "Sprint planen", variant: "secondary" },
  parameters: { docs: { description: { story: "Coverage #5. Entspricht `.button.secondary` in der produktiven CSS." } } },
};

export const DangerDefault = {
  args: { label: "Sprint schließen", variant: "danger" },
  parameters: { docs: { description: { story: "Coverage #6. Die semantische Danger-Fläche ist jetzt als produktive Komponente vorhanden; ihre fachlichen Einsatzorte werden weiterhin in der Matrix geführt." } } },
};

export const Focus = {
  play: async ({ canvasElement }) => {
    canvasElement.querySelector("button").focus();
  },
  parameters: { docs: { description: { story: "Coverage #2. Die Play-Funktion setzt den echten Tastaturfokus. Penpot-Fläche und -Rahmen werden mit dem produktiven Outline kombiniert." } } },
};

export const Disabled = {
  args: { disabled: true },
  parameters: { docs: { description: { story: "Coverage #3. Verwendet das native `disabled`-Attribut und die generische produktive Disabled-Darstellung." } } },
};

export const Loading = {
  args: { label: "Wird gestartet …", loading: true },
  parameters: { docs: { description: { story: "Coverage #4. `aria-busy` kennzeichnet den ladenden Zustand. Es gibt noch keine produktive Aktion, die diesen State verwendet; die Story ist daher keine Paritätsbehauptung." } } },
};

export const LightDark = {
  render: () => themeMatrix(theme => `<div class="ds-catalog-grid">
    ${state("Primary", button({ label: "Sprint starten", variant: "primary" }))}
    ${state("Secondary", button({ label: "Sprint planen", variant: "secondary" }))}
    ${state("Danger", button({ label: "Sprint schließen", variant: "danger" }))}
    ${state("Disabled", button({ label: "Sprint starten", disabled: true }))}
    ${state("Loading", button({ label: "Wird gestartet …", loading: true }), "Nur Design-State, noch ohne produktive Aktion.")}
  </div>`),
  parameters: { docs: { description: { story: "Dieselbe Komponentenmatrix in beiden produktiven Themes." } } },
};
