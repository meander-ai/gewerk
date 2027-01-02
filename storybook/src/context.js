// Gemeinsame Helfer und Prototyp-Hüllen für die Kontext-/Mobil-Stories.
//
// Das Komponentenkmarkup kommt aus den generierten Fixtures
// (go run ./cmd/fixtures) aus den geteilten Go-Partials
// (internal/ui/components.html, chrome.html, kontext.html); diese Datei baut
// kein Komponentenmarkup mehr in JavaScript nach. Was hier bleibt, sind
// Scope-Helfer, Interaktions-Bindung und ausdrücklich dokumentierte
// Übergangsrenderer (Prototyp-Hüllen, Empty-Zustand).
import { fixtureHtml } from "./fixtures.js";

let serial = 0;

function nextId(prefix) {
  serial += 1;
  return `${prefix}-${serial}`;
}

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

// empty ist ein verbleibender Übergangsrenderer: Der KB-Leerzustand hat wie
// vereinbart keine produktive Designänderung bekommen; eine strukturelle
// Gegenprobe gegen kontext.html steht in context.test.js.
export function empty() {
  return `<section class="ctx-state ctx-info" role="status">
    <h3>Keine KB-Vorschläge</h3>
    <p>Kein lesbares Dokument teilt Begriffe mit Titel oder Text der Aufgabe.</p>
    <footer>Normaler Leerzustand · der Kontext bleibt sichtbar.</footer>
  </section>`;
}

// errorState kombiniert die Storybook-Hülle des Kontext-Fehlers mit dem
// generierten ctxErrorActions-Fixture: der produktive Retry-Link statt eines
// funktionslosen Buttons. Die Hülle (Überschrift, Meldungstext) bleibt ein
// dokumentierter Übergangsrenderer.
export function errorState(message) {
  return `<section class="ctx-state ctx-error" role="alert">
    <h3>Kontext konnte nicht geladen werden</h3>
    <p>${escapeHtml(message)}</p>
    ${fixtureHtml("error-actions")}
  </section>`;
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
// Karten und Takeover kommen aus generierten Fixtures; der Button mit
// data-action bleibt wie in der Produktion außerhalb der Partial-Parität.
export function kbInteractive() {
  return `<div class="ctx-interactive" data-kontext-root>
    <div class="ctx-stack">${fixtureHtml("kb-vorschlag")}${fixtureHtml("kb-vorschlag-sonderzeichen")}${fixtureHtml("kb-already")}</div>
    <button class="button primary ctx-takeover-button" type="button" data-action="takeover" disabled>Vorschau vorbereiten (0)</button>
    <section class="ctx-interactive-panel" data-takeover-panel hidden>
      <button class="button secondary" type="button" data-action="back">Zurück</button>
      <div class="ctx-takeover-grid ctx-single">${fixtureHtml("takeover-create-initial")}</div>
      <p class="ctx-footnote">Modus laut Registry: create · keine automatische Änderung der Task-Datei.</p>
    </section>
  </div>`;
}

// desktopPrototype ist eine Prototyp-Hülle, die generierte Fixtures
// kombiniert. Controls und Tabs bleiben dokumentierte Übergangsrenderer und
// bilden die produktiven GET-Formulare nicht nach. Die KB-Karten starten wie
// in der Produktion ungecheckt (Initial-Fixtures); der Selected-Beispielstate
// bleibt allein der ausdrücklich benannten SelectedBeispiel-Story
// vorbehalten, damit Hülle und disabled Button „Vorschau vorbereiten (0)“
// zusammenpassen.
export function desktopPrototype() {
  const roleId = nextId("ctx-role");
  const formatId = nextId("ctx-format");
  return `<div class="ctx-desktop">
    <header class="ctx-desktop-header">
      <div>
        <p class="ctx-eyebrow">AUFGABE / KONTEXT</p>
        <h1>#${taskFixture.id} · ${taskFixture.title}</h1>
        <p class="ctx-subtitle">Spalte ${taskFixture.state} · Rolle ${taskFixture.role} · serielle Message-Liste</p>
      </div>
      <div class="ctx-controls">
        <label class="ctx-control" for="${roleId}"><span>ROLLE</span><select id="${roleId}"><option>${taskFixture.role}</option></select></label>
        <label class="ctx-control" for="${formatId}"><span>FORMAT</span><select id="${formatId}"><option>Messages</option><option>Markdown</option></select></label>
        <button class="button primary ctx-mobile-link" type="button">Mobil</button>
      </div>
    </header>
    <nav class="ctx-tabs" aria-label="Aufgabenbereiche"><span>Verlauf</span><span>Beschreibung</span><span class="on" aria-current="page">Kontext</span></nav>
    <div class="ctx-desktop-grid">
      <div class="ctx-stack">
        ${fixtureHtml("summary-messages")}
        <div class="ctx-section-heading"><h2>Message-Liste</h2><span>${metricsFixture.messages} EINTRÄGE</span></div>
        <div class="ctx-stack">
          ${fixtureHtml("message-rolle")}
          ${fixtureHtml("message-system")}
          ${fixtureHtml("message-user")}
          ${fixtureHtml("message-auftrag")}
        </div>
        <p class="ctx-footnote">Dieselbe Blockliste · Markdown und Messages bleiben austauschbar</p>
      </div>
      <aside class="ctx-stack">
        <div class="ctx-section-heading"><div><h2>KB-Vorschläge</h2><p>2 neu · 1 bereits im Kontext</p></div></div>
        ${fixtureHtml("kb-vorschlag")}
        ${fixtureHtml("kb-vorschlag-zweit")}
        ${fixtureHtml("kb-already")}
        <button class="button primary ctx-takeover-button" type="button" disabled>Vorschau vorbereiten (0)</button>
        <p class="ctx-footnote">Nur lesen · Auswahl und Übernahme bewusst vorbereiten</p>
      </aside>
    </div>
  </div>`;
}

// mobilePrototype kombiniert die generierten Chrome-/Kontext-Fixtures in der
// Device-Hülle. Kopf und Navigation kommen aus den produktiven Partialen:
// Im Kontext ist „Aufgaben“ aktiv (aria-current), nicht Board.
export function mobilePrototype() {
  return `<div class="ctx-device">
    ${fixtureHtml("mobile-kopf-kontext")}
    <main class="ctx-mobile-content">
      <div class="ctx-mobile-title-row"><div><h1>#${taskFixture.id} · ${taskFixture.title}</h1><p>Kontext · Spalte ${taskFixture.state}</p></div><button class="button primary ctx-desktop-link" type="button">Desktop</button></div>
      ${fixtureHtml("summary-messages")}
      <div class="ctx-section-heading"><h2>Message-Liste</h2><span>${metricsFixture.messages}</span></div>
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
// Registry-Suggestions; die produktiven Initialstates starten leer.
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
