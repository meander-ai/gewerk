import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import http from "node:http";
import path from "node:path";
import test from "node:test";
import { newSession, poll, startChromedriver } from "./webdriver.mjs";

// Browser-Nachweis für die KB-Takeover-Interaktion im gebauten Storybook:
// Die Story kontext-kb--interaktion-create importiert bindKbInteractive aus
// internal/ui/static/kb-interactive.mjs — derselben Datei, die die Produktion
// unter /static/ ausliefert. Der Test führt die echte Interaktion in
// Chromium aus (Auswahl → Button/Code → Panel öffnen → Zurück mit Fokus) und
// beweist damit, dass nicht nur jsdom, sondern auch der Storybook-Build das
// gemeinsame Modul tatsächlich ausführt. Voraussetzung: zuvor
// `npm run build` sowie Chromium + chromedriver auf diesem Host
// (npm run test:browser).

const staticDir = new URL("../../storybook-static/", import.meta.url).pathname;

const mimetypes = {
  ".html": "text/html; charset=utf-8",
  ".js": "text/javascript; charset=utf-8",
  ".css": "text/css; charset=utf-8",
  ".json": "application/json",
  ".svg": "image/svg+xml",
  ".png": "image/png",
  ".ico": "image/x-icon",
  ".woff2": "font/woff2",
};

function startStaticServer() {
  const server = http.createServer((req, res) => {
    const urlPath = decodeURIComponent(req.url.split("?")[0]);
    const file = path.join(staticDir, urlPath === "/" ? "index.html" : urlPath);
    if (!file.startsWith(staticDir)) {
      res.writeHead(403); res.end(); return;
    }
    try {
      const raw = readFileSync(file);
      res.writeHead(200, { "Content-Type": mimetypes[path.extname(file)] || "application/octet-stream" });
      res.end(raw);
    } catch {
      res.writeHead(404); res.end("nicht gefunden");
    }
  });
  return new Promise(resolve => {
    server.listen(0, "127.0.0.1", () => resolve({ server, port: server.address().port }));
  });
}

// Liest den Interaktionszustand der Story im iframe-Dokument.
const zustandScript = `
  const root = document.querySelector('.story-scope [data-kontext-root]') || document.querySelector('[data-kontext-root]');
  if (!root) return null;
  const button = root.querySelector('[data-action="takeover"]');
  const panel = root.querySelector('[data-takeover-panel]');
  const code = root.querySelector('[data-takeover-code]');
  if (!button || !panel || !code) return null;
  return {
    disabled: button.disabled,
    text: button.textContent,
    panelHidden: panel.hidden,
    code: code.textContent,
    modus: code.dataset.mode,
  };
`;

test("Browser: KB-Interaktion im gebauten Storybook führt das gemeinsame Modul aus", async t => {
  const { server, port } = await startStaticServer();
  const { proc, base } = await startChromedriver(9517);
  const session = await newSession(base);
  t.after(async () => {
    await session.delete().catch(() => {});
    proc.kill();
    server.close();
  });
  await session.command("POST", "/timeouts", { script: 60000, pageLoad: 60000, implicit: 0 });
  await session.rect(1440, 1000);

  await session.navigate(`http://127.0.0.1:${port}/iframe.html?id=kontext-kb--interaktion-create&viewMode=story`);
  const bereit = await poll(async () => {
    const zustand = await session.execute(zustandScript);
    return zustand ? zustand : null;
  }, { timeoutMs: 15000 });
  assert.ok(bereit, "Interaktions-Story rendert nicht");

  // Initialzustand wie in der Produktion: leer, disabled, Panel hidden.
  // Steht das Modul nicht oder lief es nicht, bliebe der Button enabled
  // beziehungsweise der Text unverändert — die Assertions schlagen fehl.
  assert.equal(bereit.disabled, true, "Button muss initial disabled sein");
  assert.equal(bereit.text, "Vorschau vorbereiten (0)");
  assert.equal(bereit.panelHidden, true, "Panel muss initial versteckt sein");
  assert.equal(bereit.modus, "create");
  assert.equal(bereit.code, "kb: []");

  // Markup-Paritätskorrektur, sichtbar im echten Browser nachgewiesen: Die
  // Story trägt seit der Controls-Fixture-Migration auch die produktive
  // Fußzeile „Nur lesen …“ aus dem Partial ctxTakeoverControls, die bisher
  // in der Story fehlte (kein neues Design). Die Fußzeile steht außerhalb
  // des versteckten Panels und muss gerendert sichtbar sein.
  const fusszeile = await session.execute(`
    const root = document.querySelector('[data-kontext-root]');
    const p = [...root.querySelectorAll('p.ctx-footnote')].find(e => e.textContent.includes('Nur lesen'));
    if (!p) return null;
    const rect = p.getBoundingClientRect();
    return { text: p.textContent, sichtbar: rect.width > 0 && rect.height > 0 };
  `);
  assert.ok(fusszeile, "produktive Fußzeile „Nur lesen …“ fehlt in der Story");
  assert.equal(fusszeile.text, "Nur lesen · Auswahl und Übernahme bewusst vorbereiten");
  assert.equal(fusszeile.sichtbar, true, "produktive Fußzeile „Nur lesen …“ ist nicht sichtbar");

  // Erste Karte mit Eingabefeld auswählen (echter Klick auf die Checkbox).
  const auswahl = await session.execute(`
    const root = document.querySelector('[data-kontext-root]');
    const karte = [...root.querySelectorAll('[data-kb-card]')].find(k => k.querySelector('.ctx-kb-input'));
    if (!karte) return null;
    karte.querySelector('.ctx-kb-input').click();
    return { yaml: karte.dataset.yaml, path: karte.dataset.path };
  `);
  assert.ok(auswahl && auswahl.yaml, "keine auswählbare KB-Karte gefunden");

  const nachAuswahl = await poll(async () => {
    const zustand = await session.execute(zustandScript);
    return zustand && !zustand.disabled ? zustand : null;
  });
  assert.ok(nachAuswahl, "Button wird nach der Auswahl nicht enabled — Bindung lief nicht");
  assert.equal(nachAuswahl.text, "Vorschau vorbereiten (1)");
  assert.equal(nachAuswahl.code, `kb:\n  - ${auswahl.yaml}`, "Code muss den data-yaml-Wert der Karte tragen");
  const selectedKlasse = await session.execute(`
    const root = document.querySelector('[data-kontext-root]');
    const karte = [...root.querySelectorAll('[data-kb-card]')].find(k => k.dataset.path === arguments[0]);
    return karte.classList.contains('selected');
  `, [auswahl.path]);
  assert.equal(selectedKlasse, true, "ausgewählte Karte trägt die selected-Klasse nicht");

  // Panel öffnen (scrollIntoView inklusive) und über Zurück schließen;
  // der Fokus muss auf dem Takeover-Button liegen.
  await session.execute(`document.querySelector('[data-kontext-root] [data-action="takeover"]').click()`);
  const offen = await poll(async () => {
    const zustand = await session.execute(zustandScript);
    return zustand && !zustand.panelHidden ? zustand : null;
  });
  assert.ok(offen, "Panel öffnet nicht");

  await session.execute(`document.querySelector('[data-kontext-root] [data-action="back"]').click()`);
  const zurueck = await poll(async () => {
    const zustand = await session.execute(zustandScript);
    return zustand && zustand.panelHidden ? zustand : null;
  });
  assert.ok(zurueck, "Zurück schließt das Panel nicht");
  const fokus = await session.execute(`
    const root = document.querySelector('[data-kontext-root]');
    return document.activeElement === root.querySelector('[data-action="takeover"]');
  `);
  assert.equal(fokus, true, "Zurück setzt den Fokus nicht auf den Takeover-Button");

  // Abwahl stellt den produktiven Leerzustand wieder her.
  await session.execute(`
    const root = document.querySelector('[data-kontext-root]');
    const karte = [...root.querySelectorAll('[data-kb-card]')].find(k => k.dataset.path === arguments[0]);
    karte.querySelector('.ctx-kb-input').click();
  `, [auswahl.path]);
  const leer = await poll(async () => {
    const zustand = await session.execute(zustandScript);
    return zustand && zustand.disabled ? zustand : null;
  });
  assert.ok(leer, "Abwahl stellt den Leerzustand nicht wieder her");
  assert.equal(leer.text, "Vorschau vorbereiten (0)");
  assert.equal(leer.code, "kb: []");

  // Kein schwerer Konsolenfehler — ein scheiternder Modul-Import wäre
  // hier sichtbar.
  const severe = (await session.logs()).filter(eintrag => eintrag.level === "SEVERE");
  assert.deepEqual(severe.map(eintrag => eintrag.message), [], "schwere Konsolenfehler");
});
