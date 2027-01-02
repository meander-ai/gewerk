import assert from "node:assert/strict";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { PNG } from "pngjs";
import {
  baselinesVerzeichnis,
  exitEntscheidung,
  fallStatus,
  htmlReport,
  loadCases,
  loadManifest,
  maxCases,
  minCases,
  parseArgumente,
  pngProbleme,
  sha256,
  storyUrl,
  storybookIndex,
  umgebungGleich,
  validateCases,
  validateManifest,
  vergleich,
} from "../visual/lib.mjs";

// Reine Unit-Tests der visuellen Regression ohne Browser: Case-/Manifest-
// Konsistenz, eindeutige IDs, vorhandene PNGs mit passendem SHA-256 und
// Negativproben für den Pixelvergleich. Laufen in `npm test` auch im
// Node-Container ohne Chromium, Go und Penpot; die eigentlichen
// Screenshot-Checks bleiben Host-Commands (npm run test:visual /
// npm run candidate:visual).

const casesDoc = loadCases();

function festesPng(breite, hoehe, fuellung) {
  const png = new PNG({ width: breite, height: hoehe });
  for (let i = 0; i < png.data.length; i += 4) {
    png.data[i] = fuellung[0];
    png.data[i + 1] = fuellung[1];
    png.data[i + 2] = fuellung[2];
    png.data[i + 3] = 255;
  }
  return png;
}

test("Visual: Cases-Allowlist ist konsistent und klein", () => {
  assert.deepEqual(validateCases(casesDoc), []);
  assert.ok(casesDoc.cases.length >= minCases && casesDoc.cases.length <= maxCases,
    `Allowlist muss ${minCases}–${maxCases} Cases haben`);
  const ids = casesDoc.cases.map(fall => fall.id);
  assert.equal(new Set(ids).size, ids.length, "Case-IDs müssen eindeutig sein");
  assert.deepEqual(casesDoc.viewports.desktop, { width: 1440, height: 1000 });
  assert.deepEqual(casesDoc.viewports.mobil, { width: 390, height: 844 });
  assert.equal(casesDoc.dpr, 1);
});

test("Visual: Case-Story-IDs existieren im Build (sobald storybook-static vorliegt)", {
  skip: !existsSync(storybookIndex) && "kein Build vorhanden (Node-Container vor npm run build)",
}, () => {
  const index = JSON.parse(readFileSync(storybookIndex, "utf8"));
  const storyIds = new Set(Object.values(index.entries).filter(e => e.type === "story").map(e => e.id));
  for (const fall of casesDoc.cases) {
    assert.ok(storyIds.has(fall.storyId), `Story ${fall.storyId} (Case ${fall.id}) fehlt im Build`);
  }
});

test("Visual: Story-URLs kodieren Args und Theme", () => {
  const mitArgs = casesDoc.cases.find(fall => fall.id === "button-focus-light");
  assert.equal(storyUrl(mitArgs), "iframe.html?id=components-button--focus&viewMode=story&args=theme:light");
  const matrix = casesDoc.cases.find(fall => fall.id === "button-matrix-dark");
  assert.equal(storyUrl(matrix), "iframe.html?id=components-button--light-dark&viewMode=story");
});

test("Visual: Manifest deckt alle Cases konsistent ab", () => {
  const manifest = loadManifest();
  assert.ok(manifest, "manifest.json fehlt: erst npm run candidate:visual ausführen und geprüfte Kandidaten manuell per Git übernehmen");
  assert.deepEqual(validateManifest(manifest, casesDoc), []);
  assert.equal(Object.keys(manifest.cases).length, casesDoc.cases.length);
  for (const feld of ["os", "arch", "chromium", "chromedriver"]) {
    assert.ok(manifest.referenzumgebung[feld], `Referenzumgebung benennt ${feld}`);
  }
  assert.equal(manifest.referenzumgebung.dpr, 1);
});

test("Visual: Baseline-PNGs sind vorhanden und SHA-256 passt zum Manifest", () => {
  const manifest = loadManifest();
  assert.ok(manifest, "manifest.json fehlt");
  assert.deepEqual(pngProbleme(manifest), []);
  for (const [id, eintrag] of Object.entries(manifest.cases)) {
    const png = readFileSync(`${baselinesVerzeichnis}${eintrag.datei}`);
    assert.equal(sha256(png), eintrag.sha256, `${id}: HashMismatch`);
    const gelesen = PNG.sync.read(png);
    assert.ok(gelesen.width > 0 && gelesen.height > 0, `${id}: leeres PNG`);
  }
});

test("Visual: Negativprobe — identische PNGs sind ok, Pixel-Diff wird sicher erkannt", () => {
  const a = PNG.sync.write(festesPng(16, 16, [255, 255, 255]));
  const gleich = vergleich(a, a, { pixelmatchSchwelle: 0.1, diffSchwelle: 0.001 });
  assert.equal(gleich.ok, true);
  assert.equal(gleich.diffPixel, 0);
  assert.equal(gleich.ratio, 0);

  const veraendert = festesPng(16, 16, [255, 255, 255]);
  // Ein 4x4-Block (16 von 256 Pixeln = 6,25 %) wird schwarz eingefärbt.
  for (let y = 0; y < 4; y += 1) {
    for (let x = 0; x < 4; x += 1) {
      const i = (y * 16 + x) * 4;
      veraendert.data[i] = 0;
      veraendert.data[i + 1] = 0;
      veraendert.data[i + 2] = 0;
    }
  }
  const diff = vergleich(PNG.sync.write(veraendert), a, { pixelmatchSchwelle: 0.1, diffSchwelle: 0.001 });
  assert.equal(diff.ok, false, "Negativprobe muss bei 6,25 % Diff fehlschlagen");
  assert.ok(diff.diffPixel >= 16, `erwartet mindestens 16 Diff-Pixel, gefunden: ${diff.diffPixel}`);
  assert.ok(diff.ratio > 0.001);
  assert.ok(diff.diffPng.length > 0, "Diff-PNG wird erzeugt");

  // Dieselbe Änderung unterhalb einer großen Schwelle bleibt ok (Schwelllogik).
  const tolerant = vergleich(PNG.sync.write(veraendert), a, { pixelmatchSchwelle: 0.1, diffSchwelle: 0.5 });
  assert.equal(tolerant.ok, true);
});

test("Visual: Negativprobe — abweichende Abmessungen werden als Befund gemeldet", () => {
  const klein = PNG.sync.write(festesPng(8, 8, [1, 2, 3]));
  const gross = PNG.sync.write(festesPng(16, 16, [1, 2, 3]));
  const erg = vergleich(klein, gross, { pixelmatchSchwelle: 0.1, diffSchwelle: 0.001 });
  assert.equal(erg.ok, false);
  assert.equal(erg.grund, "abmessungen");
  assert.deepEqual(erg.actual, { breite: 8, hoehe: 8 });
  assert.deepEqual(erg.erwartet, { breite: 16, hoehe: 16 });
});

test("Visual: Negativprobe gegen echte Baseline (nur im Speicher veraendert)", () => {
  const manifest = loadManifest();
  assert.ok(manifest, "manifest.json fehlt");
  const [id, eintrag] = Object.entries(manifest.cases)[0];
  const original = readFileSync(`${baselinesVerzeichnis}${eintrag.datei}`);
  const png = PNG.sync.read(original);
  // Rechteck in der Mitte invertieren; die committed Datei bleibt unangetastet.
  const breite = Math.max(1, Math.floor(png.width / 4));
  const hoehe = Math.max(1, Math.floor(png.height / 4));
  for (let y = 0; y < hoehe; y += 1) {
    for (let x = 0; x < breite; x += 1) {
      const i = (y * png.width + x) * 4;
      png.data[i] = 255 - png.data[i];
      png.data[i + 1] = 255 - png.data[i + 1];
      png.data[i + 2] = 255 - png.data[i + 2];
    }
  }
  const erg = vergleich(PNG.sync.write(png), original, {
    pixelmatchSchwelle: eintrag.pixelmatchSchwelle,
    diffSchwelle: eintrag.diffSchwelle,
  });
  assert.equal(erg.ok, false, `Negativprobe auf ${id} muss detected werden`);
  assert.ok(erg.diffPixel > 0);
});

test("Visual: Umgebungsvergleich unterscheidet Referenz und Abweichung", () => {
  const referenz = { os: "Beispiel-OS", arch: "x86_64", chromium: "1.2.3.4", chromedriver: "1.2.3.4", dpr: 1 };
  assert.equal(umgebungGleich(referenz, { ...referenz }), true);
  assert.equal(umgebungGleich(referenz, { ...referenz, chromium: "9.9.9.9" }), false);
  assert.equal(umgebungGleich(referenz, { ...referenz, dpr: 2 }), false);
  assert.equal(umgebungGleich(referenz, null), false);
});

test("Visual: HTML-Bericht enthält Cases, Status und Grenze", () => {
  const html = htmlReport([
    { id: "beispiel-case", storyId: "components-button--light-dark", viewport: "desktop 1440x1000", theme: "dark", status: "ok", diffPixel: 0, ratio: 0, diffSchwelle: 0.001 },
    { id: "zweiter-case", storyId: "components-feld--focus", viewport: "desktop 1440x1000", theme: "light", status: "fehler", diffPixel: 42, ratio: 0.01, diffSchwelle: 0.001 },
  ], {
    modus: "test (Referenzumgebung)",
    referenzModus: true,
    umgebung: { os: "Beispiel-OS", arch: "x86_64", chromium: "1.2.3.4", chromedriver: "1.2.3.4", dpr: 1 },
  });
  assert.match(html, /beispiel-case/);
  assert.match(html, /zweiter-case/);
  assert.match(html, /Penpot- oder Go-Parität/);
  assert.match(html, /42 Pixel/);
});

test("Visual: Manifest-Schwellen werden exakt gegen cases.json geprüft (Mutationsproben)", () => {
  const manifest = loadManifest();
  assert.ok(manifest, "manifest.json fehlt");
  assert.deepEqual(validateManifest(manifest, casesDoc), [], "Ausgangsmanifest muss valide sein");
  const mutationen = [
    ["diffSchwelle: 1", fall => { fall.diffSchwelle = 1; }],
    ["pixelmatchSchwelle: 1", fall => { fall.pixelmatchSchwelle = 1; }],
    ["diffSchwelle: 0", fall => { fall.diffSchwelle = 0; }],
    ["diffSchwelle abweichend (0.5)", fall => { fall.diffSchwelle = 0.5; }],
    ["pixelmatchSchwelle abweichend (0.2)", fall => { fall.pixelmatchSchwelle = 0.2; }],
    ["diffSchwelle: NaN", fall => { fall.diffSchwelle = Number.NaN; }],
    ["pixelmatchSchwelle: Infinity", fall => { fall.pixelmatchSchwelle = Number.POSITIVE_INFINITY; }],
    ["diffSchwelle: String", fall => { fall.diffSchwelle = "0.001"; }],
    ["pixelmatchSchwelle fehlt", fall => { delete fall.pixelmatchSchwelle; }],
  ];
  for (const [name, mutiere] of mutationen) {
    const manipuliert = JSON.parse(JSON.stringify(manifest));
    mutiere(manipuliert.cases["button-matrix-light"]);
    const probleme = validateManifest(manipuliert, casesDoc);
    assert.ok(probleme.length > 0, `Mutation "${name}" muss abgelehnt werden`);
    assert.ok(
      probleme.some(p => p.includes("button-matrix-light")),
      `Mutation "${name}" muss dem Case zugeordnet sein: ${JSON.stringify(probleme)}`,
    );
  }
});

test("Visual: Ungültige Manifeste werden abgelehnt (Mutationsproben)", () => {
  const manifest = loadManifest();
  assert.ok(manifest, "manifest.json fehlt");
  const faelle = [
    ["Case-Eintrag fehlt", m => { delete m.cases["button-matrix-light"]; }],
    ["unbekannte Version", m => { m.version = 99; }],
    ["Referenzumgebung fehlt", m => { delete m.referenzumgebung; }],
    ["sha256-Format ungültig", m => { m.cases["button-matrix-light"].sha256 = "z".repeat(64); }],
    ["StoryId weicht ab", m => { m.cases["button-matrix-light"].storyId = "components-button--playground"; }],
    // Review-Mutation: falscher Viewport-Name bei korrekten Abmessungen —
    // nur die verschärfte viewport.name-Prüfung fängt das ab.
    ["viewport.name weicht ab (Review)", m => { m.cases["button-matrix-light"].viewport.name = "mobil"; }],
    ["datei weicht von der Case-ID ab", m => { m.cases["button-matrix-light"].datei = "andere-datei.png"; }],
    // Review-Mutation: Datei und Hash zweier Cases vertauscht.
    ["vertauschte Datei/Hashes (Review)", m => {
      const a = m.cases["button-matrix-light"];
      const b = m.cases["button-matrix-dark"];
      [a.datei, b.datei] = [b.datei, a.datei];
      [a.sha256, b.sha256] = [b.sha256, a.sha256];
    }],
    ["doppelte Dateinamen", m => { m.cases["button-matrix-dark"].datei = m.cases["button-matrix-light"].datei; }],
  ];
  for (const [name, mutiere] of faelle) {
    const manipuliert = JSON.parse(JSON.stringify(manifest));
    mutiere(manipuliert);
    assert.ok(validateManifest(manipuliert, casesDoc).length > 0, `Mutation "${name}" muss abgelehnt werden`);
  }
  // Teilmanifeste (Kandidaten aus --only-Läufen) dürfen fehlende Cases
  // haben, werden aber sonst gleich streng geprüft.
  const teil = JSON.parse(JSON.stringify(manifest));
  for (const id of Object.keys(teil.cases)) {
    if (id !== "button-matrix-light") delete teil.cases[id];
  }
  assert.deepEqual(validateManifest(teil, casesDoc, { teilmanifest: true }), [], "Teilmanifest mit einem intakten Eintrag muss valide sein");
  assert.ok(validateManifest(teil, casesDoc).length > 0, "Ohne teilmanifest-Flag müssen fehlende Cases gemeldet werden");
  const teilKaputt = JSON.parse(JSON.stringify(teil));
  teilKaputt.cases["button-matrix-light"].viewport.name = "mobil";
  assert.ok(validateManifest(teilKaputt, casesDoc, { teilmanifest: true }).length > 0, "Teilmanifest mit falschem viewport.name muss abgelehnt werden");
});

test("Visual: Per-Case-Umgebung muss zur Referenz passen (kein Mischmanifest)", () => {
  const manifest = loadManifest();
  assert.ok(manifest, "manifest.json fehlt");
  const chromium = JSON.parse(JSON.stringify(manifest));
  chromium.cases["button-matrix-light"].umgebung.chromium = "999.0.0.0";
  assert.ok(
    validateManifest(chromium, casesDoc).some(p => p.includes("umgebung.chromium") && p.includes("Mischmanifest")),
    "abweichende per-Case-Chromium-Version muss als Mischmanifest gemeldet werden",
  );
  const dpr = JSON.parse(JSON.stringify(manifest));
  dpr.cases["button-matrix-light"].umgebung.dpr = 2;
  assert.ok(validateManifest(dpr, casesDoc).length > 0, "abweichende per-Case-DPR muss abgelehnt werden");
  const os = JSON.parse(JSON.stringify(manifest));
  os.cases["feld-matrix-dark"].umgebung.os = "Anderes OS";
  assert.ok(
    validateManifest(os, casesDoc).some(p => p.includes("feld-matrix-dark") && p.includes("umgebung.os")),
    "abweichende per-Case-OS muss dem Case zugeordnet gemeldet werden",
  );
});

test("Visual: Strikte Argumentprüfung — nur --only <id> und --only=<id> (browserfrei)", () => {
  const caseIds = casesDoc.cases.map(fall => fall.id);
  // Gültige Formen.
  assert.deepEqual(parseArgumente([], caseIds), { only: [], probleme: [] });
  assert.deepEqual(
    parseArgumente(["--only", "button-matrix-light"], caseIds),
    { only: ["button-matrix-light"], probleme: [] },
  );
  assert.deepEqual(
    parseArgumente(["--only=button-matrix-light"], caseIds),
    { only: ["button-matrix-light"], probleme: [] },
  );
  assert.deepEqual(
    parseArgumente(["--only", "button-matrix-light", "--only=feld-matrix-dark"], caseIds),
    { only: ["button-matrix-light", "feld-matrix-dark"], probleme: [] },
    "--only ist wiederholbar",
  );
  // Unbekannte Tokens — einschließlich der entfernten Update-/Env-Flags.
  for (const argv of [
    ["--update"],
    ["--allow-env-change"],
    ["--bogus"],
    ["-only", "button-matrix-light"],
    ["button-matrix-light"],
    ["--onlyx", "button-matrix-light"],
  ]) {
    const { probleme } = parseArgumente(argv, caseIds);
    assert.ok(probleme.length > 0, `${JSON.stringify(argv)} muss abgelehnt werden`);
  }
  // Fehlende Werte.
  assert.ok(parseArgumente(["--only"], caseIds).probleme.length > 0, "--only ohne Wert muss abgelehnt werden");
  assert.ok(parseArgumente(["--only="], caseIds).probleme.length > 0, "--only= ohne Wert muss abgelehnt werden");
  assert.ok(
    parseArgumente(["--only", "--only=button-matrix-light"], caseIds).probleme.length > 0,
    "--only gefolgt von einem weiteren Flag muss als fehlender Wert abgelehnt werden",
  );
  // Ungültige IDs.
  assert.ok(
    parseArgumente(["--only", "gibt-es-nicht"], caseIds).probleme.some(p => p.includes("gibt-es-nicht")),
    "unbekannte --only-IDs müssen abgelehnt werden",
  );
  assert.ok(parseArgumente(["--only=gibt-es-nicht"], caseIds).probleme.length > 0, "unbekannte --only=-IDs müssen abgelehnt werden");
});

test("Visual: pngProbleme prüft den Baseline-Bestand strikt flach und mengengleich (Temp-Verzeichnis)", () => {
  const tmp = mkdtempSync(join(tmpdir(), "visual-png-"));
  try {
    const png = PNG.sync.write(festesPng(4, 4, [10, 20, 30]));
    writeFileSync(join(tmp, "manifest.json"), "{}\n");
    writeFileSync(join(tmp, "a.png"), png);
    const manifest = { cases: { a: { datei: "a.png", sha256: sha256(png) } } };
    assert.deepEqual(pngProbleme(manifest, `${tmp}/`), [], "mengengleiches flaches Bestand muss sauber sein");

    // Zusätzliches kleingeschriebenes PNG ohne Manifest-Referenz ist ein Fehler.
    writeFileSync(join(tmp, "b.png"), png);
    assert.ok(
      pngProbleme(manifest, `${tmp}/`).some(p => p.includes("b.png")),
      "zusätzliches PNG muss gemeldet werden",
    );
    rmSync(join(tmp, "b.png"));

    // Uppercase-PNG ist ein Fehler (nur referenzierte kleingeschriebene .png).
    writeFileSync(join(tmp, "extra.PNG"), png);
    assert.ok(
      pngProbleme(manifest, `${tmp}/`).some(p => p.includes("extra.PNG")),
      "extra.PNG muss gemeldet werden",
    );
    rmSync(join(tmp, "extra.PNG"));

    // Beliebige andere Datei ist ein Fehler.
    writeFileSync(join(tmp, "notiz.txt"), "x");
    assert.ok(
      pngProbleme(manifest, `${tmp}/`).some(p => p.includes("notiz.txt")),
      "notiz.txt muss gemeldet werden",
    );
    rmSync(join(tmp, "notiz.txt"));

    // Unterordner ist ein Fehler — auch mit scheinbar passendem PNG-Inhalt.
    mkdirSync(join(tmp, "nested"));
    writeFileSync(join(tmp, "nested", "extra.png"), png);
    assert.ok(
      pngProbleme(manifest, `${tmp}/`).some(p => p.includes("nested")),
      "Unterordner nested/ muss gemeldet werden",
    );
    rmSync(join(tmp, "nested"), { recursive: true });

    // Fehlendes referenziertes PNG ist ein Fehler.
    rmSync(join(tmp, "a.png"));
    assert.ok(
      pngProbleme(manifest, `${tmp}/`).some(p => p.includes("a.png") && p.includes("fehlt")),
      "fehlendes PNG muss gemeldet werden",
    );

    // Hash-Mismatch ist ein Fehler.
    writeFileSync(join(tmp, "a.png"), PNG.sync.write(festesPng(4, 4, [99, 99, 99])));
    assert.ok(pngProbleme(manifest, `${tmp}/`).some(p => p.includes("SHA-256")),
      "Hash-Mismatch muss gemeldet werden");

    // Referenz auf ein Verzeichnis statt einer Datei ist ein Fehler.
    rmSync(join(tmp, "a.png"));
    mkdirSync(join(tmp, "a.png"));
    assert.ok(
      pngProbleme(manifest, `${tmp}/`).some(p => p.includes("a.png")),
      "Verzeichnis statt referenzierter Datei muss gemeldet werden",
    );
  } finally {
    rmSync(tmp, { recursive: true, force: true });
  }
});

test("Visual: Fail-closed-Gate — Status- und Exit-Entscheidung (browserfrei)", () => {
  // Pixel-Diff auf dem Referenzhost ist ein harter Fehler (Exit 1).
  assert.equal(fallStatus({ pixelProblem: true }, true), "fehler");
  assert.deepEqual(exitEntscheidung([{ id: "a", status: "fehler" }]), { fehler: ["a"], exitCode: 1 });
  // Pixel-Diff auf einem Diagnosehost ist nur Diagnose (Exit 0).
  assert.equal(fallStatus({ pixelProblem: true }, false), "diagnose");
  assert.equal(exitEntscheidung([{ id: "a", status: "diagnose" }]).exitCode, 0);
  assert.equal(exitEntscheidung([{ id: "a", status: "ok" }, { id: "b", status: "diagnose" }]).exitCode, 0);
  // Technischer Fehler bleibt auf dem Diagnosehost ein Fehler (Exit 1).
  assert.equal(fallStatus({ technischerFehler: "Timeout" }, false), "fehler");
  assert.equal(fallStatus({ technischerFehler: "Timeout" }, true), "fehler");
  assert.equal(
    exitEntscheidung([{ id: "a", status: "diagnose" }, { id: "b", status: "fehler" }]).exitCode,
    1,
    "technischer Fehler darf nicht durch Diagnose-Status verdeckt werden",
  );
  // Leere Fehlerwerte gelten als technischer Fehler (!== null/undefined).
  assert.equal(fallStatus({ technischerFehler: "" }, true), "fehler", "leerer String ist ein technischer Fehler");
  assert.equal(fallStatus({ technischerFehler: "" }, false), "fehler", "leerer String ist auch auf Diagnosehost ein Fehler");
  assert.equal(fallStatus({ technischerFehler: 0 }, false), "fehler", "0 ist ein technischer Fehler");
  assert.equal(fallStatus({ technischerFehler: null }, false), "ok", "null bedeutet kein technischer Fehler");
  assert.equal(fallStatus({ technischerFehler: undefined }, false), "ok", "undefined bedeutet kein technischer Fehler");
  // Unbekannte oder fehlende Status sind fail-closed Fehler.
  assert.deepEqual(exitEntscheidung([{ id: "a", status: "unbekannt" }]), { fehler: ["a"], exitCode: 1 });
  assert.equal(exitEntscheidung([{ id: "a", status: "" }]).exitCode, 1, "leerer Status ist ein Fehler");
  assert.equal(exitEntscheidung([{ id: "a", status: undefined }]).exitCode, 1, "undefined-Status ist ein Fehler");
  assert.equal(exitEntscheidung([{ id: "a" }]).exitCode, 1, "fehlender Status ist ein Fehler");
  // Fehlerfreier Lauf.
  assert.equal(fallStatus({ pixelProblem: false }, true), "ok");
  assert.equal(fallStatus({}, false), "ok");
  assert.deepEqual(exitEntscheidung([{ id: "a", status: "ok" }]), { fehler: [], exitCode: 0 });
  assert.deepEqual(exitEntscheidung([]), { fehler: [], exitCode: 0 });
});

test("Visual: kein impliziter Schreibzugriff auf Baselines durch npm test oder Build", () => {
  const pkg = JSON.parse(readFileSync(new URL("../package.json", import.meta.url), "utf8"));
  for (const skript of ["test", "build", "test:browser"]) {
    assert.ok(
      !/visual\/(run|candidate|runner)\.mjs|candidate:visual|test:visual/.test(pkg.scripts[skript] ?? ""),
      `Skript "${skript}" darf keine Aufnahmen erzeugen oder Baselines verändern: ${pkg.scripts[skript]}`,
    );
  }
  assert.match(pkg.scripts["test:visual"], /visual\/run\.mjs/, "test:visual muss den Test-Runner aufrufen");
  assert.match(pkg.scripts["candidate:visual"], /visual\/candidate\.mjs/, "candidate:visual muss den Kandidaten-Runner aufrufen");
  assert.equal(pkg.scripts["update:visual"], undefined, "update:visual ist entfernt");
  for (const [name, skript] of Object.entries(pkg.scripts)) {
    assert.ok(!/--update|--allow-env-change/.test(skript), `Skript "${name}" enthält entfernte Flags: ${skript}`);
  }
});
