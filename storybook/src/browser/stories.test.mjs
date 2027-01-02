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

// Vorbeständige Befunde, node-genau allowlistet: Jeder Eintrag bindet die
// Ausnahme exakt an Regel, Story-ID, Theme, Viewports und Target. Nur genau
// diese Nodes gelten als vorbeständig; eine Violation mit weiteren, nicht
// erlaubten Nodes bleibt vollständig als neuer Befund bestehen. Alle Einträge
// betreffen produktives CSS/Token, das gegen den Basis-Commit 05e9edb
// unverändert ist (git diff internal/ui/static leer); die Klärung ist eine
// offene Designfrage fürs Penpot-Review und wird nicht als gelöst behauptet.
const bekannteBefunde = [
  // Summary-Cache-Präfix (schon am Basis-Commit gemessen; die alte
  // story-übergreifende Allowlist hatte auch mobile-light verdeckt).
  {
    regel: "color-contrast",
    story: "kontext-prototypen--desktop-light",
    theme: "light",
    viewports: ["desktop", "mobil"],
    ziel: /\.ctx-success\.ctx-metric > dd$/,
    grund: "Light-Theme: --color-semantic-success (#16a34a) auf heller Fläche erreicht 3,15:1 statt 4,5:1 am Cache-Präfix-Wert der Summary; produktives CSS/Token unverändert, am Basis-Commit identisch gemessen.",
  },
  {
    regel: "color-contrast",
    story: "kontext-prototypen--mobile-light",
    theme: "light",
    viewports: ["desktop", "mobil"],
    ziel: /\.ctx-success\.ctx-metric > dd$/,
    grund: "Wie kontext-prototypen--desktop-light: derselbe vorbeständige Summary-Kontrast am mobilen Prototyp in Light.",
  },
  {
    regel: "color-contrast",
    story: "kontext-states--light-dark",
    theme: "light",
    viewports: ["desktop", "mobil"],
    ziel: /\.ctx-success\.ctx-metric > dd$/,
    grund: "Wie kontext-prototypen--desktop-light: derselbe vorbeständige Summary-Kontrast in der Light-Zelle der States-Matrix.",
  },
  // Sprintzeilen-Laufvariante in Light: erst in diesem Branch durch
  // Browser-axe gemessen (neuer Messpunkt, kein geändertes CSS).
  {
    regel: "color-contrast",
    story: "components-sprintzeile--light-dark",
    theme: "light",
    viewports: ["desktop", "mobil"],
    ziel: /#aufgabe-20 > \.success\.running-status$/,
    grund: "Light-Theme: --color-semantic-success (#16a34a) als running-status-Text (fertig) auf heller Zeilenfläche unter 4,5:1; produktives CSS/Token gegen den Basis-Commit unverändert (git diff internal/ui/static leer). Neuer Messpunkt, weil Sprintzeilen erst hier durch Browser-axe laufen; offene Designfrage fürs Penpot-Review.",
  },
  {
    regel: "color-contrast",
    story: "components-sprintzeile--light-dark",
    theme: "light",
    viewports: ["desktop", "mobil"],
    ziel: /#aufgabe-22 > \.warning\.running-status$/,
    grund: "Light-Theme: --color-semantic-warning (#d97706) als running-status-Text (wartet) auf heller Zeilenfläche unter 4,5:1; produktives CSS/Token unverändert, neuer Messpunkt wie #aufgabe-20. Offene Designfrage fürs Penpot-Review.",
  },
  {
    regel: "color-contrast",
    story: "components-sprintzeile--light-dark",
    theme: "light",
    viewports: ["desktop", "mobil"],
    ziel: /#aufgabe-24 > \.warning\.running-status$/,
    grund: "Wie #aufgabe-22: --color-semantic-warning als running-status-Text (wartet auf Mensch) in Light; produktives CSS/Token unverändert. Offene Designfrage fürs Penpot-Review.",
  },
];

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
      // Node-genaue Allowlist: Nur exakt gebundene Nodes (Regel, Story-ID,
      // Theme, Viewport, Target) gelten als vorbeständig. Alle anderen Nodes
      // derselben Violation bleiben als neuer Befund bestehen.
      const neueVerstöße = [];
      const bekannteTreffer = [];
      for (const verstoß of axe) {
        const unbekannt = [];
        for (const node of verstoß.nodes) {
          const bekannt = bekannteBefunde.find(b =>
            b.regel === verstoß.id && b.story === story.id &&
            b.theme === node.theme && b.viewports.includes(label) && b.ziel.test(node.ziel));
          if (bekannt) bekannteTreffer.push(`${verstoß.id} ${node.ziel}`);
          else unbekannt.push(node);
        }
        if (unbekannt.length > 0) neueVerstöße.push({ id: verstoß.id, nodes: unbekannt });
      }
      befunde.push({
        story: story.id,
        name: story.name,
        label,
        overflowX: bereit.overflowX,
        scrollWidth: bereit.scrollWidth,
        clientWidth: bereit.clientWidth,
        dupes: bereit.dupes,
        axe: neueVerstöße,
        bekannt: bekannteTreffer,
        konsole: logs.map(eintrag => eintrag.message),
      });
    }
  }

  const probleme = befunde.filter(b =>
    b.overflowX || b.dupes.length > 0 || b.axe.length > 0 || b.konsole.length > 0);
  for (const b of befunde) {
    const markierung = probleme.includes(b) ? "BEfund" : "ok";
    console.log(`${markierung} ${b.story} [${b.label}] overflow=${b.overflowX} (${b.scrollWidth}/${b.clientWidth}) dupes=${JSON.stringify(b.dupes)} axe=${JSON.stringify(b.axe.map(v => ({ id: v.id, nodes: v.nodes.map(n => `${n.ziel} [theme=${n.theme}]`) })))} bekannt=${JSON.stringify(b.bekannt)} konsole=${b.konsole.length}`);
  }
  assert.deepEqual(probleme.map(b => `${b.story} [${b.label}]`), [], "Befunde siehe Ausgabe oben");
});
