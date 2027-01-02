// Gemeinsame KB-Takeover-Interaktion — genau eine Quelle für Produktion und
// Storybook.
//
// Die Go-Seite liefert diese Datei eingebettet unter /static/ aus
// (static.go) und ruft bindKbInteractive über den kleinen Modul-Bootstrap in
// kontext.html auf; Storybook importiert dieselbe Datei direkt
// (storybook/src/kb.stories.js, kb-interaktion.test.js). Es gibt keine
// zweite Kopie der Logik.
//
// Die Endung .mjs ist bewusst gewählt: Innerhalb des storybook-Pakets gilt
// "type": "module", aber diese Datei liegt außerhalb dieses Package-Scopes —
// eine .js-Datei würde Node dort als CommonJS behandeln. .mjs ist für Node,
// Vite und Browser gleichermaßen ein eindeutiges ES-Modul; Go liefert den
// MIME-Type text/javascript aus.
//
// data-yaml (dataset.yaml) ist der kanonische Übernahmeswert, nur Karten mit
// .ctx-kb-input zählen (Already-Karten ohne Eingabefeld dürfen nicht
// scheitern), der Initialzustand ist leer, der Button disabled und das Panel
// versteckt. Fehlen Root, Button oder Panel, kehrt die Bindung ohne Fehler
// früh zurück.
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
