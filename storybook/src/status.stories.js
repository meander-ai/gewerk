import { statusBadge } from "./components.js";
import { scope, themeMatrix } from "./context.js";

const statuses = [
  ["Bereit", "neutral"],
  ["Läuft", "info"],
  ["Fertig", "success"],
  ["Wartet", "warning"],
  ["Zurückgestellt", "danger"],
  ["Kostenlimit", "danger"],
];

const state = (title, content) => `<section class="ds-catalog-state">
  <h3>${title}</h3>${content}
</section>`;

export default {
  title: "Components / Status",
  tags: ["autodocs"],
  parameters: {
    docs: {
      description: {
        component: "Semantischer Status mit Text und Punkt nach Penpot `01 Components`. Der Text bleibt immer sichtbar; die Farbe ist nie die einzige Information. Die sechs fachlichen States entsprechen Coverage #11–16.",
      },
    },
  },
  args: { label: "Bereit", tone: "neutral", theme: "dark" },
  argTypes: {
    tone: { control: "select", options: ["neutral", "info", "success", "warning", "danger"] },
    theme: { control: "radio", options: ["light", "dark"] },
    label: { control: "text" },
  },
  render: args => scope(`<div class="ds-catalog-state">${statusBadge(args)}</div>`, { theme: args.theme }),
};

export const Playground = {};

export const Bereit = {
  parameters: { docs: { description: { story: "Coverage #11. Fachlicher Default beziehungsweise `bereit` wird auf den neutralen Ton abgebildet." } } },
};

export const Laeuft = {
  args: { label: "Läuft", tone: "info" },
  parameters: { docs: { description: { story: "Coverage #12. Entspricht `statusTone(\"läuft\") = info`." } } },
};

export const Fertig = {
  args: { label: "Fertig", tone: "success" },
  parameters: { docs: { description: { story: "Coverage #13. Entspricht `statusTone(\"fertig\") = success`." } } },
};

export const Wartet = {
  args: { label: "Wartet", tone: "warning" },
  parameters: { docs: { description: { story: "Coverage #14. Gilt auch für den produktiven Text `wartet auf Mensch`." } } },
};

export const Zurueckgestellt = {
  args: { label: "Zurückgestellt", tone: "danger" },
  parameters: { docs: { description: { story: "Coverage #15. Entspricht `statusTone(\"zurückgestellt\") = danger`." } } },
};

export const Kostenlimit = {
  args: { label: "Kostenlimit", tone: "danger" },
  parameters: { docs: { description: { story: "Coverage #16. Wie in der produktiven Sprint-Karte danger; die Ableitung liegt derzeit außerhalb von `statusTone` und bleibt in der Matrix sichtbar." } } },
};

export const LightDark = {
  render: () => themeMatrix(() => `<div class="ds-catalog-grid">
    ${statuses.map(([label, tone]) => state(label, statusBadge({ label, tone }))).join("")}
  </div>`),
  parameters: { docs: { description: { story: "Alle sechs fachlichen States in beiden produktiven Themes." } } },
};
