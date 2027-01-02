import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { button, field, statusBadge } from "./components.js";

const read = path => readFileSync(new URL(path, import.meta.url), "utf8");
const app = read("../../internal/ui/static/app.css");
const mobile = read("../../internal/ui/static/mobile.css");
const sprints = read("../../internal/ui/sprints.html");
const board = read("../../internal/ui/board.html");
const compact = html => html.replace(/>\s+</g, "><").trim();

function declaration(css, selector, property) {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const rule = css.match(new RegExp(`^[ \\t]*${escaped}\\s*(?:,[\\s\\S]*?)?\\{([^}]*)\\}`, "m"));
  assert.ok(rule, `CSS-Regel fehlt: ${selector}`);
  const entry = rule[1].split(";").map(part => part.trim())
    .find(part => part.startsWith(`${property}:`));
  assert.ok(entry, `${property} fehlt in ${selector}`);
  return entry.slice(property.length + 1).trim();
}

function hexColors(source) {
  return [...source.matchAll(/#[0-9a-fA-F]{3,8}\b/g)].map(match => match[0]);
}

test("Button bildet Varianten und native States mit escaped Label ab", () => {
  assert.equal(
    button({ label: "Anlegen", variant: "secondary", type: "submit" }),
    '<button type="submit" class="button secondary">Anlegen</button>',
  );
  assert.ok(board.includes(button({ label: "Anlegen", variant: "secondary", type: "submit" })));
  assert.equal(
    button({ label: "<Start>", disabled: true, loading: true }),
    '<button type="button" class="button primary" disabled aria-busy="true">&lt;Start&gt;</button>',
  );
  assert.throws(() => button({ label: "X", variant: "unknown" }), /Button-Variante/);
  assert.throws(() => button({ label: "" }), /sichtbares Label/);
});

test("Button-CSS entspricht den Penpot-Token-Bindungen", () => {
  assert.equal(declaration(app, "body.pilot .button.danger", "background"), "var(--color-semantic-danger)");
  assert.equal(declaration(app, "body.pilot .button.danger", "color"), "var(--color-text-inverse)");
  assert.equal(declaration(app, "body.pilot .button.primary:focus-visible", "background"), "var(--color-accent-surface)");
  assert.equal(declaration(app, "body.pilot .button.primary:focus-visible", "border-color"), "var(--color-accent-default)");
  assert.equal(declaration(app, "body.pilot .button:disabled", "background"), "var(--color-surface-sunken)");
  assert.equal(declaration(app, "body.pilot .button:disabled", "color"), "var(--color-text-faint)");
});

test("Readonly-Feld ist strukturell identisch mit dem produktiven Go-Block", () => {
  const productive = sprints.match(/<div class="field">[\s\S]*?<\/div>/);
  assert.ok(productive, "produktiver Feldblock fehlt");
  const story = field({
    id: "sprint-name",
    label: "Name",
    value: "{{.View.Name}}",
    help: "Kennung der Sprint-Datei; das Umbenennen bleibt der CLI vorbehalten.",
    readonly: true,
  });
  assert.equal(compact(story), compact(productive[0]));
  assert.match(story, / readonly aria-readonly="true"/);
  assert.doesNotMatch(story, / disabled/);
});

test("Feld Error und Disabled behalten ihre unterschiedliche Semantik", () => {
  const error = field({ id: "feld-error", label: "Name", help: "Schon vergeben.", state: "error" });
  assert.match(error, /class="field error"/);
  assert.match(error, /aria-invalid="true"/);
  assert.match(error, /aria-describedby="feld-error-help"/);
  assert.match(error, /id="feld-error-help"/);

  const disabled = field({ id: "feld-disabled", label: "Name", help: "Nicht verfügbar.", state: "disabled" });
  assert.match(disabled, /class="field disabled"/);
  assert.match(disabled, / disabled/);
  assert.doesNotMatch(disabled, /readonly/);
  assert.throws(
    () => field({ id: "feld-x", label: "Name", help: "X", state: "disabled", readonly: true }),
    /Readonly und Disabled/,
  );
  assert.throws(() => field({ id: "bad id", label: "Name", help: "X" }), /HTML-ID/);
  assert.throws(() => field({ id: "feld-x", label: "Name" }), /Hilfetext/);
});

test("Feld-CSS verwendet die produktiven Tokens für alle vier States", () => {
  assert.equal(declaration(app, "body.pilot .field input", "background"), "var(--color-surface-base)");
  assert.equal(declaration(app, "body.pilot .field input", "font-family"), "var(--font-family-mono)");
  assert.equal(declaration(app, "body.pilot .field input:focus-visible", "border-color"), "var(--color-focus-default)");
  assert.equal(declaration(app, "body.pilot .field input:focus-visible", "border-width"), "var(--border-width-focus)");
  assert.equal(declaration(app, "body.pilot .field.error input", "border-color"), "var(--color-semantic-danger)");
  assert.equal(declaration(app, "body.pilot .field.error .field-help", "color"), "var(--color-semantic-danger)");
  assert.equal(declaration(app, "body.pilot .field input:disabled", "background"), "var(--color-surface-sunken)");
  assert.equal(declaration(app, "body.pilot .field input:disabled", "color"), "var(--color-text-muted)");
});

test("Status-Struktur und Tonfolge entsprechen dem produktiven Template", () => {
  const productive = '<span class="status-badge {{.Tone}}"><span class="status-dot" aria-hidden="true"></span>{{.Status}}</span>';
  assert.ok(sprints.includes(productive));
  const expected = productive.replace("{{.Tone}}", "success").replace("{{.Status}}", "Fertig");
  assert.equal(statusBadge({ label: "Fertig", tone: "success" }), expected);
  assert.equal(
    statusBadge({ label: "<Wartet>", tone: "warning" }),
    '<span class="status-badge warning"><span class="status-dot" aria-hidden="true"></span>&lt;Wartet&gt;</span>',
  );
  assert.throws(() => statusBadge({ label: "X", tone: "unknown" }), /Status-Ton/);
});

test("Statustext ist kontraststark und der Punkt behält die semantische Farbe", () => {
  const tones = {
    neutral: "var(--color-text-muted)",
    info: "var(--color-semantic-info)",
    success: "var(--color-semantic-success)",
    warning: "var(--color-semantic-warning)",
    danger: "var(--color-semantic-danger)",
  };
  for (const [tone, dotColor] of Object.entries(tones)) {
    for (const [css, scope] of [[app, "body.pilot"], [mobile, "body[data-mobile]"]]) {
      assert.equal(declaration(css, `${scope} .status-badge.${tone}`, "color"), "var(--color-text-default)");
      assert.equal(declaration(css, `${scope} .status-badge.${tone} .status-dot`, "color"), dotColor);
    }
  }
});

test("Story-Module laden und statische Feld-IDs sind eindeutig", async () => {
  const buttonStories = await import("./button.stories.js");
  const fieldStories = await import("./field.stories.js");
  const statusStories = await import("./status.stories.js");
  for (const module of [buttonStories, fieldStories, statusStories]) {
    assert.ok(module.default.tags.includes("autodocs"), "Docs-Eintrag fehlt");
  }
  for (const name of ["Playground", "PrimaryDefault", "Focus", "Disabled", "Loading", "LightDark"]) {
    assert.ok(buttonStories[name], `Button-Story fehlt: ${name}`);
  }
  for (const name of ["Playground", "Default", "Focus", "Error", "Disabled", "Readonly", "LightDark"]) {
    assert.ok(fieldStories[name], `Feld-Story fehlt: ${name}`);
  }
  for (const name of ["Playground", "Bereit", "Laeuft", "Fertig", "Wartet", "Zurueckgestellt", "Kostenlimit", "LightDark"]) {
    assert.ok(statusStories[name], `Status-Story fehlt: ${name}`);
  }

  const ids = [fieldStories.default.args.id];
  for (const [name, story] of Object.entries(fieldStories)) {
    if (name !== "default" && story.args?.id) ids.push(story.args.id);
  }
  assert.ok(ids.length >= 6);
  assert.equal(new Set(ids).size, ids.length, `Doppelte Feld-IDs: ${ids.join(", ")}`);
});

test("Neue Katalogdateien enthalten keine zweite Farb- oder Fontquelle", () => {
  const files = [
    "./components.js",
    "./catalog.css",
    "./button.stories.js",
    "./field.stories.js",
    "./status.stories.js",
  ];
  assert.deepEqual(hexColors("color: #fff;"), ["#fff"], "Negativprobe muss Hexfarben finden");
  for (const file of files) {
    const source = read(file);
    assert.deepEqual(hexColors(source), [], `${file} enthält hart kodierte Farben`);
    assert.doesNotMatch(source, /system-ui|IBM Plex Mono/, file);
  }
});
