# Herkunft der eingebetteten statischen Dateien

Die beiden Skripte sind unverändert von unpkg geladen und werden mit dem Binär
ausgeliefert (`static.go`). Zum Aktualisieren neu laden und die Prüfsumme hier
nachtragen.

| Datei | Paket | Version | URL | SHA-256 | Lizenz |
|---|---|---|---|---|---|
| `htmx.min.js` | htmx.org | 2.0.4 | https://unpkg.com/htmx.org@2.0.4/dist/htmx.min.js | `e209dda5c8235479f3166defc7750e1dbcd5a5c1808b7792fc2e6733768fb447` | 0BSD |
| `sse.js` | htmx-ext-sse | 2.2.2 | https://unpkg.com/htmx-ext-sse@2.2.2/sse.js | `83eca6fa0611fe2b0bf1700b424b88b5eced38ef448ef9760a2ea08fbc875611` | 0BSD (BSD Zero Clause) |

## Eigene Gestaltung

`app.css` ist eine eigene Projektdatei ohne Drittcode oder externe Ressourcen.
Die Tokens und der Scope `body.pilot` folgen dem freigegebenen Penpot-Piloten
"01 · Leer" in der Datei "Startseite Pilot" (Team `mäander`, Projekt `gewerk`).
Schriften werden nur über lokale Font-Namen mit System-Fallbacks angesprochen;
es werden keine Font-Dateien nachgeladen.

`kb-interactive.mjs` ist ebenfalls eine eigene Projektdatei ohne Drittcode:
das gemeinsame ES-Modul der KB-Takeover-Interaktion (`bindKbInteractive`).
Die Go-Seite liefert es unter `/static/kb-interactive.mjs` aus und ruft es über
den Modul-Bootstrap in `kontext.html` auf; Storybook importiert dieselbe Datei
(`storybook/src/kb.stories.js`, `kb-interaktion.test.js`) — es gibt keine zweite
Kopie. Die Endung `.mjs` hält die Datei außerhalb des storybook-Package-Scopes
eindeutig als ES-Modul (Node, Vite, Browser); der MIME-Type ist
`text/javascript` (static.go).

`sprint-actions.mjs` ist ebenso eine eigene Projektdatei ohne Drittcode: das
gemeinsame ES-Modul der Sprint-Knopf-Aktionen (`sprintAktion`,
`bindSprintActions`, `installSprintAktionCompat`). Die Go-Seite liefert es
unter `/static/sprint-actions.mjs` aus; der Modul-Bootstrap in `sprints.html`
bindet die `data-sprint-action`-Knöpfe der Pilot-/Mobile-Pfade darüber und
stellt das globale `aktion` für die unangetasteten Legacy-Inline-Handler
bereit. Storybook importiert dieselbe Datei
(`storybook/src/sprint-actions.test.js`,
`storybook/src/browser/sprint-actions.test.mjs`) — es gibt keine zweite Kopie.
Endung und MIME-Type wie bei `kb-interactive.mjs`.
