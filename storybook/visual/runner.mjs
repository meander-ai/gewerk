// Browser-Runner der visuellen Regression, geteilt von zwei Einstiegen:
//   node visual/run.mjs        (npm run test:visual)     — read-only Gate
//   node visual/candidate.mjs  (npm run candidate:visual) — Kandidatenerzeugung
// Nutzt die vorhandene WebDriver-Strecke aus src/browser/webdriver.mjs
// (lokaler Chromium + chromedriver, kein Selenium/Playwright) gegen den
// statischen Build storybook-static. Voraussetzung: zuvor `npm run build`.
//
// Modi:
//   test       Vergleich gegen die committeten Baselines in
//              visual/baselines/. Schreibzugriff ausschließlich auf das
//              ignorierte storybook/.visual-output/ (Actual-/Diff-PNGs,
//              report.json, report.html). Baselines und Manifest werden
//              niemals verändert.
//   candidate  Aufnahmen, Kandidat-Manifest und Kontaktbogen ausschließlich
//              unter storybook/.visual-output/candidates/ (ignored). Ein
//              Mensch prüft die Kandidaten und übernimmt sie bewusst
//              manuell per Git nach visual/baselines/. Es gibt keinen
//              automatischen Schreibzugriff auf visual/baselines/.
//
// Argumente (beide Modi, streng): nur `--only <id>` und `--only=<id>`
// (wiederholbar). Jedes unbekannte Token, fehlende Werte und ungültige
// IDs werden vor dem Browserstart mit Exit 2 abgelehnt; Validierungs-
// fehler (cases.json, Build, Manifest, Baseline-Bestand) ebenfalls
// Exit 2, operative Fehler Exit 1.
//
// Ressourcen (statischer Server, ChromeDriver, Session) werden über
// optionale Variablen in try/finally aufgebaut und zuverlässig
// geschlossen; Cleanup-Fehler werden ehrlich gemeldet und lassen den
// Lauf fail-closed mit Exit 1 enden.
//
// Aufnahme je Case: exakter Viewport per CDP-Emulation (DPR 1, bei
// Viewport "mobil" mit mobiler Emulation), Warten auf Render (und bei
// fokus:true auf den echten Fokus), document.fonts.ready (Rückgabe wird
// ausgewertet), zwei Frames; Animationen/Transitions werden per
// injiziertem CSS deaktiviert. Erfasst wird der Selektorbereich per
// CDP-Clip.
//
// Niemals implizit: npm test und npm run build rufen diese Skripte nicht
// auf und erzeugen oder verändern keine Baselines.
import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import http from "node:http";
import path from "node:path";
import { CHROMIUM, CHROMEDRIVER, newSession, poll, startChromedriver } from "../src/browser/webdriver.mjs";
import {
  baselinesVerzeichnis,
  exitEntscheidung,
  fallStatus,
  htmlReport,
  kandidatenVerzeichnis,
  loadCases,
  loadManifest,
  manifestDatei,
  outputVerzeichnis,
  parseArgumente,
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

// visuellLauf führt einen kompletten Lauf aus. "test" ist das read-only
// Gate gegen die committeten Baselines, "candidate" erzeugt ausschließlich
// Kandidaten unter .visual-output/candidates/. Validierungs- und
// Argumentfehler beenden mit Exit 2 VOR dem Browserstart; operative
// Fehler propagieren zum Aufrufer (Exit 1).
export async function visuellLauf(modus) {
  const testModus = modus === "test";
  const argv = process.argv.slice(2);

  // Phase 1: Validierung ohne Browser — jeder Befund endet mit Exit 2.
  let casesDoc;
  try {
    casesDoc = loadCases();
  } catch (error) {
    console.error(`FEHLER cases.json ist nicht lesbar: ${error.message}`);
    process.exit(2);
  }
  const probleme = validateCases(casesDoc);
  const caseIds = Array.isArray(casesDoc.cases)
    ? casesDoc.cases.map(fall => fall?.id).filter(id => typeof id === "string")
    : [];

  let index = null;
  if (!existsSync(storybookIndex)) {
    probleme.push("storybook-static/index.json fehlt: zuerst `npm run build` ausführen.");
  } else {
    try {
      index = JSON.parse(readFileSync(storybookIndex, "utf8"));
    } catch (error) {
      probleme.push(`storybook-static/index.json ist nicht lesbar: ${error.message}`);
    }
  }
  if (index) {
    const storyIds = new Set(Object.values(index.entries).filter(e => e.type === "story").map(e => e.id));
    for (const fall of casesDoc.cases ?? []) {
      if (!storyIds.has(fall.storyId)) probleme.push(`Case ${fall.id}: Story ${fall.storyId} fehlt im Build`);
    }
  }

  const { only, probleme: argumentProbleme } = parseArgumente(argv, caseIds);
  probleme.push(...argumentProbleme);

  // Vorhandene Manifeste werden vor dem Test voll validiert (Exit 2).
  let manifest = null;
  if (testModus) {
    if (!existsSync(manifestDatei)) {
      probleme.push("Keine Baselines vorhanden (visual/baselines/manifest.json fehlt): erst `npm run candidate:visual` ausführen und geprüfte Kandidaten bewusst manuell per Git nach visual/baselines/ übernehmen.");
    } else {
      try {
        manifest = loadManifest();
      } catch (error) {
        probleme.push(`visual/baselines/manifest.json ist nicht lesbar: ${error.message}`);
      }
      if (manifest) {
        probleme.push(...validateManifest(manifest, casesDoc));
        probleme.push(...pngProbleme(manifest));
      }
    }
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
    hinweis: "Baseline-Referenz: Pixel-Diffs sind nur auf dieser Umgebung ein Gate; abweichende Hosts erzeugen Diagnose-Reports. Neue Baselines ausschließlich über `npm run candidate:visual` und bewusste manuelle Übernahme per Git.",
  };
  const referenzModus = testModus ? umgebungGleich(manifest.referenzumgebung, aktuelleUmgebung) : false;
  if (testModus && !referenzModus) {
    console.log("HINWEIS: Umgebung weicht von der Baseline-Referenz ab — Berichte sind nur Diagnose, kein Gate.");
    console.log(`  Referenz: ${JSON.stringify(manifest.referenzumgebung)}`);
    console.log(`  Aktuell:  ${JSON.stringify(aktuelleUmgebung)}`);
  }

  // Ausschließlich ignorierte Ausgabebereiche; visual/baselines/ wird von
  // beiden Modi nie geschrieben.
  if (testModus) {
    mkdirSync(outputVerzeichnis, { recursive: true });
  } else {
    // Der Kandidatenbereich wird je Lauf neu erzeugt, damit Manifest und
    // PNGs immer zusammenpassen (er ist gitignored und jederzeit
    // regenerierbar).
    rmSync(kandidatenVerzeichnis, { recursive: true, force: true });
    mkdirSync(kandidatenVerzeichnis, { recursive: true });
  }

  // Phase 2: Ressourcen über optionale Variablen in try/finally.
  let server = null;
  let chromedriver = null;
  let session = null;
  const cleanupProbleme = [];
  try {
    const statisch = await startStaticServer();
    server = statisch.server;
    const port = statisch.port;
    chromedriver = await startChromedriver(9517);
    session = await newSession(chromedriver.base);
    await session.command("POST", "/timeouts", { script: 60000, pageLoad: 60000, implicit: 0 });
    const cdp = (cmd, params) => session.command("POST", "/goog/cdp/execute", { cmd, params });
    const ergebnisse = [];
    const kandidatCases = {};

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
          width: viewport.width,
          height: viewport.height,
          deviceScaleFactor: casesDoc.dpr,
          mobile: fall.viewport === "mobil",
        });
        await session.navigate(`http://127.0.0.1:${port}/${storyUrl(fall)}`);
        const bereit = await poll(async () => {
          const zustand = await session.execute(renderCheckScript, [fall.selector, Boolean(fall.fokus)]);
          return zustand && zustand.bereit ? zustand : null;
        }, { timeoutMs: 20000 });
        if (!bereit) throw new Error(`Selektor ${fall.selector} wurde nicht gerendert (oder Fokus fehlt)`);
        await session.execute(freezeScript);
        const fontsOk = await session.executeAsync(fontsScript);
        if (fontsOk !== true) throw new Error("document.fonts.ready nicht erfolgreich abgeschlossen (fontsScript lieferte !== true)");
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

        if (testModus) {
          const eintrag = manifest.cases[fall.id];
          const baselineDatei = `${baselinesVerzeichnis}${eintrag.datei}`;
          const actualDatei = `${fall.id}.actual.png`;
          writeFileSync(`${outputVerzeichnis}${actualDatei}`, png);
          ergebnis.actualDatei = actualDatei;
          // Ausschließlich die validierten Schwellen aus cases.json
          // verwenden, niemals manipulierbare Manifestwerte.
          const erg = vergleich(png, readFileSync(baselineDatei), {
            pixelmatchSchwelle: casesDoc.pixelmatchSchwelle,
            diffSchwelle: casesDoc.diffSchwelle,
          });
          let pixelProblem;
          if (erg.grund === "abmessungen") {
            pixelProblem = true;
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
            pixelProblem = !erg.ok;
          }
          ergebnis.status = fallStatus({ pixelProblem }, referenzModus);
          if (ergebnis.status === "ok") {
            console.log(`ok   ${fall.id}`);
          } else if (ergebnis.status === "fehler") {
            console.log(`FEHLER ${fall.id}: ${erg.grund === "abmessungen" ? `Abmessungen ${erg.actual.breite}x${erg.actual.hoehe} statt ${erg.erwartet.breite}x${erg.erwartet.hoehe}` : `${erg.diffPixel} Diff-Pixel (${(erg.ratio * 100).toFixed(4)} %) > Schwelle ${(casesDoc.diffSchwelle * 100).toFixed(3)} %`}`);
          } else {
            ergebnis.hinweis = "Umgebung weicht von der Referenz ab: nur Diagnose, kein Gate";
            console.log(`DIAGNOSE ${fall.id}: Pixel weichen ab (andere Umgebung, kein Gate)`);
          }
        } else {
          const datei = `${fall.id}.png`;
          writeFileSync(`${kandidatenVerzeichnis}${datei}`, png);
          const { hinweis, ...umgebungOhneHinweis } = aktuelleUmgebung;
          kandidatCases[fall.id] = {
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
          console.log(`ok   ${fall.id} (${rect.width}x${rect.height}) -> Kandidat ${datei}`);
        }
      } catch (error) {
        const hinweis = String(error.message || error);
        // Technischer Fehler: auf jedem Host ein Fehler (fail-closed),
        // auch auf Diagnose-Hosts.
        ergebnis.status = fallStatus({ technischerFehler: hinweis }, referenzModus);
        ergebnis.hinweis = hinweis;
        console.log(`FEHLER ${fall.id}: ${hinweis}`);
      }
      ergebnisse.push(ergebnis);
    }

    if (testModus) {
      const meta = { modus: referenzModus ? "test (Referenzumgebung)" : "test (Diagnose: abweichende Umgebung)", referenzModus, umgebung: aktuelleUmgebung };
      writeFileSync(`${outputVerzeichnis}report.json`, `${JSON.stringify({ meta, ergebnisse }, null, 2)}\n`);
      writeFileSync(`${outputVerzeichnis}report.html`, htmlReport(ergebnisse, meta));
      const { exitCode } = exitEntscheidung(ergebnisse);
      const ok = ergebnisse.filter(e => e.status === "ok").length;
      const diagnostiz = ergebnisse.filter(e => e.status === "diagnose").length;
      const fehlerhaft = ergebnisse.length - ok - diagnostiz;
      console.log(`\n${ergebnisse.length} Cases: ${ok} ok, ${fehlerhaft} fehlgeschlagen, ${diagnostiz} Diagnose.`);
      console.log(`Berichte: ${outputVerzeichnis}report.html / report.json`);
      if (exitCode !== 0) {
        console.error("Visual-Regression fehlgeschlagen (Details siehe Report). Neue Baselines nur über `npm run candidate:visual` und bewusste manuelle Übernahme per Git.");
        process.exitCode = exitCode;
      }
    } else {
      const kandidatManifest = {
        version: 1,
        referenzumgebung: aktuelleUmgebung,
        cases: kandidatCases,
        erzeugt: new Date().toISOString(),
      };
      // Das erzeugte Kandidaten-Manifest wird vor dem Schreiben gegen
      // cases.json validiert; bei einem --only-Lauf (oder Case-Fehlern)
      // ist es ein Teilmanifest.
      const vollstaendig = Object.keys(kandidatCases).length === casesDoc.cases.length;
      const manifestProbleme = validateManifest(kandidatManifest, casesDoc, { teilmanifest: !vollstaendig });
      if (manifestProbleme.length > 0) {
        for (const problem of manifestProbleme) console.error(`FEHLER ${problem}`);
        console.error("Kandidaten-Manifest wäre inkonsistent; Manifest und Kontaktbogen werden nicht geschrieben.");
        process.exitCode = 1;
        return;
      }
      writeFileSync(`${kandidatenVerzeichnis}manifest.json`, `${JSON.stringify(kandidatManifest, null, 2)}\n`);
      const bogen = Object.entries(kandidatCases).map(([id, eintrag]) =>
        `<figure style="display:inline-block;margin:8px;vertical-align:top"><img src="${eintrag.datei}" style="max-width:360px;display:block"><figcaption>${id} · ${eintrag.viewport.name} ${eintrag.viewport.width}x${eintrag.viewport.height} · ${eintrag.theme}</figcaption></figure>`
      ).join("\n");
      writeFileSync(`${kandidatenVerzeichnis}kontaktbogen.html`, `<!doctype html>
<html lang="de"><head><meta charset="utf-8"><title>Kandidaten-Kontaktbogen</title></head>
<body><h1>Kandidaten-Kontaktbogen (Lauf ${kandidatManifest.erzeugt})</h1>
<p>Diese Aufnahmen liegen ausschließlich unter <code>storybook/.visual-output/candidates/</code> (gitignored).
<code>visual/baselines/</code> wurde nicht verändert. Übernahme nur nach menschlicher
Sichtprüfung und bewusst manuell per Git: geprüfte PNGs nach
<code>visual/baselines/</code> kopieren und die Manifest-Einträge übernehmen.</p>
${bogen}
</body></html>`);
      const { exitCode } = exitEntscheidung(ergebnisse);
      console.log(`\n${Object.keys(kandidatCases).length} Kandidaten geschrieben nach ${kandidatenVerzeichnis}`);
      console.log(`Kontaktbogen zur Sichtprüfung: ${kandidatenVerzeichnis}kontaktbogen.html`);
      console.log("visual/baselines/ wurde nicht berührt; Übernahme nur manuell per Git nach Review.");
      if (exitCode !== 0) {
        console.error("Mindestens ein Case ist fehlgeschlagen; die geschriebenen Kandidaten sind unvollständig.");
        process.exitCode = exitCode;
      }
    }
  } finally {
    if (session) {
      try {
        await session.delete();
      } catch (error) {
        cleanupProbleme.push(`Session schließen: ${error.message}`);
      }
    }
    if (chromedriver) {
      try {
        chromedriver.proc.kill();
      } catch (error) {
        cleanupProbleme.push(`ChromeDriver stoppen: ${error.message}`);
      }
    }
    if (server) {
      try {
        server.close();
        server.closeAllConnections?.();
      } catch (error) {
        cleanupProbleme.push(`Statik-Server schließen: ${error.message}`);
      }
    }
    for (const problem of cleanupProbleme) console.error(`FEHLER Cleanup: ${problem}`);
    if (cleanupProbleme.length > 0 && !process.exitCode) process.exitCode = 1;
  }
}
