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
//   --allow-env-change               nur mit --update UND ohne --only: abweichende
//                                     Umgebung als neue Referenz akzeptieren
//                                     (Umgebungswechsel nur bei vollständiger
//                                     Neuaufnahme, sonst entstünde ein Mischmanifest)
//
// Updates sind transaktional: Aufnahmen gehen zunächst in einen Staging-
// Bereich (visual/.staging/, gleiche Dateisystem-Ebene wie baselines/).
// Bei irgendeinem Case-Fehler bleibt der gesamte bisherige Baseline-Bestand
// unverändert; Manifest, PNGs und Kontaktbogen werden erst bei null
// Fehlern per Verzeichnis-Tausch übernommen. Ein vollständiges Update baut
// die Manifest-Cases aus der aktuellen Allowlist neu auf und entfernt so
// verwaiste PNGs; --only ersetzt nur die aufgenommenen Cases.
//
// Aufnahme je Case: exakter Viewport per CDP-Emulation (DPR 1, bei
// Viewport "mobil" mit mobiler Emulation), Warten auf Render (und bei
// fokus:true auf den echten Fokus), document.fonts.ready (Rückgabe wird
// ausgewertet), zwei Frames; Animationen/Transitions werden per
// injiziertem CSS deaktiviert. Erfasst wird der Selektorbereich per
// CDP-Clip.
//
// Niemals implizit: npm test und npm run build rufen dieses Skript nicht
// auf und erzeugen oder verändern keine Baselines.
import { execFileSync } from "node:child_process";
import {
  copyFileSync,
  existsSync,
  mkdirSync,
  readFileSync,
  readdirSync,
  renameSync,
  rmSync,
  rmdirSync,
  writeFileSync,
} from "node:fs";
import http from "node:http";
import path from "node:path";
import { CHROMIUM, CHROMEDRIVER, newSession, poll, startChromedriver } from "../src/browser/webdriver.mjs";
import {
  baselinesVerzeichnis,
  exitEntscheidung,
  fallStatus,
  htmlReport,
  loadCases,
  loadManifest,
  outputVerzeichnis,
  pngProbleme,
  pruefeArgumente,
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

  const manifest = loadManifest();
  probleme.push(...pruefeArgumente({
    update,
    allowEnvChange,
    only,
    manifestVorhanden: Boolean(manifest),
    caseIds: casesDoc.cases.map(fall => fall.id),
  }));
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
    hinweis: "Baseline-Referenz: Pixel-Diffs sind nur auf dieser Umgebung ein Gate; abweichende Hosts erzeugen Diagnose-Reports. Baseline-Updates nur hier oder ausdrücklich mit --allow-env-change (nur vollständige Neuaufnahme).",
  };

  if (update) {
    if (manifest && !allowEnvChange && !umgebungGleich(manifest.referenzumgebung, aktuelleUmgebung)) {
      console.error("Die aktuelle Umgebung weicht von der Referenz im Manifest ab:");
      console.error(`  Referenz: ${JSON.stringify(manifest.referenzumgebung)}`);
      console.error(`  Aktuell:  ${JSON.stringify(aktuelleUmgebung)}`);
      console.error("Baseline-Updates sind der festgelegten Referenzumgebung vorbehalten.");
      console.error("Bewusster Wechsel: `npm run update:visual -- --allow-env-change` (nur vollständige Neuaufnahme, Referenz wird im Manifest aktualisiert).");
      process.exit(2);
    }
    if (manifest && only.length > 0) {
      // Teil-Update auf bestehendem Bestand: Der Bestand muss mengengleich
      // und hash-konsistent sein, sonst wird fail-closed abgelehnt.
      const bestandsProbleme = pngProbleme(manifest);
      if (bestandsProbleme.length > 0) {
        for (const problem of bestandsProbleme) console.error(`FEHLER ${problem}`);
        console.error("Bestehender Baseline-Bestand ist inkonsistent; ein --only-Update wird abgelehnt.");
        console.error("Ein vollständiges `npm run update:visual` baut den Bestand sauber neu auf.");
        process.exit(2);
      }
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

  // Transaktionales Update: Aufnahmen gehen in einen Staging-Bereich auf
  // derselben Dateisystem-Ebene wie baselines/, damit die Übernahme per
  // Verzeichnis-Tausch atomar ist. Der bisherige Bestand bleibt bis dahin
  // unverändert.
  const baselinesDir = baselinesVerzeichnis.replace(/\/+$/, "");
  const stagingWurzel = new URL("./.staging/", import.meta.url).pathname.replace(/\/+$/, "");
  const stagingNeu = path.join(stagingWurzel, "baselines-neu");
  const stagingAlt = path.join(stagingWurzel, "baselines-alt");
  let uebernommen = false;
  if (update) {
    rmSync(stagingWurzel, { recursive: true, force: true });
    mkdirSync(stagingNeu, { recursive: true });
    if (only.length > 0 && manifest) {
      // Teil-Update: unberührte Cases bytegleich aus dem Bestand übernehmen.
      for (const name of readdirSync(baselinesDir)) {
        copyFileSync(path.join(baselinesDir, name), path.join(stagingNeu, name));
      }
    }
  }

  const { server, port } = await startStaticServer();
  const { proc, base } = await startChromedriver(9517);
  const session = await newSession(base);
  try {
    await session.command("POST", "/timeouts", { script: 60000, pageLoad: 60000, implicit: 0 });
    const cdp = (cmd, params) => session.command("POST", "/goog/cdp/execute", { cmd, params });
    const ergebnisse = [];
    // Vollständiges Update baut die Cases aus der aktuellen Allowlist neu
    // auf (verwaiste Cases/PNGs entfallen); --only ersetzt nur die
    // aufgenommenen Cases im bisherigen Manifest.
    const manifestNeu = update
      ? {
          version: 1,
          referenzumgebung: only.length > 0 && manifest ? manifest.referenzumgebung : aktuelleUmgebung,
          cases: only.length > 0 && manifest ? { ...manifest.cases } : {},
          erzeugt: new Date().toISOString(),
        }
      : null;
    const geschrieben = [];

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

        if (update) {
          const datei = `${fall.id}.png`;
          writeFileSync(path.join(stagingNeu, datei), png);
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
          ergebnis.hinweis = "Baseline im Staging geschrieben";
          geschrieben.push(fall.id);
          console.log(`ok   ${fall.id} (${rect.width}x${rect.height}) -> Staging ${datei}`);
        } else {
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

    if (update) {
      const { fehler, exitCode } = exitEntscheidung(ergebnisse);
      if (exitCode !== 0) {
        // Transaktion abbrechen: Der gesamte bisherige Bestand bleibt
        // unverändert, es wird nichts übernommen.
        console.error(`\nUpdate abgebrochen: ${fehler.length} von ${ergebnisse.length} Cases fehlgeschlagen (${fehler.join(", ")}).`);
        console.error("Bisheriger Baseline-Bestand und Manifest bleiben unverändert (transaktionales Update).");
        process.exitCode = exitCode;
        return;
      }
      // Erst bei null Fehlern wird übernommen: neuen Bestand vollständig
      // ins Staging schreiben und auf Konsistenz prüfen.
      writeFileSync(path.join(stagingNeu, "manifest.json"), `${JSON.stringify(manifestNeu, null, 2)}\n`);
      const konsistenzProbleme = [
        ...validateManifest(manifestNeu, casesDoc),
        ...pngProbleme(manifestNeu, `${stagingNeu}/`),
      ];
      if (konsistenzProbleme.length > 0) {
        for (const problem of konsistenzProbleme) console.error(`FEHLER ${problem}`);
        console.error("Update abgebrochen: Der neue Bestand wäre inkonsistent; der bisherige Bestand bleibt unverändert.");
        process.exitCode = 1;
        return;
      }
      // Kontaktbogen vor der Übernahme schreiben: Ein Fehler hier darf
      // keinen bereits übernommenen unvollständigen Stand hinterlassen.
      const bogen = geschrieben.map(id => {
        const eintrag = manifestNeu.cases[id];
        return `<figure style="display:inline-block;margin:8px;vertical-align:top"><img src="../visual/baselines/${eintrag.datei}" style="max-width:360px;display:block"><figcaption>${id} · ${eintrag.viewport.name} ${eintrag.viewport.width}x${eintrag.viewport.height} · ${eintrag.theme}</figcaption></figure>`;
      }).join("\n");
      try {
        writeFileSync(`${outputVerzeichnis}kontaktbogen.html`, `<!doctype html>
<html lang="de"><head><meta charset="utf-8"><title>Baseline-Kontaktbogen</title></head>
<body><h1>Baseline-Kontaktbogen (Update ${manifestNeu.erzeugt})</h1>
<p>Vor dem Committen sichtprüfen: <code>git add storybook/visual</code> erst nach Review.</p>
${bogen}
</body></html>`);
      } catch (error) {
        console.error(`Update abgebrochen: Kontaktbogen konnte nicht geschrieben werden (${error.message}). Bestand unverändert.`);
        process.exitCode = 1;
        return;
      }
      // Übernahme als Verzeichnis-Tausch; der alte Bestand (inkl.
      // verwaister PNGs) wird erst nach gelungener Übernahme entfernt.
      try {
        if (existsSync(baselinesDir)) renameSync(baselinesDir, stagingAlt);
        renameSync(stagingNeu, baselinesDir);
        uebernommen = true;
      } catch (error) {
        try {
          if (existsSync(stagingAlt) && !existsSync(baselinesDir)) renameSync(stagingAlt, baselinesDir);
        } catch {
          console.error(`KRITISCH: Rollback fehlgeschlagen; alter Bestand liegt unter ${stagingAlt}`);
        }
        console.error(`Update abgebrochen: Übernahme fehlgeschlagen (${error.message}).`);
        process.exitCode = 1;
        return;
      }
      rmSync(stagingWurzel, { recursive: true, force: true });
      console.log(`\n${geschrieben.length} Baselines geschrieben und übernommen, Manifest aktualisiert: visual/baselines/manifest.json`);
      console.log(`Kontaktbogen zur Sichtprüfung: ${outputVerzeichnis}kontaktbogen.html`);
      console.log("Baselines sind erst nach sichtbarer Prüfung zu committen.");
    } else {
      const meta = { modus: referenzModus ? "test (Referenzumgebung)" : "test (Diagnose: abweichende Umgebung)", referenzModus, umgebung: aktuelleUmgebung };
      writeFileSync(`${outputVerzeichnis}report.json`, `${JSON.stringify({ meta, ergebnisse }, null, 2)}\n`);
      writeFileSync(`${outputVerzeichnis}report.html`, htmlReport(ergebnisse, meta));
      const { exitCode } = exitEntscheidung(ergebnisse);
      const fehlerhaft = ergebnisse.filter(e => e.status === "fehler").length;
      const diagnostiz = ergebnisse.filter(e => e.status === "diagnose").length;
      console.log(`\n${ergebnisse.length} Cases: ${ergebnisse.length - fehlerhaft - diagnostiz} ok, ${fehlerhaft} fehlgeschlagen, ${diagnostiz} Diagnose.`);
      console.log(`Berichte: ${outputVerzeichnis}report.html / report.json`);
      if (exitCode !== 0) {
        console.error("Visual-Regression fehlgeschlagen (Details siehe Report). Baseline-Update nur ausdrücklich und nach Review: npm run update:visual");
        process.exitCode = exitCode;
      }
    }
  } finally {
    await session.delete().catch(() => {});
    proc.kill();
    server.close();
    // Staging-Reste aufräumen, sofern nicht übernommen wurde; der alte
    // Bestand liegt dann weiterhin unter visual/baselines/ (ein
    // halb durchlaufener Tausch wird oben per Rollback zurückgeholt).
    // Das Wurzelverzeichnis wird nur entfernt, wenn es leer ist — ein
    // dort liegender baselines-alt-Bestand bliebe zur Rettung erhalten.
    if (update && !uebernommen) {
      rmSync(stagingNeu, { recursive: true, force: true });
      try {
        rmdirSync(stagingWurzel);
      } catch {
        // nicht leer oder bereits entfernt
      }
    }
  }
}

main().catch(error => {
  console.error(error);
  process.exit(2);
});
