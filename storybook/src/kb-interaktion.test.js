import assert from "node:assert/strict";
import test from "node:test";
import { JSDOM } from "jsdom";
import { bindKbInteractive } from "../../internal/ui/static/kb-interactive.mjs";
import { fixtureHtml } from "./fixtures.js";

// Integrationstests für die KB-Interaktion gegen generierte Fixtures:
// Attribut (data-yaml) → Auswahl → Code, mit Leerzeichen, #, Doppelpunkt,
// Anführungszeichen und einer Already-Karte. Getestet wird das gemeinsame
// Modul internal/ui/static/kb-interactive.mjs — dieselbe Datei, die die
// Produktion unter /static/ ausliefert und deren Bootstrap in kontext.html
// aufruft; es gibt keine Storybook-Kopie der Logik. scrollIntoView ist in
// jsdom nicht implementiert; die Bindung nutzt es nur beim Öffnen des Panels.
function dom(html) {
  const dom = new JSDOM(`<!doctype html><body>${html}</body>`);
  dom.window.HTMLElement.prototype.scrollIntoView = () => {};
  return dom;
}

function interaktionsRoot(mode) {
  // Der vollständige Bedienblock kommt bytegleich aus den generierten
  // Controls-Fixtures des geteilten Go-Partials ctxTakeoverControls — keine
  // zweite Markup-Wahrheit in JavaScript.
  const controls = mode === "append"
    ? fixtureHtml("takeover-controls-append-initial")
    : fixtureHtml("takeover-controls-create-initial");
  return `<div data-kontext-root>
    <div class="ctx-stack">${fixtureHtml("kb-vorschlag")}${fixtureHtml("kb-vorschlag-sonderzeichen")}${fixtureHtml("kb-already")}</div>
    ${controls}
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

// Fehlende Bindungsziele: Die Produktion rendert den Bootstrap auf jeder
// Kontextseite — auch auf Fehlerseiten ohne Button/Panel. Die Bindung muss
// dort früh und ohne Fehler zurückkehren (fail-closed, kein Wurf). Die
// Fehlfall-Hüllen entstehen aus dem generierten Controls-Fixture durch
// Entfernen der Ziele, nicht aus nachgebautem Button-/Panel-Markup.
test("KB-Interaktion: fehlende Bindungsziele kehren ohne Fehler früh zurück", () => {
  const controlsRoot = () => {
    const { window } = dom(`<div data-kontext-root>${fixtureHtml("takeover-controls-create-initial")}</div>`);
    return { window, root: window.document.querySelector("[data-kontext-root]") };
  };
  // Weder Button noch Panel (Fehlerseite ohne Übernahme): nur eine Karte,
  // kein Takeover-Markup — wie die produktive Fehlerseite.
  {
    const { window } = dom(`<div data-kontext-root>${fixtureHtml("kb-vorschlag")}</div>`);
    const root = window.document.querySelector("[data-kontext-root]");
    assert.doesNotThrow(() => bindKbInteractive(root));
    // Nichts wurde gebunden oder verändert.
    assert.equal(root.querySelector(".selected"), null);
  }
  // Button ohne Panel.
  {
    const { root } = controlsRoot();
    root.querySelector("[data-takeover-panel]").remove();
    const button = root.querySelector('[data-action="takeover"]');
    assert.doesNotThrow(() => bindKbInteractive(root));
    assert.equal(button.disabled, true, "ohne Panel bleibt der Button unverändert");
    assert.equal(button.textContent, "Vorschau vorbereiten (0)");
  }
  // Panel ohne Button.
  {
    const { root } = controlsRoot();
    root.querySelector('[data-action="takeover"]').remove();
    const panel = root.querySelector("[data-takeover-panel]");
    assert.doesNotThrow(() => bindKbInteractive(root));
    assert.equal(panel.hidden, true, "ohne Button bleibt das Panel versteckt");
  }
  // Button und Panel, aber keine KB-Karten und kein Zurück-Knopf:
  // Initialzustand wird gesetzt; ohne Auswahl bleibt der Button disabled —
  // ein Klick auf den deaktivierten Button öffnet das Panel nicht
  // (fail-closed: keine Vorschau ohne Auswahl).
  {
    const { root } = controlsRoot();
    root.querySelector('[data-action="back"]').remove();
    assert.doesNotThrow(() => bindKbInteractive(root));
    const button = root.querySelector('[data-action="takeover"]');
    const panel = root.querySelector("[data-takeover-panel]");
    const code = root.querySelector("[data-takeover-code]");
    assert.equal(button.disabled, true);
    assert.equal(button.textContent, "Vorschau vorbereiten (0)");
    assert.equal(code.textContent, "kb: []");
    button.click();
    assert.equal(panel.hidden, true, "deaktivierter Button öffnet das Panel nicht");
    // Ohne Zurück-Knopf darf die Bindung nicht scheitern.
    assert.equal(root.querySelector('[data-action="back"]'), null);
  }
});
