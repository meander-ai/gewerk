// Gemeinsame Sprint-Aktionen — genau eine Quelle für Produktion und
// Storybook.
//
// Die Go-Seite liefert diese Datei eingebettet unter /static/ aus
// (static.go) und bindet sie über den kleinen Modul-Bootstrap in
// sprints.html; Storybook importiert dieselbe Datei direkt
// (storybook/src/sprint-actions.test.js, src/browser/sprint-actions.test.mjs).
// Es gibt keine zweite Kopie der Logik.
//
// Die Endung .mjs ist bewusst gewählt: Innerhalb des storybook-Pakets gilt
// "type": "module", aber diese Datei liegt außerhalb dieses Package-Scopes —
// eine .js-Datei würde Node dort als CommonJS behandeln. .mjs ist für Node,
// Vite und Browser gleichermaßen ein eindeutiges ES-Modul; Go liefert den
// MIME-Type text/javascript aus.
//
// Verhaltensvertrag (wie die früheren Inline-Handler in sprints.html):
// POST /api/sprint/<verb> mit JSON, der Sprintname kommt aus dem aktuellen
// #sprint-seite[data-name]; für remove/retry kommt zusätzlich task aus der
// selben Zeile (closest('[data-task]').dataset.task). Die Antwort geht an die
// vorhandenen post/done-Semantiken aus chrome.html (bei ok Reload, sonst
// Fehlertext mit code/message/allowed_next/hint).
//
// Der Sprintname wird pro Aktion aktuell gelesen, nicht beim Modulladen
// gecacht: htmx/SSE tauscht das DOM aus (main#inhalt per outerHTML), und htmx
// 2.0.4 führt Skripte im getauschten Inhalt bei jedem Swap erneut aus — die
// Bindung muss daher idempotent sein und Swaps überleben. bindSprintActions
// nutzt Event-Delegation am übergebenen Root (produktiv document, das den
// Swap überlebt) und einen modulweiten WeakSet-Wächter gegen Doppelbindung.
//
// post/done/document werden erst bei der Aktion über die Umgebung aufgelöst
// (produktiv globalThis === window, wo chrome.html post/done als globale
// Funktionen definiert); der optionale Parameter umgebung macht das Modul in
// jsdom-Tests gegen ein jsdom-Window prüfbar, ohne Node-Globals zu belegen.
export async function sprintAktion(verb, extra, umgebung = globalThis) {
  const seite = umgebung.document ? umgebung.document.getElementById("sprint-seite") : null;
  const name = seite ? seite.dataset.name : undefined;
  // name steht nur im Body, wenn eine Sprint-Seite vorhanden ist; die
  // Schlüsselreihenfolge (name zuerst) entspricht dem bisherigen Inline-Code.
  const body = Object.assign(name === undefined ? {} : { name: name }, extra || {});
  const res = await umgebung.post("/api/sprint/" + verb, body);
  umgebung.done(res);
}

// gebunden merkt sich die Roots, an denen die Delegation bereits hängt
// (WeakSet: kein Eintrag hält einen Root am Leben, modulweiter Zustand
// überlebt das erneute Ausführen des Bootstraps nach einem Swap).
const gebunden = new WeakSet();

export function bindSprintActions(root, umgebung = globalThis) {
  if (gebunden.has(root)) return;
  gebunden.add(root);
  root.addEventListener("click", event => {
    const ziel = event.target;
    const knopf = ziel && ziel.closest ? ziel.closest("[data-sprint-action]") : null;
    if (!knopf) return;
    const verb = knopf.dataset.sprintAction;
    const extra = {};
    if (verb === "remove" || verb === "retry") {
      const zeile = knopf.closest("[data-task]");
      if (zeile) extra.task = zeile.dataset.task;
    }
    sprintAktion(verb, extra, umgebung);
  });
}

// installSprintAktionCompat stellt das globale aktion(verb, extra) für die
// bewusst nicht migrierten Legacy-Inline-Handler (onclick="aktion(...)" in
// den out-of-scope Zweigen von sprints.html) bereit. Es ruft dasselbe Modul
// auf — es gibt keine zweite Aktionslogik. Der Marker macht die Installation
// idempotent, wenn htmx den Bootstrap nach einem Swap erneut ausführt.
export function installSprintAktionCompat(umgebung = globalThis) {
  if (umgebung.aktion && umgebung.aktion.sprintActionsCompat) return umgebung.aktion;
  const compat = (verb, extra) => sprintAktion(verb, extra, umgebung);
  compat.sprintActionsCompat = true;
  umgebung.aktion = compat;
  return compat;
}
