import assert from "node:assert/strict";
import test from "node:test";
import { JSDOM } from "jsdom";
import { fixtureData, fixtureHtml, fixtureNames } from "./fixtures.js";

// Strukturelle Gegenprobe der generierten mobilen Startkarten-Fixtures gegen
// die Partiale in internal/ui/mobilecards.html: Kartenklassen, Status-Badge,
// Fortschrittsbalken, Aktions-Links und Formularfelder. Die Byte-Parität mit
// der gerenderten Detailseite prüft der Go-Test
// TestMobileKartenFixturesErscheinenInProduktion; die echten Handler-Daten
// pinnen die mobilen Bestands-Tests (mobile_test.go).

const namen = fixtureNames("mobile-start");

function fragment(name) {
  return new JSDOM(`<body>${fixtureHtml(name)}</body>`).window.document;
}

test("Mobile-Startkarten-Fixtures: vier Karten", () => {
  assert.deepEqual([...namen].sort(), [
    "mobile-add-card", "mobile-problems-link",
    "mobile-sprint-card-kostenlimit", "mobile-values-card",
  ]);
});

test("Sprint-Karte: Badge, Meta, Fortschritt und Aktionen im Kostenlimit", () => {
  const doc = fragment("mobile-sprint-card-kostenlimit");
  const karte = doc.querySelector("section.mobile-card.mobile-sprint-card");
  assert.ok(karte, "Sprint-Karte fehlt");
  assert.equal(karte.getAttribute("aria-label"), "Sprint s1");
  const badge = karte.querySelector(".status-badge.danger");
  assert.ok(badge, " danger-Badge fehlt");
  assert.ok(badge.textContent.includes("Kostenlimit"));
  assert.ok(karte.querySelector(".mobile-meta").textContent.includes("beendet: kostenlimit"));
  const fortschritt = karte.querySelector(".mobile-progress");
  assert.equal(fortschritt.getAttribute("aria-valuenow"), "50");
  assert.equal(fortschritt.getAttribute("role"), "progressbar");
  const summary = karte.querySelector(".mobile-summary");
  assert.ok(summary.textContent.includes("1 / 2 fertig"));
  assert.ok(summary.textContent.includes("5,00 € von 5,00 €"), "mobileGeld-Format fehlt");
  const budget = karte.querySelector("a.button.secondary");
  assert.ok(budget, "Budget-anpassen-Link fehlt");
  assert.equal(budget.getAttribute("href"), "/sprint/s1?planen=1#sprint-budget");
  assert.ok(budget.textContent.includes("Budget anpassen"));
  assert.equal(karte.querySelector("a.button.primary").getAttribute("href"), "/sprint/s1");
  // Kein Starten/Anhalten im Kostenlimit-Zustand.
  assert.equal(karte.querySelector("button[onclick]"), null, "unerwarteter Aktions-Button");
});

test("Add-Karte: Checkbox-Zeilen mit mobilen IDs und dsButton", () => {
  const doc = fragment("mobile-add-card");
  const karte = doc.querySelector("section.mobile-card.mobile-add-card");
  assert.ok(karte, "Add-Karte fehlt");
  assert.ok(karte.textContent.includes("1 verfügbar"));
  const checkbox = karte.querySelector("input[type=checkbox]#mobile-hinzu-3");
  assert.ok(checkbox, "Checkbox mobile-hinzu-3 fehlt");
  assert.equal(checkbox.value, "3");
  assert.ok(karte.textContent.includes("#3 Freie Aufgabe"));
  const submit = karte.querySelector("button.button.secondary[type=submit]");
  assert.ok(submit, "Submit über dsButton fehlt");
  assert.equal(submit.textContent, "Hinzufügen");
  assert.equal(karte.querySelector("form").getAttribute("onsubmit"), "return hinzufügen(event)");
});

test("Werte-Formular: drei Felder mit produktiven Namen und Werten", () => {
  const doc = fragment("mobile-values-card");
  const form = doc.querySelector("form.mobile-card.mobile-values-card");
  assert.ok(form, "Werte-Formular fehlt");
  assert.equal(form.getAttribute("onsubmit"), "return werte(event)");
  const retries = form.querySelector("input[name=retries]");
  assert.equal(retries.value, "3");
  const budget = form.querySelector("input[name=budget]");
  assert.equal(budget.value, "5");
  assert.equal(budget.getAttribute("placeholder"), "keins");
  const parallel = form.querySelector("input[name=parallel]");
  assert.equal(parallel.value, "1");
  assert.ok(form.querySelector("button.button.secondary[type=submit]"), "Submit fehlt");
});

test("Probleme-Link: Zähler und Ziel", () => {
  const doc = fragment("mobile-problems-link");
  const link = doc.querySelector("a.mobile-problems-link");
  assert.ok(link, "Probleme-Link fehlt");
  assert.equal(link.getAttribute("href"), "/probleme");
  assert.ok(link.textContent.includes("2 Probleme"));
  const data = fixtureData("mobile-problems-link");
  assert.equal(data.ProblemCount, 2);
  assert.equal(data.ProblemCountKnown, true);
});

test("Stories referenzieren vorhandene Fixtures", async () => {
  const modul = await import("./mobil-startkarte.stories.js");
  for (const [name, story] of Object.entries(modul)) {
    if (name === "default" || !story || typeof story !== "object") continue;
    const fixture = story.args && story.args.fixture;
    if (fixture) {
      assert.ok(namen.includes(fixture), `Story ${name} referenziert unbekanntes Fixture ${fixture}`);
    }
  }
});
