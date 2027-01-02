import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { JSDOM } from "jsdom";
import { fixtureHtml } from "./fixtures.js";

// Die produktiven Inline-Skripte aus kontext.html werden wörtlich aus der
// Template-Quelle extracted (keine JavaScript-Kopie) und gegen aus Fixtures
// gebaute Seiten laufen gelassen. So ist getestet, was die Produktion
// ausliefert — einschließlich der Reihenfolge vor dem frühen Return des
// Takeover-Skripts.
const kontext = readFileSync(new URL("../../internal/ui/kontext.html", import.meta.url), "utf8");
const skripte = [...kontext.matchAll(/<script>([\s\S]*?)<\/script>/g)].map(match => match[1]);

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
      <section class="ctx-state ctx-error" role="alert">
        <h3>Kontext konnte nicht geladen werden</h3>
        <p>Die Registry meldet: Projektkonfiguration ungültig.</p>
        ${fixtureHtml("error-actions")}
      </section>
      ${takeover}
    </div>
  </body>`;
}

function ladeSeite(mitTakeover) {
  const dom = new JSDOM(seite(mitTakeover), { runScripts: "outside-only" });
  dom.window.HTMLElement.prototype.scrollIntoView = () => {};
  for (const skript of skripte) dom.window.eval(skript);
  return dom;
}

test("Kontext-Template enthält Loading- und Takeover-Skript in dieser Reihenfolge", () => {
  assert.ok(skripte.length >= 2, "mindestens zwei Inline-Skripte erwartet");
  assert.ok(skripte[0].includes("[data-ctx-loading]"), "erstes Skript ist die Loading-Bindung");
  assert.ok(skripte[1].includes('[data-action="takeover"]'), "zweites Skript ist das Takeover-Skript");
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
  // Das Takeover-Skript ist hier früh returned (kein Button, kein Panel);
  // die Loading-Bindung steht davor und muss trotzdem funktionieren.
  assert.equal(root.querySelector('[data-action="takeover"]'), null);
  assert.equal(indicator.hidden, true);
  root.querySelector("a.ctx-retry").dispatchEvent(new window.MouseEvent("click", { button: 0 }));
  assert.equal(indicator.hidden, false);
  assert.equal(root.getAttribute("aria-busy"), "true");
  window.dispatchEvent(new window.Event("pageshow"));
  assert.equal(indicator.hidden, true);
  assert.equal(root.hasAttribute("aria-busy"), false);
});
