import { fixtureHtml, fixtureNames } from "./fixtures.js";
import { scope, themeMatrix } from "./context.js";

const section = (title, content) => `<section class="ds-catalog-state">
  <h3>${title}</h3><div class="ds-catalog-field">${content}</div>
</section>`;

export default {
  title: "Components / Feld",
  tags: ["autodocs"],
  parameters: {
    docs: {
      description: {
        component: "Feld mit Label, Input und Hilfe nach Penpot `01 Components`. Alle Stories rendern ausschließlich Fixtures aus dem geteilten Partial `dsField` in internal/ui/components.html (Generator: cmd/fixtures); in JavaScript steht kein Komponentenkmarkup mehr. Default, Focus, Error und Disabled verwenden produktive Tokens. Readonly ist ein eigener produktiver Anwendungsfall und wird nicht als Disabled dargestellt (Coverage #7–10). Playground- und Matrix-Fixtures tragen eigene HTML-IDs, damit die Docs-Seite keine doppelten IDs zeigt.",
      },
    },
  },
  args: {
    fixture: "field-playground-default",
    theme: "dark",
  },
  argTypes: {
    fixture: { control: "select", options: fixtureNames("field") },
    theme: { control: "radio", options: ["light", "dark"] },
  },
  render: args => scope(`<div class="ds-catalog-field">${fixtureHtml(args.fixture)}</div>`, { theme: args.theme }),
};

export const Playground = {};

export const Default = {
  args: { fixture: "field-default" },
  parameters: { docs: { description: { story: "Coverage #7. Label, Mono-Input und Hilfe entsprechen den Penpot-Token-Bindungen; das Markup kommt aus dem Partial `dsField`." } } },
};

export const Focus = {
  args: { fixture: "field-focus" },
  play: async ({ canvasElement }) => {
    canvasElement.querySelector("input").focus();
  },
  parameters: { docs: { description: { story: "Coverage #8. Der echte Input-Fokus zeigt den zweipixeligen Focus-Rahmen. Focus ist ein Browser-Zustand, keine Template-Variante." } } },
};

export const Error = {
  args: { fixture: "field-error" },
  parameters: { docs: { description: { story: "Coverage #9. Designreserve seit 2027-01-02: `aria-invalid` und `aria-describedby` verbinden Input und Fehlerhilfe im Partial; ein produktiver Error-Anwendungsfall existiert nicht (kein `.field.error`/`aria-invalid` außerhalb components.html/Fixtures). Keine Paritätsbehauptung." } } },
};

export const Disabled = {
  args: { fixture: "field-disabled" },
  parameters: { docs: { description: { story: "Coverage #10. Designreserve seit 2027-01-02: Das Fixture nutzt das native `disabled`-Attribut aus dem Partial; ein produktiv disabled Textfeld existiert nicht. Der Readonly-Anwendungsfall ist dagegen real und byte-paritätstestet." } } },
};

export const Readonly = {
  args: { fixture: "field-readonly" },
  parameters: { docs: { description: { story: "Produktiver Sonderfall aus `sprints.html`: Das Fixture trägt dieselben Daten wie das produktive Sprint-Namensfeld; der Go-Test prüft, dass sein Markup bei einem Sprint \"oauth-refresh\" bytegleich auf der Seite erscheint. Readonly bleibt fokussierbar und ist nicht disabled." } } },
};

export const LightDark = {
  render: () => themeMatrix(theme => `<div class="ds-catalog-grid">
    ${section("Default", fixtureHtml(`field-${theme}-default`))}
    ${section("Error", fixtureHtml(`field-${theme}-error`))}
    ${section("Disabled", fixtureHtml(`field-${theme}-disabled`))}
  </div>`),
  parameters: { docs: { description: { story: "Dieselbe Feldmatrix in beiden produktiven Themes. Die Fixtures je Theme tragen eigene HTML-IDs, damit die Docs-Seite eindeutig bleibt." } } },
};
