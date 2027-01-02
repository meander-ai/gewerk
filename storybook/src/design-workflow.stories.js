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
      <h1>Penpot → Storybook → Go-UI</h1>
      <p>Storybook läuft nur als Entwicklungs-Container. Das ausgelieferte Binary bleibt Go-only.</p>
      <ol>
        <li>Penpot: Board, Komponenten, Varianten, Interaktionen und Tokens.</li>
        <li>Storybook: Stories für alle fachlichen und visuellen States.</li>
        <li>Go-UI: Templates, CSS und Registry-Anbindung mit Tests.</li>
      </ol>
      <p>Dieser Eintrag ist nur der Container-Smoke-Test, keine Produktkomponente.</p>
    `;
    return root;
  },
};
