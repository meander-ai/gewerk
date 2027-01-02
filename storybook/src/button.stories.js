import { fixtureHtml, fixtureNames } from "./fixtures.js";
import { scope, themeMatrix } from "./context.js";

const section = (title, content, note = "") => `<section class="ds-catalog-state">
  <h3>${title}</h3>${content}${note ? `<p>${note}</p>` : ""}
</section>`;

export default {
  title: "Components / Button",
  tags: ["autodocs"],
  parameters: {
    docs: {
      description: {
        component: "Button-Varianten nach Penpot `01 Components`. Alle Stories rendern ausschließlich Fixtures, die der Go-Generator (cmd/fixtures) aus dem geteilten Partial `dsButton` in internal/ui/components.html erzeugt; in JavaScript steht kein Komponentenkmarkup mehr. Primary, Secondary und Danger verwenden die produktiven CSS-Tokens. Hover wird im Browser gegengeprüft; Focus wird in der eigenen Story tatsächlich fokussiert. Loading ist design-first und hat noch keinen produktiven Anwendungsfall (Coverage #4).",
      },
    },
  },
  args: {
    fixture: "button-primary",
    theme: "dark",
  },
  argTypes: {
    fixture: { control: "select", options: fixtureNames("button") },
    theme: { control: "radio", options: ["light", "dark"] },
  },
  render: args => scope(`<div class="ds-catalog-state">${fixtureHtml(args.fixture)}</div>`, { theme: args.theme }),
};

export const Playground = {};

export const PrimaryDefault = {
  args: { fixture: "button-primary" },
  parameters: { docs: { description: { story: "Coverage #1. Entspricht `.button.primary` in der produktiven CSS; das Markup kommt aus dem geteilten Partial `dsButton`. Produktive Primary-Knöpfe mit `onclick` bleiben außerhalb der Fixture-Parität (Coverage-Matrix)." } } },
};

export const SecondaryDefault = {
  args: { fixture: "button-secondary" },
  parameters: { docs: { description: { story: "Coverage #5. Entspricht `.button.secondary` in der produktiven CSS. Die produktiven Submit-Knöpfe (Board, Sprint-Seiten) rendern dasselbe Partial; der Go-Test prüft die Bytegleichheit am Anlegen-Knopf des Boards." } } },
};

export const DangerDefault = {
  args: { fixture: "button-danger" },
  parameters: { docs: { description: { story: "Coverage #6. Designreserve seit 2027-01-02: Die CSS-Klasse `.button.danger` ist vorhanden, aber es gibt keinen produktiven `.button.danger` in den top-level UI-Templates. Das Fixture-Label „Sprint schließen“ ist ein Katalogbeispiel, kein belegter Produktivfall — produktive Close-Aktionen nutzen `.running-close` oder `.button.secondary`. Keine Paritätsbehauptung." } } },
};

export const Focus = {
  args: { fixture: "button-primary" },
  play: async ({ canvasElement }) => {
    canvasElement.querySelector("button").focus();
  },
  parameters: { docs: { description: { story: "Coverage #2. Die Play-Funktion setzt den echten Tastaturfokus. Focus ist ein Browser-Zustand, keine Template-Variante. Penpot-Fläche und -Rahmen werden mit dem produktiven Outline kombiniert." } } },
};

export const Disabled = {
  args: { fixture: "button-primary-disabled" },
  parameters: { docs: { description: { story: "Coverage #3. Das Fixture nutzt das native `disabled`-Attribut aus dem Partial `dsButton` und die generische produktive Disabled-Darstellung." } } },
};

export const Loading = {
  args: { fixture: "button-primary-loading" },
  parameters: { docs: { description: { story: "Coverage #4. Designreserve seit 2027-01-02: `aria-busy` kennzeichnet den ladenden Zustand im Partial, aber kein produktiver Button verwendet ihn — produktiv existiert der separate Seitenindikator `data-ctx-loading`. Die Story ist keine Paritätsbehauptung." } } },
};

export const LightDark = {
  render: () => themeMatrix(() => `<div class="ds-catalog-grid">
    ${section("Primary", fixtureHtml("button-primary"))}
    ${section("Secondary", fixtureHtml("button-secondary"))}
    ${section("Danger", fixtureHtml("button-danger"))}
    ${section("Disabled", fixtureHtml("button-primary-disabled"))}
    ${section("Loading", fixtureHtml("button-primary-loading"), "Nur Design-State, noch ohne produktive Aktion.")}
  </div>`),
  parameters: { docs: { description: { story: "Dieselbe Komponentenmatrix in beiden produktiven Themes; alle Zellen rendern generierte Fixtures." } } },
};
