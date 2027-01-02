import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import test from "node:test";
import { PNG } from "pngjs";
import {
  baselinesVerzeichnis,
  htmlReport,
  loadCases,
  loadManifest,
  maxCases,
  minCases,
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
// Screenshot-Checks bleiben Host-Commands (npm run test:visual).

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
  assert.ok(manifest, "manifest.json fehlt: einmal ausdrücklich npm run update:visual ausführen");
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
