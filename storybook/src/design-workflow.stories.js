import { PENPOT_LOCAL_URL, STORYBOOK_WORKFLOW_URL } from "./design-workbench.js";

export default {
  title: "Design Workflow/Verbindlicher Ablauf",
};

// Dies ist bewusst keine Produktkomponente, sondern nur der Smoke-Test für
// den Dev-Container. ProduktStories entstehen erst nach dem Penpot-Entwurf.
export const Ablauf = {
  render: () => {
    const root = document.createElement("main");
    root.className = "story-scope pilot";
    root.dataset.storybookTheme = "dark";
    root.style.cssText = "max-width:760px;margin:48px auto;padding:32px;font-family:var(--font-family-sans);line-height:1.6;color:var(--color-text-default);background:var(--color-surface-base);border:1px solid var(--color-border-default);border-radius:var(--radius-md)";
    root.innerHTML = `
      <h1>Penpot ↔ Storybook → Go-UI</h1>
      <p>Beide Werkzeuge laufen lokal und bleiben Entwicklungswerkzeuge. Das ausgelieferte Binary bleibt Go-only.</p>
      <p>
        <a href="${PENPOT_LOCAL_URL}" target="_blank" rel="noreferrer">Penpot lokal öffnen</a><br>
        <a href="${STORYBOOK_WORKFLOW_URL}" target="_blank" rel="noreferrer">Diese Story als Ziel für den Penpot-Rücklink</a>
      </p>
      <ol>
        <li>Penpot: Board, Komponenten, Varianten, Interaktionen und Tokens.</li>
        <li>Storybook: Stories für alle fachlichen und visuellen States.</li>
        <li>Go-UI: Templates, CSS und Registry-Anbindung mit Tests.</li>
      </ol>
      <p>Migration: Vor Import und Sichtprüfung bleibt die Cloud-Revision 307 die Referenz. Danach werden lokale Instanz und Revision in Coverage und Token-JSON gemeinsam umgestellt.</p>
      <p>Für den Rücklink im Penpot-Prototyp die Aktion „Open URL“ mit der verlinkten Story-Adresse verwenden. Dieser Eintrag bleibt ein Container-Smoke-Test, keine Produktkomponente.</p>
    `;
    return root;
  },
};
