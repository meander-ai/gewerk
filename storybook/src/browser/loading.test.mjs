import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import http from "node:http";
import test from "node:test";
import { fixtureHtml } from "../fixtures.js";
import { newSession, poll, startChromedriver } from "./webdriver.mjs";

// Browser-Nachweis für den Reload-/Navigationsindikator bei verzögerter
// lokaler Antwort: Der Indikator muss vor der normalen Browsernavigation
// sichtbar werden (hidden aufgehoben, aria-busy gesetzt, tatsächlich
// gerendert) und pageshow muss den Ausgangszustand wiederherstellen.
//
// Die Seite wird aus generierten Fixtures und den wörtlich aus kontext.html
// extrahierten produktiven Skripten gebaut — keine JavaScript-Kopie. Seit der
// Migration auf das gemeinsame Skript lädt die Seite zusätzlich den
// Modul-Bootstrap aus kontext.html; der Testserver liefert dafür dieselbe
// Datei internal/ui/static/kb-interactive.mjs unter /static/ aus wie die
// Produktion. Auf der Fehlerseite ohne Button/Panel kehrt die Takeover-
// Bindung im Modul früh zurück — die eigenständige Loading-Bindung davor
// muss trotzdem greifen.
// Beobachtet wird über ein gleichursprüngliches iframe im Parent-Dokument:
// WebDriver-Skripte laufen dort ununterbrochen, während das iframe verzögert
// navigiert (execute blockiert sonst bis zum Navigationsende).
// Voraussetzung: Chromium + chromedriver auf diesem Host (npm run test:browser).

const kontext = readFileSync(new URL("../../../internal/ui/kontext.html", import.meta.url), "utf8");
const appCss = readFileSync(new URL("../../../internal/ui/static/app.css", import.meta.url), "utf8");
const kbModul = readFileSync(new URL("../../../internal/ui/static/kb-interactive.mjs", import.meta.url), "utf8");
const skripte = [...kontext.matchAll(/<script>([\s\S]*?)<\/script>/g)].map(match => match[1]);
const modulBootstraps = [...kontext.matchAll(/<script type="module">([\s\S]*?)<\/script>/g)].map(match => match[1]);

const VERZOEGERUNG_MS = 2000;

function testSeite() {
  // Fehlerseiten-Hülle mit dem generierten ctxErrorActions-Fixture; sein
  // Retry-Link zeigt auf /aufgabe/104?…, das der Testserver verzögert
  // beantwortet. Die Takeover-Bindung aus dem gemeinsamen Modul returniert
  // hier früh (kein Button, kein Panel) — die Loading-Bindung steht davor
  // und muss trotzdem greifen.
  return `<!doctype html>
<html lang="de"><head><meta charset="utf-8"><title>Loading-Test</title>
<style>${appCss}</style></head>
<body class="pilot kontext">
<div class="ctx-desktop" data-kontext-root>
  ${fixtureHtml("loading")}
  <section class="ctx-state ctx-error" role="alert">
    <h3>Kontext konnte nicht geladen werden</h3>
    <p>Die Registry meldet: Projektkonfiguration ungültig.</p>
    ${fixtureHtml("error-actions")}
  </section>
</div>
${skripte.map(s => `<script>${s}</script>`).join("\n")}
${modulBootstraps.map(s => `<script type="module">${s}</script>`).join("\n")}
</body></html>`;
}

function startServer() {
  const server = http.createServer((req, res) => {
    if (req.url === "/parent") {
      res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
      res.end('<!doctype html><title>Parent</title><body><iframe id="rahmen" src="/page" style="width:900px;height:600px"></iframe></body>');
      return;
    }
    if (req.url === "/page") {
      res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
      res.end(testSeite());
      return;
    }
    // Dasselbe gemeinsame Modul wie die Produktion unter /static/ — der
    // Modul-Bootstrap der Testseite importiert es von hier.
    if (req.url === "/static/kb-interactive.mjs") {
      res.writeHead(200, { "Content-Type": "text/javascript; charset=utf-8" });
      res.end(kbModul);
      return;
    }
    // Jede andere Route (auch das Retry-Ziel aus dem Fixture) antwortet
    // verzögert: Währenddessen bleibt die alte Seite sichtbar und muss den
    // Indikator zeigen.
    setTimeout(() => {
      res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
      res.end("<!doctype html><title>Ziel</title><body class=\"pilot\"><p>Zielseite</p></body>");
    }, VERZOEGERUNG_MS);
  });
  return new Promise(resolve => {
    server.listen(0, "127.0.0.1", () => resolve({ server, port: server.address().port }));
  });
}

// Liest den Indikatorzustand im iframe-Dokument des Parents.
const indikatorZustand = `
  const rahmen = document.getElementById('rahmen');
  const doc = rahmen.contentDocument;
  const root = doc && doc.querySelector('[data-kontext-root]');
  const el = root && root.querySelector('[data-ctx-loading]');
  if (!el) return { pfad: rahmen.contentWindow.location.pathname, keinIndikator: true };
  const style = rahmen.contentWindow.getComputedStyle(el);
  return {
    hidden: el.hidden,
    ariaBusy: root.getAttribute('aria-busy'),
    display: style.display,
    sichtbar: el.offsetWidth > 0 && el.offsetHeight > 0 && style.display !== 'none' && style.visibility !== 'hidden',
    pfad: rahmen.contentWindow.location.pathname,
  };
`;

test("Browser: Ladeindikator wird bei verzögerter Antwort sichtbar und pageshow stellt wieder her", async t => {
  const { server, port } = await startServer();
  const { proc, base } = await startChromedriver(9515);
  const session = await newSession(base);
  t.after(async () => {
    await session.delete().catch(() => {});
    proc.kill();
    server.close();
  });
  await session.command("POST", "/timeouts", { script: 60000, pageLoad: 60000, implicit: 0 });

  await session.navigate(`http://127.0.0.1:${port}/parent`);
  const bereit = await poll(() => session.execute(indikatorZustand));
  assert.ok(bereit && !bereit.keinIndikator, "Testseite im iframe lädt nicht");
  assert.equal(bereit.pfad, "/page");
  assert.equal(bereit.hidden, true, "Indikator muss initial versteckt sein");
  assert.equal(bereit.sichtbar, false, "Indikator muss initial unsichtbar sein");

  // Der Modul-Bootstrap der Testseite hat das gemeinsame Modul aus /static/
  // geladen (auf dieser Fehlerseite kehrt die Bindung darin früh zurück);
  // das Modul ist im Browser abrufbar und exportiert die Bindung.
  const modulProbe = await session.executeAsync(`
    const done = arguments[arguments.length - 1];
    import('/static/kb-interactive.mjs')
      .then(m => done({ hatBindung: typeof m.bindKbInteractive === 'function' }))
      .catch(e => done({ fehler: String(e) }));
  `);
  assert.deepEqual(modulProbe, { hatBindung: true }, "gemeinsames Modul lädt im Browser nicht");

  // Retry-Link aus dem Fixture im iframe anklicken: normale Browsernavigation
  // zur verzögerten Antwort.
  await session.execute(`document.getElementById('rahmen').contentDocument.querySelector('a.ctx-retry').click()`);

  // Während der Verzögerung muss der Indikator im alten iframe-Dokument
  // sichtbar sein.
  const waehrend = await poll(async () => {
    const zustand = await session.execute(indikatorZustand);
    if (!zustand || zustand.keinIndikator || zustand.pfad !== "/page") return null;
    return zustand.sichtbar && zustand.hidden === false && zustand.ariaBusy === "true" ? zustand : null;
  }, { timeoutMs: VERZOEGERUNG_MS - 300, intervalMs: 50 });
  assert.ok(waehrend, "Indikator wurde während der verzögerten Navigation nicht sichtbar (hidden/aria-busy/Darstellung)");
  assert.notEqual(waehrend.display, "none", "Indikator darf nicht display:none sein");

  // Die Navigation kommt an.
  const angekommen = await poll(async () => {
    const pfad = await session.execute(`return document.getElementById('rahmen').contentWindow.location.pathname`);
    return pfad === "/aufgabe/104" ? pfad : null;
  }, { timeoutMs: VERZOEGERUNG_MS + 5000 });
  assert.equal(angekommen, "/aufgabe/104", "verzögertes Retry-Ziel wurde nicht erreicht");

  // Erneutes Laden der Testseite im iframe, dann deterministische
  // pageshow-Gegenprobe im echten Browser.
  await session.execute(`document.getElementById('rahmen').src = '/page'`);
  const erneut = await poll(async () => {
    const zustand = await session.execute(indikatorZustand);
    return zustand && !zustand.keinIndikator && zustand.pfad === "/page" ? zustand : null;
  }, { timeoutMs: 5000 });
  assert.ok(erneut, "Testseite lud nicht erneut");
  assert.equal(erneut.hidden, true);

  const restore = await session.execute(`
    const doc = document.getElementById('rahmen').contentDocument;
    const root = doc.querySelector('[data-kontext-root]');
    const el = root.querySelector('[data-ctx-loading]');
    el.hidden = false;
    root.setAttribute('aria-busy', 'true');
    doc.defaultView.dispatchEvent(new Event('pageshow'));
    return { hidden: el.hidden, ariaBusy: root.getAttribute('aria-busy') };
  `);
  assert.deepEqual(restore, { hidden: true, ariaBusy: null }, "pageshow muss den Ausgangszustand wiederherstellen");

  // Review-Fix: Modifier-Klick am Retry-Link (neuer Tab/Fenster) darf den
  // Indikator nicht zeigen. Das synthetische Ereignis wird im Bubble-Phase
  // abgefangen und default-prevented, damit kein neues Tab aufgeht; die
  // produktive Bindung lief zu diesem Zeitpunkt bereits und muss wegen
  // ctrlKey früh returned sein.
  const modifier = await session.execute(`
    const doc = document.getElementById('rahmen').contentDocument;
    const root = doc.querySelector('[data-kontext-root]');
    const el = root.querySelector('[data-ctx-loading]');
    const link = root.querySelector('a.ctx-retry');
    doc.addEventListener('click', event => event.preventDefault());
    link.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, ctrlKey: true, button: 0 }));
    const nachModifier = { hidden: el.hidden, ariaBusy: root.getAttribute('aria-busy') };
    link.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, button: 1 }));
    const nachMittel = { hidden: el.hidden, ariaBusy: root.getAttribute('aria-busy') };
    return { nachModifier, nachMittel };
  `);
  assert.deepEqual(modifier.nachModifier, { hidden: true, ariaBusy: null },
    "Ctrl-Klick darf den Indikator nicht zeigen");
  assert.deepEqual(modifier.nachMittel, { hidden: true, ariaBusy: null },
    "Mittelklick darf den Indikator nicht zeigen");

  // Kein schwerer Konsolenfehler — ein scheiternder Modul-Import des
  // Bootstraps würde hier sichtbar.
  const severe = (await session.logs()).filter(eintrag => eintrag.level === "SEVERE");
  assert.deepEqual(severe.map(eintrag => eintrag.message), [], "schwere Konsolenfehler");
});
