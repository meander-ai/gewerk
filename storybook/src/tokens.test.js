import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import {
  borderWidthTokens,
  colorGroups,
  fontFamilyTokens,
  fontSizeTokens,
  fontWeightTokens,
  radiusTokens,
  spacingTokens,
} from "./foundations.js";

const read = path => readFileSync(new URL(path, import.meta.url), "utf8");
const catalog = JSON.parse(read("../../docs/design-tokens/gewerk.tokens.json"));
const app = read("../../internal/ui/static/app.css");

const lightBlock = app.split(":root {", 2)[1].split("}", 1)[0];
const darkBlock = app.split("@media (prefers-color-scheme: dark) {", 2)[1]
  .split(":root {", 2)[1].split("}", 1)[0];

function variables(block) {
  return Object.fromEntries([...block.matchAll(/--([\w-]+)\s*:\s*([^;]+);/g)]
    .map(match => [match[1], match[2].trim()]));
}

const light = variables(lightBlock);
const dark = variables(darkBlock);

function cssName(tokenName) {
  return tokenName.split(".").map(part => part
    .replace(/([a-z0-9])([A-Z])/g, "$1-$2")
    .toLowerCase())
    .join("-");
}

function fontName(value) {
  return value.trim().replace(/^(["'])(.*)\1$/, "$2");
}

function valueMatches(token, cssValue) {
  if (token.type === "fontFamilies") {
    if (!Array.isArray(token.value)) return false;
    const actual = cssValue.split(",").map(fontName);
    const expected = token.value.map(fontName);
    return actual.length > expected.length && expected.every((value, index) => actual[index] === value);
  }
  return cssValue.trim() === String(token.value).trim();
}

function mismatches(set, values) {
  const problems = [];
  for (const [name, token] of Object.entries(set)) {
    const variable = cssName(name);
    if (!(variable in values)) {
      problems.push(`${name}: --${variable} fehlt`);
    } else if (!valueMatches(token, values[variable])) {
      problems.push(`${name}: JSON ${JSON.stringify(token.value)} != CSS ${values[variable]}`);
    }
  }
  return problems;
}

const listedTokens = [
  ...colorGroups.flatMap(group => group.tokens),
  ...fontFamilyTokens,
  ...fontSizeTokens,
  ...fontWeightTokens,
  ...spacingTokens,
  ...radiusTokens,
  ...borderWidthTokens,
];

test("Token-Austauschformat benennt Quelle, Sets und Themes eindeutig", () => {
  assert.equal(catalog.format, 1);
  assert.equal(catalog.source.file, "Startseite Pilot");
  const sourceInstance = new URL(catalog.source.instance);
  assert.ok(["http:", "https:"].includes(sourceInstance.protocol));
  assert.equal(catalog.source.instance, sourceInstance.origin);
  assert.ok(Number.isInteger(catalog.source.revision) && catalog.source.revision > 0);
  assert.deepEqual(Object.keys(catalog.sets).sort(), ["dark", "gewerk"]);
  assert.deepEqual(catalog.themes.light, { group: "color-scheme", sets: ["gewerk"] });
  assert.deepEqual(catalog.themes.dark, { group: "color-scheme", sets: ["dark"] });
});

test("Beide Sets enthalten dieselben 49 Tokens und decken die CSS-Variablen ab", () => {
  const lightNames = Object.keys(catalog.sets.gewerk);
  const darkNames = Object.keys(catalog.sets.dark);
  assert.equal(lightNames.length, 49);
  assert.equal(darkNames.length, 49);
  assert.deepEqual([...lightNames].sort(), [...darkNames].sort());
  assert.equal(Object.keys(light).length, 49);
  assert.deepEqual(
    lightNames.map(cssName).sort(),
    Object.keys(light).sort(),
  );
  assert.equal(Object.keys(dark).length, 23);
  for (const variable of Object.keys(dark)) {
    const tokenName = lightNames.find(name => cssName(name) === variable);
    assert.ok(tokenName, `Dark-Variable ohne Token: ${variable}`);
    assert.equal(catalog.sets.dark[tokenName].type, "color", variable);
  }
});

test("Light-Set und produktive Light-Variablen haben identische Werte", () => {
  assert.deepEqual(mismatches(catalog.sets.gewerk, light), []);
});

test("Dark-Set überschreibt nur Farben und erbt alle anderen Werte", () => {
  const problems = [];
  for (const [name, token] of Object.entries(catalog.sets.dark)) {
    const values = token.type === "color" ? dark : light;
    problems.push(...mismatches({ [name]: token }, values));
    if (token.type !== "color") {
      assert.deepEqual(token.value, catalog.sets.gewerk[name].value, name);
    }
  }
  assert.deepEqual(problems, []);
});

test("Font-Fallbacks bleiben produktiv, ohne die Penpot-Grundfamilie zu verändern", () => {
  for (const name of ["font.family.sans", "font.family.mono"]) {
    const token = catalog.sets.gewerk[name];
    const actual = light[cssName(name)].split(",").map(fontName);
    assert.deepEqual(actual.slice(0, token.value.length), token.value);
    assert.ok(actual.length > token.value.length, `${name} braucht produktive Fallbacks`);
  }
  assert.equal(valueMatches(
    { type: "fontFamilies", value: ["Falsche Familie"] },
    light[cssName("font.family.sans")],
  ), false);
});

test("Foundations katalogisiert genau die 49 Austausch-Tokens ohne Duplikate", () => {
  assert.equal(new Set(listedTokens).size, listedTokens.length);
  assert.deepEqual(
    listedTokens.map(name => name.slice(2)).sort(),
    Object.keys(catalog.sets.gewerk).map(cssName).sort(),
  );
});

test("Abweichungserkennung hat eine Negativprobe", () => {
  assert.equal(cssName("color.semantic.dangerSurface"), "color-semantic-danger-surface");
  const problems = mismatches({
    "color.surface.base": { type: "color", value: "#000000" },
  }, light);
  assert.equal(problems.length, 1);
  assert.match(problems[0], /JSON.*!= CSS/);
});
