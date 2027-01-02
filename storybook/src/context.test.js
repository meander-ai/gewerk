import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import {
  kb,
  messages,
  metricsFixture,
  takeoverCode,
  takeoverEntries,
  taskFixture,
} from "./context.js";

function contextComponentClasses(app, mobile) {
  const appStart = app.indexOf('/* Message-/KB-Kontext nach Penpot "03 Kontext". */');
  const mobileStart = mobile.indexOf("/* Message-/KB-Kontext:");
  const source = `${appStart >= 0 ? app.slice(appStart) : ""}\n${mobileStart >= 0 ? mobile.slice(mobileStart) : ""}`;
  return new Set([...source.matchAll(/\.(ctx-[a-z0-9-]+)/g)].map(match => match[1]));
}

function duplicateComponentRules(dev, componentClasses) {
  const prototypeChrome = /(?:^|[^\w-])\.(?:ctx-device|ctx-mobile-content|ctx-mobile-title-row|ctx-takeover-prototype)(?![\w-])/;
  const duplicates = [];
  const css = dev.replace(/\/\*[\s\S]*?\*\//g, "");
  for (const match of css.matchAll(/([^{}]+)\{/g)) {
    const selector = match[1].trim();
    if (!selector || selector.startsWith("@")) continue;
    for (const part of selector.split(",")) {
      if (prototypeChrome.test(part)) continue;
      const used = [...part.matchAll(/\.(ctx-[a-z0-9-]+)/g)]
        .map(classMatch => classMatch[1])
        .filter(className => componentClasses.has(className));
      if (used.length > 0) duplicates.push(`${part.trim()} (${used.join(", ")})`);
    }
  }
  return duplicates;
}

test("Messages verwenden die tatsächliche Stability und Abschnittsbenennung", () => {
  assert.equal(messages.system.meta, "SYSTEM · KB");
  assert.equal(messages.system.title, "docs/conventions/api.md");
  assert.equal(messages.system.body, "# API-Konventionen\n\nOAuth Refresh für alle Endpunkte.");
  assert.equal(messages.user.meta, "USER · TASKSECTIONS");
  assert.equal(messages.user.title, "Beschreibung");
  assert.equal(messages.assignment.title, "Aufgabe 104 — OAuth Refresh");
  assert.equal(messages.role.title, "Rolle: dev");
});

test("KB-Fixtures entsprechen den deterministischen Test-Scores und Layern", () => {
  assert.equal(kb.default.score, 12);
  assert.equal(kb.default.reason, "begriffe: refresh (pfad), token (pfad), oauth (text), rotation (text)");
  assert.equal(kb.selected.score, 5);
  assert.equal(kb.selected.reason, "begriffe: oauth (text), refresh (text), token (text)");
  assert.equal(kb.already.contextVia, "kb");
  assert.equal(kb.already.path, "docs/conventions/api.md");
  assert.ok(kb.default.score > kb.selected.score);
});

test("TakeOver enthält nur neue Vorschläge, niemals den Already-Layer", () => {
  assert.deepEqual(takeoverEntries, [
    "docs/glossary/refresh-token.md",
    "docs/adr/0009-anbieterkosten.md",
  ]);
  for (const append of [false, true]) {
    const code = takeoverCode(append, takeoverEntries);
    assert.ok(code.includes("docs/glossary/refresh-token.md"));
    assert.ok(code.includes("docs/adr/0009-anbieterkosten.md"));
    assert.ok(!code.includes("docs/conventions/api.md"));
  }
  assert.equal(takeoverCode(false, takeoverEntries), "kb:\n  - docs/glossary/refresh-token.md\n  - docs/adr/0009-anbieterkosten.md");
  assert.equal(takeoverCode(false, []), "kb: []");
  assert.equal(takeoverCode(true, []), "Keine neuen Pfade ausgewählt.");
  const subset = takeoverCode(false, [kb.selected.path]);
  assert.ok(!subset.includes(kb.default.path));
  assert.ok(subset.includes(kb.selected.path));
});

test("TakeOver quotet YAML-Sonderzeichen in Create und Append", () => {
  const paths = [
    "docs/foo # bar.md",
    "docs/foo: bar.md",
    "docs/foo\"bar.md",
    "docs/foo\nbar.md",
  ];
  const quoted = [
    "\"docs/foo # bar.md\"",
    "\"docs/foo: bar.md\"",
    "\"docs/foo\\\"bar.md\"",
    "\"docs/foo\\nbar.md\"",
  ];
  for (const append of [false, true]) {
    const code = takeoverCode(append, paths);
    for (const scalar of quoted) {
      assert.ok(code.includes(`- ${scalar}`), `${append ? "Append" : "Create"} fehlt ${scalar}: ${code}`);
    }
    assert.ok(!code.includes("- docs/foo # bar.md"));
    assert.ok(!code.includes("- docs/foo: bar.md"));
  }
});

test("Task- und Token-Fixtures bleiben rechnerisch konsistent", () => {
  assert.deepEqual(taskFixture, { id: "104", title: "OAuth Refresh", role: "dev", state: "backlog" });
  assert.deepEqual(metricsFixture, { total: "~44", stable: "~23", messages: 4 });
});

test("Kleine Texte auf getönten Flächen nutzen den kontraststarken Default-Token", () => {
  const dev = readFileSync(new URL("./context.css", import.meta.url), "utf8");
  const app = readFileSync(new URL("../../internal/ui/static/app.css", import.meta.url), "utf8");
  const mobile = readFileSync(new URL("../../internal/ui/static/mobile.css", import.meta.url), "utf8");
  assert.match(dev, /\.story-matrix-cell > h2\s*\{[^}]*color: var\(--color-text-default\)/s);
  assert.match(app, /body\.pilot \.ctx-kb\.selected p,\s*body\.pilot \.ctx-kb\.ctx-already p\s*\{[^}]*color: var\(--color-text-default\)/s);
  assert.match(app, /body\.pilot \.ctx-state\.ctx-error p,\s*body\.pilot \.ctx-state\.ctx-error footer,\s*body\.pilot \.ctx-error h3\s*\{[^}]*color: var\(--color-text-default\)/s);
  assert.match(app, /body\.pilot \.ctx-error\s*\{[^}]*--ctx-text: var\(--color-text-default\)/s);
  assert.match(mobile, /body\[data-mobile\] \.ctx-message\.ctx-mobile\s*\{/);
});

test("Keine alten Fixture-Texte und keine zweite Farb-/Fontquelle", () => {
  const context = readFileSync(new URL("./context.js", import.meta.url), "utf8");
  assert.doesNotMatch(context, /Login-Formular|0032-message|0005-rendering|1\.240|~860|taskRefs/);
  for (const file of ["./context.css", "./design-workflow.stories.js"]) {
    const code = readFileSync(new URL(file, import.meta.url), "utf8");
    assert.doesNotMatch(code, /#[0-9a-fA-F]{3,8}\b/, file);
    assert.doesNotMatch(code, /system-ui/, file);
  }
  const app = readFileSync(new URL("../../internal/ui/static/app.css", import.meta.url), "utf8");
  const component = app.split('/* Message-/KB-Kontext nach Penpot "03 Kontext". */')[1] || "";
  assert.doesNotMatch(component, /#[0-9a-fA-F]{3,8}\b/);
  const mobile = readFileSync(new URL("../../internal/ui/static/mobile.css", import.meta.url), "utf8");
  assert.doesNotMatch(mobile, /#[0-9a-fA-F]{3,8}\b/);
});

test("Storybook-Chrome definiert keine produktiven Kontextkomponenten erneut", () => {
  const dev = readFileSync(new URL("./context.css", import.meta.url), "utf8");
  const app = readFileSync(new URL("../../internal/ui/static/app.css", import.meta.url), "utf8");
  const mobile = readFileSync(new URL("../../internal/ui/static/mobile.css", import.meta.url), "utf8");
  const componentClasses = contextComponentClasses(app, mobile);
  assert.ok(componentClasses.has("ctx-takeover"));
  assert.ok(componentClasses.has("ctx-takeover-grid"));
  assert.deepEqual(duplicateComponentRules(dev, componentClasses), []);

  for (const rule of [
    ".ctx-takeover { display: block; }",
    ".story-scope .ctx-takeover-grid { display: grid; }",
  ]) {
    assert.ok(
      duplicateComponentRules(`${dev}\n${rule}`, componentClasses).length > 0,
      `Duplikatprüfung muss anschlagen: ${rule}`,
    );
  }
});

test("Kontext-Kaskade erhält Einzelspalte und 72px-Navigation", () => {
  const app = readFileSync(new URL("../../internal/ui/static/app.css", import.meta.url), "utf8");
  const component = app.split('/* Message-/KB-Kontext nach Penpot "03 Kontext". */')[1] || "";
  const takeover = component.indexOf("body.pilot .ctx-takeover-grid {");
  const single = component.indexOf("body.pilot .ctx-single {");
  assert.ok(takeover >= 0 && single > takeover, "ctx-single muss nach ctx-takeover-grid stehen");
  assert.match(component, /@media \(max-width: 1200px\) \{\s*body\.pilot\.kontext \{ grid-template-columns: 72px minmax\(0, 1fr\); \}\s*\}/);
  assert.match(component, /@media \(max-width: 900px\) \{\s*body\.pilot\.kontext \{ grid-template-columns: 64px minmax\(0, 1fr\); \}\s*\}/);
});
