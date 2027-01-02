import { escapeHtml } from "./context.js";

const buttonVariants = new Set(["primary", "secondary", "danger"]);
const buttonTypes = new Set(["button", "submit", "reset"]);
const fieldStates = new Set(["default", "error", "disabled"]);
const statusTones = new Set(["neutral", "info", "success", "warning", "danger"]);

function choice(value, allowed, label) {
  if (!allowed.has(value)) throw new Error(`Unbekannte ${label}: ${value}`);
  return value;
}

// Übergangsrenderer nach ADR 0034: Die strukturellen Gegenproben stehen in
// components.test.js. Zielbild sind aus den Go-Templates erzeugte Fixtures.
export function button({
  label,
  variant = "primary",
  type = "button",
  disabled = false,
  loading = false,
} = {}) {
  choice(variant, buttonVariants, "Button-Variante");
  choice(type, buttonTypes, "Button-Typ");
  if (typeof label !== "string" || label.length === 0) {
    throw new Error("Ein Button braucht ein sichtbares Label");
  }
  return `<button type="${type}" class="button ${variant}"${disabled ? " disabled" : ""}${loading ? ' aria-busy="true"' : ""}>${escapeHtml(label)}</button>`;
}

export function field({
  id,
  label,
  value = "",
  help,
  state = "default",
  readonly = false,
} = {}) {
  choice(state, fieldStates, "Feld-State");
  if (!/^[A-Za-z][A-Za-z0-9_-]*$/.test(id || "")) {
    throw new Error("Ein Feld braucht eine sichere, eindeutige HTML-ID");
  }
  if (typeof label !== "string" || label.length === 0) {
    throw new Error("Ein Feld braucht ein sichtbares Label");
  }
  if (typeof help !== "string") {
    throw new Error("Ein Feld braucht einen Hilfetext (darf leer sein)");
  }
  if (readonly && state === "disabled") {
    throw new Error("Readonly und Disabled sind verschiedene States");
  }
  const helpId = `${id}-help`;
  const classes = ["field", state === "default" ? "" : state].filter(Boolean).join(" ");
  const attributes = [
    state === "disabled" ? " disabled" : "",
    readonly ? ' readonly aria-readonly="true"' : "",
    state === "error" ? ' aria-invalid="true"' : "",
    ` aria-describedby="${helpId}"`,
  ].join("");
  return `<div class="${classes}">
  <label for="${id}">${escapeHtml(label)}</label>
  <input id="${id}" name="${id}" type="text" value="${escapeHtml(value)}"${attributes}>
  <p class="field-help" id="${helpId}">${escapeHtml(help)}</p>
</div>`;
}

export function statusBadge({ label, tone = "neutral" } = {}) {
  choice(tone, statusTones, "Status-Ton");
  if (typeof label !== "string" || label.length === 0) {
    throw new Error("Ein Status braucht einen sichtbaren Text");
  }
  return `<span class="status-badge ${tone}"><span class="status-dot" aria-hidden="true"></span>${escapeHtml(label)}</span>`;
}
