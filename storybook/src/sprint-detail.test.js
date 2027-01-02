import assert from "node:assert/strict";
import test from "node:test";
import { JSDOM } from "jsdom";
import { fixtureData, fixtureHtml, fixtureNames } from "./fixtures.js";

// Strukturelle Gegenprobe der generierten Sprint-Detail-Hüllen-Fixtures gegen
// die Partiale in internal/ui/sprintcards.html (sprintRunningCard,
// sprintBudgetCard, sprintPlanningCard, sprintMetrics): Kartenklassen,
// Status-Badges, Metriken, Aktions-Haken und Formularfelder. Die Byte-Parität
// mit den produktiven Seiten prüft der Go-Test
// TestSprintKartenFixturesErscheinenInProduktion (Template- und
// Handler-Ebene); die Sprint-Bestands-Tests (ui_test.go) pinnen dieselben
// Hüllen mit ihren eigenen Szenarien.

const namen = fixtureNames("sprint-detail");

function fragment(name) {
  return new JSDOM(`<body>${fixtureHtml(name)}</body>`).window.document;
}

test("Sprint-Detail-Fixtures: fünf Hüllen", () => {
  assert.deepEqual([...namen].sort(), [
    "sprint-budget-card", "sprint-metriken-kosten-bekannt",
    "sprint-metriken-kosten-unbekannt", "sprint-planning-card",
    "sprint-running-card",
  ]);
});

test("Hüllen-Fixtures: IDs je Fixture eindeutig", () => {
  for (const name of namen) {
    const doc = fragment(name);
    const ids = [...doc.querySelectorAll("[id]")].map(el => el.id);
    assert.equal(new Set(ids).size, ids.length, `${name}: doppelte IDs ${ids}`);
  }
});

test("Lauf-Karte: Fortschritt, Badge, Metriken, Aktionen und Running-Zeilen", () => {
  const doc = fragment("sprint-running-card");
  const karte = doc.querySelector("section.running-card");
  assert.ok(karte, "Lauf-Karte fehlt");
  assert.equal(karte.getAttribute("aria-label"), "Laufender Sprint");
  const fortschritt = karte.querySelector(".running-progress");
  assert.equal(fortschritt.getAttribute("role"), "progressbar");
  assert.equal(fortschritt.getAttribute("aria-valuenow"), "0");
  const badge = karte.querySelector(".status-badge.info.running-state");
  assert.ok(badge, "RunningBadge mit Zusatzklasse fehlt");
  assert.ok(badge.textContent.includes("läuft"));
  const metriken = [...karte.querySelectorAll(".metric-card")];
  assert.equal(metriken.length, 3);
  assert.ok(metriken[0].textContent.includes("Kosten"));
  assert.ok(metriken[0].textContent.includes("1.25 USD"));
  assert.ok(metriken[1].textContent.includes("0 / 2"));
  assert.ok(metriken[2].textContent.includes("Läufe"));
  assert.ok(metriken[2].textContent.includes("1"));
  const aktionen = [...karte.querySelectorAll(".running-actions button")].map(b => b.dataset.sprintAction);
  assert.deepEqual(aktionen, ["close", "stop"]);
  const zeilen = [...karte.querySelectorAll("article.running-task")];
  assert.equal(zeilen.length, 2);
  assert.equal(zeilen[0].id, "aufgabe-1");
  assert.equal(zeilen[0].dataset.task, "1");
  assert.ok(zeilen[0].querySelector(".running-status.neutral"));
  assert.ok(karte.textContent.includes("Live aus dem Event-Log"));
  // Keine Planungselemente in der Lauf-Karte.
  assert.equal(karte.querySelector(".planning-task"), null);
  assert.equal(karte.querySelector(".task-remove"), null);
  assert.equal(karte.querySelector(".value-cards"), null);
});

test("Budget-Karte: Kostenlimit-Hinweis, Badge, Budget-Link und Running-Zeilen", () => {
  const doc = fragment("sprint-budget-card");
  const karte = doc.querySelector("section.running-card.budget-card");
  assert.ok(karte, "Budget-Karte fehlt");
  assert.equal(karte.getAttribute("aria-label"), "Kostenlimit erreicht");
  const alert = karte.querySelector(".budget-alert");
  assert.ok(alert, "budget-alert fehlt");
  assert.equal(alert.getAttribute("role"), "alert");
  assert.ok(alert.textContent.includes("Kostenlimit erreicht"));
  assert.ok(alert.textContent.includes("0.00 USD von 5.00 USD ausgegeben. Der letzte Lauf endete regulär; kein neuer startet."));
  const badge = karte.querySelector(".status-badge.danger.budget-status");
  assert.ok(badge, "BudgetBadge mit Zusatzklasse fehlt");
  assert.ok(badge.textContent.includes("Kostenlimit"));
  const budgetLink = karte.querySelector("a.button.primary");
  assert.ok(budgetLink, "Budget-anpassen-Link fehlt");
  assert.equal(budgetLink.getAttribute("href"), "/sprint/s1?planen=1#sprint-budget");
  assert.ok(budgetLink.textContent.includes("Budget anpassen"));
  // Kein Anhalten im Budget-Zustand; die Aktionen folgen dem produktiven
  // data-sprint-action-Vertrag statt des Legacy-Inline-Handlers.
  assert.equal(karte.querySelector('button[data-sprint-action="stop"]'), null);
  assert.ok(karte.querySelector('button[data-sprint-action="close"]'));
  assert.equal(karte.querySelectorAll("article.running-task").length, 1);
  assert.ok(karte.textContent.includes("0 fertig · 0 wartet · 0 zurückgestellt"));
  assert.equal(karte.querySelector(".planning-task"), null);
});

test("Planungs-Karte: Namensfeld, Werte-Formular, Aktionen, Zeilen und Hinzufügen", () => {
  const doc = fragment("sprint-planning-card");
  const karte = doc.querySelector("section.planning-card");
  assert.ok(karte, "Planungs-Karte fehlt");
  assert.equal(karte.getAttribute("aria-label"), "Sprint planen");
  const nameFeld = karte.querySelector("input#sprint-name");
  assert.ok(nameFeld, "Readonly-Namensfeld fehlt");
  assert.equal(nameFeld.value, "s1");
  assert.ok(nameFeld.hasAttribute("readonly"));
  const form = karte.querySelector("form.value-cards");
  assert.ok(form, "value-cards-Formular fehlt");
  assert.equal(form.getAttribute("onsubmit"), "return werte(event)");
  assert.equal(form.querySelector("input[name=retries]").value, "3");
  const budget = form.querySelector("input[name=budget]#sprint-budget");
  assert.ok(budget, "Budget-Feld mit ID sprint-budget fehlt");
  assert.equal(budget.getAttribute("placeholder"), "keins");
  assert.equal(form.querySelector("input[name=parallel]").value, "1");
  assert.ok(form.querySelector("button.value-save[type=submit]"));
  assert.ok(karte.textContent.includes("Bisherige Kosten: 0.0000 USD"));
  const aktionen = [...karte.querySelectorAll(".planning-actions button")].map(b => b.dataset.sprintAction);
  assert.deepEqual(aktionen, ["close", "start"]);
  const zeilen = [...karte.querySelectorAll("article.planning-task")];
  assert.equal(zeilen.length, 2);
  assert.ok(zeilen[0].querySelector(".status-badge.neutral"));
  assert.ok(zeilen[0].querySelector('button.task-remove[data-sprint-action="remove"]'));
  assert.equal(zeilen[0].querySelector(".task-cost").textContent, "0.0000 USD");
  const hinzu = karte.querySelector("details.add-tasks");
  assert.ok(hinzu, "Aufgaben-hinzufügen-Details fehlt");
  assert.ok(hinzu.textContent.includes("1 verfügbar"));
  const checkbox = hinzu.querySelector("input#hinzu-3");
  assert.ok(checkbox, "Checkbox hinzu-3 fehlt");
  assert.equal(checkbox.value, "3");
  assert.equal(hinzu.querySelector("form").getAttribute("onsubmit"), "return hinzufügen(event)");
  const submit = hinzu.querySelector("button.button.secondary[type=submit]");
  assert.ok(submit, "Submit über dsButton fehlt");
  assert.equal(submit.textContent, "Ausgewählte hinzufügen");
  // Keine Lauf-Elemente in der Planungs-Karte.
  assert.equal(karte.querySelector(".running-task"), null);
  assert.equal(karte.querySelector(".budget-alert"), null);
});

test("Metriken: bekannte und unbekannte Kosten als benannte Varianten", () => {
  const bekannt = fragment("sprint-metriken-kosten-bekannt");
  const karten = [...bekannt.querySelectorAll(".metric-card")];
  assert.equal(karten.length, 3);
  assert.ok(karten[0].textContent.includes("1.25 USD"));
  assert.ok(karten[1].textContent.includes("0 / 2"));
  assert.ok(karten[2].textContent.includes("1"));
  const unbekannt = fragment("sprint-metriken-kosten-unbekannt");
  const kartenUnbekannt = [...unbekannt.querySelectorAll(".metric-card")];
  assert.equal(kartenUnbekannt.length, 3);
  assert.ok(kartenUnbekannt[0].textContent.includes("unbekannt"));
  assert.ok(!kartenUnbekannt[0].textContent.includes("USD"));
  // Die Daten tragen den benannten Beispielstate (fehlende Preistabelle);
  // die JSON-Feldnamen folgen den Registry-Tags (cost_known, cost).
  const data = fixtureData("sprint-metriken-kosten-unbekannt");
  assert.equal(data.View.cost_known, false);
  assert.equal(data.View.cost, 0);
  assert.equal(data.View.currency, undefined);
  const dataBekannt = fixtureData("sprint-metriken-kosten-bekannt");
  assert.equal(dataBekannt.View.cost_known, true);
  assert.equal(dataBekannt.View.cost, 1.25);
  assert.equal(dataBekannt.View.currency, "USD");
});

test("Stories referenzieren vorhandene Fixtures", async () => {
  const modul = await import("./sprint-detail.stories.js");
  for (const [name, story] of Object.entries(modul)) {
    if (name === "default" || !story || typeof story !== "object") continue;
    const fixture = story.args && story.args.fixture;
    if (fixture) {
      assert.ok(namen.includes(fixture), `Story ${name} referenziert unbekanntes Fixture ${fixture}`);
    }
  }
  // Die Controls bieten genau die Fixtures der Komponente.
  assert.deepEqual([...modul.default.argTypes.fixture.options].sort(), [...namen].sort());
});
