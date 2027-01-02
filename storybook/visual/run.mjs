// Browser-Runner der visuellen Regression (npm run test:visual /
// npm run update:visual). Nutzt die vorhandene WebDriver-Strecke aus
// src/browser/webdriver.mjs (lokaler Chromium + chromedriver, kein
// Selenium/Playwright) gegen den statischen Build storybook-static.
// Voraussetzung: zuvor `npm run build`.
//
// Modi:
//   node visual/run.mjs              Vergleich gegen die committeten Baselines
//   node visual/run.mjs --update     Baselines + Manifest neu schreiben
//                                     (ausdrücklicher Eingriff, nie implizit)
//   --only <case-id>                 nur dieser Case (wiederholbar); beim
//                                     ersten Update ohne Manifest nicht erlaubt
//   --allow-env-change               nur mit --update: abweichende Umgebung
//                                     als neue Referenz akzeptieren
//
// Aufnahme je Case: exakter Viewport per CDP-Emulation (DPR 1), Warten auf
// Render (und bei fokus:true auf den echten Fokus), document.fonts.ready,
// zwei Frames; Animationen/Transitions werden per injiziertem CSS
// deaktiviert. Erfasst wird der Selektorbereich per CDP-Clip.
//
// Niemals implizit: npm test und npm run build rufen dieses Skript nicht
// auf und erzeugen oder verändern keine Baselines.
import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import http from "node:http";
import path from "node:path";
import { CHROMIUM, CHROMEDRIVER, newSession, poll, startChromedriver } from "../src/browser/webdriver.mjs";
import {
  baselinesVerzeichnis,
  htmlReport,
  loadCases,
  loadManifest,
  manifestDatei,
  outputVerzeichnis,
  pngProbleme,
  sha256,
  storyUrl,
  storybookIndex,
  umgebungGleich,
  validateCases,
  validateManifest,
  vergleich,
} from "./lib.mjs";

const statischesVerzeichnis = new URL("../storybook-static/", import.meta.url).pathname;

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
    const file = path.join(statischesVerzeichnis, urlPath === "/" ? "index.html" : urlPath);
    if (!file.startsWith(statischesVerzeichnis)) {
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

function versionsangabe(binaer) {
  const ausgabe = execFileSync(binaer, ["--version"], { encoding: "utf8" }).trim();
  const treffer = ausgabe.match(/\d+\.\d+\.\d+\.\d+/);
  if (!treffer) throw new Error(`Versionsangabe unlesbar: ${ausgabe}`);
  return treffer[0];
}

function osName() {
  try {
    const release = readFileSync("/etc/os-release", "utf8");
    const treffer = release.match(/^PRETTY_NAME="?([^"\n]+)"?$/m);
    if (treffer) return treffer[1];
  } catch {
    // kein /etc/os-release (nicht-Linux): Fallback unten
  }
  return process.platform;
}

// Skripte für den Browser (WebDriver execute erwartet einen Funktionskörper
// mit return; Argumente stehen in arguments).
const renderCheckScript = `
  const selector = arguments[0];
  const fokus = arguments[1];
  const el = document.querySelector(selector);
  if (!el) return { bereit: false };
  const r = el.getBoundingClientRect();
  if (r.width < 2 || r.height < 2) return { bereit: false };
  if (fokus && !el.contains(document.activeElement)) return { bereit: false };
  return { bereit: true, breite: Math.round(r.width), hoehe: Math.round(r.height) };
`;

const freezeScript = `
  if (!document.getElementById("visual-freeze")) {
    const style = document.createElement("style");
    style.id = "visual-freeze";
    style.textContent = "*,*::before,*::after{animation:none!important;transition:none!important;caret-color:transparent!important;scroll-behavior:auto!important}";
    document.head.appendChild(style);
  }
  return true;
`;

const fontsScript = `
  const done = arguments[arguments.length - 1];
  document.fonts.ready.then(() => done(true)).catch(() => done(false));
`;

const framesScript = `
  const done = arguments[arguments.length - 1];
  requestAnimationFrame(() => requestAnimationFrame(() => done(true)));
`;

const rectScript = `
  const el = document.querySelector(arguments[0]);
  if (!el) return null;
  const r = el.getBoundingClientRect();
  return {
    x: Math.round(r.left + window.scrollX),
    y: Math.round(r.top + window.scrollY),
    width: Math.round(r.width),
    height: Math.round(r.height),
  };
`;

async function main() {
  const argv = process.argv.slice(2);
  const update = argv.includes("--update");
  const allowEnvChange = argv.includes("--allow-env-change");
  const only = [];
  for (let i = 0; i < argv.length; i += 1) {
    if (argv[i] === "--only") only.push(argv[i + 1]);
  }
  const modus = update ? "update" : "test";

  const casesDoc = loadCases();
  const probleme = validateCases(casesDoc);
  if (!existsSync(storybookIndex)) {
    console.error("storybook-static/index.json fehlt: zuerst `npm run build` ausführen.");
    process.exit(2);
  }
  const index = JSON.parse(readFileSync(storybookIndex, "utf8"));
  const storyIds = new Set(Object.values(index.entries).filter(e => e.type === "story").map(e => e.id));
  for (const fall of casesDoc.cases) {
    if (!storyIds.has(fall.storyId)) probleme.push(`Case ${fall.id}: Story ${fall.storyId} fehlt im Build`);
  }
  if (only.length > 0) {
    const bekannte = new Set(casesDoc.cases.map(fall => fall.id));
    for (const id of only) if (!bekannte.has(id)) probleme.push(`--only ${id}: unbekannter Case`);
  }
  if (probleme.length > 0) {
    for (const problem of probleme) console.error(`FEHLER ${problem}`);
    process.exit(2);
  }

  const cases = only.length > 0 ? casesDoc.cases.filter(fall => only.includes(fall.id)) : casesDoc.cases;
  const aktuelleUmgebung = {
    os: osName(),
    arch: process.arch === "x64" ? "x86_64" : process.arch,
    chromium: versionsangabe(CHROMIUM),
    chromedriver: versionsangabe(CHROMEDRIVER),
    dpr: casesDoc.dpr,
    hinweis: "Baseline-Referenz: Pixel-Diffs sind nur auf dieser Umgebung ein Gate; abweichende Hosts erzeugen Diagnose-Reports. Baseline-Updates nur hier oder ausdrücklich mit --allow-env-change.",
  };

  let manifest = loadManifest();
  if (update) {
    if (!manifest && only.length > 0) {
      console.error("Erstes Update ohne Manifest muss vollständig laufen (kein --only).");
      process.exit(2);
    }
    if (manifest && !allowEnvChange && !umgebungGleich(manifest.referenzumgebung, aktuelleUmgebung)) {
      console.error("Die aktuelle Umgebung weicht von der Referenz im Manifest ab:");
      console.error(`  Referenz: ${JSON.stringify(manifest.referenzumgebung)}`);
      console.error(`  Aktuell:  ${JSON.stringify(aktuelleUmgebung)}`);
      console.error("Baseline-Updates sind der festgelegten Referenzumgebung vorbehalten.");
      console.error("Bewusster Wechsel: `npm run update:visual -- --allow-env-change` (Referenz wird im Manifest aktualisiert).");
      process.exit(2);
    }
  } else {
    if (!manifest) {
      console.error("Keine Baselines vorhanden: einmal ausdrücklich `npm run update:visual` auf der Referenzumgebung ausführen.");
      process.exit(2);
    }
    const manifestProbleme = [...validateManifest(manifest, casesDoc), ...pngProbleme(manifest)];
    if (manifestProbleme.length > 0) {
      for (const problem of manifestProbleme) console.error(`FEHLER ${problem}`);
      console.error("Manifest/Baselines sind inkonsistent; bitte prüfen statt still zu aktualisieren.");
      process.exit(2);
    }
  }
  const referenzModus = manifest ? umgebungGleich(manifest.referenzumgebung, aktuelleUmgebung) : true;
  if (!update && !referenzModus) {
    console.log("HINWEIS: Umgebung weicht von der Baseline-Referenz ab — Berichte sind nur Diagnose, kein Gate.");
    console.log(`  Referenz: ${JSON.stringify(manifest.referenzumgebung)}`);
    console.log(`  Aktuell:  ${JSON.stringify(aktuelleUmgebung)}`);
  }

  mkdirSync(outputVerzeichnis, { recursive: true });
  if (update) mkdirSync(baselinesVerzeichnis, { recursive: true });

  const { server, port } = await startStaticServer();
  const { proc, base } = await startChromedriver(9517);
  const session = await newSession(base);
  const fehler = [];
  try {
    await session.command("POST", "/timeouts", { script: 60000, pageLoad: 60000, implicit: 0 });
    const cdp = (cmd, params) => session.command("POST", "/goog/cdp/execute", { cmd, params });
    const ergebnisse = [];
    const manifestNeu = { ...(manifest ?? {}), version: 1, referenzumgebung: aktuelleUmgebung, cases: { ...(manifest?.cases ?? {}) } };
    if (update) manifestNeu.erzeugt = new Date().toISOString();

    for (const fall of cases) {
      const viewport = casesDoc.viewports[fall.viewport];
      const ergebnis = {
        id: fall.id,
        storyId: fall.storyId,
        viewport: `${fall.viewport} ${viewport.width}x${viewport.height}`,
        theme: fall.theme,
        diffSchwelle: casesDoc.diffSchwelle,
      };
      try {
        await cdp("Emulation.setDeviceMetricsOverride", {
          width: viewport.width, height: viewport.height, deviceScaleFactor: casesDoc.dpr, mobile: false,
        });
        await session.navigate(`http://127.0.0.1:${port}/${storyUrl(fall)}`);
        const bereit = await poll(async () => {
          const zustand = await session.execute(renderCheckScript, [fall.selector, Boolean(fall.fokus)]);
          return zustand && zustand.bereit ? zustand : null;
        }, { timeoutMs: 20000 });
        if (!bereit) throw new Error(`Selektor ${fall.selector} wurde nicht gerendert (oder Fokus fehlt)`);
        await session.execute(freezeScript);
        await session.executeAsync(fontsScript);
        await session.executeAsync(framesScript);
        const rect = await session.execute(rectScript, [fall.selector]);
        if (!rect || rect.width < 2 || rect.height < 2) throw new Error("Capture-Rechteck ist leer");
        const shot = await cdp("Page.captureScreenshot", {
          format: "png",
          captureBeyondViewport: true,
          clip: { x: rect.x, y: rect.y, width: rect.width, height: rect.height, scale: 1 },
        });
        const base64 = typeof shot === "string" ? shot : shot?.data;
        if (!base64) throw new Error("CDP-Screenshot ohne Daten");
        const png = Buffer.from(base64, "base64");

        if (update) {
          const datei = `${fall.id}.png`;
          writeFileSync(`${baselinesVerzeichnis}${datei}`, png);
          const { hinweis, ...umgebungOhneHinweis } = aktuelleUmgebung;
          manifestNeu.cases[fall.id] = {
            storyId: fall.storyId,
            args: fall.args ?? {},
            theme: fall.theme,
            viewport: { name: fall.viewport, width: viewport.width, height: viewport.height },
            selector: fall.selector,
            datei,
            sha256: sha256(png),
            dpr: casesDoc.dpr,
            diffSchwelle: casesDoc.diffSchwelle,
            pixelmatchSchwelle: casesDoc.pixelmatchSchwelle,
            umgebung: umgebungOhneHinweis,
          };
          ergebnis.status = "ok";
          ergebnis.hinweis = "Baseline geschrieben";
          console.log(`ok   ${fall.id} (${rect.width}x${rect.height}) -> visual/baselines/${datei}`);
        } else {
          const eintrag = manifest.cases[fall.id];
          const baselineDatei = `${baselinesVerzeichnis}${eintrag.datei}`;
          const actualDatei = `${fall.id}.actual.png`;
          writeFileSync(`${outputVerzeichnis}${actualDatei}`, png);
          ergebnis.actualDatei = actualDatei;
          const erg = vergleich(png, readFileSync(baselineDatei), {
            pixelmatchSchwelle: eintrag.pixelmatchSchwelle,
            diffSchwelle: eintrag.diffSchwelle,
          });
          if (erg.grund === "abmessungen") {
            ergebnis.grund = "abmessungen";
            ergebnis.actual = erg.actual;
            ergebnis.erwartet = erg.erwartet;
          } else {
            ergebnis.diffPixel = erg.diffPixel;
            ergebnis.ratio = erg.ratio;
            if (erg.diffPixel > 0) {
              const diffDatei = `${fall.id}.diff.png`;
              writeFileSync(`${outputVerzeichnis}${diffDatei}`, erg.diffPng);
              ergebnis.diffDatei = diffDatei;
            }
          }
          const pixelProblem = erg.grund === "abmessungen" || !erg.ok;
          if (!pixelProblem) {
            ergebnis.status = "ok";
            console.log(`ok   ${fall.id}`);
          } else if (referenzModus) {
            ergebnis.status = "fehler";
            fehler.push(fall.id);
            console.log(`FEHLER ${fall.id}: ${erg.grund === "abmessungen" ? `Abmessungen ${erg.actual.breite}x${erg.actual.hoehe} statt ${erg.erwartet.breite}x${erg.erwartet.hoehe}` : `${erg.diffPixel} Diff-Pixel (${(erg.ratio * 100).toFixed(4)} %) > Schwelle ${(eintrag.diffSchwelle * 100).toFixed(3)} %`}`);
          } else {
            ergebnis.status = "diagnose";
            ergebnis.hinweis = "Umgebung weicht von der Referenz ab: nur Diagnose, kein Gate";
            console.log(`DIAGNOSE ${fall.id}: Pixel weichen ab (andere Umgebung, kein Gate)`);
          }
        }
      } catch (error) {
        ergebnis.status = "fehler";
        ergebnis.hinweis = String(error.message || error);
        fehler.push(fall.id);
        console.log(`FEHLER ${fall.id}: ${ergebnis.hinweis}`);
      }
      ergebnisse.push(ergebnis);
    }

    if (update) {
      writeFileSync(manifestDatei, `${JSON.stringify(manifestNeu, null, 2)}\n`);
      const bogen = ergebnisse.map(ergebnis => {
        const eintrag = manifestNeu.cases[ergebnis.id];
        return `<figure style="display:inline-block;margin:8px;vertical-align:top"><img src="../visual/baselines/${eintrag.datei}" style="max-width:360px;display:block"><figcaption>${ergebnis.id} · ${ergebnis.viewport} · ${ergebnis.theme}</figcaption></figure>`;
      }).join("\n");
      writeFileSync(`${outputVerzeichnis}kontaktbogen.html`, `<!doctype html>
<html lang="de"><head><meta charset="utf-8"><title>Baseline-Kontaktbogen</title></head>
<body><h1>Baseline-Kontaktbogen (Update ${manifestNeu.erzeugt})</h1>
<p>Vor dem Committen sichtprüfen: <code>git add storybook/visual</code> erst nach Review.</p>
${bogen}
</body></html>`);
      console.log(`\n${ergebnisse.length} Baselines geschrieben, Manifest aktualisiert: visual/baselines/manifest.json`);
      console.log(`Kontaktbogen zur Sichtprüfung: ${outputVerzeichnis}kontaktbogen.html`);
      console.log("Baselines sind erst nach sichtbarer Prüfung zu committen.");
      if (fehler.length > 0) process.exitCode = 1;
    } else {
      const meta = { modus: referenzModus ? "test (Referenzumgebung)" : "test (Diagnose: abweichende Umgebung)", referenzModus, umgebung: aktuelleUmgebung };
      writeFileSync(`${outputVerzeichnis}report.json`, `${JSON.stringify({ meta, ergebnisse }, null, 2)}\n`);
      writeFileSync(`${outputVerzeichnis}report.html`, htmlReport(ergebnisse, meta));
      const fehlerhaft = ergebnisse.filter(e => e.status === "fehler").length;
      const diagnostiz = ergebnisse.filter(e => e.status === "diagnose").length;
      console.log(`\n${ergebnisse.length} Cases: ${ergebnisse.length - fehlerhaft - diagnostiz} ok, ${fehlerhaft} fehlgeschlagen, ${diagnostiz} Diagnose.`);
      console.log(`Berichte: ${outputVerzeichnis}report.html / report.json`);
      if (fehler.length > 0) {
        console.error("Visual-Regression fehlgeschlagen (Details siehe Report). Baseline-Update nur ausdrücklich und nach Review: npm run update:visual");
        process.exitCode = 1;
      }
    }
  } finally {
    await session.delete().catch(() => {});
    proc.kill();
    server.close();
  }
}

main().catch(error => {
  console.error(error);
  process.exit(2);
});
