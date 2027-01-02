import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import http from "node:http";
import test from "node:test";
import { fixtureHtml } from "../fixtures.js";
import { newSession, poll, startChromedriver } from "./webdriver.mjs";

// Browser-Nachweis für die Sprint-Knopf-Aktionen in echtem Chromium: Die
// Testseite lädt den produktiven Modul-Bootstrap wörtlich aus sprints.html;
// der Testserver liefert dasselbe Modul internal/ui/static/sprint-actions.mjs
// unter /static/ aus wie die Produktion (text/javascript). post/done aus
// chrome.html sind am Window gemockt — es entstehen keine echten
// Schreibaktionen und kein Reload; die Aufrufe werden nur protokolliert.
//
// Gefahrene werden echte Klicks: start/stop/close, remove/retry mit task aus
// der Fixture-Zeile des geteilten Partials sprintTask, der Sprintname nach
// einem simulierten htmx/SSE-Swap (neues #sprint-seite, Bootstrap erneut
// ausgeführt wie htmx 2.0.4 es tut), der Fehlerfall, die Doppelbindungs-
// probe nach erneutem Binden und der unangetastete Legacy-Inline-Handler
// onclick="aktion('stop')" über die Kompatibilitäts-Installation.
// Voraussetzung: Chromium + chromedriver auf diesem Host
// (npm run test:browser).

const sprints = readFileSync(new URL("../../../internal/ui/sprints.html", import.meta.url), "utf8");
const modul = readFileSync(new URL("../../../internal/ui/static/sprint-actions.mjs", import.meta.url), "utf8");
const modulBootstraps = [...sprints.matchAll(/<script type="module">([\s\S]*?)<\/script>/g)].map(match => match[1]);

function testSeite() {
  return `<!doctype html>
<html lang="de"><head><meta charset="utf-8"><title>Sprint-Aktionen-Test</title></head>
<body class="pilot">
<main id="inhalt">
<div id="sprint-seite" data-name="s1">
  <button type="button" id="knopf-start" data-sprint-action="start">Sprint starten</button>
  <button type="button" id="knopf-stop" data-sprint-action="stop">Anhalten</button>
  <button type="button" id="knopf-close" data-sprint-action="close">Schließen</button>
  ${fixtureHtml("sprint-zeile-zurueckgestellt-planung")}
  <button type="button" id="legacy-stop" onclick="aktion('stop')">Legacy Anhalten</button>
</div>
</main>
<script>
// Mocks der chrome.html-Kollaborateure post/done: keine echten
// Schreibaktionen, kein Reload; die Aufrufe werden nur protokolliert.
window.__rufe = [];
window.__antwort = { ok: true };
window.post = async (route, body) => { window.__rufe.push({ art: "post", route, body }); return window.__antwort; };
window.done = res => { window.__rufe.push({ art: "done", res }); };
</script>
${modulBootstraps.map(s => `<script type="module">${s}</script>`).join("\n")}
</body></html>`;
}

function startServer() {
  const server = http.createServer((req, res) => {
    if (req.url === "/page") {
      res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
      res.end(testSeite());
      return;
    }
    // Dasselbe gemeinsame Modul wie die Produktion unter /static/ — der
    // produktive Modul-Bootstrap der Testseite importiert es von hier.
    if (req.url === "/static/sprint-actions.mjs") {
      res.writeHead(200, { "Content-Type": "text/javascript; charset=utf-8" });
      res.end(modul);
      return;
    }
    if (req.url === "/favicon.ico") {
      // Sonst protokolliert Chromium den 404 als SEVERE-Konsolenfehler.
      res.writeHead(204);
      res.end();
      return;
    }
    res.writeHead(404);
    res.end("nicht gefunden");
  });
  return new Promise(resolve => {
    server.listen(0, "127.0.0.1", () => resolve({ server, port: server.address().port }));
  });
}

test("Browser: Sprint-Aktionen führen das gemeinsame Modul aus (Klicks, Swap, Fehler, Legacy)", async t => {
  assert.equal(modulBootstraps.length, 1, "sprints.html muss genau einen Modul-Bootstrap tragen");
  const { server, port } = await startServer();
  const { proc, base } = await startChromedriver(9518);
  const session = await newSession(base);
  t.after(async () => {
    await session.delete().catch(() => {});
    proc.kill();
    server.close();
  });
  await session.command("POST", "/timeouts", { script: 60000, pageLoad: 60000, implicit: 0 });
  await session.rect(1440, 1000);

  await session.navigate(`http://127.0.0.1:${port}/page`);

  // Modul-Probe: der produktive Bootstrap lud das gemeinsame Modul aus
  // /static/ (gleicher Pfad und MIME-Type wie die Go-Auslieferung).
  const modulProbe = await session.executeAsync(`
    const done = arguments[arguments.length - 1];
    import('/static/sprint-actions.mjs')
      .then(m => done({
        hatBindung: typeof m.bindSprintActions === 'function',
        hatAktion: typeof m.sprintAktion === 'function',
        hatCompat: typeof m.installSprintAktionCompat === 'function',
      }))
      .catch(e => done({ fehler: String(e) }));
  `);
  assert.deepEqual(modulProbe, { hatBindung: true, hatAktion: true, hatCompat: true },
    "gemeinsames Modul lädt im Browser nicht");

  // Der Bootstrap ist deferred gelaufen: window.aktion ist installiert.
  const bereit = await poll(() =>
    session.execute(`return typeof window.aktion === 'function' && Array.isArray(window.__rufe) ? true : null`));
  assert.ok(bereit, "Modul-Bootstrap lief nicht (window.aktion fehlt)");

  const alleRufe = () => session.execute(`return window.__rufe`);
  const postRufe = async () => (await alleRufe()).filter(r => r.art === "post");
  const doneRufe = async () => (await alleRufe()).filter(r => r.art === "done");
  async function warteAufPost(mindestens) {
    const liste = await poll(async () => {
      const gefunden = await postRufe();
      return gefunden.length >= mindestens ? gefunden : null;
    });
    assert.ok(liste, `erwartet mindestens ${mindestens} post-Aufrufe`);
    return liste;
  }

  // start/stop/close mit dem Sprintnamen aus #sprint-seite[data-name].
  await session.execute(`document.getElementById('knopf-start').click()`);
  await session.execute(`document.getElementById('knopf-stop').click()`);
  await session.execute(`document.getElementById('knopf-close').click()`);
  let posts = await warteAufPost(3);
  assert.deepEqual(posts.map(r => [r.route, r.body]), [
    ["/api/sprint/start", { name: "s1" }],
    ["/api/sprint/stop", { name: "s1" }],
    ["/api/sprint/close", { name: "s1" }],
  ]);

  // remove/retry lesen task aus der selben Zeile der Fixture (data-task="3").
  await session.execute(`document.querySelector('[data-task] [data-sprint-action="remove"]').click()`);
  await session.execute(`document.querySelector('[data-task] [data-sprint-action="retry"]').click()`);
  posts = await warteAufPost(5);
  assert.deepEqual(posts.slice(3).map(r => [r.route, r.body]), [
    ["/api/sprint/remove", { name: "s1", task: "3" }],
    ["/api/sprint/retry", { name: "s1", task: "3" }],
  ]);

  // Der unangetastete Legacy-Inline-Handler onclick="aktion('stop')" funktioniert
  // im echten Browser über die Kompatibilitäts-Installation desselben Moduls.
  await session.execute(`document.getElementById('legacy-stop').click()`);
  posts = await warteAufPost(6);
  assert.deepEqual(posts[5], { art: "post", route: "/api/sprint/stop", body: { name: "s1" } },
    "Legacy-Inline-Handler erreicht das Modul nicht");

  // Fehlerfall: die Fehlerantwort geht unverändert an done (code/message/
  // allowed_next/hint — die Anzeige selbst liegt in chrome.html).
  const fehler = {
    ok: false,
    error: {
      code: "code_sprint_running",
      message: "Sprint läuft bereits",
      allowed_next: ["stop", "close"],
      hint: "Erst anhalten, dann schließen.",
    },
  };
  await session.execute(`window.__antwort = arguments[0]`, [fehler]);
  await session.execute(`document.getElementById('knopf-start').click()`);
  posts = await warteAufPost(7);
  const dones = await doneRufe();
  assert.deepEqual(dones[dones.length - 1].res, fehler, "done erhielt die Fehlerantwort nicht unverändert");
  await session.execute(`window.__antwort = { ok: true }`);

  // Simulierter htmx/SSE-Swap: #sprint-seite wird ersetzt (neuer Name s2,
  // neuer Knopf). htmx 2.0.4 führt den Bootstrap im getauschten Inhalt
  // erneut aus — hier nachgebildet über denselben Modul-Import. Ein Klick
  // danach muss genau eine Aktion mit dem NEUEN Namen auslösen.
  await session.execute(`
    const alt = document.getElementById('sprint-seite');
    const neu = document.createElement('div');
    neu.id = 'sprint-seite';
    neu.dataset.name = 's2';
    neu.innerHTML = '<button type="button" id="knopf-stop-neu" data-sprint-action="stop">Anhalten</button>';
    alt.replaceWith(neu);
  `);
  const rebind = await session.executeAsync(`
    const done = arguments[arguments.length - 1];
    import('/static/sprint-actions.mjs')
      .then(m => { m.bindSprintActions(document); m.installSprintAktionCompat(); done(true); })
      .catch(e => done(String(e)));
  `);
  assert.equal(rebind, true, `Re-Bind nach Swap fehlgeschlagen: ${rebind}`);
  const vorher = (await postRufe()).length;
  await session.execute(`document.getElementById('knopf-stop-neu').click()`);
  posts = await warteAufPost(vorher + 1);
  assert.equal(posts.length, vorher + 1, "Doppelbindung: ein Klick löste mehr als eine Aktion aus");
  assert.deepEqual(posts[posts.length - 1],
    { art: "post", route: "/api/sprint/stop", body: { name: "s2" } },
    "Sprintname wurde gecacht statt nach dem Swap aktuell gelesen");

  // Jede Aktion wurde genau einmal an done übergeben.
  const donesEnde = await doneRufe();
  assert.equal(donesEnde.length, posts.length, "post/done-Aufrufzahlen laufen auseinander");

  // Kein schwerer Konsolenfehler — ein scheiternder Modul-Import des
  // Bootstraps wäre hier sichtbar.
  const severe = (await session.logs()).filter(eintrag => eintrag.level === "SEVERE");
  assert.deepEqual(severe.map(eintrag => eintrag.message), [], "schwere Konsolenfehler");
});
