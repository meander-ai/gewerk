import { scope, themeMatrix } from "./context.js";
import {
  borderCatalog,
  catalogShell,
  colorCatalog,
  fillThemeMatrix,
  fontFamilyCatalog,
  fontSizeCatalog,
  fontWeightCatalog,
  mountAndFill,
  radiusCatalog,
  spacingCatalog,
} from "./foundations.js";

// Einzelner Scope: kurz anhängen, Token-Werte lesen, Katalog füllen.
// Das Lesen selbst liegt in mountAndFill aus foundations.js.
const foundationScope = (theme, catalog) => mountAndFill(scope("", { theme }), (root, read) => {
  root.innerHTML = catalogShell(catalog(read));
});

export default {
  title: "Foundations / Tokens",
  tags: ["autodocs"],
  parameters: {
    docs: {
      description: {
        component: "Übersicht über die produktiven Design-Tokens aus internal/ui/static/app.css: Farben in Light und Dark, Typografie, Spacing sowie Radien und Rahmenbreiten. Alle angezeigten Werte werden zur Laufzeit live aus den CSS-Variablen gelesen; die Stories enthalten keine eigenen Token-Werte.",
      },
    },
  },
};

export const FarbenLightDark = {
  name: "Farben · Light/Dark",
  render: () => mountAndFill(themeMatrix(() => ""), matrix => fillThemeMatrix(matrix, colorCatalog)),
  parameters: {
    docs: {
      description: {
        story: "Alle Farb-Tokens mit Farbfeld, Token-Namen und live gelesenem Wert in einer Light/Dark-Matrix. Gleiche Token-Namen, themeabhängige Werte: Jede Spalte liest den jeweils aktiven Wert aus denselben produktiven Variablen.",
      },
    },
  },
};

export const TypografieFamilien = {
  name: "Typografie · Familien",
  render: () => foundationScope("dark", fontFamilyCatalog),
  parameters: {
    docs: {
      description: {
        story: "Die produktiven Schriftfamilien-Tokens mit Beispielbuchstaben in der jeweiligen Familie. Darstellung und ausgegebener Wert stammen aus derselben CSS-Variable.",
      },
    },
  },
};

export const TypografieGroessen = {
  name: "Typografie · Größen",
  render: () => foundationScope("dark", fontSizeCatalog),
  parameters: {
    docs: {
      description: {
        story: "Schriftgrößen-Tokens von xs bis display als Beispielbuchstaben in der jeweiligen Größe. Darstellung und ausgegebener Wert stammen aus derselben CSS-Variable.",
      },
    },
  },
};

export const TypografieGewichte = {
  name: "Typografie · Gewichte",
  render: () => foundationScope("dark", fontWeightCatalog),
  parameters: {
    docs: {
      description: {
        story: "Schriftgewichte-Tokens von regular bis bold als Beispielbuchstaben in der jeweiligen Gewichtung. Darstellung und ausgegebener Wert stammen aus derselben CSS-Variable.",
      },
    },
  },
};

export const SpacingSkala = {
  name: "Spacing · Skala",
  render: () => foundationScope("dark", spacingCatalog),
  parameters: {
    docs: {
      description: {
        story: "Abstands-Tokens als Balken in der jeweiligen Breite. Balkenbreite und ausgegebener Wert stammen aus derselben produktiven CSS-Variable.",
      },
    },
  },
};

export const RadienSkala = {
  name: "Radien & Rahmen · Radien",
  render: () => foundationScope("dark", radiusCatalog),
  parameters: {
    docs: {
      description: {
        story: "Radien-Tokens als Boxen mit der jeweiligen Eckenrundung bis zur Pill-Form. Darstellung und ausgegebener Wert stammen aus derselben CSS-Variable.",
      },
    },
  },
};

export const RahmenSkala = {
  name: "Radien & Rahmen · Rahmenbreiten",
  render: () => foundationScope("dark", borderCatalog),
  parameters: {
    docs: {
      description: {
        story: "Rahmenbreiten-Tokens als Boxen mit der jeweiligen Strichstärke. Darstellung und ausgegebener Wert stammen aus derselben CSS-Variable.",
      },
    },
  },
};
