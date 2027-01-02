import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { JSDOM } from "jsdom";
import { bindKbInteractive } from "../../internal/ui/static/kb-interactive.mjs";
import { fixtureHtml } from "./fixtures.js";

// Die produktiven Inline-Skripte aus kontext.html werden wörtlich aus der
// Template-Quelle extrahiert (keine JavaScript-Kopie) und gegen aus Fixtures
// gebaute Seiten laufen gelassen — inklusive der Fehlerhülle aus dem
// error-kontext-Fixture (Partial ctxError). Seit der Migration auf das
// gemeinsame Skript steht die Takeover-Logik nicht mehr inline im Template:
// kontext.html trägt nur noch den kleinen Modul-Bootstrap; die Bindung selbst
// steht genau einmal in internal/ui/static/kb-interactive.mjs (die die
// Produktion unter /static/ ausliefert) und wird hier direkt importiert.
const kontext = readFileSync(new URL("../../internal/ui/kontext.html", import.meta.url), "utf8");
const modulQuelle = readFileSync(new URL("../../internal/ui/static/kb-interactive.mjs", import.meta.url), "utf8");
// Nur klassische Inline-Skripte (<script> ohne Attribute): das Loading-Skript.
const skripte = [...kontext.matchAll(/<script>([\s\S]*?)<\/script>/g)].map(match => match[1]);
const modulBootstraps = [...kontext.matchAll(/<script type="module">([\s\S]*?)<\/script>/g)].map(match => match[1]);

function seite(mitTakeover) {
  const takeover = mitTakeover ? `
      <button class="button primary ctx-takeover-button" type="button" data-action="takeover" disabled>Vorschau vorbereiten (0)</button>
      <section class="ctx-interactive-panel" data-takeover-panel hidden>
        <button class="button secondary" type="button" data-action="back">Zurück</button>
        <div class="ctx-takeover-grid ctx-single">${fixtureHtml("takeover-create-initial")}</div>
      </section>` : "";
  return `<!doctype html><body>
    <div class="ctx-desktop" data-kontext-root>
      <form class="ctx-controls" method="get" action="/aufgabe/104">
        <select id="ctx-role" name="role"><option>dev</option></select>
      </form>
      ${fixtureHtml("loading")}
      ${fixtureHtml("error-kontext")}
      ${takeover}
    </div>
  </body>`;
}

function ladeSeite(mitTakeover) {
  const dom = new JSDOM(seite(mitTakeover), { runScripts: "outside-only" });
  dom.window.HTMLElement.prototype.scrollIntoView = () => {};
  for (const skript of skripte) dom.window.eval(skript);
  // jsdom führt Modul-Skripte nicht aus; der Bootstrap aus kontext.html wird
  // hier nachgebildet: dieselbe importierte Funktion, gleiches Root-Lookup.
  const root = dom.window.document.querySelector("[data-kontext-root]");
  if (root) bindKbInteractive(root);
  return dom;
}

test("Kontext-Template: Loading-Skript vor dem Modul-Bootstrap, Takeover-Logik genau einmal im gemeinsamen Modul", () => {
  assert.equal(skripte.length, 1, "genau ein klassisches Inline-Skript (Loading-Bindung) erwartet");
  assert.ok(skripte[0].includes("[data-ctx-loading]"), "das Inline-Skript ist die Loading-Bindung");
  assert.equal(modulBootstraps.length, 1, "genau ein Modul-Bootstrap erwartet");
  const bootstrap = modulBootstraps[0];
  assert.ok(
    bootstrap.includes('import { bindKbInteractive } from "/static/kb-interactive.mjs"'),
    "Bootstrap lädt das gemeinsame Modul aus /static/",
  );
  assert.ok(bootstrap.includes("bindKbInteractive(root)"), "Bootstrap ruft die Bindung am Root auf");
  // Reihenfolge wie bisher: Die Loading-Bindung steht vor der Takeover-
  // Initialisierung und ist von deren frühem Return unabhängig.
  const loadingAt = kontext.indexOf("<script>");
  const bootstrapAt = kontext.indexOf('<script type="module">');
  assert.ok(loadingAt >= 0 && bootstrapAt > loadingAt, "Loading-Skript steht vor dem Modul-Bootstrap");
  // Die alte Inline-IIFE ist ersetzt; die Logik steht nur noch im Modul.
  assert.ok(!kontext.includes("Vorschau vorbereiten (${"), "alte Takeover-IIFE ist noch inline im Template");
  for (const marker of [
    "export function bindKbInteractive",
    '[data-action="takeover"]',
    "[data-takeover-panel]",
    ".ctx-kb-input",
    "dataset.yaml",
    "scrollIntoView",
  ]) {
    assert.ok(modulQuelle.includes(marker), `gemeinsames Modul fehlt ${marker}`);
  }
});

test("Loading-Bindung: GET-Formular, select-change, Retry-Link und pageshow", () => {
  const { window } = ladeSeite(true);
  const root = window.document.querySelector("[data-kontext-root]");
  const indicator = root.querySelector("[data-ctx-loading]");
  assert.equal(indicator.hidden, true);
  assert.equal(root.hasAttribute("aria-busy"), false);

  // GET-Formular absenden.
  root.querySelector("form").dispatchEvent(new window.Event("submit"));
  assert.equal(indicator.hidden, false);
  assert.equal(root.getAttribute("aria-busy"), "true");

  // pageshow stellt den Ausgangszustand wieder her (auch aus dem bfcache).
  window.dispatchEvent(new window.Event("pageshow"));
  assert.equal(indicator.hidden, true);
  assert.equal(root.hasAttribute("aria-busy"), false);

  // select-change: form.submit() aus den onchange-Handlern löst kein
  // submit-Ereignis aus, deshalb bindet change zusätzlich.
  root.querySelector("select").dispatchEvent(new window.Event("change"));
  assert.equal(indicator.hidden, false);
  assert.equal(root.getAttribute("aria-busy"), "true");

  // Retry-Link vor der normalen Browsernavigation (Primärklick, button 0).
  window.dispatchEvent(new window.Event("pageshow"));
  root.querySelector("a.ctx-retry").dispatchEvent(new window.MouseEvent("click", { button: 0 }));
  assert.equal(indicator.hidden, false);
  assert.equal(root.getAttribute("aria-busy"), "true");
  window.dispatchEvent(new window.Event("pageshow"));
  assert.equal(indicator.hidden, true);
});

test("Loading-Bindung: Retry-Link nur bei unbelegtem Primärklick ohne Modifier", () => {
  const { window } = ladeSeite(false);
  const root = window.document.querySelector("[data-kontext-root]");
  const indicator = root.querySelector("[data-ctx-loading]");
  const link = root.querySelector("a.ctx-retry");
  const klick = init => link.dispatchEvent(new window.MouseEvent("click", init));

  // Modifier-Klicks (neuer Tab/Fenster) dürfen den Indikator nicht zeigen.
  for (const init of [
    { button: 0, ctrlKey: true },
    { button: 0, metaKey: true },
    { button: 0, shiftKey: true },
    { button: 0, altKey: true },
    { button: 1 }, // Mittelklick
    { button: 2 }, // Rechtsklick
  ]) {
    klick(init);
    assert.equal(indicator.hidden, true, `Modifier ${JSON.stringify(init)} darf nicht zeigen`);
    assert.equal(root.hasAttribute("aria-busy"), false, `Modifier ${JSON.stringify(init)}`);
  }

  // Ein bereits behandeltes Ereignis (defaultPrevented) zeigt ebenfalls nicht.
  const verhindert = new window.MouseEvent("click", { button: 0, cancelable: true });
  verhindert.preventDefault();
  link.dispatchEvent(verhindert);
  assert.equal(indicator.hidden, true, "defaultPrevented darf nicht zeigen");
  assert.equal(root.hasAttribute("aria-busy"), false);

  // Der unbelegte Primärklick zeigt weiter wie bisher.
  klick({ button: 0 });
  assert.equal(indicator.hidden, false);
  assert.equal(root.getAttribute("aria-busy"), "true");
  window.dispatchEvent(new window.Event("pageshow"));
  assert.equal(indicator.hidden, true);
});

test("Loading-Bindung greift auch auf Fehlerseiten ohne Takeover-Panel", () => {
  const { window } = ladeSeite(false);
  const root = window.document.querySelector("[data-kontext-root]");
  const indicator = root.querySelector("[data-ctx-loading]");
  // Die Takeover-Bindung aus dem gemeinsamen Modul ist hier früh returned
  // (kein Button, kein Panel); die eigenständige Loading-Bindung steht davor
  // und muss trotzdem funktionieren.
  assert.equal(root.querySelector('[data-action="takeover"]'), null);
  assert.equal(indicator.hidden, true);
  root.querySelector("a.ctx-retry").dispatchEvent(new window.MouseEvent("click", { button: 0 }));
  assert.equal(indicator.hidden, false);
  assert.equal(root.getAttribute("aria-busy"), "true");
  window.dispatchEvent(new window.Event("pageshow"));
  assert.equal(indicator.hidden, true);
  assert.equal(root.hasAttribute("aria-busy"), false);
});
