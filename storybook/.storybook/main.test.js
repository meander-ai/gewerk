import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import config, { transformStorybookCss } from "./main.js";

const app = readFileSync(new URL("../../internal/ui/static/app.css", import.meta.url), "utf8");
const mobile = readFileSync(new URL("../../internal/ui/static/mobile.css", import.meta.url), "utf8");

function assertBalanced(code) {
  let depth = 0;
  for (const character of code) {
    if (character === "{") depth += 1;
    if (character === "}") depth -= 1;
    assert.ok(depth >= 0, "Unerwartete schließende Klammer");
  }
  assert.equal(depth, 0, "Unausgeglichene Klammern");
}

test("App-CSS behält Tokens und Komponenten, aber nicht den body-Scope", () => {
  const result = transformStorybookCss(app, "/workspace/internal/ui/static/app.css");
  assert.match(result, /--color-surface-base: #ffffff/);
  assert.match(result, /--color-surface-base: #111418/);
  assert.match(result, /\.story-scope\.pilot \.button/);
  assert.doesNotMatch(result, /body\.pilot/);
  assertBalanced(result);
});

test("Light und Dark werden explicite Story-Scopes ohne doppelte Token-Werte", () => {
  const result = transformStorybookCss(app, "/workspace/internal/ui/static/app.css?direct");
  assert.match(result, /\[data-storybook-theme="light"\]/);
  assert.match(result, /\[data-storybook-theme="dark"\]/);
  assert.doesNotMatch(result, /@media \(prefers-color-scheme: dark\)/);
  assert.equal(result.match(/--color-surface-base: #ffffff/g).length, 1);
  assert.equal(result.match(/--color-surface-base: #111418/g).length, 1);
  assertBalanced(result);
});

test("Mobile-CSS wird ein Container-Scope und behält die 360px-Regel", () => {
  const result = transformStorybookCss(mobile, "/workspace/internal/ui/static/mobile.css");
  assert.match(result, /\.story-scope\[data-mobile\] \.mobile-kopf/);
  assert.doesNotMatch(result, /body\[data-mobile\]/);
  assert.doesNotMatch(result, /@media \(max-width: 640px\)/);
  assert.match(result, /@media \(max-width: 360px\)/);
  assertBalanced(result);
});

test("Fremde CSS-Dateien bleiben unverändert", () => {
  const code = "body.pilot { color: red; }";
  assert.equal(transformStorybookCss(code, "/workspace/storybook/src/other.css"), code);
});

test("Docs und A11y sind mit ihrem konkreten Prüfzweck aktiviert", () => {
  assert.deepEqual(config.addons, ["@storybook/addon-docs", "@storybook/addon-a11y"]);
  assert.deepEqual(config.stories, ["../src/**/*.stories.js"]);
  assert.equal(config.core.disableTelemetry, true);
});

test("Manager und Preview fragen kein fehlendes Favicon an", () => {
  for (const file of ["manager-head.html", "preview-head.html"]) {
    const head = readFileSync(new URL(file, import.meta.url), "utf8");
    assert.match(head, /<link rel="icon" href="data:,">/);
  }
});

test("Dev-Server darf Dateien außerhalb des Storybook-Roots ausliefern (gemeinsames KB-Modul)", async () => {
  // kb.stories.js importiert ../../internal/ui/static/kb-interactive.mjs;
  // ohne ausreichende fs.allow-Freigabe scheitert der Dev-Server-Abruf.
  const final = await config.viteFinal({});
  const allow = final.server?.fs?.allow ?? [];
  assert.ok(
    allow.some(entry => entry === ".." || entry.endsWith("/..")),
    `fs.allow muss das Repo-Root (Elternverzeichnis) freigeben, gefunden: ${JSON.stringify(allow)}`,
  );
});
