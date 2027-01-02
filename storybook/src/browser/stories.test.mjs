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
  "Components / Sprintzeile",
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

// Axe wird ohne Allowlist ausgewertet: Jeder Verstoß ist ein Befund.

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
            nodes: v.nodes.map(n => {
              const target = n.target || [];
              const ziel = target.join(" ");
              const el = target.length ? document.querySelector(target[target.length - 1]) : null;
              const scope = el && el.closest ? el.closest("[data-storybook-theme]") : null;
              return { ziel, theme: scope ? scope.getAttribute("data-storybook-theme") : null };
            }),
          }))))
          .catch(e => done([{ id: "axe-fehler", nodes: [{ ziel: String(e), theme: null }] }]));
      `);
      const logs = (await session.logs()).filter(eintrag => eintrag.level === "SEVERE");
      const neueVerstöße = axe;
      befunde.push({
        story: story.id,
        name: story.name,
        label,
        overflowX: bereit.overflowX,
        scrollWidth: bereit.scrollWidth,
        clientWidth: bereit.clientWidth,
        dupes: bereit.dupes,
        axe: neueVerstöße,
        konsole: logs.map(eintrag => eintrag.message),
      });
    }
  }

  const probleme = befunde.filter(b =>
    b.overflowX || b.dupes.length > 0 || b.axe.length > 0 || b.konsole.length > 0);
  for (const b of befunde) {
    const markierung = probleme.includes(b) ? "BEfund" : "ok";
    console.log(`${markierung} ${b.story} [${b.label}] overflow=${b.overflowX} (${b.scrollWidth}/${b.clientWidth}) dupes=${JSON.stringify(b.dupes)} axe=${JSON.stringify(b.axe.map(v => ({ id: v.id, nodes: v.nodes.map(n => `${n.ziel} [theme=${n.theme}]`) })))} konsole=${b.konsole.length}`);
  }
  assert.deepEqual(probleme.map(b => `${b.story} [${b.label}]`), [], "Befunde siehe Ausgabe oben");
});
