import { escapeHtml } from "./context.js";

// Foundations-Katalog fürs Storybook: Token-Namen, reine HTML-Bausteine und
// die einzige Lesestelle für die produktiven CSS-Variablen. Die Werte selbst
// stehen bewusst nicht in dieser Datei, sondern werden zur Laufzeit mit
// getComputedStyle aus internal/ui/static/app.css gelesen. Es gibt hier
// keine zweiten Farb-, Font-, Spacing- oder Radiuswerte.

export const colorGroups = [
  {
    title: "Flächen",
    tokens: [
      "--color-surface-base",
      "--color-surface-raised",
      "--color-surface-sunken",
      "--color-surface-overlay",
    ],
  },
  {
    title: "Text",
    tokens: [
      "--color-text-default",
      "--color-text-muted",
      "--color-text-faint",
      "--color-text-inverse",
    ],
  },
  {
    title: "Rahmenfarben",
    tokens: ["--color-border-default", "--color-border-strong"],
  },
  {
    title: "Akzent",
    tokens: [
      "--color-accent-default",
      "--color-accent-hover",
      "--color-accent-surface",
    ],
  },
  {
    title: "Semantik",
    tokens: [
      "--color-semantic-danger",
      "--color-semantic-danger-surface",
      "--color-semantic-warning",
      "--color-semantic-warning-surface",
      "--color-semantic-info",
      "--color-semantic-info-surface",
      "--color-semantic-success",
      "--color-semantic-success-surface",
    ],
  },
  {
    title: "Fokus und Live",
    tokens: ["--color-focus-default", "--color-live-default"],
  },
];

export const fontFamilyTokens = ["--font-family-sans", "--font-family-mono"];

export const fontSizeTokens = [
  "--font-size-xs",
  "--font-size-sm",
  "--font-size-base",
  "--font-size-lg",
  "--font-size-xl",
  "--font-size-display",
];

export const fontWeightTokens = [
  "--font-weight-regular",
  "--font-weight-medium",
  "--font-weight-semibold",
  "--font-weight-bold",
];

export const spacingTokens = [
  "--spacing-1",
  "--spacing-2",
  "--spacing-3",
  "--spacing-4",
  "--spacing-5",
  "--spacing-6",
  "--spacing-7",
  "--spacing-8",
];

export const radiusTokens = ["--radius-sm", "--radius-md", "--radius-lg", "--radius-pill"];

export const borderWidthTokens = ["--border-width-thin", "--border-width-focus"];

export function tokenLabel(name) {
  return String(name).replace(/^--/, "");
}

// Token-Namen werden nur als Namen in var()-Referenzen eingesetzt, niemals
// als Werte. Die Validierung hält Tippfehler und Injection aus den Listen fern.
export function tokenRef(token) {
  const name = String(token);
  if (!/^--[a-z0-9-]+$/.test(name)) {
    throw new Error(`Ungültiger Token-Name: ${name}`);
  }
  return `var(${name})`;
}

export function definedTokenNames(cssSource) {
  return new Set([...String(cssSource).matchAll(/(--[a-z0-9-]+)\s*:/g)].map(match => match[1]));
}

export function missingTokenNames(cssSource, names) {
  const defined = definedTokenNames(cssSource);
  return names.filter(name => !defined.has(name));
}

function row(visual, token, value) {
  return `<div class="ds-foundation-row">
    ${visual}
    <code class="ds-foundation-name">${escapeHtml(tokenLabel(token))}</code>
    <span class="ds-foundation-value">${escapeHtml(value)}</span>
  </div>`;
}

export function colorRow(token, value) {
  return row(`<span class="ds-foundation-visual ds-foundation-swatch" style="background: ${tokenRef(token)}" aria-hidden="true"></span>`, token, value);
}

export function fontFamilyRow(token, value) {
  return row(`<span class="ds-foundation-visual ds-foundation-specimen" style="font-family: ${tokenRef(token)}" aria-hidden="true">Ag</span>`, token, value);
}

export function fontSizeRow(token, value) {
  return row(`<span class="ds-foundation-visual ds-foundation-specimen" style="font-size: ${tokenRef(token)}" aria-hidden="true">Ag</span>`, token, value);
}

export function fontWeightRow(token, value) {
  return row(`<span class="ds-foundation-visual ds-foundation-specimen" style="font-weight: ${tokenRef(token)}" aria-hidden="true">Ag</span>`, token, value);
}

export function spacingRow(token, value) {
  return row(`<span class="ds-foundation-visual ds-foundation-bar" style="width: ${tokenRef(token)}" aria-hidden="true"></span>`, token, value);
}

export function radiusRow(token, value) {
  return row(`<span class="ds-foundation-visual ds-foundation-radius-box" style="border-radius: ${tokenRef(token)}" aria-hidden="true"></span>`, token, value);
}

export function borderRow(token, value) {
  return row(`<span class="ds-foundation-visual ds-foundation-border-box" style="border-width: ${tokenRef(token)}" aria-hidden="true"></span>`, token, value);
}

export function catalogGroup(title, rows) {
  return `<section class="ds-foundation-group">
    <h2 class="ds-foundation-heading">${escapeHtml(title)}</h2>
    <div class="ds-foundation-rows">${rows.join("")}</div>
  </section>`;
}

export const liveNote = "Alle Werte werden zur Laufzeit mit getComputedStyle aus den produktiven CSS-Variablen in internal/ui/static/app.css gelesen.";

export function catalogShell(content) {
  return `<div class="ds-foundation-catalog">${content}<p class="ds-foundation-note">${escapeHtml(liveNote)}</p></div>`;
}

// Die Katalogfunktionen nehmen das Lesen als injizierte Funktion entgegen und
// bleiben dadurch reine String-Bausteine, die auch in Node-Tests laufen.
export function colorCatalog(read) {
  return colorGroups
    .map(group => catalogGroup(group.title, group.tokens.map(token => colorRow(token, read(token)))))
    .join("");
}

export function fontFamilyCatalog(read) {
  return catalogGroup("Schriftfamilien", fontFamilyTokens.map(token => fontFamilyRow(token, read(token))));
}

export function fontSizeCatalog(read) {
  return catalogGroup("Schriftgrößen", fontSizeTokens.map(token => fontSizeRow(token, read(token))));
}

export function fontWeightCatalog(read) {
  return catalogGroup("Schriftgewichte", fontWeightTokens.map(token => fontWeightRow(token, read(token))));
}

export function spacingCatalog(read) {
  return catalogGroup("Abstände", spacingTokens.map(token => spacingRow(token, read(token))));
}

export function radiusCatalog(read) {
  return catalogGroup("Radien", radiusTokens.map(token => radiusRow(token, read(token))));
}

export function borderCatalog(read) {
  return catalogGroup("Rahmenbreiten", borderWidthTokens.map(token => borderRow(token, read(token))));
}

// getComputedStyle löst CSS-Variablen nur für Knoten im Dokument auf. Der
// Scope wird darum zum Lesen kurz angehängt und sofort wieder entfernt;
// Storybook hängt denselben Knoten nach dem Render selbst in die Preview.
export function mountAndFill(root, fill) {
  document.body.append(root);
  try {
    fill(root, name => getComputedStyle(root).getPropertyValue(name).trim());
  } finally {
    root.remove();
  }
  return root;
}

export function fillThemeMatrix(matrix, catalog) {
  for (const panel of matrix.querySelectorAll("[data-storybook-theme]")) {
    const read = name => getComputedStyle(panel).getPropertyValue(name).trim();
    panel.innerHTML = catalogShell(catalog(read));
  }
  return matrix;
}
