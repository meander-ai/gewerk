import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import http from "node:http";
import path from "node:path";
import test from "node:test";
import { newSession, poll, startChromedriver } from "./webdriver.mjs";

// Story-Pass über den Storybook-Build (storybook-static): geänderte und neue
// Stories in Desktop (1440×1000) und Mobil (390×844) — dokumentierter
// Overflow, doppelte IDs, schwere Konsolenfehler und axe-core
// (wcag2a/wcag2aa/wcag21aa). Voraussetzung: zuvor `npm run build` sowie
// Chromium + chromedriver auf diesem Host (npm run test:browser).

const staticDir = new URL("../../storybook-static/", import.meta.url).pathname;
const axeQuelle = readFileSync(new URL("../../node_modules/axe-core/axe.min.js", import.meta.url), "utf8");
const index = JSON.parse(readFileSync(new URL("../../storybook-static/index.json", import.meta.url), "utf8"));

// Geänderte und neue Stories dieses Branch.
const titles = [
  "Mobil / Kopf",
  "Mobil / Navigation",
  "Kontext / Message",
  "Kontext / KB",
  "Kontext / Takeover",
  "Kontext / States",
  "Kontext / Prototypen",
];
const stories = Object.values(index.entries)
  .filter(entry => entry.type === "story" && titles.includes(entry.title))
  .map(entry => ({ id: entry.id, title: entry.title, name: entry.name }));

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

// Vorbeständige Befunde, gegen den Basis-Commit 4b13bcf verifiziert (gleicher
// Verstoß in kontext-states--light-dark und kontext-prototypen--desktop-light
// bereits dort). Sie werden weiter gemeldet, aber nicht als neuer Fehler
// gewertet; die Klärung ist eine offene Designfrage fürs Penpot-Review.
const bekannteBefunde = [
  {
    regel: "color-contrast",
    ziel: /\.ctx-success\.ctx-metric > dd$/,
    grund: "Light-Theme: --color-semantic-success (#16a34a) auf heller Fläche erreicht 3,15:1 statt 4,5:1 am Cache-Präfix-Wert der Summary; produktives CSS/Token aus dem Basis-Commit, in diesem Branch unverändert.",
  },
];

function istBekannt(verstoß) {
  return bekannteBefunde.some(bekannt =>
    verstoß.id === bekannt.regel && verstoß.ziele.some(ziel => bekannt.ziel.test(ziel)));
}

const checkScript = `
  const doc = document;
  const ids = [...doc.querySelectorAll('[id]')].map(e => e.id);
  const dupes = [...new Set(ids.filter((id, i) => ids.indexOf(id) !== i))];
  return {
    hatScope: Boolean(doc.querySelector('.story-scope')),
    overflowX: doc.documentElement.scrollWidth > doc.documentElement.clientWidth + 1,
    scrollWidth: doc.documentElement.scrollWidth,
    clientWidth: doc.documentElement.clientWidth,
    dupes,
  };
`;

test("Browser: geänderte Stories in Desktop und Mobil (Overflow, IDs, Konsole, axe)", async t => {
  assert.ok(stories.length >= 30, `erwartet mindestens 30 geänderte Stories, gefunden: ${stories.length}`);
  const { server, port } = await startStaticServer();
  const { proc, base } = await startChromedriver(9516);
  const session = await newSession(base);
  t.after(async () => {
    await session.delete().catch(() => {});
    proc.kill();
    server.close();
  });
  await session.command("POST", "/timeouts", { script: 60000, pageLoad: 60000, implicit: 0 });

  const befunde = [];
  for (const story of stories) {
    for (const [breite, hoehe, label] of [[1440, 1000, "desktop"], [390, 844, "mobil"]]) {
      await session.rect(breite, hoehe);
      await session.navigate(`http://127.0.0.1:${port}/iframe.html?id=${story.id}&viewMode=story`);
      const bereit = await poll(async () => {
        const zustand = await session.execute(checkScript);
        return zustand && zustand.hatScope ? zustand : null;
      }, { timeoutMs: 15000 });
      assert.ok(bereit, `${story.id} (${label}): kein Story-Scope gerendert`);

      await session.execute(axeQuelle);
      const axe = await session.executeAsync(`
        const done = arguments[arguments.length - 1];
        axe.run(document, { runOnly: { type: "tag", values: ["wcag2a", "wcag2aa", "wcag21aa"] } })
          .then(r => done(r.violations.map(v => ({
            id: v.id,
            nodes: v.nodes.length,
            ziele: v.nodes.map(n => (n.target || []).join(" ")),
          }))))
          .catch(e => done([{ id: "axe-fehler", nodes: 1, ziele: [String(e)] }]));
      `);
      const logs = (await session.logs()).filter(eintrag => eintrag.level === "SEVERE");
      const neueVerstöße = axe.filter(verstoß => !istBekannt(verstoß));
      const bekannteVerstöße = axe.filter(istBekannt);
      befunde.push({
        story: story.id,
        name: story.name,
        label,
        overflowX: bereit.overflowX,
        scrollWidth: bereit.scrollWidth,
        clientWidth: bereit.clientWidth,
        dupes: bereit.dupes,
        axe: neueVerstöße,
        bekannt: bekannteVerstöße.map(v => v.id),
        konsole: logs.map(eintrag => eintrag.message),
      });
    }
  }

  const probleme = befunde.filter(b =>
    b.overflowX || b.dupes.length > 0 || b.axe.length > 0 || b.konsole.length > 0);
  for (const b of befunde) {
    const markierung = probleme.includes(b) ? "BEfund" : "ok";
    console.log(`${markierung} ${b.story} [${b.label}] overflow=${b.overflowX} (${b.scrollWidth}/${b.clientWidth}) dupes=${JSON.stringify(b.dupes)} axe=${JSON.stringify(b.axe.map(v => v.id))} bekannt=${JSON.stringify(b.bekannt)} konsole=${b.konsole.length}`);
  }
  assert.deepEqual(probleme.map(b => `${b.story} [${b.label}]`), [], "Befunde siehe Ausgabe oben");
});
