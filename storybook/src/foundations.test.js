import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { escapeHtml } from "./context.js";
import {
  borderCatalog,
  borderWidthTokens,
  catalogShell,
  colorCatalog,
  colorGroups,
  definedTokenNames,
  fontFamilyCatalog,
  fontFamilyTokens,
  fontSizeCatalog,
  fontSizeTokens,
  fontWeightCatalog,
  fontWeightTokens,
  missingTokenNames,
  radiusCatalog,
  radiusTokens,
  spacingCatalog,
  spacingTokens,
  tokenLabel,
  tokenRef,
} from "./foundations.js";

const app = readFileSync(new URL("../../internal/ui/static/app.css", import.meta.url), "utf8");
const foundationsJs = readFileSync(new URL("./foundations.js", import.meta.url), "utf8");
const stories = readFileSync(new URL("./foundations.stories.js", import.meta.url), "utf8");
const css = readFileSync(new URL("./foundations.css", import.meta.url), "utf8");

const listedTokens = [
  ...colorGroups.flatMap(group => group.tokens),
  ...fontFamilyTokens,
  ...fontSizeTokens,
  ...fontWeightTokens,
  ...spacingTokens,
  ...radiusTokens,
  ...borderWidthTokens,
];

function forbiddenHits(code) {
  const hits = [...code.matchAll(/#[0-9a-fA-F]{3,8}\b/g)].map(match => match[0]);
  hits.push(...[...code.matchAll(/\d+px\b/g)].map(match => match[0]));
  if (code.includes("system-ui")) hits.push("system-ui");
  return hits;
}

function selectorParts(cssSource) {
  const withoutComments = cssSource.replace(/\/\*[\s\S]*?\*\//g, "");
  const parts = [];
  for (const match of withoutComments.matchAll(/([^{}]+)\{/g)) {
    const selector = match[1].trim();
    if (!selector || selector.startsWith("@")) continue;
    parts.push(...selector.split(",").map(part => part.trim()).filter(Boolean));
  }
  return parts;
}

test("Katalog listet genau die produktiven Token-Namen ohne Duplikate", () => {
  assert.equal(new Set(listedTokens).size, listedTokens.length);
  assert.equal(colorGroups.flatMap(group => group.tokens).length, 23);
  assert.equal(fontFamilyTokens.length, 2);
  assert.equal(fontSizeTokens.length, 6);
  assert.equal(fontWeightTokens.length, 4);
  assert.equal(spacingTokens.length, 8);
  assert.equal(radiusTokens.length, 4);
  assert.equal(borderWidthTokens.length, 2);
});

test("Alle katalogisierten Token-Namen existieren in der produktiven app.css", () => {
  assert.deepEqual(missingTokenNames(app, listedTokens), []);
  // Negativprobe: Unbekannte Namen muss die Prüfung melden.
  assert.deepEqual(missingTokenNames(app, ["--color-gibt-es-nicht"]), ["--color-gibt-es-nicht"]);
});

test("Jede var()-Referenz im Foundations-CSS zeigt auf ein produktives Token", () => {
  const refs = [...css.matchAll(/var\((--[a-z0-9-]+)\)/g)].map(match => match[1]);
  assert.ok(refs.length > 0);
  assert.deepEqual(missingTokenNames(app, refs), []);
  // Negativprobe: Eine Referenz auf ein nicht vorhandenes Token muss auffallen.
  const probe = [...".x { color: var(--color-gibt-es-nicht); }".matchAll(/var\((--[a-z0-9-]+)\)/g)].map(match => match[1]);
  assert.deepEqual(missingTokenNames(app, probe), ["--color-gibt-es-nicht"]);
});

test("Foundations-Quelldateien enthalten keine hart kodierten Farb-, Font- oder Längenwerte", () => {
  for (const [name, code] of [
    ["foundations.js", foundationsJs],
    ["foundations.stories.js", stories],
    ["foundations.css", css],
  ]) {
    assert.deepEqual(forbiddenHits(code), [], name);
  }
  assert.doesNotMatch(css, /font-family:(?!\s*var\()/);
  // Negativprobe: Der Detektor muss bei Hexfarbe, Längenwert und system-ui anschlagen.
  assert.deepEqual(
    forbiddenHits(".x { color: #fff; width: 12px; font-family: system-ui; }"),
    ["#fff", "12px", "system-ui"],
  );
  // Negativprobe: Eine Font-Deklaration ohne Variable muss die Prüfung auslösen.
  assert.match(".x { font-family: Inter; }", /font-family:(?!\s*var\()/);
});

test("Foundations-CSS enthält ausschließlich ds-foundation-Katalogklassen", () => {
  const parts = selectorParts(css);
  assert.ok(parts.length > 0);
  for (const part of parts) {
    assert.ok(part.includes(".ds-foundation-"), `Selektor ohne Katalog-Präfix: ${part}`);
    for (const classMatch of part.matchAll(/\.([a-zA-Z][\w-]*)/g)) {
      assert.ok(classMatch[1].startsWith("ds-foundation-"), `Fremde Klasse: ${classMatch[1]}`);
    }
  }
  // Negativprobe: Produktive Komponentenklassen muss die Prüfung ablehnen.
  const probe = selectorParts(".ds-foundation-row, .ctx-message { color: red; }");
  assert.ok(probe.some(part => !part.includes(".ds-foundation-")));
  const probeClasses = [...probe.join(" ").matchAll(/\.([a-zA-Z][\w-]*)/g)].map(match => match[1]);
  assert.ok(probeClasses.some(name => !name.startsWith("ds-foundation-")));
});

test("Stories tragen den Foundations-Titel, sprechende Namen und deutsche Docs-Texte", () => {
  const meta = stories.split(/^export default /m)[1];
  assert.match(meta, /title: "Foundations \/ [^"]+"/);
  assert.match(meta, /tags: \["autodocs"\]/);
  assert.match(meta, /description: \{\s*component: "[^"]{40,}"/);
  const names = [...stories.matchAll(/name: "([^"]+)"/g)].map(match => match[1]);
  assert.deepEqual(names, [
    "Farben · Light/Dark",
    "Typografie · Familien",
    "Typografie · Größen",
    "Typografie · Gewichte",
    "Spacing · Skala",
    "Radien & Rahmen · Radien",
    "Radien & Rahmen · Rahmenbreiten",
  ]);
  const blocks = stories.split(/^export const /m).slice(1);
  assert.equal(blocks.length, names.length);
  for (const block of blocks) {
    assert.match(block, /render:/);
    assert.match(
      block,
      /parameters: \{\s*docs: \{\s*description: \{\s*story: "[^"]{40,}"/,
      "Jede Story braucht eine deutsche Docs-Beschreibung",
    );
  }
});

test("Stories lesen Werte nur über die Helper aus context.js und foundations.js", () => {
  assert.match(stories, /import \{[^}]*\bscope\b[^}]*\} from "\.\/context\.js"/);
  assert.match(stories, /from "\.\/foundations\.js"/);
  assert.doesNotMatch(stories, /getComputedStyle|document\.|querySelector/);
  assert.match(foundationsJs, /getComputedStyle/);
});

test("tokenLabel und tokenRef behandeln Token-Namen als Namen, nicht als Werte", () => {
  assert.equal(tokenLabel("--color-surface-base"), "color-surface-base");
  assert.equal(tokenLabel("--spacing-4"), "spacing-4");
  assert.equal(tokenRef("--radius-md"), "var(--radius-md)");
  // Negativprobe: Werte oder injectionartige Namen werden abgelehnt.
  assert.throws(() => tokenRef("radius-md"), /Ungültiger Token-Name/);
  assert.throws(() => tokenRef("--radius-md; color: red"), /Ungültiger Token-Name/);
});

test("escapeHtml maskiert gelesene Werte für den Katalog", () => {
  assert.equal(escapeHtml('<b class="x">&</b>'), "&lt;b class=&quot;x&quot;&gt;&amp;&lt;/b&gt;");
});

test("Farbkatalog liest jeden Token genau einmal über die injizierte Funktion", () => {
  const reads = [];
  const html = colorCatalog(name => {
    reads.push(name);
    return `wert-${name}`;
  });
  const listed = colorGroups.flatMap(group => group.tokens);
  assert.deepEqual(reads, listed);
  for (const token of listed) {
    assert.ok(html.includes(`var(${token})`), token);
    assert.ok(html.includes(`>${tokenLabel(token)}<`), token);
    assert.ok(html.includes(`wert-${token}`), token);
  }
  assert.equal([...html.matchAll(/ds-foundation-group/g)].length, colorGroups.length);
  // Negativprobe: Gelesene Werte werden maskiert, nicht als HTML eingeschleust.
  const risky = colorCatalog(() => "<img src=x>");
  assert.ok(!risky.includes("<img"));
  assert.ok(risky.includes("&lt;img src=x&gt;"));
});

test("Typografie-, Spacing-, Radien- und Rahmenkataloge setzen nur produktive Variablen ein", () => {
  const read = () => "gelesen";
  for (const token of fontFamilyTokens) {
    assert.ok(fontFamilyCatalog(read).includes(`style="font-family: var(${token})"`), token);
  }
  for (const token of fontSizeTokens) {
    assert.ok(fontSizeCatalog(read).includes(`style="font-size: var(${token})"`), token);
  }
  for (const token of fontWeightTokens) {
    assert.ok(fontWeightCatalog(read).includes(`style="font-weight: var(${token})"`), token);
  }
  for (const token of spacingTokens) {
    assert.ok(spacingCatalog(read).includes(`style="width: var(${token})"`), token);
  }
  for (const token of radiusTokens) {
    assert.ok(radiusCatalog(read).includes(`style="border-radius: var(${token})"`), token);
  }
  for (const token of borderWidthTokens) {
    assert.ok(borderCatalog(read).includes(`style="border-width: var(${token})"`), token);
  }
});

test("catalogShell rahmt den Katalog mit dem Live-Hinweis ein", () => {
  const html = catalogShell("<p>Inhalt</p>");
  assert.ok(html.startsWith('<div class="ds-foundation-catalog">'));
  assert.ok(html.includes('<p class="ds-foundation-note">'));
  assert.ok(html.includes("getComputedStyle"));
  assert.ok(html.includes("<p>Inhalt</p>"));
});

test("definedTokenNames liest die Custom Properties aus der produktiven app.css", () => {
  const defined = definedTokenNames(app);
  for (const token of ["--color-surface-base", "--font-family-mono", "--spacing-8", "--radius-pill", "--border-width-focus"]) {
    assert.ok(defined.has(token), token);
  }
  assert.ok(!defined.has("--color-gibt-es-nicht"));
});
