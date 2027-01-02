import assert from "node:assert/strict";
import test from "node:test";
import { JSDOM } from "jsdom";
import { fixtureData, fixtureHtml, fixtureNames } from "./fixtures.js";

// Strukturelle Gegenprobe der generierten Sprint-Header-/Leer-Zustands-
// Fixtures gegen die Partiale in internal/ui/sprintheader.html
// (sprintStartHeader, sprintStartEmpty, sprintListeHeader,
// sprintRunningHeader, sprintBudgetHeader, sprintPlanningHeader): Klassen,
// Live-Pillen, IDs und gepinnte Strings. Die Byte-Parität mit den
// produktiven Seiten prüft der Go-Test
// TestSprintHeaderFixturesErscheinenInProduktion (Template- und
// Handler-Ebene); TestPilotLeerzustandUndScope pinnt die Leer-Zustands-
// Strings auf /.

const namen = fixtureNames("sprint-start");

function fragment(name) {
  return new JSDOM(`<body>${fixtureHtml(name)}</body>`).window.document;
}

test("Sprint-Start-Fixtures: sechs Hüllen", () => {
  assert.deepEqual([...namen].sort(), [
    "sprint-budget-header", "sprint-liste-header", "sprint-planning-header",
    "sprint-running-header", "sprint-start-empty", "sprint-start-header",
  ]);
});

test("Header-Fixtures: IDs je Fixture eindeutig", () => {
  for (const name of namen) {
    const doc = fragment(name);
    const ids = [...doc.querySelectorAll("[id]")].map(el => el.id);
    assert.equal(new Set(ids).size, ids.length, `${name}: doppelte IDs ${ids}`);
  }
});

test("Start-Header: Pilot-Header mit Live-Pille, ID-frei", () => {
  const doc = fragment("sprint-start-header");
  const header = doc.querySelector("header.pilot-header");
  assert.ok(header, "Pilot-Header fehlt");
  assert.ok(header.textContent.includes("PROJEKT / SPRINTS"));
  assert.ok(header.textContent.includes("Sprints"));
  assert.ok(header.textContent.includes("Planen, starten und den Überblick behalten."));
  const live = header.querySelector(".live-status.neutral");
  assert.ok(live, "Live-Pille fehlt");
  assert.equal(live.getAttribute("role"), "status");
  assert.ok(live.textContent.includes("Live bereit"));
  // ID-frei: keine id-Attribute im Header.
  assert.equal(header.querySelector("[id]"), null);
});

test("Leer-Zustand: empty-card mit gepinnten Strings und empty-title", () => {
  const doc = fragment("sprint-start-empty");
  const card = doc.querySelector("section.empty-card");
  assert.ok(card, "empty-card fehlt");
  assert.equal(card.getAttribute("aria-labelledby"), "empty-title");
  const titel = card.querySelector("#empty-title");
  assert.ok(titel, "empty-title fehlt");
  assert.ok(titel.textContent.includes("Noch kein Sprint angelegt."));
  const primary = card.querySelector("a.button.primary");
  assert.ok(primary, "Primary-Link fehlt");
  assert.equal(primary.getAttribute("href"), "/sprint/#anlegen");
  assert.ok(primary.textContent.includes("Sprint anlegen"));
  const textLink = card.querySelector("a.text-link");
  assert.ok(textLink, "Text-Link fehlt");
  assert.equal(textLink.getAttribute("href"), "/sprint/");
  assert.ok(textLink.textContent.includes("Vorhandenen Sprint öffnen"));
  // Gepinnte Strings aus TestPilotLeerzustandUndScope.
  const html = fixtureHtml("sprint-start-empty");
  for (const want of ['class="empty-card"', 'class="button primary"', 'href="/sprint/#anlegen"', "Vorhandenen Sprint öffnen"]) {
    assert.ok(html.includes(want), `gepinnter String fehlt: ${want}`);
  }
});

test("Listen-Kopf: Pilot-Header der Sprint-Liste, ID-frei", () => {
  const doc = fragment("sprint-liste-header");
  const header = doc.querySelector("header.pilot-header");
  assert.ok(header, "Pilot-Header fehlt");
  assert.ok(header.textContent.includes("Alle Sprints, ihr Stand und ihre Kosten."));
  const live = header.querySelector(".live-status.neutral");
  assert.ok(live, "Live-Pille fehlt");
  assert.ok(live.textContent.includes("Live bereit"));
  assert.equal(header.querySelector("[id]"), null);
});

test("Running-Header: running-header mit sprint-live-status (aria-live)", () => {
  const doc = fragment("sprint-running-header");
  const header = doc.querySelector("header.pilot-header.running-header");
  assert.ok(header, "running-header fehlt");
  assert.ok(header.textContent.includes("SPRINT / LÄUFT"));
  assert.ok(header.textContent.includes("s1"));
  const live = header.querySelector("#sprint-live-status");
  assert.ok(live, "sprint-live-status fehlt");
  assert.equal(live.getAttribute("aria-live"), "polite");
  assert.equal(live.getAttribute("role"), "status");
  assert.ok(live.className.includes("live-status"));
  assert.ok(live.textContent.includes("Live wird verbunden"));
  // Desktop-/Mobil-Untertitel sind beide vorhanden (responsive Steuerung).
  assert.ok(header.querySelector(".running-subtitle-desktop"));
  assert.ok(header.querySelector(".running-subtitle-mobile"));
});

test("Budget-Header: budget-header mit sprint-live-status (aria-live)", () => {
  const doc = fragment("sprint-budget-header");
  const header = doc.querySelector("header.pilot-header.budget-header");
  assert.ok(header, "budget-header fehlt");
  assert.ok(header.textContent.includes("SPRINT / UNTERBROCHEN"));
  assert.ok(header.textContent.includes("Durch Kostenlimit angehalten"));
  const live = header.querySelector("#sprint-live-status");
  assert.ok(live, "sprint-live-status fehlt");
  assert.equal(live.getAttribute("aria-live"), "polite");
  assert.ok(header.querySelector(".budget-subtitle-desktop"));
  assert.ok(header.querySelector(".budget-subtitle-mobile"));
});

test("Planning-Header: Pilot-Header der Planungsansicht, ID-frei", () => {
  const doc = fragment("sprint-planning-header");
  const header = doc.querySelector("header.pilot-header");
  assert.ok(header, "Pilot-Header fehlt");
  assert.ok(!header.className.includes("running-header"));
  assert.ok(!header.className.includes("budget-header"));
  assert.ok(header.textContent.includes("SPRINT / PLANUNG"));
  assert.ok(header.textContent.includes("s1"));
  const live = header.querySelector(".live-status.neutral");
  assert.ok(live, "Live-Pille fehlt");
  assert.ok(live.textContent.includes("Live bereit"));
  // ID-frei: kein sprint-live-status im Planungs-Header.
  assert.equal(header.querySelector("#sprint-live-status"), null);
  assert.equal(header.querySelector("[id]"), null);
});

test("ID-Disziplin: nur Start-/Listen-/Planungs-Header sind ID-frei", () => {
  const idFrei = ["sprint-start-header", "sprint-liste-header", "sprint-planning-header"];
  const idTragend = ["sprint-start-empty", "sprint-running-header", "sprint-budget-header"];
  for (const name of idFrei) {
    const doc = fragment(name);
    assert.equal(doc.querySelector("[id]"), null, `${name} sollte ID-frei sein`);
  }
  assert.ok(fragment("sprint-start-empty").querySelector("#empty-title"), "empty-title fehlt");
  assert.ok(fragment("sprint-running-header").querySelector("#sprint-live-status"), "sprint-live-status (running) fehlt");
  assert.ok(fragment("sprint-budget-header").querySelector("#sprint-live-status"), "sprint-live-status (budget) fehlt");
});

test("Stories referenzieren vorhandene Fixtures", async () => {
  const modul = await import("./sprint-start.stories.js");
  for (const [name, story] of Object.entries(modul)) {
    if (name === "default" || !story || typeof story !== "object") continue;
    const fixture = story.args && story.args.fixture;
    if (fixture) {
      assert.ok(namen.includes(fixture), `Story ${name} referenziert unbekanntes Fixture ${fixture}`);
    }
  }
  // Die Controls bieten genau die Fixtures der Komponente.
  assert.deepEqual([...modul.default.argTypes.fixture.options].sort(), [...namen].sort());
  // ID-Disziplin bei Matrix-/LightDark-Stories: Die ID-tragenden Hüllen
  // (empty-title, sprint-live-status) dürfen nicht doppelt vergeben werden.
  // Seit Paket E (2027-01-02) ist der Light-Theme-Kontrastpunkt der
  // Live-Pille behoben; die ID-freien Header haben deshalb die gemeinsame
  // Story HeaderLightDark. Weitere Matrix-/LightDark-Stories sind nicht
  // vorgesehen.
  const storyNamen = Object.keys(modul).filter(k => k !== "default");
  const matrixStories = storyNamen.filter(n => /lightdark|matrix|alle/i.test(n));
  assert.deepEqual(matrixStories, ["HeaderLightDark"],
    `nur HeaderLightDark als Matrix-/LightDark-Story erwartet, gefunden: ${matrixStories}`);
  // Playground referenziert ein vorhandenes Fixture.
  assert.ok(namen.includes(modul.default.args.fixture));
});
