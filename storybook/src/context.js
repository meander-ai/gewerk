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

const assignmentTitle = `Aufgabe ${taskFixture.id} — ${taskFixture.title}`;
const taskHeading = `#${taskFixture.id} · ${taskFixture.title}`;

export function scope(content, { theme = "dark", mobile = false, className = "" } = {}) {
  const root = document.createElement("div");
  root.className = `story-scope pilot ${className}`.trim();
  root.dataset.storybookTheme = theme;
  if (mobile) root.dataset.mobile = "context";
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

export const messages = {
  role: {
    meta: "SYSTEM · ROLE",
    title: `Rolle: ${taskFixture.role}`,
    body: "",
    footer: "stabil · einleitender Cache-Kopf",
    tone: "info",
    compact: true,
    titleMono: false,
  },
  system: {
    meta: "SYSTEM · KB",
    title: "docs/conventions/api.md",
    body: "# API-Konventionen\n\nOAuth Refresh für alle Endpunkte.",
    footer: "system · stabil im Cache-Präfix",
    tone: "info",
    badge: "STABIL",
  },
  user: {
    meta: "USER · TASKSECTIONS",
    title: "Beschreibung",
    body: "OAuth Refresh mit Token-Rotation umsetzen.",
    footer: "user · außerhalb des Cache-Präfix",
    tone: "warning",
    badge: "FLÜCHTIG",
  },
  assignment: {
    meta: "USER · AUFTRAG",
    title: assignmentTitle,
    body: "",
    footer: "user · bewusst am Ende der Message-Liste",
    tone: "warning",
    compact: true,
    titleMono: false,
  },
  mobileSystem: {
    meta: "SYSTEM · KB",
    title: "docs/conventions/api.md",
    body: "# API-Konventionen\n\nOAuth Refresh für alle Endpunkte.",
    footer: "system · stabil",
    tone: "info",
    badge: "STABIL",
    mobile: true,
  },
  mobileUser: {
    meta: "USER · TASKSECTIONS",
    title: "Beschreibung",
    body: "OAuth Refresh mit Token-Rotation umsetzen.",
    footer: "user · flüchtig",
    tone: "warning",
    badge: "FLÜCHTIG",
    mobile: true,
  },
};

export function message(options) {
  const classes = [
    "ctx-message",
    `ctx-${options.tone || "info"}`,
    options.compact ? "ctx-compact" : "",
    options.mobile ? "ctx-mobile" : "",
    options.mobileCompact ? "ctx-mobile-compact" : "",
  ].filter(Boolean).join(" ");
  return `<article class="${classes}">
    <header class="ctx-message-header">
      <span class="ctx-meta">${escapeHtml(options.meta)}</span>
      ${options.badge ? `<span class="ctx-badge ctx-${options.tone}">${escapeHtml(options.badge)}</span>` : ""}
    </header>
    <h3 class="${options.titleMono === false ? "" : "ctx-mono"}">${escapeHtml(options.title)}</h3>
    ${options.body ? `<p>${escapeHtml(options.body)}</p>` : ""}
    <footer>${escapeHtml(options.footer)}</footer>
  </article>`;
}

export const kb = {
  default: {
    path: "docs/glossary/refresh-token.md",
    score: 12,
    reason: "begriffe: refresh (pfad), token (pfad), oauth (text), rotation (text)",
  },
  selected: {
    path: "docs/adr/0009-anbieterkosten.md",
    score: 5,
    reason: "begriffe: oauth (text), refresh (text), token (text)",
    selected: true,
  },
  already: {
    path: "docs/conventions/api.md",
    reason: "begriffe: oauth (text), refresh (text); layer \"kb\", rendering unverändert",
    already: true,
    contextVia: "kb",
  },
};

export const takeoverEntries = [kb.default.path, kb.selected.path];

const plainYAML = /^[A-Za-z0-9_./+~-]+$/;

export function yamlScalar(path) {
  const value = String(path);
  return plainYAML.test(value) ? value : JSON.stringify(value);
}

export function kbSuggestion(options) {
  const already = Boolean(options.already);
  const selected = Boolean(options.selected);
  const tone = already ? "success" : "info";
  const classes = [
    "ctx-kb",
    `ctx-${tone}`,
    selected ? "selected" : "",
    already ? "ctx-already" : "",
  ].filter(Boolean).join(" ");
  const inputId = nextId("ctx-kb-input");
  return `<article class="${classes}" data-kb-card data-path="${escapeHtml(options.path)}">
    <header class="ctx-kb-header">
      <span class="ctx-meta">${already ? `BEREITS IM KONTEXT${options.contextVia ? ` · ${escapeHtml(options.contextVia).toUpperCase()}` : ""}` : "KB-VORSCHLAG"}</span>
      ${already ? "" : `<span class="ctx-badge ctx-info">SCORE ${escapeHtml(options.score)}</span>`}
    </header>
    <h3 class="ctx-mono">${escapeHtml(options.path)}</h3>
    <p>${escapeHtml(options.reason)}</p>
    <footer class="${already ? "ctx-already-footer" : "ctx-kb-footer"}">
      ${already ? "Kein Übernehmen nötig" : `<input class="ctx-kb-input" id="${inputId}" type="checkbox"${selected ? " checked" : ""}>
        <label for="${inputId}">Für Übernahme auswählen</label>`}
    </footer>
  </article>`;
}

export function loading() {
  return `<section class="ctx-state ctx-loading" role="status" aria-live="polite">
    <span class="ctx-meta">KONTEXT WIRD GELADEN</span>
    <span class="ctx-skeleton" style="width:25%" aria-hidden="true"></span>
    <span class="ctx-skeleton" style="width:86%" aria-hidden="true"></span>
    <span class="ctx-skeleton" style="width:75%" aria-hidden="true"></span>
    <footer>Messages und KB-Vorschläge werden gelesen …</footer>
  </section>`;
}

export function empty() {
  return `<section class="ctx-state ctx-info" role="status">
    <h3>Keine KB-Vorschläge</h3>
    <p>Kein lesbares Dokument teilt Begriffe mit Titel oder Text der Aufgabe.</p>
    <footer>Normaler Leerzustand · der Kontext bleibt sichtbar.</footer>
  </section>`;
}

export function error() {
  return `<section class="ctx-state ctx-error" role="alert">
    <h3>Kontext konnte nicht geladen werden</h3>
    <p>Die Registry meldet: Projektkonfiguration ungültig.</p>
    <div class="ctx-error-actions">
      <footer>Lesender Zugriff · keine Änderung am Projekt</footer>
      <button class="button primary ctx-retry" type="button">Erneut versuchen</button>
    </div>
  </section>`;
}

export function summary({ mobile = false } = {}) {
  return `<section class="ctx-summary${mobile ? " ctx-mobile" : ""}" aria-label="Kontextübersicht">
    <header><h3>Kontextübersicht</h3><span class="ctx-badge ctx-info">MESSAGES</span></header>
    <dl class="ctx-metrics">
      <div class="ctx-metric"><dt>Token gesamt</dt><dd>${metricsFixture.total}</dd></div>
      <div class="ctx-metric ctx-success"><dt>im Cache-Präfix</dt><dd>${metricsFixture.stable}</dd></div>
      <div class="ctx-metric"><dt>Messages</dt><dd>${metricsFixture.messages}</dd></div>
    </dl>
    ${mobile ? '<footer class="ctx-summary-footer">Cache-Präfix zusammenhängend</footer>' : ""}
  </section>`;
}

export function takeoverCode(append, entries) {
  const paths = entries.filter(Boolean);
  if (paths.length === 0) return append ? "Keine neuen Pfade ausgewählt." : "kb: []";
  if (append) {
    return ["Neue Pfade (nicht automatisch geschrieben):", ...paths.map(path => `- ${yamlScalar(path)}`)].join("\n");
  }
  return ["kb:", ...paths.map(path => `  - ${yamlScalar(path)}`)].join("\n");
}

export function takeover({ append = false, entries = takeoverEntries } = {}) {
  const code = takeoverCode(append, entries);
  return `<section class="ctx-takeover">
    <h3>${append ? "Übernahme manuell ergänzen" : "Übernahme vorbereiten"}</h3>
    <p>${append
      ? "Der vorhandene KB-Block behält seine YAML-Schreibweise. Übernimm nur die neuen Pfade bewusst von Hand."
      : "Die Vorschläge werden nicht automatisch geschrieben. Prüfe den Block und übernimm ihn bewusst ins Frontmatter."}</p>
    <pre class="ctx-mono"><code data-takeover-code data-mode="${append ? "append" : "create"}">${escapeHtml(code)}</code></pre>
    <footer>${append
      ? "Modus: append · vorhandene Einträge bleiben unverändert"
      : "Modus: create · Block vor dem Übernehmen prüfen"}</footer>
  </section>`;
}

export function desktopPrototype() {
  const roleId = nextId("ctx-role");
  const formatId = nextId("ctx-format");
  return `<div class="ctx-desktop">
    <header class="ctx-desktop-header">
      <div>
        <p class="ctx-eyebrow">AUFGABE / KONTEXT</p>
        <h1>${taskHeading}</h1>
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
        ${summary()}
        <div class="ctx-section-heading"><h2>Message-Liste</h2><span>${metricsFixture.messages} EINTRÄGE</span></div>
        <div class="ctx-stack">
          ${message(messages.role)}
          ${message(messages.system)}
          ${message(messages.user)}
          ${message(messages.assignment)}
        </div>
        <p class="ctx-footnote">Dieselbe Blockliste · Markdown und Messages bleiben austauschbar</p>
      </div>
      <aside class="ctx-stack">
        <div class="ctx-section-heading"><div><h2>KB-Vorschläge</h2><p>2 neu · 1 bereits im Kontext</p></div></div>
        ${kbSuggestion({ ...kb.default, selected: true })}
        ${kbSuggestion(kb.selected)}
        ${kbSuggestion(kb.already)}
        <button class="button primary ctx-takeover-button" type="button">Übernahme</button>
        <p class="ctx-footnote">Nur lesen · Übernahme bewusst vorbereiten</p>
      </aside>
    </div>
  </div>`;
}

export function mobilePrototype() {
  return `<div class="ctx-device">
    <header class="mobile-kopf"><span class="mobile-marke">g</span><span class="mobile-titel">Kontext</span><details class="mobile-menu"><summary aria-label="Menü">☰</summary><div class="mobile-menu-panel"><a href="#desktop">Desktop</a><a href="#einstellungen">Einstellungen</a></div></details></header>
    <main class="ctx-mobile-content">
      <div class="ctx-mobile-title-row"><div><h1>${taskHeading}</h1><p>Kontext · Spalte ${taskFixture.state}</p></div><button class="button primary ctx-desktop-link" type="button">Desktop</button></div>
      ${summary({ mobile: true })}
      <div class="ctx-section-heading"><h2>Message-Liste</h2><span>${metricsFixture.messages}</span></div>
      <div class="ctx-stack">
        ${message({ ...messages.role, mobileCompact: true, footer: "stabil · Cache-Kopf" })}
        ${message(messages.mobileSystem)}
        ${message(messages.mobileUser)}
        ${message({ ...messages.assignment, mobileCompact: true, footer: "user · bewusst am Ende" })}
      </div>
      <div class="ctx-section-heading"><h2>KB-Vorschläge</h2></div>
      <div class="ctx-stack">${kbSuggestion({ ...kb.default, selected: true })}${kbSuggestion(kb.already)}</div>
    </main>
    <nav class="mobile-navigation" aria-label="Hauptnavigation">
      <a class="mobile-nav-link" href="#sprint"><span class="mobile-nav-icon">▶</span>Sprint</a>
      <a class="mobile-nav-link on" href="#board"><span class="mobile-nav-icon">B</span>Board</a>
      <a class="mobile-nav-link" href="#aufgaben"><span class="mobile-nav-icon">☰</span>Aufgaben</a>
      <a class="mobile-nav-link" href="#laeufe"><span class="mobile-nav-icon">↻</span>Läufe</a>
      <a class="mobile-nav-link" href="#probleme"><span class="mobile-nav-icon">!</span>Probleme<span class="mobile-problem-count">2</span></a>
    </nav>
  </div>`;
}

export function takeoverPrototype() {
  return `<div class="ctx-takeover-prototype">
    <header class="ctx-desktop-header"><div><p class="ctx-eyebrow">AUFGABE #${taskFixture.id} / KB-ÜBERNAHME</p><h1>Verweise bewusst übernehmen</h1><p class="ctx-subtitle">Create und Append · keine automatische Änderung der Task-Datei</p></div><button class="button secondary" type="button">Zurück</button></header>
    <div class="ctx-takeover-grid">
      <section><h2 class="ctx-meta ctx-info">CREATE</h2>${takeover()}</section>
      <section><h2 class="ctx-meta ctx-warning">APPEND</h2>${takeover({ append: true })}</section>
    </div>
    <p class="ctx-footnote">Diese Ansicht schreibt nicht. Create liefert YAML, Append bleibt manuelle Handarbeit an der Task-Datei.</p>
  </div>`;
}

export function kbInteractive() {
  return `<div class="ctx-interactive">
    <div class="ctx-stack">${kbSuggestion({ ...kb.default, selected: true })}${kbSuggestion(kb.selected)}</div>
    <button class="button primary ctx-takeover-button" type="button" data-action="takeover">Übernahme</button>
    <section class="ctx-interactive-panel" data-takeover-panel hidden>
      <button class="button secondary" type="button" data-action="back">Zurück</button>
      <div class="ctx-takeover-grid">${takeover()}${takeover({ append: true })}</div>
    </section>
  </div>`;
}

export function bindKbInteractive(root) {
  const button = root.querySelector('[data-action="takeover"]');
  const panel = root.querySelector("[data-takeover-panel]");
  const cards = [...root.querySelectorAll("[data-kb-card]")];
  const update = () => {
    const entries = cards.filter(card => card.querySelector(".ctx-kb-input").checked).map(card => card.dataset.path);
    button.textContent = `Übernahme (${entries.length})`;
    button.disabled = entries.length === 0;
    root.querySelectorAll("[data-takeover-code]").forEach(code => {
      code.textContent = takeoverCode(code.dataset.mode === "append", entries);
    });
  };
  cards.forEach(card => {
    const input = card.querySelector(".ctx-kb-input");
    input.addEventListener("change", () => {
      card.classList.toggle("selected", input.checked);
      update();
    });
  });
  button.addEventListener("click", () => {
    panel.hidden = false;
    panel.scrollIntoView({ block: "start" });
  });
  root.querySelector('[data-action="back"]').addEventListener("click", () => {
    panel.hidden = true;
    button.focus();
  });
  update();
}
