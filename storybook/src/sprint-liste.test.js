import assert from "node:assert/strict";
import test from "node:test";
import { JSDOM } from "jsdom";
import { fixtureData, fixtureHtml, fixtureNames } from "./fixtures.js";

// Strukturelle Gegenprobe der generierten Sprint-Listen-Fixtures gegen den
// Vertrag des geteilten Partials sprintListeZeile (internal/ui/sprints.html):
// jede Zeile ist ein <tr> mit vier Zellen, die Status-, Fortschritts- und
// Kostenzelle tragen data-label für die gestapelte Ansicht schmaler
// Breakpoints, und der Badge folgt sprintListEintrag.Badge() (sprints.go).
// Die Byte-Parität mit der produktiven Liste prüft der Go-Test
// TestSprintListeFixturesErscheinenInProduktion.

const namen = fixtureNames("sprint-liste");

function zeile(name) {
  // <tr> nur im Tabellenkontext parsen, sonst verwirft der Parser sie.
  const doc = new JSDOM(`<body><table><tbody>${fixtureHtml(name)}</tbody></table></body>`).window.document;
  const rows = doc.querySelectorAll("tr");
  assert.equal(rows.length, 1, `${name}: genau eine Zeile erwartet`);
  return rows[0];
}

const erwartung = {
  "sprint-liste-zeile-laeuft": { tone: "info", label: "läuft" },
  "sprint-liste-zeile-offen": { tone: "neutral", label: "offen" },
  "sprint-liste-zeile-fertig": { tone: "success", label: "fertig" },
  "sprint-liste-zeile-geschlossen": { tone: "neutral", label: "geschlossen" },
  "sprint-liste-zeile-kaputt": { tone: "danger", label: "kaputt" },
};

test("Sprint-Listen-Fixtures: fünf eindeutige Zustandszeilen", () => {
  assert.equal(namen.length, 5);
  assert.deepEqual([...namen].sort(), Object.keys(erwartung).sort());
});

test("Sprint-Listen-Fixtures: vier Zellen mit data-label ab der Statuszelle", () => {
  for (const name of namen) {
    const zellen = zeile(name).querySelectorAll("td");
    assert.equal(zellen.length, 4, `${name}: vier Zellen erwartet`);
    assert.equal(zellen[0].hasAttribute("data-label"), false, `${name}: Namenszelle ohne data-label`);
    for (const [i, label] of [[1, "Status"], [2, "Fortschritt"], [3, "Kosten"]]) {
      assert.equal(zellen[i].getAttribute("data-label"), label, `${name}: Zelle ${i} trägt data-label ${label}`);
    }
  }
});

test("Sprint-Listen-Fixtures: Badge folgt der Statusreihenfolge", () => {
  for (const name of namen) {
    const badge = zeile(name).querySelector(".status-badge");
    assert.ok(badge, `${name}: Status-Badge fehlt`);
    const { tone, label } = erwartung[name];
    assert.ok(badge.classList.contains(tone), `${name}: Badge-Ton ${tone} fehlt`);
    assert.ok(badge.textContent.includes(label), `${name}: Badge-Text ${label} fehlt`);
    assert.ok(badge.querySelector(".status-dot"), `${name}: Status-Punkt fehlt`);
  }
});

test("Sprint-Listen-Fixtures tragen die fachlichen Daten", () => {
  const laeuft = fixtureData("sprint-liste-zeile-laeuft");
  assert.equal(laeuft.Name, "oauth-refresh");
  assert.equal(laeuft.Running, true);
  assert.equal(laeuft.Done, 2);
  assert.equal(laeuft.Tasks, 5);
  const offen = fixtureData("sprint-liste-zeile-offen");
  assert.equal(offen.Open, true);
  assert.equal(offen.CostKnown, false);
  const kaputt = fixtureData("sprint-liste-zeile-kaputt");
  assert.ok(kaputt.Error.length > 0, "kaputte Zeile braucht einen Fehlertext");
});

test("Kaputte Zeile trägt den Fehlertext als title an Name und Badge", () => {
  const row = zeile("sprint-liste-zeile-kaputt");
  const zellen = row.querySelectorAll("td");
  const nameSpan = zellen[0].querySelector("span[title]");
  assert.ok(nameSpan, "Namenszelle ohne title mit Fehlertext");
  const badge = zellen[1].querySelector(".status-badge[title]");
  assert.ok(badge, "Badge ohne title mit Fehlertext");
  assert.equal(nameSpan.getAttribute("title"), badge.getAttribute("title"));
  // Fortschritt und Kosten zeigen bei Fehler nur den Gedankenstrich.
  assert.equal(zellen[2].textContent.trim(), "—");
  assert.equal(zellen[3].textContent.trim(), "—");
});

test("Offene Zeile zeigt unbekannte Kosten gedimmt", () => {
  const row = zeile("sprint-liste-zeile-offen");
  const kosten = row.querySelectorAll("td")[3];
  assert.ok(kosten.querySelector(".muted"), "unbekannte Kosten ohne .muted");
  assert.ok(kosten.textContent.includes("unbekannt"));
});

test("Stories referenzieren vorhandene Fixtures", async () => {
  const modul = await import("./sprint-liste.stories.js");
  for (const [name, story] of Object.entries(modul)) {
    if (name === "default" || !story || typeof story !== "object") continue;
    const fixture = story.args && story.args.fixture;
    if (fixture) {
      assert.ok(namen.includes(fixture), `Story ${name} referenziert unbekanntes Fixture ${fixture}`);
    }
  }
});
