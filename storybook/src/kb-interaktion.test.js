import assert from "node:assert/strict";
import test from "node:test";
import { JSDOM } from "jsdom";
import { bindKbInteractive } from "./context.js";
import { fixtureHtml } from "./fixtures.js";

// Integrationstests für die KB-Interaktion gegen generierte Fixtures:
// Attribut (data-yaml) → Auswahl → Code, mit Leerzeichen, #, Doppelpunkt,
// Anführungszeichen und einer Already-Karte. scrollIntoView ist in jsdom
// nicht implementiert; die Bindung nutzt es nur beim Öffnen des Panels.
function dom(html) {
  const dom = new JSDOM(`<!doctype html><body>${html}</body>`);
  dom.window.HTMLElement.prototype.scrollIntoView = () => {};
  return dom;
}

function interaktionsRoot(mode) {
  const takeover = mode === "append" ? fixtureHtml("takeover-append-initial") : fixtureHtml("takeover-create-initial");
  return `<div data-kontext-root>
    <div class="ctx-stack">${fixtureHtml("kb-vorschlag")}${fixtureHtml("kb-vorschlag-sonderzeichen")}${fixtureHtml("kb-already")}</div>
    <button class="button primary ctx-takeover-button" type="button" data-action="takeover" disabled>Vorschau vorbereiten (0)</button>
    <section class="ctx-interactive-panel" data-takeover-panel hidden>
      <button class="button secondary" type="button" data-action="back">Zurück</button>
      <div class="ctx-takeover-grid ctx-single">${takeover}</div>
    </section>
  </div>`;
}

function check(window, karte) {
  const input = karte.querySelector(".ctx-kb-input");
  input.checked = true;
  input.dispatchEvent(new window.Event("change"));
}

function uncheck(window, karte) {
  const input = karte.querySelector(".ctx-kb-input");
  input.checked = false;
  input.dispatchEvent(new window.Event("change"));
}

test("KB-Interaktion: Attribut → Auswahl → Code mit Sonderzeichen und Already-Karte", () => {
  const { window } = dom(interaktionsRoot("create"));
  const root = window.document.querySelector("[data-kontext-root]");
  bindKbInteractive(root);
  const button = root.querySelector('[data-action="takeover"]');
  const panel = root.querySelector("[data-takeover-panel]");
  const code = root.querySelector("[data-takeover-code]");
  const karten = [...root.querySelectorAll("[data-kb-card]")];
  const vorschlag = karten.find(k => k.dataset.path === "docs/glossary/refresh-token.md");
  const sonder = karten.find(k => k.dataset.path.includes("foo"));
  const already = karten.find(k => k.classList.contains("ctx-already"));

  // Initialzustand wie in der Produktion: leer, disabled, Panel hidden.
  assert.equal(button.disabled, true);
  assert.equal(button.textContent, "Vorschau vorbereiten (0)");
  assert.equal(panel.hidden, true);
  assert.equal(code.textContent, "kb: []");
  assert.equal(vorschlag.classList.contains("selected"), false);
  // Die Already-Karte hat kein Eingabefeld und darf die Bindung nicht stören.
  assert.equal(already.querySelector(".ctx-kb-input"), null);

  // data-yaml ist der kanonische Übernahmeswert; der Sonderzeichen-Pfad ist
  // serverseitig quotiert (Leerzeichen, #, Doppelpunkt, Anführungszeichen).
  const yamlSonder = sonder.dataset.yaml;
  assert.ok(yamlSonder.startsWith('"'), "Sonderzeichen-Pfad muss als YAML-Scalar quotiert sein");
  assert.ok(yamlSonder.includes("#") && yamlSonder.includes(":") && yamlSonder.includes('\\"'));

  check(window, sonder);
  assert.equal(button.disabled, false);
  assert.equal(button.textContent, "Vorschau vorbereiten (1)");
  assert.equal(sonder.classList.contains("selected"), true);
  assert.equal(code.textContent, `kb:\n  - ${yamlSonder}`);
  assert.ok(!code.textContent.includes("- docs/foo # bar"), "unquotierter Pfad darf nicht erscheinen");

  check(window, vorschlag);
  assert.equal(button.textContent, "Vorschau vorbereiten (2)");
  assert.equal(code.textContent, `kb:\n  - ${vorschlag.dataset.yaml}\n  - ${yamlSonder}`);
  assert.equal(already.classList.contains("selected"), false);

  // Panel öffnen und zurück.
  button.click();
  assert.equal(panel.hidden, false);
  root.querySelector('[data-action="back"]').click();
  assert.equal(panel.hidden, true);

  // Abwahl stellt den produktiven Leerzustand wieder her.
  uncheck(window, sonder);
  uncheck(window, vorschlag);
  assert.equal(button.disabled, true);
  assert.equal(button.textContent, "Vorschau vorbereiten (0)");
  assert.equal(code.textContent, "kb: []");
  assert.equal(sonder.classList.contains("selected"), false);
});

test("KB-Interaktion im Append-Modus nutzt denselben data-yaml-Wert", () => {
  const { window } = dom(interaktionsRoot("append"));
  const root = window.document.querySelector("[data-kontext-root]");
  bindKbInteractive(root);
  const button = root.querySelector('[data-action="takeover"]');
  const code = root.querySelector("[data-takeover-code]");
  assert.equal(code.dataset.mode, "append");
  assert.equal(code.textContent, "Keine neuen Pfade ausgewählt.");
  assert.equal(button.disabled, true);

  const vorschlag = [...root.querySelectorAll("[data-kb-card]")]
    .find(k => k.dataset.path === "docs/glossary/refresh-token.md");
  check(window, vorschlag);
  assert.equal(code.textContent, `Neue Pfade (nicht automatisch geschrieben):\n- ${vorschlag.dataset.yaml}`);
  assert.equal(button.textContent, "Vorschau vorbereiten (1)");
});
