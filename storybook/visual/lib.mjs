// Reine, browserfreie Logik der visuellen Regression: Cases laden und
// validieren, Manifest prüfen, PNG-Vergleich (pngjs/pixelmatch), Reports.
// Der Browser-Runner steht in runner.mjs (Einstiege: run.mjs für den
// read-only Test, candidate.mjs für die Kandidatenerzeugung);
// src/visual.test.js prüft genau diese Funktionen ohne Browser, damit
// `npm test` im Node-Container ohne Chromium/Go/Penpot lauffähig bleibt.
import { createHash } from "node:crypto";
import { existsSync, readFileSync, readdirSync } from "node:fs";
import { PNG } from "pngjs";
import pixelmatch from "pixelmatch";

export const casesDatei = new URL("./cases.json", import.meta.url).pathname;
export const baselinesVerzeichnis = new URL("./baselines/", import.meta.url).pathname;
export const manifestDatei = new URL("./baselines/manifest.json", import.meta.url).pathname;
export const outputVerzeichnis = new URL("../.visual-output/", import.meta.url).pathname;
export const kandidatenVerzeichnis = new URL("../.visual-output/candidates/", import.meta.url).pathname;
export const storybookIndex = new URL("../storybook-static/index.json", import.meta.url).pathname;

// Rahmen der Allowlist (dokumentiert in README/coverage): bewusst klein.
// 2027-01-02 von 22 auf 28 erhöht: sechs Cases für die migrierten Seiten
// (Sprint-Liste Desktop/Mobil, Board, Mobil Board, Sprint-Metriken,
// Kontext-Shell) nach der Seiten-Migration.
export const minCases = 12;
export const maxCases = 28;

export function loadCases() {
  return JSON.parse(readFileSync(casesDatei, "utf8"));
}

export function loadManifest() {
  if (!existsSync(manifestDatei)) return null;
  return JSON.parse(readFileSync(manifestDatei, "utf8"));
}

export function sha256(puffer) {
  return createHash("sha256").update(puffer).digest("hex");
}

const idMuster = /^[a-z0-9-]+$/;
const storyIdMuster = /^[a-z0-9-]+--[a-z0-9-]+$/;
const shaMuster = /^[0-9a-f]{64}$/;
const dateiMuster = /^[-a-z0-9]+\.png$/;

// validateCases prüft die Allowlist ohne Browser und ohne Build. Die
// Existenz der Story-IDs im konkreten Build prüft runner.mjs gegen
// storybook-static/index.json (der Unit-Test tut dasselbe, sobald ein Build
// vorliegt, und überspringt die Prüfung sonst).
export function validateCases(doc) {
  const probleme = [];
  if (!doc || typeof doc !== "object") return ["cases.json ist kein Objekt"];
  if (doc.version !== 1) probleme.push(`cases.json: unbekannte Version ${doc.version}`);
  for (const name of ["desktop", "mobil"]) {
    const vp = doc.viewports?.[name];
    if (!vp || !Number.isInteger(vp.width) || !Number.isInteger(vp.height)) {
      probleme.push(`cases.json: Viewport ${name} fehlt oder ist ungueltig`);
    }
  }
  if (doc.viewports?.desktop?.width !== 1440 || doc.viewports?.desktop?.height !== 1000) {
    probleme.push("cases.json: Desktop-Viewport muss 1440x1000 sein");
  }
  if (doc.viewports?.mobil?.width !== 390 || doc.viewports?.mobil?.height !== 844) {
    probleme.push("cases.json: Mobil-Viewport muss 390x844 sein");
  }
  if (doc.dpr !== 1) probleme.push("cases.json: dpr muss 1 sein");
  for (const schluessel of ["pixelmatchSchwelle", "diffSchwelle"]) {
    const wert = doc[schluessel];
    if (typeof wert !== "number" || !Number.isFinite(wert) || !(wert > 0 && wert < 1)) {
      probleme.push(`cases.json: ${schluessel} muss eine endliche Zahl zwischen 0 und 1 sein`);
    }
  }
  const cases = Array.isArray(doc.cases) ? doc.cases : [];
  if (cases.length < minCases || cases.length > maxCases) {
    probleme.push(`cases.json: Allowlist muss ${minCases}–${maxCases} Cases haben, gefunden: ${cases.length}`);
  }
  const ids = new Set();
  for (const fall of cases) {
    const wo = `Case ${fall?.id ?? "(ohne id)"}`;
    if (!fall || typeof fall !== "object") { probleme.push(`${wo}: kein Objekt`); continue; }
    if (!idMuster.test(fall.id || "")) probleme.push(`${wo}: ungueltige id`);
    if (ids.has(fall.id)) probleme.push(`${wo}: doppelte id`);
    ids.add(fall.id);
    if (!storyIdMuster.test(fall.storyId || "")) probleme.push(`${wo}: ungueltige storyId`);
    if (!doc.viewports?.[fall.viewport]) probleme.push(`${wo}: unbekannter Viewport ${fall.viewport}`);
    if (typeof fall.selector !== "string" || fall.selector.trim() === "") probleme.push(`${wo}: Selektor fehlt`);
    if (!["light", "dark"].includes(fall.theme)) probleme.push(`${wo}: theme muss light|dark sein`);
    if (fall.args !== undefined && (typeof fall.args !== "object" || fall.args === null || Array.isArray(fall.args))) {
      probleme.push(`${wo}: args muss ein Objekt sein`);
    }
    if (fall.args?.theme !== undefined && fall.args.theme !== fall.theme) {
      probleme.push(`${wo}: args.theme (${fall.args.theme}) widerspricht theme (${fall.theme})`);
    }
    if (fall.fokus !== undefined && typeof fall.fokus !== "boolean") probleme.push(`${wo}: fokus muss boolean sein`);
  }
  return probleme;
}

// parseArgumente validiert die Runner-Argumente streng und browserfrei.
// Erlaubt sind ausschließlich `--only <id>` und `--only=<id>` (wiederholbar).
// Jedes unbekannte Token, fehlende Werte und unbekannte Case-IDs werden als
// Problem gemeldet; der Aufrufer bricht damit VOR dem Browserstart mit
// Exit 2 ab. Update- oder Env-Change-Flags existieren nicht mehr — sie
// fallen als unbekannte Token auf.
export function parseArgumente(argv, caseIds) {
  const probleme = [];
  const only = [];
  const bekannte = new Set(caseIds);
  for (let i = 0; i < argv.length; i += 1) {
    const token = argv[i];
    if (token === "--only") {
      const wert = argv[i + 1];
      if (wert === undefined || wert.startsWith("--")) {
        probleme.push("--only ohne Wert");
        continue;
      }
      i += 1;
      if (!bekannte.has(wert)) probleme.push(`--only ${wert}: unbekannter Case`);
      else only.push(wert);
    } else if (token.startsWith("--only=")) {
      const wert = token.slice("--only=".length);
      if (wert === "") probleme.push("--only= ohne Wert");
      else if (!bekannte.has(wert)) probleme.push(`--only ${wert}: unbekannter Case`);
      else only.push(wert);
    } else {
      probleme.push(`Unbekanntes Argument: ${token}`);
    }
  }
  return { only, probleme };
}

// validateManifest gleicht das Manifest gegen die Case-Definition ab
// (Drift-Schutz) und prüft die Pflichtfelder je Eintrag. Mit
// { teilmanifest: true } fehlen Cases ohne Eintrag nicht als Fehler —
// das gilt nur für Kandidaten-Manifeste aus einem --only-Lauf; das
// committete Baseline-Manifest wird immer vollständig geprüft.
export function validateManifest(manifest, casesDoc, { teilmanifest = false } = {}) {
  const probleme = [];
  if (!manifest || typeof manifest !== "object") return ["manifest.json fehlt oder ist kein Objekt"];
  if (manifest.version !== 1) probleme.push(`manifest.json: unbekannte Version ${manifest.version}`);
  const referenz = manifest.referenzumgebung;
  if (!referenz || typeof referenz !== "object") {
    probleme.push("manifest.json: referenzumgebung fehlt");
  } else {
    for (const feld of ["os", "arch", "chromium", "chromedriver"]) {
      if (typeof referenz[feld] !== "string" || referenz[feld] === "") probleme.push(`manifest.json: referenzumgebung.${feld} fehlt`);
    }
    if (referenz.dpr !== 1) probleme.push("manifest.json: referenzumgebung.dpr muss 1 sein");
  }
  const eintraege = manifest.cases && typeof manifest.cases === "object" ? manifest.cases : {};
  const fallById = new Map((casesDoc.cases || []).map(fall => [fall.id, fall]));
  for (const id of Object.keys(eintraege)) {
    if (!fallById.has(id)) probleme.push(`manifest.json: Eintrag ${id} hat keinen Case in cases.json`);
  }
  // Dateinamen müssen über alle Manifest-Einträge eindeutig sein.
  const dateiVon = new Map();
  for (const [id, eintrag] of Object.entries(eintraege)) {
    if (typeof eintrag?.datei !== "string") continue;
    if (dateiVon.has(eintrag.datei)) {
      probleme.push(`manifest.json: Dateiname ${eintrag.datei} ist nicht eindeutig (${dateiVon.get(eintrag.datei)} und ${id})`);
    } else {
      dateiVon.set(eintrag.datei, id);
    }
  }
  for (const fall of casesDoc.cases || []) {
    const eintrag = eintraege[fall.id];
    const wo = `Manifest ${fall.id}`;
    if (!eintrag) {
      if (!teilmanifest) probleme.push(`${wo}: fehlt`);
      continue;
    }
    if (eintrag.storyId !== fall.storyId) probleme.push(`${wo}: storyId weicht von cases.json ab`);
    if (JSON.stringify(eintrag.args ?? {}) !== JSON.stringify(fall.args ?? {})) probleme.push(`${wo}: args weichen von cases.json ab`);
    if (eintrag.theme !== fall.theme) probleme.push(`${wo}: theme weicht von cases.json ab`);
    if (eintrag.selector !== fall.selector) probleme.push(`${wo}: Selektor weicht von cases.json ab`);
    const vp = casesDoc.viewports[fall.viewport];
    if (eintrag.viewport?.name !== fall.viewport) {
      probleme.push(`${wo}: viewport.name (${JSON.stringify(eintrag.viewport?.name)}) weicht von cases.json ab (${fall.viewport})`);
    }
    if (eintrag.viewport?.width !== vp?.width || eintrag.viewport?.height !== vp?.height) {
      probleme.push(`${wo}: Viewport weicht von cases.json ab`);
    }
    // Der Dateiname ist exakt an die Case-ID gebunden; damit sind
    // kleingeschriebene .png-Namen und die Zuordnung Datei↔Case fix.
    if (eintrag.datei !== `${fall.id}.png`) {
      probleme.push(`${wo}: datei muss exakt ${fall.id}.png sein (gefunden: ${JSON.stringify(eintrag.datei)})`);
    }
    if (!shaMuster.test(eintrag.sha256 || "")) probleme.push(`${wo}: sha256 fehlt oder ist ungueltig`);
    // Schwellen fail-closed: endliche Werte im Intervall (0,1) UND exakt
    // gleich den Werten aus cases.json. Manipulierte Manifest-Schwellen
    // (z.B. diffSchwelle: 1) werden so abgelehnt statt still akzeptiert.
    for (const schluessel of ["diffSchwelle", "pixelmatchSchwelle"]) {
      const wert = eintrag[schluessel];
      if (typeof wert !== "number" || !Number.isFinite(wert) || !(wert > 0 && wert < 1)) {
        probleme.push(`${wo}: ${schluessel} muss eine endliche Zahl zwischen 0 und 1 sein`);
      } else if (wert !== casesDoc[schluessel]) {
        probleme.push(`${wo}: ${schluessel} weicht von cases.json ab (${wert} statt ${casesDoc[schluessel]})`);
      }
    }
    if (eintrag.dpr !== 1) probleme.push(`${wo}: dpr muss 1 sein`);
    const umgebung = eintrag.umgebung;
    if (!umgebung || typeof umgebung !== "object") {
      probleme.push(`${wo}: umgebung fehlt`);
    } else {
      for (const feld of ["os", "arch", "chromium", "chromedriver"]) {
        if (typeof umgebung[feld] !== "string" || umgebung[feld] === "") probleme.push(`${wo}: umgebung.${feld} fehlt`);
      }
      if (umgebung.dpr !== 1) probleme.push(`${wo}: umgebung.dpr muss 1 sein`);
      // Kein Mischmanifest: Jede per-Case-Umgebung muss exakt der globalen
      // Referenzumgebung entsprechen (OS, Arch, Chromium, ChromeDriver, DPR).
      if (referenz && typeof referenz === "object") {
        for (const feld of ["os", "arch", "chromium", "chromedriver", "dpr"]) {
          if (umgebung[feld] !== undefined && umgebung[feld] !== referenz[feld]) {
            probleme.push(`${wo}: umgebung.${feld} weicht von referenzumgebung ab (Mischmanifest)`);
          }
        }
      }
    }
  }
  return probleme;
}

// pngProbleme prüft den Baseline-Bestand strikt flach und mengengleich:
// Erlaubt sind ausschließlich `manifest.json` plus genau die im Manifest
// referenzierten kleingeschriebenen `.png`-Dateien, jede mit passendem
// SHA-256. Jeder andere Verzeichniseintrag — Unterordner, `extra.PNG`,
// nicht referenzierte oder zusätzliche Dateien — ist ein Fehler. Läuft
// bewusst ohne Browser (npm test). Das Verzeichnis ist parametrierbar,
// damit Unit-Tests gegen temporäre Bestände prüfen können; es muss mit
// "/" enden. Niemals schreibend: diese Funktion liest nur.
export function pngProbleme(manifest, verzeichnis = baselinesVerzeichnis) {
  const probleme = [];
  let eintraege;
  try {
    eintraege = readdirSync(verzeichnis, { withFileTypes: true });
  } catch {
    return [`Baseline-Verzeichnis fehlt oder ist unlesbar: ${verzeichnis}`];
  }
  const bestand = new Map();
  for (const eintrag of eintraege) bestand.set(eintrag.name, eintrag.isDirectory());

  const referenziert = new Map();
  for (const [id, eintrag] of Object.entries(manifest?.cases ?? {})) {
    const datei = eintrag?.datei;
    if (typeof datei !== "string" || !dateiMuster.test(datei)) {
      probleme.push(`${id}: ungueltiger Dateiname im Manifest: ${JSON.stringify(datei)}`);
      continue;
    }
    if (referenziert.has(datei)) {
      probleme.push(`${id}: Dateiname ${datei} ist nicht eindeutig (auch bei ${referenziert.get(datei)})`);
      continue;
    }
    referenziert.set(datei, id);
    if (!bestand.has(datei)) {
      probleme.push(`${id}: Baseline-Datei fehlt: ${datei}`);
      continue;
    }
    if (bestand.get(datei)) {
      probleme.push(`${id}: ${datei} ist ein Verzeichnis, keine Datei`);
      continue;
    }
    if (sha256(readFileSync(`${verzeichnis}${datei}`)) !== eintrag.sha256) {
      probleme.push(`${id}: SHA-256 von ${datei} passt nicht zum Manifest`);
    }
  }
  for (const [name, istVerzeichnis] of bestand) {
    if (istVerzeichnis) {
      probleme.push(`Baseline-Verzeichnis muss flach sein: Unterordner ${name}/ ist nicht erlaubt`);
    } else if (name !== "manifest.json" && !referenziert.has(name)) {
      probleme.push(`Unerwarteter Eintrag im Baseline-Verzeichnis: ${name} (erlaubt sind nur manifest.json und referenzierte kleingeschriebene .png-Dateien)`);
    }
  }
  return probleme;
}

// vergleich vergleicht zwei PNG-Puffer. Rückgabe: ok (Ratio innerhalb der
// Schwelle), diffPixel, ratio, Abmessungen und ein Diff-PNG. Abweichende
// Abmessungen sind ein eigener Befund (grund: "abmessungen").
// pixelmatch zählt anti-aliaste Pixel mit der Default-Option nicht als
// Diff; die Farb-distance-Schwelle steht in pixelmatchSchwelle.
export function vergleich(actual, erwartet, { pixelmatchSchwelle = 0.1, diffSchwelle = 0.001 } = {}) {
  const a = PNG.sync.read(actual);
  const e = PNG.sync.read(erwartet);
  if (a.width !== e.width || a.height !== e.height) {
    return {
      ok: false,
      grund: "abmessungen",
      actual: { breite: a.width, hoehe: a.height },
      erwartet: { breite: e.width, hoehe: e.height },
    };
  }
  const diff = new PNG({ width: a.width, height: a.height });
  const diffPixel = pixelmatch(a.data, e.data, diff.data, a.width, a.height, { threshold: pixelmatchSchwelle });
  const ratio = diffPixel / (a.width * a.height);
  return {
    ok: ratio <= diffSchwelle,
    diffPixel,
    ratio,
    breite: a.width,
    hoehe: a.height,
    diffPng: PNG.sync.write(diff),
  };
}

// umgebungGleich vergleicht die aktuelle Host-Umgebung mit der im Manifest
// festgehaltenen Referenz. Nur bei Gleichheit ist ein Pixel-Diff ein
// harter Fehler; abweichende Hosts erzeugen Diagnose-Reports.
export function umgebungGleich(referenz, aktuell) {
  if (!referenz || !aktuell) return false;
  return ["os", "arch", "chromium", "chromedriver", "dpr"].every(feld => referenz[feld] === aktuell[feld]);
}

// fallStatus entscheidet browserfrei den Status eines Cases. Technische
// Fehler (Aufnahme abgebrochen, z.B. Fonts oder Selektor) sind immer ein
// Fehler — auch auf Diagnose-Hosts. Erkannt wird jeder Wert außer null
// und undefined, also auch leere Strings oder 0. Pixel-Abweichungen sind
// nur auf der Referenzumgebung ein Gate, sonst reine Diagnose.
export function fallStatus({ pixelProblem = false, technischerFehler = null }, referenzModus) {
  if (technischerFehler !== null && technischerFehler !== undefined) return "fehler";
  if (!pixelProblem) return "ok";
  return referenzModus ? "fehler" : "diagnose";
}

// exitEntscheidung aggregiert die Case-Status fail-closed zur
// Exit-Entscheidung: Jeder Status außer "ok" und "diagnose" — also auch
// unbekannte oder fehlende Status — erzwingt Exit 1; reine
// Diagnose-Ergebnisse niemals.
export function exitEntscheidung(ergebnisse) {
  const fehler = ergebnisse
    .filter(ergebnis => ergebnis.status !== "ok" && ergebnis.status !== "diagnose")
    .map(ergebnis => ergebnis.id);
  return { fehler, exitCode: fehler.length > 0 ? 1 : 0 };
}

// storyUrl baut die iframe-URL eines Cases (Storybook-Args-Syntax
// args=key:value;key:value). Werte werden kodiert, Schlüssel nicht.
export function storyUrl(fall) {
  const args = Object.entries(fall.args ?? {})
    .map(([schluessel, wert]) => `${schluessel}:${encodeURIComponent(String(wert))}`)
    .join(";");
  return `iframe.html?id=${encodeURIComponent(fall.storyId)}&viewMode=story${args ? `&args=${args}` : ""}`;
}

function escapeHtml(wert) {
  return String(wert).replace(/[&<>"']/g, zeichen => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  })[zeichen]);
}

// htmlReport baut den selbstenthaltenen HTML-Bericht aus den
// Einzelergebnissen. Bildpfade sind relativ zum Ausgabeverzeichnis.
export function htmlReport(ergebnisse, meta) {
  const zeilen = ergebnisse.map(ergebnis => {
    const farbe = ergebnis.status === "ok" ? "#1a7f37" : ergebnis.status === "diagnose" ? "#9a6700" : "#cf222e";
    const details = ergebnis.grund === "abmessungen"
      ? `Abmessungen: actual ${ergebnis.actual.breite}x${ergebnis.actual.hoehe}, Baseline ${ergebnis.erwartet.breite}x${ergebnis.erwartet.hoehe}`
      : `Diff: ${ergebnis.diffPixel ?? 0} Pixel (${((ergebnis.ratio ?? 0) * 100).toFixed(4)} %), Schwelle ${(ergebnis.diffSchwelle * 100).toFixed(3)} %`;
    const bilder = [
      ergebnis.actualDatei ? `<a href="${escapeHtml(ergebnis.actualDatei)}"><img src="${escapeHtml(ergebnis.actualDatei)}" alt="actual" loading="lazy" style="max-width:320px;vertical-align:top"></a>` : "",
      ergebnis.diffDatei ? `<a href="${escapeHtml(ergebnis.diffDatei)}"><img src="${escapeHtml(ergebnis.diffDatei)}" alt="diff" loading="lazy" style="max-width:320px;vertical-align:top"></a>` : "",
    ].join(" ");
    return `<tr>
      <td>${escapeHtml(ergebnis.id)}</td>
      <td>${escapeHtml(ergebnis.storyId)}</td>
      <td>${escapeHtml(ergebnis.viewport)}</td>
      <td>${escapeHtml(ergebnis.theme)}</td>
      <td style="color:${farbe};font-weight:bold">${escapeHtml(ergebnis.status)}</td>
      <td>${escapeHtml(details)}${ergebnis.hinweis ? `<br>${escapeHtml(ergebnis.hinweis)}` : ""}</td>
      <td>${bilder}</td>
    </tr>`;
  }).join("\n");
  return `<!doctype html>
<html lang="de"><head><meta charset="utf-8"><title>Visual-Regression ${escapeHtml(meta.modus)}</title>
<style>body{font-family:sans-serif;margin:24px}table{border-collapse:collapse;width:100%}td,th{border:1px solid #ccc;padding:6px;text-align:left;vertical-align:top}img{max-height:240px}</style>
</head><body>
<h1>Visual-Regression: ${escapeHtml(meta.modus)}</h1>
<p>Modus: <strong>${escapeHtml(meta.modus)}</strong> · Umgebung entspricht Referenz: <strong>${meta.referenzModus ? "ja" : "nein (nur Diagnose)"}</strong><br>
Chromium ${escapeHtml(meta.umgebung.chromium)} · ChromeDriver ${escapeHtml(meta.umgebung.chromedriver)} · ${escapeHtml(meta.umgebung.os)} (${escapeHtml(meta.umgebung.arch)}) · DPR ${meta.umgebung.dpr}<br>
Cases: ${ergebnisse.length} · fehlgeschlagen: ${ergebnisse.filter(e => e.status !== "ok" && e.status !== "diagnose").length} · Diagnose: ${ergebnisse.filter(e => e.status === "diagnose").length}</p>
<p>Ein grüner Pixelvergleich beweist nur die Übereinstimmung mit der committeten Storybook-Baseline, nicht Penpot- oder Go-Parität.</p>
<table><thead><tr><th>Case</th><th>Story</th><th>Viewport</th><th>Theme</th><th>Status</th><th>Details</th><th>Actual / Diff</th></tr></thead>
<tbody>
${zeilen}
</tbody></table>
</body></html>`;
}
