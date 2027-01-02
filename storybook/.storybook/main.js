function unwrapMedia(code, marker, transform = inner => inner) {
  const start = code.indexOf(marker);
  if (start < 0) throw new Error(`Storybook-CSS-Marker fehlt: ${marker}`);
  const open = code.indexOf("{", start);
  let depth = 0;
  for (let index = open; index < code.length; index += 1) {
    if (code[index] === "{") depth += 1;
    if (code[index] !== "}") continue;
    depth -= 1;
    if (depth !== 0) continue;
    const inner = code.slice(open + 1, index);
    return code.slice(0, start) + transform(inner) + code.slice(index + 1);
  }
  throw new Error(`Storybook-CSS-Block ist nicht geschlossen: ${marker}`);
}

// Ausschließlich für den Dev-Build: Die produktiven CSS-Dateien bleiben die
// einzige Quelle für Tokens und Komponenten. Scopes machen ihre Regeln in
// Storybook ohne Browser-Mediaqueries und ohne body-Element nutzbar.
export function cutMarked(code, startMarker, endMarker) {
  const start = code.indexOf(startMarker);
  const end = code.indexOf(endMarker);
  if (start < 0 || end < 0 || end < start) {
    throw new Error(`Storybook-CSS-Marker fehlt: ${startMarker} / ${endMarker}`);
  }
  return code.slice(0, start) + code.slice(end + endMarker.length);
}

export function transformStorybookCss(code, id) {
  const path = id.split("?")[0];
  if (path.endsWith("/internal/ui/static/app.css")) {
    // Die produktive App-Shell-Basis (bis 2027-01-02 inline in chrome.html)
    // gehört nicht in den Komponenten-Katalog: Als globale Element-Regeln
    // (body, h1, button, pre, table …) sickerte sie in jede Story und
    // verschob deren Metriken. Der markierte Block wird deshalb entfernt;
    // die body.pilot-Nachzüge unten bleiben als Story-Scopes erhalten.
    let transformed = cutMarked(code, "/* storybook-shell-start */", "/* storybook-shell-ende */");
    transformed = transformed.split("body.pilot").join(".story-scope.pilot");
    transformed = transformed.replace(
      ":root {",
      ':root,\n[data-storybook-theme="light"] {',
    );
    return unwrapMedia(
      transformed,
      "@media (prefers-color-scheme: dark) {",
      inner => inner.replace(":root {", '[data-storybook-theme="dark"] {'),
    );
  }
  if (path.endsWith("/internal/ui/static/mobile.css")) {
    const transformed = code.split("body[data-mobile]").join(".story-scope[data-mobile]");
    return unwrapMedia(transformed, "@media (max-width: 640px) {");
  }
  return code;
}

export default {
  stories: ["../src/**/*.stories.js"],
  addons: ["@storybook/addon-docs", "@storybook/addon-a11y"],
  core: { disableTelemetry: true },
  framework: {
    name: "@storybook/html-vite",
    options: {},
  },
  async viteFinal(config) {
    config.server = config.server || {};
    config.server.fs = config.server.fs || {};
    config.server.fs.allow = [".."];
    config.plugins = config.plugins || [];
    config.plugins.push({
      name: "gewerk-storybook-scopes",
      transform(code, id) {
        return transformStorybookCss(code, id);
      },
    });
    return config;
  },
};
