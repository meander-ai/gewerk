import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";
import test from "node:test";
import { desktopPrototype, kbInteractive, metricsFixture, taskFixture } from "./context.js";
import { fixtureData, fixtureHtml, fixtureNames } from "./fixtures.js";

const read = path => readFileSync(new URL(path, import.meta.url), "utf8");

function contextComponentClasses(app, mobile) {
  const appStart = app.indexOf('/* Message-/KB-Kontext nach Penpot "03 Kontext". */');
  const mobileStart = mobile.indexOf("/* Message-/KB-Kontext:");
  const source = `${appStart >= 0 ? app.slice(appStart) : ""}\n${mobileStart >= 0 ? mobile.slice(mobileStart) : ""}`;
  return new Set([...source.matchAll(/\.(ctx-[a-z0-9-]+)/g)].map(match => match[1]));
}

function duplicateComponentRules(dev, componentClasses) {
  const prototypeChrome = /(?:^|[^\w-])\.(?:story-device|story-mobile-content|story-mobile-title-row|ctx-takeover-prototype|story-mobile-frame)(?![\w-])/;
  const duplicates = [];
  const css = dev.replace(/\/\*[\s\S]*?\*\//g, "");
  for (const match of css.matchAll(/([^{}]+)\{/g)) {
    const selector = match[1].trim();
    if (!selector || selector.startsWith("@")) continue;
    for (const part of selector.split(",")) {
      if (prototypeChrome.test(part)) continue;
      const used = [...part.matchAll(/\.(ctx-[a-z0-9-]+)/g)]
        .map(classMatch => classMatch[1])
        .filter(className => componentClasses.has(className));
      if (used.length > 0) duplicates.push(`${part.trim()} (${used.join(", ")})`);
    }
  }
  return duplicates;
}

test("Message-Fixtures spiegeln die produktive Präsentationsabbildung", () => {
  const rolle = fixtureData("message-rolle");
  assert.equal(rolle.meta, "SYSTEM · ROLE");
  assert.equal(rolle.title, "Rolle: dev");
  assert.equal(rolle.compact, true);
  assert.equal(rolle.tone, "info");
  const system = fixtureData("message-system");
  assert.equal(system.meta, "SYSTEM · KB");
  assert.equal(system.title, "docs/conventions/api.md");
  assert.equal(system.body, "# API-Konventionen\n\nOAuth Refresh für alle Endpunkte.");
  assert.equal(system.badge, "STABIL");
  assert.equal(system.footer, "system · stabil im Cache-Präfix");
  const user = fixtureData("message-user");
  assert.equal(user.meta, "USER · TASKSECTIONS");
  assert.equal(user.title, "Beschreibung");
  assert.equal(user.badge, "FLÜCHTIG");
  const auftrag = fixtureData("message-auftrag");
  assert.equal(auftrag.meta, "USER · AUFTRAG");
  assert.equal(auftrag.title, "Aufgabe 104 — OAuth Refresh");
  assert.equal(auftrag.compact, true);
});

test("Message-Fixtures folgen dem produktiven Klassenmodell", () => {
  for (const name of fixtureNames("message")) {
    const html = fixtureHtml(name);
    const data = fixtureData(name);
    // Basis immer ctx-message ctx-<ton> ctx-mobile; compact ergänzt beide
    // Compact-Klassen. mobile steuert nur den Scope, nie die Klassen.
    assert.ok(html.includes(`class="ctx-message ctx-${data.tone}`), name);
    assert.match(html, /ctx-mobile"/, name);
    if (data.compact) {
      assert.match(html, /ctx-compact ctx-mobile-compact/, name);
    } else {
      assert.doesNotMatch(html, /ctx-compact/, name);
    }
  }
  // Die frühere zweite Klassenwahrheit mobileCompact ist entfernt.
  assert.doesNotMatch(read("./context.js"), /mobileCompact/);
});

test("KB-Fixtures entsprechen der Registry-Ausgabe des Testprojekts", () => {
  const vorschlag = fixtureData("kb-vorschlag");
  assert.equal(vorschlag.path, "docs/glossary/refresh-token.md");
  assert.equal(vorschlag.score, 12);
  assert.equal(vorschlag.reason, "begriffe: refresh (pfad), token (pfad), oauth (text), rotation (text)");
  const selected = fixtureData("kb-vorschlag-selected-beispiel");
  assert.equal(selected.path, "docs/adr/0009-anbieterkosten.md");
  assert.equal(selected.score, 5);
  assert.equal(selected.selected, true);
  const already = fixtureData("kb-already");
  assert.equal(already.contextVia, "kb");
  assert.equal(already.path, "docs/conventions/api.md");
  assert.equal(already.reason, "begriffe: oauth (text), refresh (text)");
  assert.ok(vorschlag.score > selected.score);
});

test("Desktop-Prototyp startet mit ungecheckten KB-Karten und disabled Button", () => {
  // Review-Fix: die Prototyp-Hülle mischte zuvor eine selected/checked-Karte
  // mit disabled „Vorschau vorbereiten (0)“. Selected bleibt allein dem
  // ausdrücklich benannten SelectedBeispiel vorbehalten.
  const html = desktopPrototype();
  assert.doesNotMatch(html, /checked/, "Prototyp darf keine vorausgewählte KB-Karte zeigen");
  assert.doesNotMatch(html, /ctx-kb ctx-\w+ selected/, "Prototyp darf keine selected-Karte zeigen");
  assert.match(html, /Vorschau vorbereiten \(0\)/);
  // Bedienblock, Controls und Tabs kommen seit der Partial-Migration
  // bytegleich aus den generierten Fixtures der geteilten Go-Partials —
  // keine Inline-Kopien mehr in der Hülle.
  assert.ok(html.includes(fixtureHtml("takeover-controls-create-initial")), "Takeover-Controls-Fixture fehlt");
  assert.ok(html.includes(fixtureHtml("kontext-shell-header-desktop")), "Desktop-Header-Fixture fehlt");
  assert.ok(html.includes(fixtureHtml("kontext-shell-tabs-desktop")), "Desktop-Tabs-Fixture fehlt");
  assert.ok(html.includes('name="desktop" value="1"'), "Desktop-Zustand desktop=1 fehlt");
  assert.doesNotMatch(html, /<div class="ctx-controls">/, "Inline-Controls-Attrappe darf nicht mehr vorkommen");
  assert.doesNotMatch(html, /<span>Verlauf<\/span>/, "Inline-Tabs-Attrappe darf nicht mehr vorkommen");
  // Zwei ungecheckte Vorschläge plus Already-Karte aus Initial-Fixtures.
  assert.ok(html.includes(fixtureHtml("kb-vorschlag")), "erster Vorschlag fehlt");
  assert.ok(html.includes(fixtureHtml("kb-vorschlag-zweit")), "zweiter ungecheckter Vorschlag fehlt");
  assert.ok(!html.includes(fixtureHtml("kb-vorschlag-selected-beispiel")), "Selected-Beispiel darf nicht in der Hülle stehen");
});

test("KB-Vorschlags-Fixtures tragen data-yaml genau einmal, Already-Karten nicht", () => {
  for (const name of ["kb-vorschlag", "kb-vorschlag-selected-beispiel", "kb-vorschlag-sonderzeichen"]) {
    const html = fixtureHtml(name);
    assert.equal(html.match(/data-yaml=/g).length, 1, name);
    assert.match(html, /data-path="[^"]+" data-yaml="/, name);
    assert.match(html, /class="ctx-kb-input"/, name);
  }
  const already = fixtureHtml("kb-already");
  assert.doesNotMatch(already, /data-yaml=/);
  assert.doesNotMatch(already, /ctx-kb-input/);
  // Der Sonderzeichen-Pfad wird serverseitig als YAML-Scalar quotiert und
  // nicht unquotiert aus data-path übernommen.
  const sonder = fixtureHtml("kb-vorschlag-sonderzeichen");
  assert.doesNotMatch(sonder, /data-yaml="docs\/foo/);
  assert.match(sonder, /data-yaml="&#34;docs\/foo # bar:/);
});

test("Takeover-Fixtures trennen produktive Initialstates von Beispielstates", () => {
  assert.match(fixtureHtml("takeover-create-initial"), /data-mode="create">kb: \[\]<\/code>/);
  assert.match(fixtureHtml("takeover-append-initial"), /data-mode="append">Keine neuen Pfade ausgewählt\.<\/code>/);
  const create = fixtureHtml("takeover-create-beispiel");
  assert.ok(create.includes('data-mode="create">kb:\n  - docs/glossary/refresh-token.md\n  - docs/adr/0009-anbieterkosten.md</code>'));
  const append = fixtureHtml("takeover-append-beispiel");
  assert.ok(append.includes("Neue Pfade (nicht automatisch geschrieben):\n- docs/glossary/refresh-token.md\n- docs/adr/0009-anbieterkosten.md"));
  for (const html of [create, append]) {
    assert.ok(!html.includes("docs/conventions/api.md"), "Already-Pfad darf nicht in der Übernahme erscheinen");
  }
});

test("Controls-Fixtures bilden den vollständigen produktiven Bedienblock ab", () => {
  for (const [name, mode, leerCode] of [
    ["takeover-controls-create-initial", "create", "kb: []"],
    ["takeover-controls-append-initial", "append", "Keine neuen Pfade ausgewählt."],
  ]) {
    const html = fixtureHtml(name);
    const daten = fixtureData(name);
    // Typisierte Daten aus kontext.go: Modus und kontextTakeover-Vorschau.
    assert.equal(daten.takeoverMode, mode, name);
    assert.equal(daten.takeover.mode, mode, name);
    assert.ok(html.includes(`data-mode="${mode}">${leerCode}</code>`), `${name}: leerer Code`);
    // Vollständiger Block: disabled Button, verstecktes Panel mit
    // Zurück-Knopf, ctxTakeover im Grid, Modus-Hinweis und Fußzeile.
    assert.match(html, /<button class="button primary ctx-takeover-button" type="button" data-action="takeover" disabled>Vorschau vorbereiten \(0\)<\/button>/, name);
    assert.match(html, /<section class="ctx-interactive-panel" data-takeover-panel hidden>/, name);
    assert.match(html, /<button class="button secondary" type="button" data-action="back">Zurück<\/button>/, name);
    assert.match(html, /<div class="ctx-takeover-grid ctx-single">/, name);
    assert.ok(html.includes(`Modus laut Registry: ${mode} · keine automatische Änderung der Task-Datei.`), name);
    assert.ok(html.includes("Nur lesen · Auswahl und Übernahme bewusst vorbereiten"), name);
    // Das ctxTakeover-Markup ist bytegleich aus dem eigenen Partial enthalten.
    assert.ok(html.includes(fixtureHtml(`takeover-${mode}-initial`)), `${name}: ctxTakeover nicht bytegleich enthalten`);
  }
});

test("kbInteractive() kombiniert Root/Karten mit dem Controls-Fixture ohne Inline-Duplikate", () => {
  const html = kbInteractive();
  // Root-/Karten-Komposition bleibt Storybook-seitig, der Bedienblock kommt
  // bytegleich aus dem generierten Fixture des Partials ctxTakeoverControls.
  assert.match(html, /<div class="ctx-interactive" data-kontext-root>/);
  assert.ok(html.includes(fixtureHtml("kb-vorschlag")), "kb-vorschlag fehlt");
  assert.ok(html.includes(fixtureHtml("kb-vorschlag-sonderzeichen")), "Sonderzeichen-Karte fehlt");
  assert.ok(html.includes(fixtureHtml("kb-already")), "Already-Karte fehlt");
  assert.ok(html.includes(fixtureHtml("takeover-controls-create-initial")), "Controls-Fixture fehlt bytegleich");
  // Markup-Paritätskorrektur: Die Story trägt jetzt auch die produktive
  // Fußzeile „Nur lesen …“, die bisher in der Story fehlte (kein neues Design).
  assert.ok(html.includes("Nur lesen · Auswahl und Übernahme bewusst vorbereiten"), "produktive Fußzeile fehlt");
  // Keine zweite Markup-Wahrheit mehr: weder in context.js noch in den
  // Interaktionstests steht Button-/Panel-Markup als JS-String.
  const context = read("./context.js");
  assert.doesNotMatch(context, /data-action="takeover"/, "context.js enthält noch Takeover-Button-Markup");
  assert.doesNotMatch(context, /data-takeover-panel/, "context.js enthält noch Panel-Markup");
  for (const datei of ["./kb-interaktion.test.js", "./loading-interaktion.test.js"]) {
    const quelle = read(datei);
    assert.doesNotMatch(quelle, /ctx-takeover-button/, `${datei} enthält noch Button-Markup`);
    assert.doesNotMatch(quelle, /ctx-interactive-panel/, `${datei} enthält noch Panel-Markup`);
  }
});

test("Summary-Fixtures tragen wie in der Produktion immer ctx-mobile und Footer", () => {
  for (const name of fixtureNames("summary")) {
    const html = fixtureHtml(name);
    assert.match(html, /class="ctx-summary ctx-mobile"/, name);
    assert.match(html, /ctx-summary-footer/, name);
  }
  assert.match(fixtureHtml("summary-messages"), /MESSAGES/);
  assert.match(fixtureHtml("summary-markdown"), /BLOCKS/);
});

test("Error-Fixture ist der produktive Retry-Link mit View-State", () => {
  const html = fixtureHtml("error-actions");
  assert.ok(html.includes('<a class="button primary ctx-retry" href="/aufgabe/104?desktop=1&amp;format=messages&amp;role=dev&amp;tab=kontext">Erneut versuchen</a>'));
  assert.doesNotMatch(html, /<button/);
});

test("Navigations-Fixtures haben genau einen aktiven Link mit aria-current", () => {
  const erwarteteHrefs = { sprint: "/", board: "/board", aufgaben: "/aufgabe/" };
  for (const name of fixtureNames("mobile-navigation")) {
    const html = fixtureHtml(name);
    const { nav } = fixtureData(name);
    assert.equal(html.match(/mobile-nav-link on/g).length, 1, name);
    assert.equal(html.match(/aria-current="page"/g).length, 1, name);
    assert.ok(html.includes(`class="mobile-nav-link on" aria-current="page" href="${erwarteteHrefs[nav]}"`), name);
    for (const href of ["/", "/board", "/aufgabe/", "/lauf/", "/probleme"]) {
      assert.ok(html.includes(`href="${href}"`), `${name}: produktives Ziel ${href} fehlt`);
    }
  }
  // Im Kontext ist Aufgaben aktiv, nicht Board.
  assert.doesNotMatch(fixtureHtml("navigation-aufgaben"), /mobile-nav-link on" aria-current="page" href="\/board"/);
});

test("Kopf-Fixtures verwenden die produktiven Linktexte und Ziele", () => {
  const kontext = fixtureHtml("mobile-kopf-kontext");
  assert.match(kontext, /<a class="mobile-marke" href="\/" aria-label="Startseite">g<\/a>/);
  assert.match(kontext, /<span class="mobile-titel">Kontext<\/span>/);
  assert.match(kontext, /<a href="\/adr\/">ADR<\/a>/);
  assert.match(kontext, /<a href="\/einstellungen">Einrichten<\/a>/);
  assert.match(fixtureHtml("mobile-kopf-board"), /<span class="mobile-titel">Board<\/span>/);
});

test("Loading-Fixture startet versteckt und mit generischem Text", () => {
  const html = fixtureHtml("loading");
  assert.match(html, /data-ctx-loading role="status" aria-live="polite" hidden>/);
  assert.match(html, /Die aktuelle Ansicht wird neu geladen …/);
  assert.doesNotMatch(html, /Messages und KB-Vorschläge/);
});

test("Task- und Token-Fixtures bleiben rechnerisch konsistent", () => {
  assert.deepEqual(taskFixture, { id: "104", title: "OAuth Refresh", role: "dev", state: "backlog" });
  assert.deepEqual(metricsFixture, { total: "~44", stable: "~23", messages: 4 });
  const summary = fixtureData("summary-messages");
  assert.equal(summary.tokens, 44);
  assert.equal(summary.stableTokens, 23);
  assert.equal(summary.messageCount, 4);
});

test("Already-Karte bleibt strukturell deckungsgleich", () => {
  // Already-Karte aus dem Partial ctxKBAlready, ohne Eingabefeld.
  const already = fixtureHtml("kb-already");
  assert.match(already, /ctx-kb ctx-success ctx-already/);
  assert.match(already, /BEREITS IM KONTEXT · KB/);
  assert.match(already, /Kein Übernehmen nötig/);
});

test("Empty-/Error-Hüllen kommen aus den geteilten Partialen ctxEmpty/ctxError", () => {
  const kontext = read("../../internal/ui/kontext.html");
  const kontextGo = read("../../internal/ui/kontext.go");
  // Partials definiert; ctxError an beiden produktiven Fehlerstellen
  // (Kontextfehler und KB-Fehler) aufgerufen, ctxEmpty am KB-Leerzustand.
  assert.match(kontext, /\{\{- define "ctxEmpty"\}\}/);
  assert.match(kontext, /\{\{- define "ctxError"\}\}/);
  assert.ok(kontext.includes('{{template "ctxEmpty"'), "ctxEmpty-Aufruf fehlt");
  assert.equal(kontext.match(/\{\{template "ctxError" /g).length, 2, "ctxError muss an beiden Fehlerstellen aufgerufen werden");
  // Das Hüllen-Markup steht nur noch in den Defines, nicht mehr inline
  // an den Aufrufstellen.
  assert.equal(kontext.match(/<section class="ctx-state ctx-error" role="alert">/g).length, 1);
  // Die produktiven Texte stehen genau einmal in kontext.go (typisierte
  // Daten), nicht mehr im Template oder in context.js.
  for (const text of [
    "Keine KB-Vorschläge",
    "Kein lesbares Dokument teilt Begriffe mit Titel oder Text der Aufgabe.",
    "Normaler Leerzustand · der Kontext bleibt sichtbar.",
    "Kontext konnte nicht geladen werden",
    "KB-Vorschläge konnten nicht geladen werden",
  ]) {
    assert.ok(kontextGo.includes(text), `kontext.go: ${text}`);
    assert.ok(!kontext.includes(text), `kontext.html trägt den Text noch inline: ${text}`);
  }
  // Keine JS-Komponentenrenderer für Empty/Error mehr.
  const context = read("./context.js");
  assert.doesNotMatch(context, /export function empty\(/, "empty() ist nicht entfernt");
  assert.doesNotMatch(context, /export function errorState\(/, "errorState() ist nicht entfernt");
  for (const text of ["Keine KB-Vorschläge", "Kontext konnte nicht geladen werden", "KB-Vorschläge konnten nicht geladen werden"]) {
    assert.ok(!context.includes(text), `context.js trägt noch Komponententext: ${text}`);
  }
});

test("Empty-/Error-Fixtures bilden die Partial-Struktur mit typisierten Daten ab", () => {
  const leer = fixtureHtml("kb-leer");
  const leerDaten = fixtureData("kb-leer");
  assert.match(leer, /^<section class="ctx-state ctx-info" role="status">/);
  assert.equal(leerDaten.title, "Keine KB-Vorschläge");
  assert.ok(leer.includes(`<h3>${leerDaten.title}</h3>`), "kb-leer: Titel aus den Daten");
  assert.ok(leer.includes(`<p>${leerDaten.body}</p>`), "kb-leer: Text aus den Daten");
  assert.ok(leer.includes(`<footer>${leerDaten.footer}</footer>`), "kb-leer: Footer aus den Daten");

  for (const [name, titel] of [["error-kontext", "Kontext konnte nicht geladen werden"], ["error-kb", "KB-Vorschläge konnten nicht geladen werden"]]) {
    const html = fixtureHtml(name);
    const daten = fixtureData(name);
    assert.match(html, /^<section class="ctx-state ctx-error" role="alert">/, name);
    assert.equal(daten.title, titel, name);
    assert.ok(html.includes(`<h3>${daten.title}</h3>`), `${name}: Titel aus den Daten`);
    assert.ok(html.includes(`<p>${daten.message}</p>`), `${name}: Meldung aus den Daten`);
    // Die Retry-Aktionen kommen bytegleich aus dem Partial ctxErrorActions.
    assert.ok(html.includes(fixtureHtml("error-actions")), `${name}: error-actions nicht bytegleich enthalten`);
    assert.equal(daten.retryUrl, fixtureData("error-actions"), `${name}: Retry-URL wie error-actions`);
  }
});

test("Produktive Templates verwenden die geteilten Kontext-/Chrome-Partials", () => {
  const kontext = read("../../internal/ui/kontext.html");
  for (const partial of ["ctxMessage", "ctxTakeover", "ctxTakeoverControls", "ctxErrorActions", "ctxSummary", "ctxKBSuggestion", "ctxKBAlready", "ctxLoading", "ctxEmpty", "ctxError"]) {
    assert.match(kontext, new RegExp(`\\{\\{-?\\s?define "${partial}"\\}\\}`), `Partial fehlt: ${partial}`);
  }
  for (const aufruf of ['{{template "ctxErrorActions"', '{{template "ctxSummary"', '{{template "ctxKBSuggestion"', '{{template "ctxKBAlready"', '{{template "ctxLoading"', '{{template "ctxEmpty"', '{{template "ctxError"', '{{template "ctxTakeoverControls"']) {
    assert.ok(kontext.includes(aufruf), `Aufruf fehlt: ${aufruf}`);
  }
  // Eine Markup-Wahrheit: Die extrahierten Blöcke stehen nur noch im Define.
  assert.equal(kontext.match(/<div class="ctx-error-actions">/g).length, 1);
  assert.equal(kontext.match(/<section class="ctx-state ctx-error" role="alert">/g).length, 1);
  assert.equal(kontext.match(/<section class="ctx-summary /g).length, 1);
  assert.equal(kontext.match(/<article class="ctx-kb ctx-info/g).length, 1);
  assert.equal(kontext.match(/<article class="ctx-kb ctx-success ctx-already/g).length, 1);
  // Der Takeover-Bedienblock steht genau einmal im Partial ctxTakeoverControls;
  // der Fall „Registry-Modus fehlt oder unbekannt“ bleibt separat inline.
  assert.equal(kontext.match(/<button class="button primary ctx-takeover-button"/g).length, 1);
  assert.equal(kontext.match(/<section class="ctx-interactive-panel" data-takeover-panel hidden>/g).length, 1);
  assert.equal(kontext.match(/Nur lesen · Auswahl und Übernahme bewusst vorbereiten/g).length, 1);
  assert.equal(kontext.match(/Keine Übernahmvorschau: Der Registry-Modus fehlt oder ist unbekannt\./g).length, 1);
  const chrome = read("../../internal/ui/chrome.html");
  assert.match(chrome, /\{\{-?\s?define "mobileKopf"\}\}/);
  assert.match(chrome, /\{\{-?\s?define "mobileNavigation"\}\}/);
  assert.ok(chrome.includes('{{template "mobileKopf" .}}'));
  assert.ok(chrome.includes('{{template "mobileNavigation" .}}'));
  assert.equal(chrome.match(/<header class="mobile-kopf">/g).length, 1);
  assert.equal(chrome.match(/<nav class="mobile-navigation"/g).length, 1);
});

test("Kontext-Shell steht nur in den geteilten Partialen, nicht in JS-Hüllen", () => {
  const kontext = read("../../internal/ui/kontext.html");
  const shell = read("../../internal/ui/kontextshell.html");
  for (const partial of ["ctxShellHeader", "ctxControls", "ctxTabs"]) {
    assert.match(shell, new RegExp(`\\{\\{-?\\s?define "${partial}"\\}\\}`), `Partial fehlt: ${partial}`);
  }
  // kontext.html ruft die Shell-Partiale nur noch auf.
  assert.ok(kontext.includes('{{template "ctxShellHeader" .}}'), "Aufruf ctxShellHeader fehlt");
  assert.ok(kontext.includes('{{template "ctxTabs" .CtxTabsDaten}}'), "Aufruf ctxTabs mit Main-Datenbuilder fehlt");
  assert.ok(shell.includes('{{template "ctxControls" .CtxControlsDaten}}'), "Aufruf ctxControls mit Main-Datenbuilder fehlt");
  // Eine Markup-Wahrheit: Header, Controls und Tabs stehen je genau einmal
  // über beide Template-Dateien verteilt (nur in den Defines).
  const beide = kontext + shell;
  assert.equal(beide.match(/<header class="ctx-desktop-header">/g).length, 1);
  assert.equal(beide.match(/<form class="ctx-controls"/g).length, 1);
  assert.equal(beide.match(/<nav class="ctx-tabs"/g).length, 1);
  // Die Storybook-Hüllen spiegeln Controls und Tabs nicht mehr von Hand;
  // sie kombinieren die generierten Shell-Fixtures.
  const context = read("./context.js");
  assert.doesNotMatch(context, /ctx-controls|ctx-tabs/);
  for (const fixture of ["kontext-shell-header-desktop", "kontext-shell-tabs-desktop"]) {
    assert.ok(context.includes(`fixtureHtml("${fixture}")`), `${fixture} fehlt in context.js`);
  }
});

test("Story-Module laden und referenzieren nur vorhandene Fixtures", async () => {
  const module = {
    "mobil-kopf": await import("./mobil-kopf.stories.js"),
    "mobil-navigation": await import("./mobil-navigation.stories.js"),
    "message": await import("./message.stories.js"),
    "kb": await import("./kb.stories.js"),
    "takeover": await import("./takeover.stories.js"),
    "states": await import("./states.stories.js"),
    "prototypes": await import("./prototypes.stories.js"),
    "kontext-shell": await import("./kontext-shell.stories.js"),
    "sprintzeile": await import("./sprintzeile.stories.js"),
  };
  const erwartet = {
    "mobil-kopf": ["MobileKopfKontext", "MobileKopfBoard", "LightDark"],
    "mobil-navigation": ["NavigationSprintAktiv", "NavigationBoardAktiv", "NavigationAufgabenAktivKontext"],
    "message": ["SystemStable", "UserFluechtig", "RolleAuftrag", "MobileVarianten", "MobileKompakt", "LightDark"],
    "kb": ["VorschlagInitial", "SelectedBeispiel", "AlreadyInContext", "InteraktionCreate", "LightDark"],
    "takeover": ["CreateInitial", "AppendInitial", "CreateBeispiel", "AppendBeispiel", "TakeoverModeMatrix", "CreateLightDark", "AppendLightDark"],
    "states": ["Loading", "Empty", "Error", "Summary", "SummaryMobile", "LightDark"],
    "prototypes": ["Desktop", "DesktopLight", "Mobile", "MobileLight"],
    "kontext-shell": ["Playground", "ShellHeader", "ShellHeaderOhneRollen", "ControlsPrompt", "ControlsExplain", "ControlsDesktop", "TabsKontextAktiv", "AlleZustaende", "LightDark"],
    "sprintzeile": ["Playground", "Bereit", "Laeuft", "Fertig", "Wartet", "WartetAufMensch", "ZurueckgestelltPlanung", "ZurueckgestelltLauf", "ModusMatrix", "LightDark"],
  };
  for (const [name, mod] of Object.entries(module)) {
    for (const story of erwartet[name]) {
      assert.ok(mod[story], `${name}: Story fehlt: ${story}`);
    }
  }
  // Takeover: Doppelmodus nur in der ausdrücklich benannten
  // TakeoverModeMatrix; ein kombinierendes LightDark darf nicht mehr
  // existieren (CreateLightDark/AppendLightDark je genau ein Modus).
  assert.equal(module.takeover.LightDark, undefined, "takeover: kombinierendes LightDark ist entfernt");
  for (const datei of ["mobil-kopf.stories.js", "mobil-navigation.stories.js", "message.stories.js", "kb.stories.js", "takeover.stories.js", "states.stories.js", "prototypes.stories.js", "kontext-shell.stories.js", "sprintzeile.stories.js", "context.js"]) {
    const quelle = read(`./${datei}`);
    for (const match of quelle.matchAll(/fixtureHtml\("([^"]+)"\)/g)) {
      assert.ok(fixtureHtml(match[1]), `${datei}: unbekanntes Fixture ${match[1]}`);
    }
    // Template-Literale mit ${theme} werden für beide Themes aufgelöst.
    for (const match of quelle.matchAll(/fixtureHtml\(`([^`]+)`\)/g)) {
      for (const theme of ["light", "dark"]) {
        const name = match[1].replaceAll("${theme}", theme);
        assert.ok(fixtureHtml(name), `${datei}: unbekanntes Fixture ${name}`);
      }
    }
  }
});

test("Kleine Texte auf getönten Flächen nutzen den kontraststarken Default-Token", () => {
  const dev = read("./context.css");
  const app = read("../../internal/ui/static/app.css");
  const mobile = read("../../internal/ui/static/mobile.css");
  assert.match(dev, /\.story-matrix-cell > h2\s*\{[^}]*color: var\(--color-text-default\)/s);
  assert.match(app, /body\.pilot \.ctx-kb\.selected p,\s*body\.pilot \.ctx-kb\.ctx-already p\s*\{[^}]*color: var\(--color-text-default\)/s);
  assert.match(app, /body\.pilot \.ctx-state\.ctx-error p,\s*body\.pilot \.ctx-state\.ctx-error footer,\s*body\.pilot \.ctx-error h3\s*\{[^}]*color: var\(--color-text-default\)/s);
  assert.match(app, /body\.pilot \.ctx-error\s*\{[^}]*--ctx-text: var\(--color-text-default\)/s);
  assert.match(mobile, /body\[data-mobile\] \.ctx-message\.ctx-mobile\s*\{/);
});

test("Keine alten Fixture-Texte und keine zweite Farb-/Fontquelle", () => {
  const context = read("./context.js");
  assert.doesNotMatch(context, /Login-Formular|0032-message|0005-rendering|1\.240|~860|taskRefs/);
  for (const file of ["./context.css", "./design-workflow.stories.js"]) {
    const code = read(file);
    assert.doesNotMatch(code, /#[0-9a-fA-F]{3,8}\b/, file);
    assert.doesNotMatch(code, /system-ui/, file);
  }
  const app = read("../../internal/ui/static/app.css");
  const component = app.split('/* Message-/KB-Kontext nach Penpot "03 Kontext". */')[1] || "";
  assert.doesNotMatch(component, /#[0-9a-fA-F]{3,8}\b/);
  const mobile = read("../../internal/ui/static/mobile.css");
  assert.doesNotMatch(mobile, /#[0-9a-fA-F]{3,8}\b/);
});

test("Storybook-Chrome definiert keine produktiven Kontextkomponenten erneut", () => {
  const dev = read("./context.css");
  const app = read("../../internal/ui/static/app.css");
  const mobile = read("../../internal/ui/static/mobile.css");
  const componentClasses = contextComponentClasses(app, mobile);
  assert.ok(componentClasses.has("ctx-takeover"));
  assert.ok(componentClasses.has("ctx-takeover-grid"));
  assert.deepEqual(duplicateComponentRules(dev, componentClasses), []);

  for (const rule of [
    ".ctx-takeover { display: block; }",
    ".story-scope .ctx-takeover-grid { display: grid; }",
  ]) {
    assert.ok(
      duplicateComponentRules(`${dev}\n${rule}`, componentClasses).length > 0,
      `Duplikatprüfung muss anschlagen: ${rule}`,
    );
  }
})

test("Device-Hüllen sind story-*-Kataloginfrastruktur ohne produktive Gegenstelle", () => {
  // Wächter gegen Rückbenennung: Die drei alten ctx-Device-Namen dürfen in
  // aktuellem Storybook-Quelltext/CSS nicht wieder auftauchen. Testdateien
  // sind ausgenommen, sie tragen die Verbotsliste selbst.
  const alteDeviceNamen = /(?<![\w-])(?:ctx-device|ctx-mobile-content|ctx-mobile-title-row)(?![\w-])/;
  const quelldateien = [];
  for (const wurzel of ["./", "../.storybook/"]) {
    for (const eintrag of readdirSync(new URL(wurzel, import.meta.url), { recursive: true })) {
      if (/\.(?:js|mjs|css|html|json)$/.test(eintrag) && !/\.test\.(?:js|mjs)$/.test(eintrag)) {
        quelldateien.push(`${wurzel}${eintrag}`);
      }
    }
  }
  assert.ok(quelldateien.length > 0, "Scan darf nicht leer sein");
  for (const datei of quelldateien) {
    assert.doesNotMatch(read(datei), alteDeviceNamen, `${datei}: alter Device-Klassenname ist zurückgekehrt`);
  }
  // Die neuen Hüllen stehen in Markup und CSS und haben bewusst keine
  // produktive Gegenstelle: story-* darf nicht in den produktiven UI-Quellen
  // auftauchen (keine erfundenen Go-Partials/Regeln dafür).
  const context = read("./context.js");
  const css = read("./context.css");
  const produktiveQuellen = [
    "../../internal/ui/static/app.css",
    "../../internal/ui/static/mobile.css",
    "../../internal/ui/kontext.html",
    "../../internal/ui/chrome.html",
    "../../internal/ui/components.html",
  ];
  for (const name of ["story-device", "story-mobile-content", "story-mobile-title-row"]) {
    assert.ok(context.includes(name), `context.js: Hülle ${name} fehlt im Markup`);
    assert.ok(css.includes(`.${name}`), `context.css: Hülle .${name} fehlt`);
    for (const quelle of produktiveQuellen) {
      assert.ok(!read(quelle).includes(name), `${quelle}: unerwartete produktive Gegenstelle für ${name}`);
    }
  }
  // Getrennte Bewertung bleibt erhalten: Dieselbe produktive Klasse ist
  // innerhalb eines Hüllen-Selektors als reine Positionierung erlaubt
  // (Hüllen-Kontext), außerhalb davon als Neudefinition verboten.
  const app = read("../../internal/ui/static/app.css");
  const mobile = read("../../internal/ui/static/mobile.css");
  const componentClasses = contextComponentClasses(app, mobile);
  assert.ok(componentClasses.has("ctx-summary"), "Positivkontrolle: ctx-summary muss produktiv sein");
  assert.deepEqual(
    duplicateComponentRules(".story-mobile-content > .ctx-summary { margin-bottom: 24px; }", componentClasses),
    [],
    "Hüllen-Nachfahrenregel darf nicht als produktives Duplikat gewertet werden",
  );
  assert.ok(
    duplicateComponentRules(".ctx-summary { margin-bottom: 24px; }", componentClasses).length > 0,
    "Dieselbe produktive Klasse außerhalb der Hülle muss als Duplikat anschlagen",
  );
});

test("Kontext-Kaskade erhält Einzelspalte und 72px-Navigation", () => {
  const app = read("../../internal/ui/static/app.css");
  const component = app.split('/* Message-/KB-Kontext nach Penpot "03 Kontext". */')[1] || "";
  const takeover = component.indexOf("body.pilot .ctx-takeover-grid {");
  const single = component.indexOf("body.pilot .ctx-single {");
  assert.ok(takeover >= 0 && single > takeover, "ctx-single muss nach ctx-takeover-grid stehen");
  assert.match(component, /@media \(max-width: 1200px\) \{\s*body\.pilot\.kontext \{ grid-template-columns: 72px minmax\(0, 1fr\); \}\s*\}/);
  assert.match(component, /@media \(max-width: 900px\) \{\s*body\.pilot\.kontext \{ grid-template-columns: 64px minmax\(0, 1fr\); \}\s*\}/);
});
