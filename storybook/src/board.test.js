import assert from "node:assert/strict";
import test from "node:test";
import { JSDOM } from "jsdom";
import { fixtureData, fixtureHtml, fixtureNames } from "./fixtures.js";

// Strukturelle Gegenprobe der generierten Board-Karten-Fixtures gegen den
// Vertrag des geteilten Partials boardTask (internal/ui/boardtask.html):
// Verhaltens-Haken der Seite (Klasse task, data-task, move/advance-
// Signaturen, Kontext-Link) und der Endzustands-Verzicht auf „▸ weiter“.
// Die Byte-Parität mit der echten Seite /board prüft der Go-Test
// TestBoardTaskFixturesErscheinenInProduktion.

const namen = fixtureNames("board");
// Die Karten-Tests gelten den Aufgabenkarten (board-task-*); die
// Recovery-Warnkarte (board-stranded) ist eine section, keine article-Karte,
// und hat ihre eigene Gegenprobe unten.
const karten = namen.filter(name => name !== "board-stranded");

function karte(name) {
  const doc = new JSDOM(`<body>${fixtureHtml(name)}</body>`).window.document;
  const articles = doc.querySelectorAll("article");
  assert.equal(articles.length, 1, `${name}: genau eine Karte erwartet`);
  return articles[0];
}

test("Board-Fixtures: drei Karten-Zustände und die Recovery-Warnkarte", () => {
  assert.deepEqual([...namen].sort(), ["board-stranded", "board-task-backlog", "board-task-end", "board-task-fanout"]);
});

test("Board-Karten tragen die Verhaltens-Haken der Seite", () => {
  for (const name of karten) {
    const el = karte(name);
    assert.ok(el.classList.contains("task"), `${name}: Klasse task fehlt (taskOf)`);
    assert.ok(el.classList.contains("board-task"), `${name}: Klasse board-task fehlt`);
    const id = el.getAttribute("data-task");
    assert.ok(id, `${name}: data-task fehlt`);
    const titel = el.querySelector("a.board-task-title");
    assert.ok(titel, `${name}: Titel-Link fehlt`);
    assert.equal(titel.getAttribute("href"), `/aufgabe/${id}`);
    const kontext = el.querySelector("a.board-kontext");
    assert.ok(kontext, `${name}: Kontext-Link fehlt`);
    assert.equal(kontext.getAttribute("href"), `/aufgabe/${id}?tab=kontext`);
  }
});

test("Backlog-Karte: Zug-Knopf mit move-Signatur und Weiter-Knopf", () => {
  const el = karte("board-task-backlog");
  const move = el.querySelector("button.board-move");
  assert.ok(move, "Zug-Knopf fehlt");
  assert.equal(move.getAttribute("onclick"), "move('gewerk', 'backlog', 'ready')");
  assert.equal(move.textContent, "ready");
  const weiter = el.querySelector("button.board-advance");
  assert.ok(weiter, "Weiter-Knopf fehlt");
  assert.equal(weiter.getAttribute("onclick"), "advance()");
  assert.ok(weiter.textContent.includes("▸ weiter"));
});

test("End-Karte: kein Weiter-Knopf und keine Zug-Knöpfe", () => {
  const el = karte("board-task-end");
  assert.equal(el.querySelector("button.board-advance"), null, "Endzustand hat einen Weiter-Knopf");
  assert.equal(el.querySelector("button.board-move"), null, "Endzustand hat einen Zug-Knopf");
  assert.ok(el.querySelector("a.board-kontext"), "Kontext-Link fehlt im Endzustand");
});

test("Fanout-Karte: Perspektiven-Zeile und Zug-Reihenfolge", () => {
  const el = karte("board-task-fanout");
  const fanout = el.querySelector(".board-task-fanout");
  assert.ok(fanout, "Fanout-Zeile fehlt");
  assert.ok(fanout.textContent.includes("Perspektiven 1 von 2"));
  assert.ok(fanout.textContent.includes("offen: security"));
  const zuege = [...el.querySelectorAll("button.board-move")].map(b => b.textContent);
  assert.deepEqual(zuege, ["doing", "done"], "Zug-Reihenfolge folgt der Deklaration");
  const data = fixtureData("board-task-fanout");
  assert.equal(data.Fanout.have, 1);
  assert.equal(data.Fanout.total, 2);
});

test("Recovery-Warnkarte: gestrandete Spalte mit recoverState/removeState-Haken", () => {
  const doc = new JSDOM(`<body>${fixtureHtml("board-stranded")}</body>`).window.document;
  const warnung = doc.querySelector("section.stranded-card");
  assert.ok(warnung, "Recovery-Warnkarte fehlt");
  assert.ok(warnung.classList.contains("stranded"), "Klasse stranded fehlt (mobile.css-Haken)");
  assert.equal(warnung.getAttribute("aria-label"), "Gestrandete Spalten");
  assert.ok(warnung.querySelector(".stranded-title").textContent.includes("gestrandet"));
  const spalte = warnung.querySelector(".stranded-col");
  assert.ok(spalte, "gestrandete Spalte fehlt");
  assert.ok(spalte.querySelector(".board-col-head h2").textContent.includes("doing (1)"));
  const zurueck = spalte.querySelector("button[onclick^='recoverState']");
  assert.ok(zurueck, "zurückholen-Knopf fehlt");
  assert.equal(zurueck.getAttribute("onclick"), "recoverState('doing')");
  const abraum = spalte.querySelector("button.stranded-remove");
  assert.ok(abraum, "abräumen-Knopf fehlt");
  assert.ok(abraum.getAttribute("onclick").startsWith("removeState('doing',"), "removeState-Haken fehlt");
  const task = spalte.querySelector(".stranded-task");
  assert.ok(task, "gestrandete Aufgabe fehlt");
  assert.ok(task.textContent.includes("#1") && task.textContent.includes("Test"));
});

test("Stories referenzieren vorhandene Fixtures", async () => {
  const modul = await import("./board.stories.js");
  for (const [name, story] of Object.entries(modul)) {
    if (name === "default" || !story || typeof story !== "object") continue;
    const fixture = story.args && story.args.fixture;
    if (fixture) {
      assert.ok(namen.includes(fixture), `Story ${name} referenziert unbekanntes Fixture ${fixture}`);
    }
  }
});
