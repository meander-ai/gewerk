import assert from "node:assert/strict";
import test from "node:test";
import { JSDOM } from "jsdom";
import { fixtureData, fixtureHtml, fixtureNames } from "./fixtures.js";

// Strukturelle Gegenprobe der generierten Kontext-Shell-Fixtures gegen die
// Partiale in internal/ui/kontextshell.html (ctxShellHeader, ctxControls,
// ctxTabs): Header mit Eyebrow/Titel/Subtitle, GET-Controls-Formular mit
// Rollen-/Format-/Sicht-Selects, Desktop-Link über kontextURL, noscript-Knopf,
// Roles-Guard und Tabs mit aktivem Kontext-Link. Die Byte-Parität mit der
// gerenderten Produktivseite prüft der Go-Test
// TestKontextShellFixturesErscheinenInProduktion; die gepinnten
// Bestands-Tests bleiben kontext_test.go.

const namen = fixtureNames("kontext-shell");

function fragment(name) {
  return new JSDOM(`<body>${fixtureHtml(name)}</body>`).window.document;
}

test("Kontext-Shell-Fixtures: acht Zustände", () => {
  assert.deepEqual([...namen].sort(), [
    "kontext-shell-controls", "kontext-shell-controls-desktop",
    "kontext-shell-controls-explain", "kontext-shell-header",
    "kontext-shell-header-desktop", "kontext-shell-header-ohne-rollen",
    "kontext-shell-tabs", "kontext-shell-tabs-desktop",
  ]);
});

test("Header: Eyebrow, Titel, Subtitle und Controls hinter dem Roles-Guard", () => {
  const doc = fragment("kontext-shell-header");
  const header = doc.querySelector("header.ctx-desktop-header");
  assert.ok(header, "Header fehlt");
  assert.equal(header.querySelector(".ctx-eyebrow").textContent, "AUFGABE / KONTEXT");
  assert.equal(header.querySelector("h1").textContent, "#104 · OAuth Refresh");
  assert.ok(header.querySelector(".ctx-subtitle").textContent.includes("Spalte backlog · Rolle dev · serielle Message-Liste"));
  const form = header.querySelector("form.ctx-controls");
  assert.ok(form, "Controls-Formular fehlt");
  assert.equal(form.getAttribute("method"), "get");
  assert.equal(form.getAttribute("action"), "/aufgabe/104");
  const tab = form.querySelector('input[type=hidden][name=tab]');
  assert.equal(tab.value, "kontext");
  assert.equal(form.querySelector('input[name=desktop]'), null, "ohne Desktop-Zustand kein hidden-Feld");
  const data = fixtureData("kontext-shell-header");
  assert.equal(data.ID, "104");
  assert.equal(data.Role, "dev");
  assert.deepEqual(data.Roles, ["dev"]);
  assert.equal(data.Format, "messages");
});

test("Header ohne Rollen: kein Controls-Formular, Kopf bleibt", () => {
  const doc = fragment("kontext-shell-header-ohne-rollen");
  const header = doc.querySelector("header.ctx-desktop-header");
  assert.ok(header, "Header fehlt");
  assert.equal(header.querySelector("form.ctx-controls"), null, "Roles-Guard muss das Formular weglassen");
  assert.equal(header.querySelectorAll("select").length, 0);
  assert.ok(header.querySelector(".ctx-subtitle").textContent.includes("Spalte backlog"));
});

test("Controls: Selects mit produktiven Namen, IDs und onchange-Submit", () => {
  const doc = fragment("kontext-shell-controls");
  const form = doc.querySelector("form.ctx-controls");
  assert.ok(form, "Formular fehlt");
  const rolle = form.querySelector("select#ctx-role");
  assert.equal(rolle.getAttribute("name"), "role");
  assert.equal(rolle.getAttribute("onchange"), "this.form.submit()");
  assert.equal(rolle.querySelector("option").value, "dev");
  assert.ok(rolle.querySelector("option").hasAttribute("selected"));
  const format = form.querySelector("select#ctx-format");
  assert.equal(format.getAttribute("name"), "format");
  assert.equal(format.querySelector("option[value=messages]").hasAttribute("selected"), true);
  assert.equal(format.querySelector("option[value=markdown]").hasAttribute("selected"), false);
  const sicht = form.querySelector("select#ctx-explain");
  assert.equal(sicht.getAttribute("name"), "explain");
  assert.ok(sicht.getAttribute("onchange").includes("this.form.elements.format.value = 'markdown'"));
  assert.equal(sicht.querySelector("option[value='']").hasAttribute("selected"), true, "Prompt ist gewählt");
  // Desktop-Link über kontextURL (forceDesktop) und noscript-Knopf.
  const desktop = form.querySelector("a.ctx-desktop-link");
  assert.ok(desktop, "Desktop-Link fehlt");
  assert.equal(desktop.getAttribute("href"), "/aufgabe/104?desktop=1&format=messages&role=dev&tab=kontext");
  assert.ok(form.querySelector("noscript").textContent.includes("Anzeigen"));
});

test("Controls Explain: Warum gewählt, Format auf Markdown normalisiert", () => {
  const doc = fragment("kontext-shell-controls-explain");
  const form = doc.querySelector("form.ctx-controls");
  const format = form.querySelector("select#ctx-format");
  assert.equal(format.querySelector("option[value=markdown]").hasAttribute("selected"), true);
  assert.equal(format.querySelector("option[value=messages]").hasAttribute("selected"), false);
  const sicht = form.querySelector("select#ctx-explain");
  assert.equal(sicht.querySelector("option[value='1']").hasAttribute("selected"), true, "Warum ist gewählt");
  assert.equal(sicht.querySelector("option[value='']").hasAttribute("selected"), false);
  const data = fixtureData("kontext-shell-controls-explain");
  assert.equal(data.explain, true);
  assert.equal(data.format, "markdown");
});

test("Controls Desktop: hidden-Feld und Desktop-Link mit desktop=1", () => {
  const doc = fragment("kontext-shell-controls-desktop");
  const form = doc.querySelector("form.ctx-controls");
  const hidden = form.querySelector('input[type=hidden][name=desktop]');
  assert.ok(hidden, "hidden-Feld desktop fehlt");
  assert.equal(hidden.value, "1");
  const desktop = form.querySelector("a.ctx-desktop-link");
  assert.equal(desktop.getAttribute("href"), "/aufgabe/104?desktop=1&format=messages&role=dev&tab=kontext");

  // Header und Tabs haben eigene Desktop-Fixtures, damit die Prototyp-Hülle
  // nicht still auf den generischen Nicht-Desktop-Zustand zurückfällt.
  const header = fragment("kontext-shell-header-desktop");
  assert.ok(header.querySelector('input[type=hidden][name=desktop][value="1"]'));
  const tabs = fragment("kontext-shell-tabs-desktop");
  assert.ok(tabs.querySelector("a.on").getAttribute("href").includes("desktop=1"));
});

test("Tabs: genau ein aktiver Kontext-Link mit aria-current und View-State", () => {
  const doc = fragment("kontext-shell-tabs");
  const nav = doc.querySelector("nav.ctx-tabs");
  assert.ok(nav, "Tabs-Navigation fehlt");
  assert.equal(nav.getAttribute("aria-label"), "Aufgabenbereiche");
  const links = [...nav.querySelectorAll("a")];
  assert.deepEqual(links.map(a => a.textContent), ["Verlauf", "Beschreibung", "Kontext"]);
  assert.equal(links[0].getAttribute("href"), "/aufgabe/104");
  assert.equal(links[1].getAttribute("href"), "/aufgabe/104?tab=text");
  assert.equal(nav.querySelectorAll("a.on").length, 1, "genau ein aktiver Tab");
  assert.equal(nav.querySelectorAll('[aria-current="page"]').length, 1, "genau ein aria-current");
  const aktiv = nav.querySelector("a.on");
  assert.equal(aktiv.getAttribute("aria-current"), "page");
  assert.equal(aktiv.getAttribute("href"), "/aufgabe/104?format=messages&role=dev&tab=kontext");
});

test("Stories referenzieren vorhandene Fixtures", async () => {
  const modul = await import("./kontext-shell.stories.js");
  for (const [name, story] of Object.entries(modul)) {
    if (name === "default" || !story || typeof story !== "object") continue;
    const fixture = story.args && story.args.fixture;
    if (fixture) {
      assert.ok(namen.includes(fixture), `Story ${name} referenziert unbekanntes Fixture ${fixture}`);
    }
  }
});
