import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { fixtureData, fixtureNames } from "./fixtures.js";

const read = path => readFileSync(new URL(path, import.meta.url), "utf8");
const app = read("../../internal/ui/static/app.css");
const mobile = read("../../internal/ui/static/mobile.css");
const generated = JSON.parse(read("./generated/fixtures.json"));
const fixtures = generated.fixtures;

function regelKoerper(css, selector) {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const rule = css.match(new RegExp(`^[ \\t]*${escaped}\\s*(?:,[\\s\\S]*?)?\\{([^}]*)\\}`, "m"));
  return rule ? rule[1] : null;
}

// optionale Deklarationsabfrage für Negativproben: null, wenn die Regel
// oder die Property fehlt (beides bedeutet "keine Deklaration").
function optionalDeclaration(css, selector, property) {
  const koerper = regelKoerper(css, selector);
  if (koerper === null) return null;
  const entry = koerper.split(";").map(part => part.trim())
    .find(part => part.startsWith(`${property}:`));
  return entry ? entry.slice(property.length + 1).trim() : null;
}

function declaration(css, selector, property) {
  const koerper = regelKoerper(css, selector);
  assert.ok(koerper !== null, `CSS-Regel fehlt: ${selector}`);
  const entry = koerper.split(";").map(part => part.trim())
    .find(part => part.startsWith(`${property}:`));
  assert.ok(entry, `${property} fehlt in ${selector}`);
  return entry.slice(property.length + 1).trim();
}

function hexColors(source) {
  return [...source.matchAll(/#[0-9a-fA-F]{3,8}\b/g)].map(match => match[0]);
}

test("Button-CSS entspricht den Penpot-Token-Bindungen", () => {
  assert.equal(declaration(app, "body.pilot .button.danger", "background"), "var(--color-semantic-danger)");
  assert.equal(declaration(app, "body.pilot .button.danger", "color"), "var(--color-text-inverse)");
  assert.equal(declaration(app, "body.pilot .button.primary:focus-visible", "background"), "var(--color-accent-surface)");
  assert.equal(declaration(app, "body.pilot .button.primary:focus-visible", "border-color"), "var(--color-accent-default)");
  assert.equal(declaration(app, "body.pilot .button:disabled", "background"), "var(--color-surface-sunken)");
  assert.equal(declaration(app, "body.pilot .button:disabled", "color"), "var(--color-text-faint)");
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

test("Running-Status trennt kontraststarken Text vom semantischen Punkt", () => {
  const tones = {
    neutral: "var(--color-text-muted)",
    info: "var(--color-semantic-info)",
    success: "var(--color-semantic-success)",
    warning: "var(--color-semantic-warning)",
    danger: "var(--color-semantic-danger)",
  };
  for (const [tone, dotColor] of Object.entries(tones)) {
    assert.equal(declaration(app, `body.pilot .running-status.${tone} .status-dot`, "color"), dotColor);
    // Negativprobe: Die alte Elternregel `body.pilot .running-status.${tone}
    // { color: ... }` darf nicht wieder auftauchen — die semantische Farbe
    // trägt ausschließlich der Punkt, der Text bleibt kontraststark.
    assert.equal(
      optionalDeclaration(app, `body.pilot .running-status.${tone}`, "color"),
      null,
      `${tone}: Elternselektor trägt noch ein color (alte Regel wieder eingeführt?)`,
    );
  }
  assert.equal(declaration(app, "body.pilot .running-status", "color"), "var(--color-text-default)");
});

test("Summary-Metrikwerte nutzen die generische kontraststarke Textfarbe", () => {
  assert.equal(declaration(app, "body.pilot .ctx-metric dd", "color"), "var(--color-text-default)");
  // Negativprobe: Am Success-Spezialselektor steht kein color mehr; die
  // entfernte Spezialregel (deklarativ redundant zur generischen dd-Regel)
  // darf nicht wieder auftauchen. Der Browser-Axe-Lauf (npm run test:browser)
  // bleibt der Verhaltensnachweis.
  assert.equal(
    optionalDeclaration(app, "body.pilot .ctx-metric.ctx-success dd", "color"),
    null,
    "Success-Spezialselektor trägt wieder ein color",
  );
});

test("Generierte Button-Fixtures bilden die Partial-Struktur ab", () => {
  for (const variant of ["primary", "secondary", "danger"]) {
    const html = fixtures[`button-${variant}`].html;
    assert.match(html, new RegExp(`^<button type="button" class="button ${variant}">`), variant);
    assert.match(fixtures[`button-${variant}-disabled`].html, / disabled>/, `${variant} disabled`);
    assert.match(fixtures[`button-${variant}-loading`].html, / aria-busy="true">/, `${variant} loading`);
  }
  assert.equal(
    fixtures["button-secondary-submit"].html,
    '<button type="submit" class="button secondary">Anlegen</button>',
    "Submit-Fixture entspricht dem produktiven Anlegen-Knopf des Boards",
  );
});

test("Generierte Feld-Fixtures verbinden Label, Input und Hilfe", () => {
  for (const name of fixtureNames("field")) {
    const html = fixtures[name].html;
    const { id } = fixtureData(name);
    assert.match(html, new RegExp(`<label for="${id}">`), `${name}: Label`);
    assert.match(html, new RegExp(`<input id="${id}" name="${id}"`), `${name}: Input`);
    assert.match(html, new RegExp(`aria-describedby="${id}-help"`), `${name}: describedby`);
    assert.match(html, new RegExp(`<p class="field-help" id="${id}-help">`), `${name}: Hilfe`);
  }
  assert.match(fixtures["field-error"].html, /class="field error"/);
  assert.match(fixtures["field-error"].html, /aria-invalid="true"/);
  assert.match(fixtures["field-disabled"].html, /class="field disabled"/);
  assert.match(fixtures["field-disabled"].html, / disabled/);
  assert.doesNotMatch(fixtures["field-disabled"].html, /readonly/);
  assert.match(fixtures["field-readonly"].html, / readonly aria-readonly="true"/);
  assert.doesNotMatch(fixtures["field-readonly"].html, / disabled/);
});

test("Generierte Status-Fixtures sind intern konsistent", () => {
  const tones = new Set(["neutral", "info", "success", "warning", "danger"]);
  for (const name of fixtureNames("status")) {
    const { tone, label } = fixtureData(name);
    assert.ok(tones.has(tone), `${name}: unbekannter Ton ${tone}`);
    assert.ok(label.length > 0, `${name}: leerer Text`);
    assert.equal(
      fixtures[name].html,
      `<span class="status-badge ${tone}"><span class="status-dot" aria-hidden="true"></span>${label}</span>`,
      name,
    );
  }
});

test("Produktive Templates verwenden die geteilten Partials", () => {
  const components = read("../../internal/ui/components.html");
  for (const partial of ["dsButton", "dsField", "dsStatus"]) {
    assert.match(components, new RegExp(`\\{\\{-? define "${partial}"\\}\\}`), `Partial fehlt: ${partial}`);
  }
  const sprints = read("../../internal/ui/sprints.html");
  const board = read("../../internal/ui/board.html");
  assert.match(sprints, /\{\{template "dsStatus" /, "sprints.html ohne Status-Partial");
  assert.match(sprints, /\{\{template "dsField" /, "sprints.html ohne Feld-Partial");
  assert.match(sprints, /\{\{template "dsButton" /, "sprints.html ohne Button-Partial");
  assert.match(board, /\{\{template "dsButton" /, "board.html ohne Button-Partial");
  // Rückfall-Schutz: kein inline Status-Badge mit Template-Ton und kein
  // inline Submit-Knopf mehr — Markup gehört nur in components.html.
  assert.doesNotMatch(sprints, /class="status-badge \{\{/, "sprints.html pflegt Status-Markup inline");
  assert.doesNotMatch(board, /<button type="submit" class="button/, "board.html pflegt Button-Markup inline");
});

test("HTML-Dateien und fixtures.json sind konsistent", () => {
  for (const [name, eintrag] of Object.entries(fixtures)) {
    assert.equal(read(`./generated/${name}.html`), eintrag.html, name);
  }
});

test("Story-Module laden und Controls bieten nur generierte Fixtures", async () => {
  const buttonStories = await import("./button.stories.js");
  const fieldStories = await import("./field.stories.js");
  const statusStories = await import("./status.stories.js");
  for (const module of [buttonStories, fieldStories, statusStories]) {
    assert.ok(module.default.tags.includes("autodocs"), "Docs-Eintrag fehlt");
  }
  for (const name of ["Playground", "PrimaryDefault", "SecondaryDefault", "DangerDefault", "Focus", "Disabled", "Loading", "LightDark"]) {
    assert.ok(buttonStories[name], `Button-Story fehlt: ${name}`);
  }
  for (const name of ["Playground", "Default", "Focus", "Error", "Disabled", "Readonly", "LightDark"]) {
    assert.ok(fieldStories[name], `Feld-Story fehlt: ${name}`);
  }
  for (const name of ["Playground", "Bereit", "Laeuft", "Fertig", "Wartet", "Zurueckgestellt", "Kostenlimit", "LightDark"]) {
    assert.ok(statusStories[name], `Status-Story fehlt: ${name}`);
  }

  for (const [module, component, datei] of [
    [buttonStories, "button", "./button.stories.js"],
    [fieldStories, "field", "./field.stories.js"],
    [statusStories, "status", "./status.stories.js"],
  ]) {
    const optionen = module.default.argTypes.fixture.options;
    assert.deepEqual([...optionen].sort(), fixtureNames(component).sort(), `${component}: Controls`);
    for (const [name, story] of Object.entries(module)) {
      if (name === "default") continue;
      const gewaehlt = story.args?.fixture ?? module.default.args.fixture;
      if (gewaehlt !== undefined) {
        assert.ok(fixtures[gewaehlt], `${component}/${name}: unbekanntes Fixture ${gewaehlt}`);
      }
    }
    // Literale Fixture-Namen im Story-Quelltext (Matrix-Render) müssen
    // existieren; ${theme} wird für beide Themes aufgelöst.
    const quelle = read(datei);
    for (const match of quelle.matchAll(/fixtureHtml\("([^"]+)"\)/g)) {
      assert.ok(fixtures[match[1]], `${datei}: unbekanntes Fixture ${match[1]}`);
    }
    for (const match of quelle.matchAll(/fixtureHtml\(`([^`]+)`\)/g)) {
      for (const theme of ["light", "dark"]) {
        const name = match[1].replaceAll("${theme}", theme);
        assert.ok(fixtures[name], `${datei}: unbekanntes Fixture ${name}`);
      }
    }
  }
});

test("Feld-IDs sind über alle Fixtures eindeutig", () => {
  const ids = [];
  for (const name of fixtureNames("field")) {
    for (const match of fixtures[name].html.matchAll(/\sid="([^"]+)"/g)) {
      ids.push(match[1]);
    }
  }
  assert.ok(ids.length > 0, "keine Feld-IDs gefunden");
  assert.equal(new Set(ids).size, ids.length, `Doppelte Feld-IDs: ${ids.join(", ")}`);
});

test("Katalogdateien und Fixtures enthalten keine zweite Farb- oder Fontquelle", () => {
  const files = [
    "./fixtures.js",
    "./catalog.css",
    "./button.stories.js",
    "./field.stories.js",
    "./status.stories.js",
    "./generated/fixtures.json",
  ];
  assert.deepEqual(hexColors("color: #fff;"), ["#fff"], "Negativprobe muss Hexfarben finden");
  for (const file of files) {
    const source = read(file);
    assert.deepEqual(hexColors(source), [], `${file} enthält hart kodierte Farben`);
    assert.doesNotMatch(source, /system-ui|IBM Plex Mono/, file);
  }
});
