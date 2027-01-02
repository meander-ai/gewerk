import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { fixtureData, fixtureNames } from "./fixtures.js";

const read = path => readFileSync(new URL(path, import.meta.url), "utf8");
const app = read("../../internal/ui/static/app.css");
const mobile = read("../../internal/ui/static/mobile.css");
const generated = JSON.parse(read("./generated/fixtures.json"));
const fixtures = generated.fixtures;

// Minimaler CSS-Parser für die vorhandenen produktiven Dateien: Er zerlegt
// Regel-/Selektorlisten vollständig (gruppierte Selektoren in jeder
// Position und Regeln in verschachtelten Media-Blöcken), statt per Regex
// nur den ersten Treffer am Zeilenanfang zu finden. So dürfen die
// Negativproben gruppierte Alt-Regeln nicht übersehen.
function splitSelektoren(prelude) {
  const teile = [];
  let tiefe = 0;
  let start = 0;
  for (let i = 0; i < prelude.length; i += 1) {
    const zeichen = prelude[i];
    if (zeichen === '"' || zeichen === "'") {
      const ende = prelude.indexOf(zeichen, i + 1);
      i = ende === -1 ? prelude.length : ende;
      continue;
    }
    if (zeichen === "(" || zeichen === "[") tiefe += 1;
    else if (zeichen === ")" || zeichen === "]") tiefe -= 1;
    else if (zeichen === "," && tiefe === 0) {
      teile.push(prelude.slice(start, i).trim());
      start = i + 1;
    }
  }
  teile.push(prelude.slice(start).trim());
  return teile.filter(teil => teil.length > 0);
}

// Liest ab position (zeigt auf "{") einen Block bis zur passenden "}"
// (Klammerzählung ab tiefe 1 für die öffnende Klammer; Kommentare und
// Strings werden übersprungen).
function liesBlock(text, position) {
  let tiefe = 1;
  let pos = position + 1;
  const start = pos;
  while (pos < text.length) {
    const zeichen = text[pos];
    if (zeichen === "/" && text[pos + 1] === "*") {
      const ende = text.indexOf("*/", pos + 2);
      pos = ende === -1 ? text.length : ende + 2;
      continue;
    }
    if (zeichen === '"' || zeichen === "'") {
      const ende = text.indexOf(zeichen, pos + 1);
      pos = ende === -1 ? text.length : ende + 1;
      continue;
    }
    if (zeichen === "{") tiefe += 1;
    else if (zeichen === "}") {
      tiefe -= 1;
      if (tiefe === 0) return { inhalt: text.slice(start, pos), ende: pos + 1 };
    }
    pos += 1;
  }
  return { inhalt: text.slice(start), ende: text.length };
}

function parseEbene(text, media, regeln) {
  let pos = 0;
  while (pos < text.length) {
    for (;;) {
      while (pos < text.length && /\s/.test(text[pos])) pos += 1;
      if (text.startsWith("/*", pos)) {
        const ende = text.indexOf("*/", pos + 2);
        pos = ende === -1 ? text.length : ende + 2;
      } else break;
    }
    if (pos >= text.length) return;
    // Prelude bis "{", ";" oder "}" auf Klammerebene 0 lesen.
    const start = pos;
    let tiefe = 0;
    for (; pos < text.length; pos += 1) {
      const zeichen = text[pos];
      if (zeichen === '"' || zeichen === "'") {
        const ende = text.indexOf(zeichen, pos + 1);
        pos = ende === -1 ? text.length : ende;
        continue;
      }
      if (zeichen === "(" || zeichen === "[") tiefe += 1;
      else if (zeichen === ")" || zeichen === "]") tiefe -= 1;
      else if (tiefe === 0 && (zeichen === "{" || zeichen === "}" || zeichen === ";")) break;
    }
    const prelude = text.slice(start, pos).trim();
    const stop = text[pos];
    if (stop === ";" || stop === "}") { pos += 1; continue; }
    if (stop !== "{") return; // Dateiende ohne Block
    const block = liesBlock(text, pos);
    pos = block.ende;
    if (prelude.startsWith("@media")) {
      // Verschachtelte Media-Regeln rekursiv auswerten.
      parseEbene(block.inhalt, [...media, prelude], regeln);
    } else if (!prelude.startsWith("@")) {
      regeln.push({ selektoren: splitSelektoren(prelude), koerper: block.inhalt, media });
    }
    // Andere At-Rules (@font-face, @keyframes, ...) haben keine
    // Selektorliste und werden übersprungen.
  }
}

const regelCache = new Map();

// Alle Regeln in Dateireihenfolge, deren Selektorliste den exakten
// Selektor enthält — auch als zweites oder späteres Listenelement und
// auch innerhalb von Media-Blöcken.
function regelnFuer(css, selector) {
  if (!regelCache.has(css)) {
    const regeln = [];
    parseEbene(css, [], regeln);
    regelCache.set(css, regeln);
  }
  return regelCache.get(css).filter(regel => regel.selektoren.includes(selector));
}

function declarationInRegel(koerper, property) {
  const entry = koerper.split(";").map(part => part.trim())
    .find(part => part.startsWith(`${property}:`));
  return entry ? entry.slice(property.length + 1).trim() : null;
}

function declaration(css, selector, property) {
  const regeln = regelnFuer(css, selector);
  assert.ok(regeln.length > 0, `CSS-Regel fehlt: ${selector}`);
  for (const regel of regeln) {
    const wert = declarationInRegel(regel.koerper, property);
    if (wert !== null) return wert;
  }
  assert.fail(`${property} fehlt in ${selector}`);
}

// Optionale Deklarationsabfrage für Negativproben: null, wenn KEINE der
// passenden Regeln die Property deklariert (Regel oder Property fehlt —
// beides bedeutet "keine Deklaration"). Es werden alle passenden Regeln
// geprüft, nicht nur die erste.
function optionalDeclaration(css, selector, property) {
  for (const regel of regelnFuer(css, selector)) {
    const wert = declarationInRegel(regel.koerper, property);
    if (wert !== null) return wert;
  }
  return null;
}

function hexColors(source) {
  return [...source.matchAll(/#[0-9a-fA-F]{3,8}\b/g)].map(match => match[0]);
}

// taskReferenzenEntfernen nimmt dezimale Aufgaben-Referenzen wie #104 aus
// gerendertem Fixture-HTML, bevor der naive Hex-Farben-Scan läuft: Das
// produktive Markup schreibt die Aufgaben-Kennung als #{{.ID}} (etwa
// „#104 · OAuth Refresh“), und „104“ besteht zufällig nur aus Hex-Ziffern.
// Das ist Inhalt, keine Farbquelle. Der Scan der CSS- und Story-Dateien
// bleibt unverändert scharf (dort stehen keine Aufgaben-Referenzen); auch
// rein dezimale Hexfarben wie #123456 werden in CSS weiter gefunden.
function taskReferenzenEntfernen(html) {
  return html.replace(/#\d+\b/g, "");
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

test("CSS-Parser: Blockgrenzen bei aufeinanderfolgenden Regeln und Media-Verschachtelung", () => {
  // Direktprobe für liesBlock/parseEbene: Die Blockgrenze muss exakt die
  // passende schließende Klammer treffen — zwei aufeinanderfolgende Regeln
  // dürfen nicht verschmelzen, eine Media-Regel muss rekursiv gelesen
  // werden und die Regel danach wieder auf oberster Ebene liegen.
  const css = [
    ".a { color: rot; }",
    ".b, .c { color: blau; }",
    "@media (max-width: 640px) {",
    "  .d { color: gruen; }",
    "  .e { color: gelb; }",
    "}",
    ".f { color: lila; }",
  ].join("\n");
  const regeln = [];
  parseEbene(css, [], regeln);
  assert.deepEqual(
    regeln.map(regel => regel.selektoren),
    [[".a"], [".b", ".c"], [".d"], [".e"], [".f"]],
    "Regelgrenzen und Selektorlisten müssen exakt gelesen werden",
  );
  assert.equal(declarationInRegel(regeln[0].koerper, "color"), "rot");
  assert.equal(declarationInRegel(regeln[1].koerper, "color"), "blau");
  assert.equal(declarationInRegel(regeln[2].koerper, "color"), "gruen");
  assert.equal(declarationInRegel(regeln[3].koerper, "color"), "gelb");
  assert.equal(declarationInRegel(regeln[4].koerper, "color"), "lila");
  assert.deepEqual(regeln[2].media, ["@media (max-width: 640px)"]);
  assert.deepEqual(regeln[4].media, [], "Regel nach dem Media-Block liegt wieder auf oberster Ebene");
  // liesBlock direkt: Inhalt ohne die äußerste Klammer, Ende direkt hinter
  // der passenden schließenden Klammer (nicht erst am Dateiende).
  const block = liesBlock(css, css.indexOf("{"));
  assert.equal(block.inhalt.trim(), "color: rot;");
  assert.equal(css[block.ende], "\n", "Blockende muss direkt hinter der passenden } liegen");
});

test("CSS-Selektorlisten: Negativproben erkennen direkte und gruppierte Alt-Regeln (Mutationsproben)", () => {
  const faelle = [
    {
      name: "running-status direkt",
      selector: "body.pilot .running-status.info",
      wert: "var(--color-semantic-info)",
      mutation: "body.pilot .running-status.info { color: var(--color-semantic-info); }",
    },
    {
      name: "running-status gruppiert (Ziel zuerst)",
      selector: "body.pilot .running-status.info",
      wert: "var(--color-semantic-info)",
      mutation: "body.pilot .running-status.info, body.pilot .running-status.warning { color: var(--color-semantic-info); }",
    },
    {
      name: "running-status gruppiert (Ziel danach)",
      selector: "body.pilot .running-status.info",
      wert: "var(--color-semantic-info)",
      mutation: "body.pilot .status-badge, body.pilot .running-status.info { color: var(--color-semantic-info); }",
    },
    {
      name: "running-status in Media-Regel",
      selector: "body.pilot .running-status.info",
      wert: "var(--color-semantic-info)",
      mutation: "@media (max-width: 640px) { body.pilot .running-status.info { color: var(--color-semantic-info); } }",
    },
    {
      name: "Summary direkt",
      selector: "body.pilot .ctx-metric.ctx-success dd",
      wert: "var(--color-semantic-success)",
      mutation: "body.pilot .ctx-metric.ctx-success dd { color: var(--color-semantic-success); }",
    },
    {
      name: "Summary gruppiert (Ziel danach)",
      selector: "body.pilot .ctx-metric.ctx-success dd",
      wert: "var(--color-semantic-success)",
      mutation: "body.pilot .ctx-metric dt, body.pilot .ctx-metric.ctx-success dd { color: var(--color-semantic-success); }",
    },
  ];
  for (const { name, selector, wert, mutation } of faelle) {
    // Ausgangsbestand: Die Negativprobe ist grün (keine Deklaration).
    assert.equal(
      optionalDeclaration(app, selector, "color"),
      null,
      `${name}: Ausgangsbestand muss sauber sein`,
    );
    // Positive Mutationsprobe: Mit wieder eingefügter Alt-Regel MUSS die
    // Probe den Wert finden — sonst wäre die Negativprobe wirkungslos.
    // Das gilt auch für gruppierte Selektorlisten (Ziel an jeder Position)
    // und für Regeln in verschachtelten Media-Blöcken.
    const mutiert = `${app}\n${mutation}\n`;
    assert.equal(
      optionalDeclaration(mutiert, selector, "color"),
      wert,
      `${name}: Mutation muss erkannt werden`,
    );
  }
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
  const sprintcards = read("../../internal/ui/sprintcards.html");
  const board = read("../../internal/ui/board.html");
  const mobileboard = read("../../internal/ui/mobileboard.html");
  assert.match(sprints, /\{\{template "dsStatus" /, "sprints.html ohne Status-Partial");
  assert.match(sprints, /\{\{template "dsButton" /, "sprints.html ohne Button-Partial");
  // Die Sprint-Detail-Hüllen liegen seit der Partial-Extraktion in
  // sprintcards.html (sprintRunningCard/sprintBudgetCard/sprintPlanningCard);
  // dort nutzen sie Feld-, Status- und Button-Partial wie zuvor inline.
  assert.match(sprintcards, /\{\{template "dsField" /, "sprintcards.html ohne Feld-Partial");
  assert.match(sprintcards, /\{\{template "dsStatus" /, "sprintcards.html ohne Status-Partial");
  assert.match(sprintcards, /\{\{template "dsButton" /, "sprintcards.html ohne Button-Partial");
  assert.match(board, /\{\{template "dsButton" /, "board.html ohne Button-Partial");
  // Das mobile Board liegt seit der Partial-Extraktion in mobileboard.html
  // (mobileBoardNewTask/mobileBoardTask/mobileBoardColumn/mobileBoard); das
  // Anlege-Formular nutzt dort das Button-Partial wie zuvor inline.
  assert.match(mobileboard, /\{\{template "dsButton" /, "mobileboard.html ohne Button-Partial");
  assert.match(mobileboard, /\{\{template "mobileBoardTask" /, "mobileboard.html ohne Karten-Partial");
  // Rückfall-Schutz: kein inline Status-Badge mit Template-Ton und kein
  // inline Submit-Knopf mehr — Markup gehört nur in components.html.
  assert.doesNotMatch(sprints, /class="status-badge \{\{/, "sprints.html pflegt Status-Markup inline");
  assert.doesNotMatch(sprintcards, /class="status-badge \{\{/, "sprintcards.html pflegt Status-Markup inline");
  assert.doesNotMatch(board, /<button type="submit" class="button/, "board.html pflegt Button-Markup inline");
  assert.doesNotMatch(mobileboard, /<button type="submit" class="button/, "mobileboard.html pflegt Button-Markup inline");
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
  assert.deepEqual(hexColors("color: #123456;"), ["#123456"], "Negativprobe muss dezimale Hexfarben finden");
  // Aufgaben-Referenzen im gerenderten Fixture-HTML sind Inhalt, keine
  // Farben; der Scan nimmt sie vor dem Vergleich heraus.
  assert.deepEqual(hexColors(taskReferenzenEntfernen("<h1>#104 · OAuth Refresh</h1>")), [], "Task-Referenz muss herausfallen");
  assert.deepEqual(hexColors("<h1>#104 · OAuth Refresh</h1>"), ["#104"], "Negativprobe: ohne Filter würde die Task-Referenz anschlagen");
  for (const file of files) {
    const source = read(file);
    const scan = file.endsWith("fixtures.json") ? taskReferenzenEntfernen(source) : source;
    assert.deepEqual(hexColors(scan), [], `${file} enthält hart kodierte Farben`);
    assert.doesNotMatch(source, /system-ui|IBM Plex Mono/, file);
  }
});
