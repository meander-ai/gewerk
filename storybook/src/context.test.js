import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { JSDOM } from "jsdom";
import { desktopPrototype, empty, errorState, metricsFixture, taskFixture } from "./context.js";
import { fixtureData, fixtureHtml, fixtureNames } from "./fixtures.js";

const read = path => readFileSync(new URL(path, import.meta.url), "utf8");

function contextComponentClasses(app, mobile) {
  const appStart = app.indexOf('/* Message-/KB-Kontext nach Penpot "03 Kontext". */');
  const mobileStart = mobile.indexOf("/* Message-/KB-Kontext:");
  const source = `${appStart >= 0 ? app.slice(appStart) : ""}\n${mobileStart >= 0 ? mobile.slice(mobileStart) : ""}`;
  return new Set([...source.matchAll(/\.(ctx-[a-z0-9-]+)/g)].map(match => match[1]));
}

function duplicateComponentRules(dev, componentClasses) {
  const prototypeChrome = /(?:^|[^\w-])\.(?:ctx-device|ctx-mobile-content|ctx-mobile-title-row|ctx-takeover-prototype|story-mobile-frame)(?![\w-])/;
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
  assert.match(html, /ctx-takeover-button" type="button" disabled/);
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
  // errorState parametrisiert seit D2 die Hülle aus dem Fixture state-error:
  // variable Meldung plus bestehendes error-actions-Fixture, ohne die feste
  // Beispiel-Meldung/Retry-URL des Fixtures (Rolle „gibtsnicht“).
  const story = errorState("Die Registry meldet: Projektkonfiguration ungültig.");
  assert.ok(story.startsWith('<section class="ctx-state ctx-error" role="alert">'), "Hülle aus state-error");
  assert.ok(story.includes("<h3>Kontext konnte nicht geladen werden</h3>"), "Überschrift aus state-error");
  assert.ok(story.includes("<p>Die Registry meldet: Projektkonfiguration ungültig.</p>"), "parametrisierte Meldung");
  assert.ok(story.includes(fixtureHtml("error-actions")), "error-actions-Fixture eingebettet");
  assert.doesNotMatch(story, /gibtsnicht/, "Beispiel-Meldung/Retry-URL des Fixtures ersetzt");
  // HTML-Escaping der variablen Meldung bleibt erhalten.
  assert.ok(errorState('<kaputt & "laut">').includes("<p>&lt;kaputt &amp; &quot;laut&quot;&gt;</p>"));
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

test("Empty-Fixture und Already-Karte bleiben strukturell deckungsgleich", () => {
  // Der KB-Leerzustand steht seit D1 im Partial ctxKbEmpty in
  // kontextstates.html; empty() rendert seit D2 das daraus generierte
  // Fixture kb-empty statt einer eigenen Markup-Kopie. Die Probe pinnt die
  // Texte in beiden produktiven Quellen und die Fixture-Nutzung in context.js.
  const states = read("../../internal/ui/kontextstates.html");
  const context = read("./context.js");
  const fixture = fixtureHtml("kb-empty");
  assert.match(states, /\{\{-?\s?define "ctxKbEmpty"\}\}/, "Partial ctxKbEmpty fehlt in kontextstates.html");
  for (const text of [
    "Keine KB-Vorschläge",
    "Kein lesbares Dokument teilt Begriffe mit Titel oder Text der Aufgabe.",
    "Normaler Leerzustand · der Kontext bleibt sichtbar.",
  ]) {
    assert.ok(states.includes(text), `kontextstates.html (ctxKbEmpty): ${text}`);
    assert.ok(fixture.includes(text), `kb-empty-Fixture: ${text}`);
  }
  // Die Story rendert das Fixture unverändert (Byte-Gleichheit) und hält
  // keine zweite Markup-Kopie des Leerzustands mehr in JavaScript.
  assert.equal(empty(), fixture, "empty() muss das kb-empty-Fixture bytegleich rendern");
  assert.ok(context.includes('fixtureHtml("kb-empty")'), "context.js: empty() nutzt das kb-empty-Fixture");
  assert.doesNotMatch(context, /Keine KB-Vorschläge/, "context.js: keine zweite Markup-Kopie des Leerzustands");
  // Already-Karte aus dem Partial ctxKBAlready, ohne Eingabefeld.
  const already = fixtureHtml("kb-already");
  assert.match(already, /ctx-kb ctx-success ctx-already/);
  assert.match(already, /BEREITS IM KONTEXT · KB/);
  assert.match(already, /Kein Übernehmen nötig/);
});

test("Produktive Templates verwenden die geteilten Kontext-/Chrome-Partials", () => {
  const kontext = read("../../internal/ui/kontext.html");
  const states = read("../../internal/ui/kontextstates.html");
  const beide = kontext + states;
  // Defines: die Kontext-Partiale stehen in kontext.html, die seit D1
  // extrahierten Zustands- und Inhaltsblöcke in kontextstates.html.
  for (const partial of ["ctxMessage", "ctxTakeover", "ctxErrorActions", "ctxSummary", "ctxKBSuggestion", "ctxKBAlready", "ctxLoading"]) {
    assert.match(kontext, new RegExp(`\\{\\{-?\\s?define "${partial}"\\}\\}`), `Partial fehlt in kontext.html: ${partial}`);
  }
  for (const partial of ["ctxStateNoRole", "ctxStateError", "ctxExplainReport", "ctxListHeading", "ctxMarkdownBlock", "ctxTokensFootnote", "ctxExchangeFootnote", "ctxKbError", "ctxKbEmpty", "ctxTakeoverModeNote", "ctxTakeoverReadonlyNote", "ctxTakeoverNoneNote"]) {
    assert.match(states, new RegExp(`\\{\\{-?\\s?define "${partial}"\\}\\}`), `Partial fehlt in kontextstates.html: ${partial}`);
  }
  // Aufrufe: die If/Else-Ketten rufen die Partiale in kontext.html auf.
  for (const aufruf of ['{{template "ctxMessage"', '{{template "ctxTakeover"', '{{template "ctxSummary"', '{{template "ctxKBSuggestion"', '{{template "ctxKBAlready"', '{{template "ctxLoading"', '{{template "ctxStateNoRole"', '{{template "ctxStateError"', '{{template "ctxExplainReport"', '{{template "ctxListHeading"', '{{template "ctxMarkdownBlock"', '{{template "ctxTokensFootnote"', '{{template "ctxExchangeFootnote"', '{{template "ctxKbError"', '{{template "ctxKbEmpty"', '{{template "ctxTakeoverModeNote"', '{{template "ctxTakeoverReadonlyNote"', '{{template "ctxTakeoverNoneNote"']) {
    assert.ok(kontext.includes(aufruf), `Aufruf fehlt in kontext.html: ${aufruf}`);
  }
  // Der ctxErrorActions-Aufruf steht seit D1 in den Fehlerhüllen ctxStateError
  // und ctxKbError in kontextstates.html (je genau einmal), nicht mehr in
  // kontext.html.
  assert.equal(states.match(/\{\{template "ctxErrorActions"/g).length, 2, "ctxErrorActions-Aufrufe in kontextstates.html (ctxStateError + ctxKbError)");
  assert.ok(!kontext.includes('{{template "ctxErrorActions"'), "ctxErrorActions-Aufruf darf nicht mehr in kontext.html stehen");
  // Eine Markup-Wahrheit über beide Dateien: die extrahierten Blöcke stehen
  // nur noch in den Defines, nicht zusätzlich inline an den Aufrufstellen.
  assert.equal(beide.match(/<div class="ctx-error-actions">/g).length, 1);
  assert.equal(beide.match(/<section class="ctx-summary /g).length, 1);
  assert.equal(beide.match(/<article class="ctx-kb ctx-info/g).length, 1);
  assert.equal(beide.match(/<article class="ctx-kb ctx-success ctx-already/g).length, 1);
  assert.equal(beide.match(/<h3>Kontext konnte nicht geladen werden<\/h3>/g).length, 1);
  assert.equal(beide.match(/<h3>KB-Vorschläge konnten nicht geladen werden<\/h3>/g).length, 1);
  assert.equal(beide.match(/<h3>Keine KB-Vorschläge<\/h3>/g).length, 1);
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
  assert.ok(kontext.includes('{{template "ctxTabs" .}}'), "Aufruf ctxTabs fehlt");
  assert.ok(shell.includes('{{template "ctxControls" .}}'), "Aufruf ctxControls fehlt");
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
  for (const fixture of ["kontext-shell-header", "kontext-shell-tabs"]) {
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
    "states": ["Loading", "Empty", "Error", "Summary", "SummaryMobile", "LightDark", "ZustaendeMatrix"],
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

test("ZustaendeMatrix bündelt die neun ID-freien D1-Fixtures bytegleich aus dem Generator", async () => {
  // Paket D3: die neun seit D1 ohne Story-Nutzung gebliebenen Fixtures aus
  // kontextstates.html rendern in genau einer benannten Matrix-Story
  // (states.stories.js ZustaendeMatrix). Alle neun sind ID-frei (generated-
  // HTML und Defines in kontextstates.html ohne id-Attribute, auch ohne
  // template-generierte IDs), deshalb genügt die einzelne Dark-Matrix ohne
  // LightDark. Die Probe rendert die Story im jsdom-Scope und pinnt: genau
  // eine Sektion je Fixture, die neun Namen als Überschriften und das
  // Markup je Sektion bytegleich aus fixtureHtml — kein Hand-Markup.
  const erwartet = [
    "state-no-role",
    "explain-report",
    "list-heading-blocks",
    "markdown-block",
    "tokens-footnote-messages",
    "tokens-footnote-markdown",
    "kb-error",
    "takeover-mode-note-append",
    "takeover-none-note",
  ];
  // ID-Freiheit der neun Fixtures als Voraussetzung der Matrix nochmals
  // gegen die generative Quelle gepinnt (Regression, falls je ein Define
  // eine ID bekäme, müsste die Matrix geteilt oder die Story entfernt werden).
  const states = read("../../internal/ui/kontextstates.html");
  assert.doesNotMatch(states, /\sid=/, "kontextstates.html darf keine id-Attribute tragen (Matrix-Voraussetzung)");
  for (const name of erwartet) {
    assert.doesNotMatch(fixtureHtml(name), /\sid=/, `${name}: Fixture muss ID-frei bleiben`);
  }
  const dom = new JSDOM(`<body></body>`);
  const previousDocument = globalThis.document;
  globalThis.document = dom.window.document;
  try {
    const modul = await import("./states.stories.js");
    const root = modul.ZustaendeMatrix.render();
    const abschnitte = [...root.querySelectorAll("section.ds-catalog-state")];
    assert.equal(abschnitte.length, erwartet.length, "genau eine Sektion je Fixture");
    assert.deepEqual(
      abschnitte.map(abschnitt => abschnitt.querySelector("h3").textContent),
      erwartet,
      "die neun Fixture-Namen als Überschriften in Listenreihenfolge",
    );
    for (const abschnitt of abschnitte) {
      const name = abschnitt.querySelector("h3").textContent;
      abschnitt.querySelector("h3").remove();
      assert.equal(
        abschnitt.innerHTML,
        fixtureHtml(name),
        `${name}: Sektions-Markup muss bytegleich aus dem Fixture kommen (kein Hand-Markup)`,
      );
    }
  } finally {
    if (previousDocument === undefined) delete globalThis.document;
    else globalThis.document = previousDocument;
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
