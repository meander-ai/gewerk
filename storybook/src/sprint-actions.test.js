import assert from "node:assert/strict";
import test from "node:test";
import { JSDOM } from "jsdom";
import { bindSprintActions, installSprintAktionCompat, sprintAktion } from "../../internal/ui/static/sprint-actions.mjs";
import { fixtureHtml } from "./fixtures.js";

// Integrationstests für die Sprint-Knopf-Aktionen gegen das gemeinsame Modul
// internal/ui/static/sprint-actions.mjs — dieselbe Datei, die die Produktion
// unter /static/ ausliefert und deren Bootstrap in sprints.html aufruft; es
// gibt keine Storybook-Kopie der Logik. Die Sprintzeile kommt bytegleich aus
// dem generierten Fixture des geteilten Go-Partials sprintTask.
//
// post/done sind die Kollaborateure aus chrome.html (dort unverändert); hier
// sind sie am jsdom-Window gemockt, damit keine echten Schreibaktionen
// entstehen und kein Reload auslöst. Der Sprintname wird pro Aktion aus
// #sprint-seite[data-name] gelesen — die Tests wechseln ihn bewusst
// zwischen den Klicks (simulierter htmx/SSE-Swap).

function dom(html) {
  return new JSDOM(`<!doctype html><body>${html}</body>`);
}

// mockUmgebung hängt post/done-Mocks an das jsdom-Window und gibt die
// Aufrufliste zurück.
function mockUmgebung(window, antwort = { ok: true }) {
  const rufe = [];
  window.post = async (route, body) => {
    rufe.push({ art: "post", route, body });
    return antwort;
  };
  window.done = res => {
    rufe.push({ art: "done", res });
  };
  return rufe;
}

// seitenHtml baut die Sprint-Detailhülle mit den data-sprint-action-Knöpfen
// und einer Sprintzeile aus dem generierten Fixture (zurückgestellt:
// Retry + Entfernen, data-task="3").
function seitenHtml(name) {
  return `<main id="inhalt">
  <div id="sprint-seite" data-name="${name}">
    <button type="button" id="knopf-start" data-sprint-action="start">Sprint starten</button>
    <button type="button" id="knopf-stop" data-sprint-action="stop">Anhalten</button>
    <button type="button" id="knopf-close" data-sprint-action="close">Schließen</button>
    ${fixtureHtml("sprint-zeile-zurueckgestellt-planung")}
  </div>
</main>`;
}

// klick löst einen echten bubbling Click aus und wartet auf die asynchrone
// Aktionskette (post → done).
async function klick(window, selektor) {
  const el = window.document.querySelector(selektor);
  assert.ok(el, `Klickziel ${selektor} fehlt`);
  el.click();
  await new Promise(resolve => setTimeout(resolve, 0));
}

const postRufe = rufe => rufe.filter(r => r.art === "post");
const doneRufe = rufe => rufe.filter(r => r.art === "done");

test("Sprint-Aktionen: start/stop/close posten mit dem aktuellen Sprintnamen", async () => {
  const { window } = dom(seitenHtml("s1"));
  const rufe = mockUmgebung(window);
  bindSprintActions(window.document, window);

  await klick(window, "#knopf-start");
  await klick(window, "#knopf-stop");
  await klick(window, "#knopf-close");

  assert.deepEqual(postRufe(rufe).map(r => [r.route, r.body]), [
    ["/api/sprint/start", { name: "s1" }],
    ["/api/sprint/stop", { name: "s1" }],
    ["/api/sprint/close", { name: "s1" }],
  ]);
  // Jede Antwort geht unverändert an done (chrome.html entscheidet über
  // Reload/Fehlertext — hier nur die Übergabe geprüft).
  assert.equal(doneRufe(rufe).length, 3);
  for (const d of doneRufe(rufe)) assert.deepEqual(d.res, { ok: true });
});

test("Sprint-Aktionen: remove/retry lesen task aus der selben Zeile", async () => {
  const { window } = dom(seitenHtml("s1"));
  const rufe = mockUmgebung(window);
  bindSprintActions(window.document, window);

  const zeile = window.document.querySelector("[data-task]");
  assert.equal(zeile.dataset.task, "3", "Fixture-Zeile trägt unerwarteten Task");
  await klick(window, "[data-task] [data-sprint-action='remove']");
  await klick(window, "[data-task] [data-sprint-action='retry']");

  assert.deepEqual(postRufe(rufe).map(r => [r.route, r.body]), [
    ["/api/sprint/remove", { name: "s1", task: "3" }],
    ["/api/sprint/retry", { name: "s1", task: "3" }],
  ]);
});

test("Sprint-Aktionen: Sprintname wird pro Aktion gelesen, nicht gecacht (SSE-Swap)", async () => {
  const { window } = dom(seitenHtml("s1"));
  const rufe = mockUmgebung(window);
  bindSprintActions(window.document, window);

  await klick(window, "#knopf-stop");
  // Simulierter htmx/SSE-Swap: main#inhalt wird per outerHTML ersetzt — neue
  // Sprint-Seite mit anderem Namen und neuen Knöpfen, document bleibt.
  window.document.getElementById("inhalt").outerHTML = seitenHtml("s2");
  // htmx führt den Bootstrap nach dem Swap erneut aus; die Bindung muss
  // idempotent bleiben (WeakSet-Wächter) und die Delegation am document
  // überleben.
  bindSprintActions(window.document, window);
  installSprintAktionCompat(window);

  await klick(window, "#knopf-stop");
  assert.deepEqual(postRufe(rufe).map(r => [r.route, r.body]), [
    ["/api/sprint/stop", { name: "s1" }],
    ["/api/sprint/stop", { name: "s2" }],
  ], "zweiter Klick muss den neuen Sprintnamen s2 lesen");
  // Ein Klick nach erneuter Bindung löst genau eine Aktion aus.
  assert.equal(postRufe(rufe).length, 2, "Doppelbindung nach Swap/Re-Bind");
});

test("Sprint-Aktionen: Fehlerantwort geht unverändert an done", async () => {
  const fehler = {
    ok: false,
    error: {
      code: "code_sprint_running",
      message: "Sprint läuft bereits",
      allowed_next: ["stop", "close"],
      hint: "Erst anhalten, dann schließen.",
    },
  };
  const { window } = dom(seitenHtml("s1"));
  const rufe = mockUmgebung(window, fehler);
  bindSprintActions(window.document, window);

  await klick(window, "#knopf-start");
  assert.equal(doneRufe(rufe).length, 1);
  assert.deepEqual(doneRufe(rufe)[0].res, fehler,
    "done muss code/message/allowed_next/hint unverändert erhalten");
});

test("Sprint-Aktionen: keine Doppelbindung bei wiederholtem Binden", async () => {
  const { window } = dom(seitenHtml("s1"));
  const rufe = mockUmgebung(window);
  bindSprintActions(window.document, window);
  bindSprintActions(window.document, window);
  bindSprintActions(window.document, window);

  await klick(window, "#knopf-start");
  assert.equal(postRufe(rufe).length, 1, "mehrfaches Binden darf nicht mehrfach posting auslösen");
});

test("Sprint-Aktionen: Klicks ohne data-sprint-action lösen nichts aus", async () => {
  const { window } = dom(seitenHtml("s1"));
  const rufe = mockUmgebung(window);
  bindSprintActions(window.document, window);

  await klick(window, "#sprint-seite");
  await klick(window, "main");
  assert.equal(postRufe(rufe).length, 0);
});

test("Sprint-Aktionen: Legacy-Kompatibilität aktion(verb, extra) nutzt dasselbe Modul", async () => {
  const { window } = dom(seitenHtml("s1"));
  const rufe = mockUmgebung(window);
  bindSprintActions(window.document, window);

  const compat = installSprintAktionCompat(window);
  assert.equal(typeof window.aktion, "function", "globales aktion fehlt");
  // Idempotent: erneute Installation liefert dieselbe Funktion und hängt
  // keine zweite Logik an.
  assert.equal(installSprintAktionCompat(window), compat);

  // So rufen die unangetasteten Legacy-Inline-Handler auf: aktion('stop')
  // und aktion('remove', {task: ...}) mit explizitem extra.
  window.aktion("stop");
  await new Promise(resolve => setTimeout(resolve, 0));
  window.aktion("remove", { task: "7" });
  await new Promise(resolve => setTimeout(resolve, 0));

  assert.deepEqual(postRufe(rufe).map(r => [r.route, r.body]), [
    ["/api/sprint/stop", { name: "s1" }],
    ["/api/sprint/remove", { name: "s1", task: "7" }],
  ]);
});

test("Sprint-Aktionen: sprintAktion ohne #sprint-seite bricht nicht, postet ohne name", async () => {
  const { window } = dom("<main><p>ohne Sprint-Seite</p></main>");
  const rufe = mockUmgebung(window);
  await sprintAktion("stop", undefined, window);
  assert.deepEqual(postRufe(rufe).map(r => r.route), ["/api/sprint/stop"]);
  assert.deepEqual(postRufe(rufe)[0].body, {}, "ohne #sprint-seite darf kein name stehen");
  assert.equal(doneRufe(rufe).length, 1);
});
