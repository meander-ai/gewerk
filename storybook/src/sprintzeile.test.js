import assert from "node:assert/strict";
import test from "node:test";
import { JSDOM } from "jsdom";
import { fixtureData, fixtureHtml, fixtureNames } from "./fixtures.js";
import { sprintMatrix } from "./sprintzeile-matrix.js";

// Strukturelle Gegenprobe der generierten Sprintzeilen-Fixtures gegen den
// Modusvertrag des geteilten Partials sprintTask (internal/ui/sprints.html):
// beide Modi tragen dieselben fachlichen Daten aus registry.SprintTaskView
// und unterscheiden sich nur in den dokumentierten darstellerischen
// Varianten. Die Byte-Parität mit den produktiven Seiten prüfen die Go-Tests
// (TestSprintTaskFixturesErscheinenInProduktion).

const namen = fixtureNames("sprintzeile");

function zeile(name) {
  const doc = new JSDOM(`<body>${fixtureHtml(name)}</body>`).window.document;
  const artikel = doc.querySelectorAll("article");
  assert.equal(artikel.length, 1, `${name}: genau eine Zeile erwartet`);
  return artikel[0];
}

const tonFuerStatus = {
  "bereit": "neutral",
  "läuft": "info",
  "fertig": "success",
  "wartet": "warning",
  "wartet auf Mensch": "warning",
  "zurückgestellt": "danger",
};

test("Sprintzeilen-Fixtures: 24 eindeutige Zeilen (6 States × 2 Modi × 2 Theme-IDs)", () => {
  assert.equal(namen.length, 24);
  const ids = new Set();
  for (const name of namen) {
    const el = zeile(name);
    assert.ok(!ids.has(el.id), `${name}: doppelte ID ${el.id}`);
    ids.add(el.id);
  }
  // Die Matrix referenziert genau diese 24 Fixtures, jede genau einmal.
  const matrixNamen = sprintMatrix.flatMap(zelle => [zelle.dunkel, zelle.hell]);
  assert.equal(new Set(matrixNamen).size, 24);
  for (const name of matrixNamen) {
    assert.ok(namen.includes(name), `Matrix referenziert unbekanntes Fixture ${name}`);
  }
});

test("Sprintzeilen-Fixtures tragen die fachlichen Daten in beiden Modi", () => {
  for (const name of namen) {
    const data = fixtureData(name);
    const el = zeile(name);
    assert.equal(el.id, `aufgabe-${data.Task}`, name);
    assert.equal(el.dataset.task, data.Task, name);
    assert.ok(el.querySelector(`a.task-id[href="/aufgabe/${data.Task}"]`), `${name}: Task-Link`);
    assert.equal(el.querySelector(".task-state").textContent, data.State, name);
    assert.equal(el.querySelector(".task-runs").textContent, `${data.runs} ${data.runs === 1 ? "Lauf" : "Läufe"}`, name);
    const titel = el.querySelector("a.task-title");
    assert.equal(titel.getAttribute("href"), `/aufgabe/${data.Task}`, name);
    assert.equal(titel.textContent, data.Title || data.Task, name);
  }
});

test("Planungsvariante: Status-Partial, Entfernen, %.4f beziehungsweise Kosten unbekannt", () => {
  for (const name of namen.filter(n => fixtureData(n).mode === "planning")) {
    const data = fixtureData(name);
    const el = zeile(name);
    assert.ok(el.classList.contains("planning-task"), name);
    assert.ok(el.querySelector(".status-badge"), `${name}: Status-Partial fehlt`);
    assert.ok(el.querySelector(".status-badge").classList.contains(tonFuerStatus[data.status]), name);
    assert.equal(el.querySelector(".status-badge").textContent.replace(/\s+/g, " ").trim(), data.status, name);
    assert.ok(el.querySelector(".task-remove"), `${name}: Entfernen fehlt`);
    assert.ok(el.querySelector(".task-main .task-meta"), `${name}: task-main/task-meta fehlt`);
    assert.ok(!el.querySelector(".running-status"), name);
    const kostentext = el.querySelector(".task-cost").textContent;
    if (data.cost_known) {
      assert.match(kostentext, /^\d+\.\d{4}( USD)?$/, `${name}: Planungsformat %.4f`);
    } else {
      assert.equal(kostentext, "Kosten unbekannt", name);
    }
  }
});

test("Laufvariante: running-status, kein Entfernen, %.2f beziehungsweise —", () => {
  for (const name of namen.filter(n => fixtureData(n).mode === "running")) {
    const data = fixtureData(name);
    const el = zeile(name);
    assert.ok(el.classList.contains("running-task"), name);
    const status = el.querySelector(".running-status");
    assert.ok(status, `${name}: running-status fehlt`);
    assert.ok(status.classList.contains(tonFuerStatus[data.status]), name);
    assert.equal(status.textContent.replace(/\s+/g, " ").trim(), data.status, name);
    assert.ok(!el.querySelector(".task-remove"), `${name}: Entfernen darf nicht erscheinen`);
    assert.ok(!el.querySelector(".status-badge"), name);
    assert.ok(el.querySelector(".running-task-meta"), `${name}: running-task-meta fehlt`);
    const kostentext = el.querySelector(".task-cost").textContent;
    if (data.cost_known) {
      assert.match(kostentext, /^\d+\.\d{2}( USD)?$/, `${name}: Lauf-Format %.2f`);
    } else {
      assert.equal(kostentext, "—", name);
    }
  }
});

test("Retry nur bei zurückgestellt, in beiden Modi; Entfernen nur in der Planung", () => {
  for (const name of namen) {
    const data = fixtureData(name);
    const el = zeile(name);
    const retry = [...el.querySelectorAll("button")].some(b => b.textContent === "Erneut versuchen");
    assert.equal(retry, data.status === "zurückgestellt", `${name}: Retry-Sichtbarkeit`);
    const entfernen = Boolean(el.querySelector(".task-remove"));
    assert.equal(entfernen, data.mode === "planning", `${name}: Entfernen-Sichtbarkeit`);
  }
});

test("Benannte Sprintzeilen-Stories referenzieren vorhandene Fixtures", async () => {
  const modul = await import("./sprintzeile.stories.js");
  assert.ok(fixtureHtml(modul.default.args.fixture), "Playground-Default-Fixture fehlt");
  for (const story of ["Bereit", "Laeuft", "Fertig", "Wartet", "WartetAufMensch", "ZurueckgestelltPlanung", "ZurueckgestelltLauf"]) {
    const fixture = modul[story].args.fixture;
    assert.ok(fixtureHtml(fixture), `${story}: unbekanntes Fixture ${fixture}`);
  }
});

test("Kosten-Modusvariante ist an Paaren mit gleichem Betrag sichtbar", () => {
  // Gleicher fachlicher Betrag in beiden Modi: nur das Format unterscheidet
  // sich (dokumentierte Drift, Coverage #17–21).
  for (const status of ["bereit", "laeuft", "fertig", "zurueckgestellt", "wartet-auf-mensch"]) {
    const planung = fixtureData(`sprint-zeile-${status}-planung`);
    const lauf = fixtureData(`sprint-zeile-${status}-lauf`);
    assert.equal(planung.cost, lauf.cost, status);
    assert.equal(planung.cost_known, lauf.cost_known, status);
  }
});
