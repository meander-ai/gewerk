import assert from "node:assert/strict";
import test from "node:test";
import { JSDOM } from "jsdom";
import { fixtureData, fixtureHtml, fixtureNames } from "./fixtures.js";

// Strukturelle Gegenprobe der generierten Mobil-Board-Fixtures gegen die
// Partiale in internal/ui/mobileboard.html: Spalten mit aria-label und
// Zähler, Karten mit data-task und den Verhaltens-Haken der Seite
// (move/advance-Signaturen, Aktionsreihenfolge, Kontext-Link, Endzustand
// ohne „▸ weiter“), Anlege-Formular mit NextID-Vorschlag. Die Byte-Parität
// mit der produktiven Seite prüft der Go-Test
// TestMobileBoardFixturesErscheinenInProduktion auf Template- und
// Handler-Ebene; die echten Handler-Daten pinnen die mobilen Bestands-Tests
// (mobile_test.go).

const namen = fixtureNames("mobile-board");

function fragment(name) {
  return new JSDOM(`<body>${fixtureHtml(name)}</body>`).window.document;
}

test("Mobil-Board-Fixtures: neun benannte Zustände", () => {
  assert.deepEqual([...namen].sort(), [
    "mobile-board-anlegeformular", "mobile-board-gesamt",
    "mobile-board-karte-backlog", "mobile-board-karte-done", "mobile-board-karte-review",
    "mobile-board-spalte-backlog", "mobile-board-spalte-done",
    "mobile-board-spalte-leer", "mobile-board-spalte-review",
  ]);
});

test("Anlegeformular: NextID-Vorschlag und Formular-Haken", () => {
  const doc = fragment("mobile-board-anlegeformular");
  const form = doc.querySelector("form.mobile-card.mobile-new-form");
  assert.ok(form, "Anlege-Formular fehlt");
  assert.equal(form.getAttribute("onsubmit"), "anlegen(event)");
  const id = form.querySelector("input#mobile-neu-id");
  assert.ok(id, "Kennungsfeld fehlt");
  assert.equal(id.getAttribute("name"), "task");
  assert.equal(id.value, "110", "NextID-Vorschlag fehlt");
  const titel = form.querySelector("input#mobile-neu-titel");
  assert.ok(titel, "Titelfeld fehlt");
  assert.equal(titel.getAttribute("name"), "title");
  const submit = form.querySelector("button.button.secondary[type=submit]");
  assert.ok(submit, "Submit über dsButton fehlt");
  assert.equal(submit.textContent, "Anlegen");
  const data = fixtureData("mobile-board-anlegeformular");
  assert.equal(data.NextID, "110");
  assert.equal(data.Mobile, "board");
});

test("Karten tragen die Verhaltens-Haken der Seite", () => {
  for (const name of ["mobile-board-karte-backlog", "mobile-board-karte-review", "mobile-board-karte-done"]) {
    const doc = fragment(name);
    const karte = doc.querySelector("article.task.mobile-task");
    assert.ok(karte, `${name}: Karte fehlt`);
    const id = karte.getAttribute("data-task");
    assert.ok(id, `${name}: data-task fehlt (taskOf)`);
    const titel = karte.querySelector("a.titel.mobile-task-title");
    assert.ok(titel, `${name}: Titel-Link fehlt`);
    assert.equal(titel.getAttribute("href"), `/aufgabe/${id}`);
    const kontext = karte.querySelector("a.lupe");
    assert.ok(kontext, `${name}: Kontext-Link fehlt`);
    assert.equal(kontext.getAttribute("href"), `/aufgabe/${id}?tab=kontext`);
  }
});

test("Backlog-Karte: move-Signatur und Aktionsreihenfolge", () => {
  const html = fixtureHtml("mobile-board-karte-backlog");
  assert.ok(html.includes(`onclick="move('gewerk', 'backlog', 'ready')"`), "move-Signatur fehlt");
  const iReady = html.indexOf(">ready</button>");
  const iWeiter = html.indexOf("▸ weiter");
  const iKontext = html.indexOf(">Kontext</a>");
  assert.ok(iReady > 0 && iReady < iWeiter && iWeiter < iKontext,
    "Reihenfolge muss sein: Zug vor ▸ weiter vor Kontext");
  assert.ok(html.includes(`onclick="advance()"`), "advance-Signatur fehlt");
});

test("Review-Karte: Züge in Spaltenfolge vor Weiter", () => {
  const html = fixtureHtml("mobile-board-karte-review");
  assert.ok(html.includes(`onclick="move('gewerk', 'review', 'doing')"`), "Zug doing fehlt");
  assert.ok(html.includes(`onclick="move('gewerk', 'review', 'done')"`), "Zug done fehlt");
  const iDoing = html.indexOf(">doing</button>");
  const iDone = html.indexOf(">done</button>");
  const iWeiter = html.indexOf("▸ weiter");
  assert.ok(iDoing > 0 && iDoing < iDone && iDone < iWeiter,
    "Reihenfolge muss sein: doing vor done vor ▸ weiter");
});

test("Done-Karte: kein Weiter-Knopf und keine Züge", () => {
  const doc = fragment("mobile-board-karte-done");
  const karte = doc.querySelector("article.mobile-task");
  assert.equal(karte.querySelector("button.adv"), null, "Endzustand hat einen Weiter-Knopf");
  assert.equal(karte.querySelector(".moves button:not(.adv)"), null, "Endzustand hat einen Zug-Knopf");
  assert.ok(karte.querySelector("a.lupe"), "Kontext-Link fehlt im Endzustand");
});

test("Spalten: aria-label, Zähler, Karten und Leerzustand", () => {
  const review = fragment("mobile-board-spalte-review");
  const spalte = review.querySelector("section.mobile-column");
  assert.ok(spalte, "Spalte fehlt");
  assert.equal(spalte.getAttribute("aria-label"), "Spalte review");
  assert.equal(spalte.querySelector("header.mobile-column-header h2").textContent, "review");
  assert.ok(spalte.querySelector("header.mobile-column-header span").textContent.includes("(2)"));
  assert.equal(spalte.querySelectorAll("article.mobile-task").length, 2);
  const leer = fragment("mobile-board-spalte-leer");
  const leereSpalte = leer.querySelector("section.mobile-column");
  assert.equal(leereSpalte.getAttribute("aria-label"), "Spalte ready");
  assert.ok(leereSpalte.querySelector("div.mobile-empty"), "Leerzustand mobile-empty fehlt");
  assert.equal(leereSpalte.querySelectorAll("article.mobile-task").length, 0);
  assert.ok(leereSpalte.querySelector("header.mobile-column-header span").textContent.includes("(0)"));
});

test("Gesamtes Board: Formular plus sechs Spalten wie auf /board", () => {
  const doc = fragment("mobile-board-gesamt");
  assert.ok(doc.querySelector("form.mobile-new-form"), "Anlege-Formular fehlt");
  assert.equal(doc.querySelector("input#mobile-neu-id").value, "110");
  const spalten = [...doc.querySelectorAll("section.mobile-column")];
  assert.deepEqual(spalten.map(s => s.getAttribute("aria-label")), [
    "Spalte backlog", "Spalte ready", "Spalte design",
    "Spalte doing", "Spalte review", "Spalte done",
  ]);
  assert.equal(doc.querySelectorAll("article.mobile-task").length, 5);
});

test("Stories rendern im Scope data-mobile=\"board\"", async () => {
  const dom = new JSDOM(`<body></body>`);
  const previousDocument = globalThis.document;
  globalThis.document = dom.window.document;
  try {
    const modul = await import("./mobil-board.stories.js");
    const el = modul.default.render({ fixture: "mobile-board-karte-backlog", theme: "dark" });
    assert.equal(el.dataset.mobile, "board", "mobilen Scope fehlt");
    assert.ok(el.querySelector("div.mobile-board"), "produktiver Wrapper fehlt");
    assert.ok(el.querySelector("article.mobile-task"), "Karte fehlt im Scope");
  } finally {
    if (previousDocument === undefined) delete globalThis.document;
    else globalThis.document = previousDocument;
  }
});

test("Stories referenzieren vorhandene Fixtures", async () => {
  const modul = await import("./mobil-board.stories.js");
  for (const [name, story] of Object.entries(modul)) {
    if (name === "default" || !story || typeof story !== "object") continue;
    const fixture = story.args && story.args.fixture;
    if (fixture) {
      assert.ok(namen.includes(fixture), `Story ${name} referenziert unbekanntes Fixture ${fixture}`);
    }
  }
});
