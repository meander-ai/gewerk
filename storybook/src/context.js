// Gemeinsame Helfer und Prototyp-Hüllen für die Kontext-/Mobil-Stories.
//
// Das Komponentenkmarkup kommt aus den generierten Fixtures
// (go run ./cmd/fixtures) aus den geteilten Go-Partials
// (internal/ui/components.html, chrome.html, kontext.html, kontextshell.html,
// kontextstates.html); diese Datei baut kein Komponentenmarkup mehr in
// JavaScript nach. Was hier bleibt, sind Scope-Helfer, die Interaktions-
// Bindung (bindKbInteractive — Verhalten, kein Markup) und die Prototyp-
// Hüllen ohne eigenes Partial: Device-Rahmen und mobile Titelzeile,
// KB-Überschrift mit Zählern, Takeover-Knopf mit Panel (data-action-Haken)
// und die Fußnote der TakeoverModeMatrix (Storybook-only, kein 1:1-
// Produktionsblock). Empty, Fehlerhülle, Listen-Köpfe und Fußnoten rendern
// seit Paket D2 aus den D1-Fixtures (kontextstates.html).
import { fixtureHtml } from "./fixtures.js";

export function escapeHtml(value) {
  return String(value).replace(/[&<>"']/g, character => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;",
  })[character]);
}

export const taskFixture = {
  id: "104",
  title: "OAuth Refresh",
  role: "dev",
  state: "backlog",
};

// Beispieldatensatz des Kontext-Testprojekts 104/dev/backlog. Die Listen-
// Köpfe rendern seit D2 aus den Fixtures list-heading-messages/-blocks; der
// Datensatz bleibt als rechnerische Gegenprobe gegen die Fixture-Daten
// gepinnt (context.test.js „Task- und Token-Fixtures bleiben rechnerisch
// konsistent“).
export const metricsFixture = {
  total: "~44",
  stable: "~23",
  messages: 4,
};

export function scope(content, { theme = "dark", mobile = false, className = "" } = {}) {
  const root = document.createElement("div");
  root.className = `story-scope pilot ${className}`.trim();
  root.dataset.storybookTheme = theme;
  // mobile steuert nur den Darstellungs-Scope data-mobile, niemals
  // produktive Klassen; ein String setzt den Scope-Wert direkt.
  if (mobile) root.dataset.mobile = typeof mobile === "string" ? mobile : "context";
  root.innerHTML = content;
  return root;
}

export function themeMatrix(render, { mobile = false, className = "" } = {}) {
  const matrix = document.createElement("div");
  matrix.className = "story-matrix";
  for (const theme of ["light", "dark"]) {
    const cell = document.createElement("section");
    cell.className = "story-matrix-cell";
    const label = document.createElement("h2");
    label.textContent = theme === "light" ? "Light" : "Dark";
    cell.append(label, scope(render(theme), { theme, mobile, className }));
    matrix.append(cell);
  }
  return matrix;
}

// loadingSichtbar zeigt den Ladeindikator als State-Beispiel. Produktiv
// startet das Fixture versteckt (hidden) und wird erst vor der normalen
// Browsernavigation eingeblendet; die Story entfernt das Attribut nur für
// die Darstellung.
export function loadingSichtbar() {
  const html = fixtureHtml("loading");
  if (!html.includes(" hidden>")) throw new Error("Loading-Fixture ohne hidden-Attribut");
  return html.replace(" hidden>", ">");
}

// empty rendert seit Paket D2 das generierte Fixture kb-empty (Partial
// ctxKbEmpty in internal/ui/kontextstates.html) statt einer eigenen
// Markup-Kopie; der KB-Leerzustand hat wie vereinbart keine produktive
// Designänderung bekommen. Die strukturelle Gegenprobe steht in
// context.test.js.
export function empty() {
  return fixtureHtml("kb-empty");
}

// errorState rendert seit Paket D2 die Hülle aus dem generierten Fixture
// state-error (Partial ctxStateError in kontextstates.html) mit dem
// bestehenden error-actions-Fixture: der produktive Retry-Link statt eines
// funktionslosen Buttons. Das state-error-Fixture trägt eine feste Beispiel-
// Meldung inkl. Retry-URL (Rolle „gibtsnicht“); für variable Meldungen wird
// die Hülle parametrisiert — die Beispiel-Meldung wird durch die übergebene
// Meldung ersetzt, der Beispiel-Aktionsblock durch das error-actions-Fixture
// (Retry-Link der Rolle dev, wie bisher). Die Ersetzung ist gegen das
// Fixture abgesichert und wirft, wenn die Platzhalter fehlen.
export function errorState(message) {
  const huelle = fixtureHtml("state-error");
  const mitMeldung = huelle.replace(/<p>[\s\S]*?<\/p>/, () => `<p>${escapeHtml(message)}</p>`);
  if (mitMeldung === huelle) throw new Error("state-error-Fixture: Beispiel-Meldung nicht gefunden");
  const fertig = mitMeldung.replace(/<div class="ctx-error-actions">[\s\S]*?<\/div>/, () => fixtureHtml("error-actions"));
  if (fertig === mitMeldung) throw new Error("state-error-Fixture: Beispiel-Aktionsblock nicht gefunden");
  return fertig;
}

// bindKbInteractive spiegelt das produktive Takeover-Skript aus kontext.html:
// data-yaml (dataset.yaml) ist der kanonische Übernahmeswert, nur Karten mit
// .ctx-kb-input zählen (Already-Karten dürfen nicht scheitern), der
// Initialzustand ist leer, der Button disabled und das Panel versteckt.
export function bindKbInteractive(root) {
  const button = root.querySelector('[data-action="takeover"]');
  const panel = root.querySelector("[data-takeover-panel]");
  if (!button || !panel) return;
  const cards = [...root.querySelectorAll("[data-kb-card]")].filter(card => card.querySelector(".ctx-kb-input"));
  const codes = [...root.querySelectorAll("[data-takeover-code]")];
  const update = () => {
    const selected = cards.filter(card => card.querySelector(".ctx-kb-input").checked);
    button.textContent = `Vorschau vorbereiten (${selected.length})`;
    button.disabled = selected.length === 0;
    cards.forEach(card => card.classList.toggle("selected", card.querySelector(".ctx-kb-input").checked));
    codes.forEach(code => {
      if (code.dataset.mode === "create") {
        code.textContent = selected.length
          ? "kb:\n" + selected.map(card => `  - ${card.dataset.yaml}`).join("\n")
          : "kb: []";
      } else {
        code.textContent = selected.length
          ? "Neue Pfade (nicht automatisch geschrieben):\n" + selected.map(card => `- ${card.dataset.yaml}`).join("\n")
          : "Keine neuen Pfade ausgewählt.";
      }
    });
  };
  cards.forEach(card => card.querySelector(".ctx-kb-input").addEventListener("change", update));
  button.addEventListener("click", () => {
    panel.hidden = false;
    panel.scrollIntoView({ block: "start" });
  });
  const back = root.querySelector('[data-action="back"]');
  if (back) back.addEventListener("click", () => {
    panel.hidden = true;
    button.focus();
  });
  update();
}

// kbInteractive ist die Interaktions-Hülle mit genau einem Modus (create) und
// produktivem Leerstart: ungecheckt, Button disabled, Panel hidden, Code leer.
// Karten, Takeover und die Modus-Fußnote kommen aus generierten Fixtures
// (takeover-mode-note-create aus ctxTakeoverModeNote); der Button mit
// data-action bleibt wie in der Produktion außerhalb der Partial-Parität.
// bindKbInteractive bleibt die Verhaltens-Bindung (mittelfristig durch ein
// geteiltes Skript zu ersetzen, siehe coverage.md).
export function kbInteractive() {
  return `<div class="ctx-interactive" data-kontext-root>
    <div class="ctx-stack">${fixtureHtml("kb-vorschlag")}${fixtureHtml("kb-vorschlag-sonderzeichen")}${fixtureHtml("kb-already")}</div>
    <button class="button primary ctx-takeover-button" type="button" data-action="takeover" disabled>Vorschau vorbereiten (0)</button>
    <section class="ctx-interactive-panel" data-takeover-panel hidden>
      <button class="button secondary" type="button" data-action="back">Zurück</button>
      <div class="ctx-takeover-grid ctx-single">${fixtureHtml("takeover-create-initial")}</div>
      ${fixtureHtml("takeover-mode-note-create")}
    </section>
  </div>`;
}

// desktopPrototype ist eine Prototyp-Hülle, die generierte Fixtures
// kombiniert. Header, Controls und Tabs kommen aus den geteilten Partialen
// in internal/ui/kontextshell.html (Fixtures kontext-shell-header und
// kontext-shell-tabs); Listen-Kopf und Fußnoten seit Paket D2 aus den
// D1-Fixtures (list-heading-messages, exchange-footnote,
// takeover-readonly-note). Bewusst inline bleiben die KB-Überschrift mit
// ihren Zählern und der Takeover-Knopf (kein Fixture vorhanden, siehe
// coverage.md). In JavaScript steht kein Komponentenmarkup mehr. Die
// KB-Karten starten wie in der Produktion ungecheckt (Initial-Fixtures); der
// Selected-Beispielstate bleibt allein der ausdrücklich benannten
// SelectedBeispiel-Story vorbehalten, damit Hülle und disabled Button
// „Vorschau vorbereiten (0)“ zusammenpassen.
export function desktopPrototype() {
  return `<div class="ctx-desktop">
    ${fixtureHtml("kontext-shell-header")}
    ${fixtureHtml("kontext-shell-tabs")}
    <div class="ctx-desktop-grid">
      <div class="ctx-stack">
        ${fixtureHtml("summary-messages")}
        ${fixtureHtml("list-heading-messages")}
        <div class="ctx-stack">
          ${fixtureHtml("message-rolle")}
          ${fixtureHtml("message-system")}
          ${fixtureHtml("message-user")}
          ${fixtureHtml("message-auftrag")}
        </div>
        ${fixtureHtml("exchange-footnote")}
      </div>
      <aside class="ctx-stack">
        <div class="ctx-section-heading"><div><h2>KB-Vorschläge</h2><p>2 neu · 1 bereits im Kontext</p></div></div>
        ${fixtureHtml("kb-vorschlag")}
        ${fixtureHtml("kb-vorschlag-zweit")}
        ${fixtureHtml("kb-already")}
        <button class="button primary ctx-takeover-button" type="button" disabled>Vorschau vorbereiten (0)</button>
        ${fixtureHtml("takeover-readonly-note")}
      </aside>
    </div>
  </div>`;
}

// mobilePrototype kombiniert die generierten Chrome-/Kontext-Fixtures in der
// Device-Hülle. Kopf und Navigation kommen aus den produktiven Partialen:
// Im Kontext ist „Aufgaben“ aktiv (aria-current), nicht Board. Der Message-
// Listen-Kopf kommt seit Paket D2 aus dem Fixture list-heading-messages und
// zeigt damit wie produktiv „4 EINTRÄGE“ — bewusste Angleichung an die
// Produktion (vorher stand mobil nur die Zahl ohne „EINTRÄGE“); kein Test-Pin
// und keine visuelle Baseline betrafen die Abweichung. Bewusst inline bleiben:
// die mobile Titelzeile, der Device-Rahmen und die KB-Überschrift (kein
// Fixture vorhanden).
export function mobilePrototype() {
  return `<div class="ctx-device">
    ${fixtureHtml("mobile-kopf-kontext")}
    <main class="ctx-mobile-content">
      <div class="ctx-mobile-title-row"><div><h1>#${taskFixture.id} · ${taskFixture.title}</h1><p>Kontext · Spalte ${taskFixture.state}</p></div><button class="button primary ctx-desktop-link" type="button">Desktop</button></div>
      ${fixtureHtml("summary-messages")}
      ${fixtureHtml("list-heading-messages")}
      <div class="ctx-stack">
        ${fixtureHtml("message-rolle")}
        ${fixtureHtml("message-system")}
        ${fixtureHtml("message-user")}
        ${fixtureHtml("message-auftrag")}
      </div>
      <div class="ctx-section-heading"><h2>KB-Vorschläge</h2></div>
      <div class="ctx-stack">${fixtureHtml("kb-vorschlag")}${fixtureHtml("kb-already")}</div>
    </main>
    ${fixtureHtml("navigation-aufgaben-probleme")}
  </div>`;
}

// takeoverModeMatrix ist der einzige erlaubte Modusvergleich, ausdrücklich
// als Matrix benannt. Sie zeigt Beispielstates mit den tatsächlichen
// Registry-Suggestions; die produktiven Initialstates starten leer. Die
// abschließende Fußnote bleibt bewusst inline: Sie erklärt den
// Storybook-only-Modusvergleich und hat keinen 1:1-Produktionsblock (kein
// Fixture vorhanden, siehe coverage.md).
export function takeoverModeMatrix() {
  return `<div class="ctx-takeover-prototype">
    <header class="ctx-desktop-header"><div><p class="ctx-eyebrow">AUFGABE #${taskFixture.id} / KB-ÜBERNAHME</p><h1>Verweise bewusst übernehmen</h1><p class="ctx-subtitle">Create und Append im Vergleich · keine automatische Änderung der Task-Datei</p></div></header>
    <div class="ctx-takeover-grid">
      <section><h2 class="ctx-meta ctx-info">CREATE</h2>${fixtureHtml("takeover-create-beispiel")}</section>
      <section><h2 class="ctx-meta ctx-warning">APPEND</h2>${fixtureHtml("takeover-append-beispiel")}</section>
    </div>
    <p class="ctx-footnote">Ausdrücklicher Modusvergleich mit Beispielstates; die produktiven Initialstates (CreateInitial/AppendInitial) starten leer. Diese Ansicht schreibt nicht.</p>
  </div>`;
}
