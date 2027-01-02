# gewerk — Handover

> Arbeitstitel. Umbenennen: Suche/Ersetze `gewerk` global.
> Zielgruppe dieses Dokuments: ein Coding-Agent, der das Repo von Null aufbaut.

## 1. Was gebaut wird

Ein Framework, das ein Entwickler in sein Git-Repo installiert und mit dem er
**Team, Board und Workflow selbst definiert**. Alle Zustände liegen als
lesbare Dateien im Repo. Agenten steuern das Board ausschließlich über die CLI.
Es gibt **keinen orchestrierenden Agenten** — der Kontext für jeden Lauf wird
deterministisch aus dem Board gerendert, und ein Mensch löst Läufe aus.

Abgrenzung: Das ist keine Workflow-Engine (kein LangGraph) und kein Issue-Tracker
(kein Jira). Es ist eine schmale Zustandsmaschine mit scharfen Gates plus ein
deterministischer Kontext-Renderer.

## 2. Nicht verhandelbare Invarianten

Diese Punkte sind das Produkt. Sie werden nicht "vereinfacht", nicht "flexibler
gemacht" und nicht durch Konfiguration aufweichbar.

1. **Der Framework besitzt das Schema.** Systemfelder im Frontmatter, die
   Semantik von Zustandsübergängen und das Event-Format kommen vom Framework,
   nicht vom Nutzer. Nutzerdaten leben in einem separaten `meta:`-Block.
2. **Das Event-Log ist die Wahrheit.** Append-only JSONL. Der Board-Zustand ist
   eine Projektion darüber. Der `state` im Frontmatter ist ein Cache.
3. **Nur die CLI schreibt Zustand.** UI und MCP sind Clients derselben
   Command-Registry, niemals eigene Schreibpfade.
4. **Kontext-Rendering ist eine reine Funktion**: `render(task, state, role, kb)`.
   Gleiche Eingabe → byte-identischer Prompt. Keine Suche, keine LLM-Aufrufe,
   keine Zeitabhängigkeit im Rendering.
5. **Berechtigungen verengen sich nur.** Auflösung ist eine Schnittmenge,
   kommutativ, ohne Spezifitätsregeln. Keine Ebene kann etwas zurückholen.
6. **Ein Lauf schreibt genau eine Ergebnisdatei**, die kein anderer Lauf anfasst.

## 3. Verzeichnislayout im Zielprojekt

```
.gewerk/
  config.ts              # Projekt-Definition (Rollen, Board, Gates, Scopes)
  schema.json            # Version des Frontmatter-Vertrags
  tasks/
    104-oauth-refresh.md         # Prosa, Menschenhand
    104/
      design.md                  # Ergebnis des Laufs in `design`
      review.security.md         # ein Lauf, eine Datei
      review.a11y.md
  events/
    2026-08.jsonl        # append-only, monatlich rotiert
    compact/
      board.json         # abgeleiteter Board-Snapshot, jederzeit löschbar (ADR 0031)
  gates/
    npm-test.sh
  views/
    board.md             # generiert, nie von Hand editieren
docs/
  glossary/              # Ubiquitous Language, ein Term pro Datei
  adr/
  ux/
brain/                   # Second Brain, nur für synthetisierende Rollen
AGENTS.md                # generiert: instruiert Agenten, nur die CLI zu nutzen
```

## 4. Architektur

### 4.1 Konfiguration

Keine eigene DSL. Typisierte TypeScript-Config im Stil von `vite.config.ts`.
`defineProject()` gibt **eine reine Datenstruktur** zurück; die wird nach JSON
serialisiert, und alles Weitere im System arbeitet ausschließlich mit dem JSON.
Die TS-Datei ist Bequemlichkeit (Autovervollständigung, Typprüfung), nicht die
einzige Eingangstür.

```ts
export default defineProject({
  roles: { /* siehe 4.5 */ },
  board: board(["backlog", "ready", "design", "doing", "review", "done"])
    .transition("ready", "doing", {
      assign: "dev",
      gates: [schema(["acceptance_criteria"])],
    })
    .transition("doing", "review", {
      gates: [cmd("npm test"), scopeCheck()],
    })
    .transition("review", "done", {
      fanout: ["reviewer-security", "reviewer-a11y"],
      gates: [quorum({ require: "all", blockOn: "any_reject" })],
      requireHuman: true,
    }),
});
```

### 4.2 Zustandsmaschine — v1 bewusst dumm

- Genau ein Start- und ein Endzustand
- Ein Übergang ist ein Kantenpaar plus Gates. Mehr nicht.
- **Keine** bedingten Verzweigungen, **keine** Schleifen im Übergang,
  **keine** Zeit-Trigger, **keine** Sub-Boards
- Wer Verzweigung braucht, schreibt ein Gate, das die Entscheidung trifft

Begründung: Sobald Verzweigung und Schleifen erlaubt sind, ist es eine
Programmiersprache und konkurriert mit LangGraph statt mit Jira.

### 4.3 Gate-Protokoll

Ein Gate ist ein **Prozess**, kein Plugin. Damit muss das Framework nichts über
Sprachen, Frameworks oder Modelle wissen.

```
stdin:   { task, from, to, workspace, event_log_tail }
stdout:  { pass: bool, reason: string, evidence?: [...] }
exit:    0 = Gate hat entschieden, !=0 = Gate selbst ist kaputt
```

Drei eingebaute Typen:
- `cmd(...)`   — deterministisch, Shell
- `schema(...)` — Struktur des Task-Files
- `judge(role, promptFile)` — Urteil, zwingend von einer **anderen** Rolle als
  der ausführenden
- `quorum({...})` — aggregiert vorhandene Ergebnisdateien mehrerer Perspektiven

### 4.4 Event-Log und OCEL

Object-centric, weil die Beziehung Run↔Task echt n:m ist (ein Run berührt
mehrere Tasks, ein Task wird von mehreren Runs bearbeitet). Eine Case-ID zu
wählen würde entweder Divergenz oder Konvergenz verschlucken.

Objekttypen: `task`, `role`, `run`, `gate`, `artifact`, `context`

**Die Board-Spalte ist kein Objekt**, sondern ein zeitveränderliches Attribut
von `task`. Nur so ist "welche Spalte war beim Request aktiv" auswertbar.

```jsonl
{"id":"e-8f2a","type":"llm_request","time":"2026-08-23T10:14:02.881Z",
 "attrs":{"model":"claude-sonnet-4-6","provider":"anthropic",
          "input":1204,"output":877,"cache_read":41902,"cache_write":6100,
          "reasoning":2310,"latency_ms":8412,"pricing_version":"2026-08"},
 "rel":[{"object":"run-3c1","qualifier":"emitted_by"},
        {"object":"task-104","qualifier":"charged_to"},
        {"object":"role-dev","qualifier":"acting_as"}]}
```

Qualifier sind bedeutungstragend: `charged_to` vs. `subject` löst später
Divergenz auf, ohne die Rohdaten anzufassen.

Schreibpfad: eigenes JSONL (append-only, git-diffbar).
Lesepfad: Konverter `log → OCEL 2.0 SQLite` als reine Projektion, für pm4py.
OCEL nicht als Schreibformat verwenden — JSON/XML sind Dokumente, SQLite ist
in Git nicht diffbar.

### 4.5 Kosten

- **Token sind Fakten, Geld ist abgeleitet.** Niemals nur einen Dollarbetrag
  speichern. Preistabelle versioniert im Repo, Umrechnung beim Auswerten.
- Token-Klassen **einzeln** speichern. Cache-Reads kosten grob ein Zehntel,
  Cache-Writes ein Vielfaches — eine naive Input-Summe liegt bei agentischen
  Workloads systematisch daneben, und zwar zulasten langer Sessions.
- **Compaction** ist ein eigener Event-Typ mit Relation nur zum `run`, nie zum
  Task. Sonst verzerrt Kontext-Management die Task-Kosten.
- Divergenz (ein Run, mehrere Tasks) **nicht beim Schreiben auflösen**. Alle
  Relationen eintragen, Aufteilungsregel erst im Analyseschritt.

### 4.6 Rollen, Gewerke, Berechtigungen

Drei unabhängige Achsen: **Gewerk** (frontend/backend/infra) × **Funktion**
(analyst/dev/reviewer) × **Zustand**. Diese werden **komponiert**, nicht
vererbt — sonst braucht man `backend-reviewer-in-review` als eigene Klasse und
hat nach vier Wochen dreißig davon. Modell: benannte Scopes wie
Utility-Classes, flach und kombinierbar.

```ts
const scope = {
  glossary: read("docs/glossary/**"),
  adr:      read("docs/adr/**"),
  ux:       read("docs/ux/**"),
  brain:    read("brain/**"),
  webCode:  write("src/web/**", "tests/web/**"),
};

const gewerk = {
  frontend: [scope.glossary, scope.adr, scope.ux, scope.webCode],
  analysis: [scope.glossary, scope.brain, scope.adr],
};

role("frontend-dev", {
  grant: gewerk.frontend,
  deny: ["**/.env*", "infra/**", ".gewerk/events/**"],
  commands: ["task.move", "task.comment", "gate.run"],
  isolation: worktree({ base: "main", branch: "task/${id}" }),
});
```

**`scope` und `deny` sind begrifflich zu trennen und dürfen nie über denselben
Mechanismus laufen:**

| | `scope` | `deny` |
|---|---|---|
| Zweck | Relevanz, Kontextkuration | echte Sicherheitsgrenze |
| Standard | eng | projektweit |
| Änderbar durch | jede Ebene | nur zentral |
| Bei Konflikt | verengt | überstimmt alles |

Grund: Wenn beides derselbe Mechanismus ist, lockert jemand eine Regel wegen zu
wenig Kontext und lockert dabei versehentlich eine echte Grenze.

Inhaltlich: Der Analyst bekommt `brain/`, weil sein Job Synthese ist. Der
Frontend-Dev bekommt ADRs und UX (Entscheidungen, an die er sich halten muss),
aber **nicht** `brain/` — sonst verhandelt er gefallene Entscheidungen neu.

**Der Agent steht an der Aufgabe, nicht das Modell.** Seit ADR 0038 trägt das
Frontmatter ein optionales Systemfeld `assignee`: die Default-Rolle der
Aufgabe. `gewerk next`, `gewerk context` und `gewerk run` ohne Rollenangabe
greifen darauf zurück; eine explizit aufgerufene Rolle geht vor. Der Wert wird
gegen die definierten Rollen geprüft (`task edit --assignee`, Formularfeld im
Aufgaben-Editor der UI) — `gewerk problems` meldet einen von Hand
geschriebenen undefinierten Namen als `assignee_unknown`. Bewusst *nicht* im
Frontmatter steht ein Modellname: Die Rollen tragen ihre Modelle über die
Kaskade (Junior/Senior-Paare), ein Modellwechsel bleibt so eine Änderung an
der Rolle statt an hunderten Aufgaben. Übergaben laufen über die Kanten:
Nimmt eine Aufgabe eine Kante mit `assign`, schreibt der Übergang diese Rolle
als assignee ins Frontmatter ([ADR 0039](docs/adr/0039-uebergang-mit-assign-uebergibt-den-assignee.md))
— der Loop kommt ohne manuelles Zuweisen aus.

### 4.7 Kontext-Rendering

```ts
role("dev", {
  layers: [
    kb("docs/conventions/**"),   // stabil
    kb("docs/glossary/**"),      // stabil
    workflow(),                  // Zustände, erlaubte Übergänge, DoD
    roleBrief("roles/dev.md"),
    taskSections(["Beschreibung", "Akzeptanzkriterien", "Architektur-Notiz"]),
    taskRefs(),                  // aus frontmatter kb: [...]
    lastRejection(),             // nur wenn aus review zurückgekommen
  ],
});
```

**Layer-Reihenfolge ist stabil → flüchtig.** Nicht kosmetisch: identisches
Präfix über viele Läufe lässt den Prompt-Cache greifen. Das ist der größte
einzelne Kostenhebel im System.

KB-Auswahl in dieser Priorität:
1. explizit im Task (`kb: [auth/oauth, glossary/Refresh-Token]`)
2. Rollen-Scope
3. Zustands-Scope

**Kein Agent durchsucht die KB zur Prompt-Bauzeit** — das würde die
Nicht-Determiniertheit durch die Hintertür wieder einführen.
`gewerk kb suggest <task> <role>` läuft stattdessen *offline*, strikt lesend
und deterministisch und schlägt einem Menschen Verweise vor (ADR 0030). Die
Entscheidung landet im Dokument, nicht im Lauf.

Grenze: Deterministisch ist die **Kontextzusammenstellung**, nicht die
**Exploration**. Welche Quelldateien relevant sind, findet der Agent selbst über
`read`/`bash` heraus. Der Prompt sagt ihm, *wer er ist, was gilt und was zu tun
ist* — nicht, was im Code steht.

### 4.8 Kein Orchestrator — die tragende Bedingung

Ohne Orchestrator muss das Ergebnis jedes Laufs **ins Dokument geschrieben
werden**, sonst startet der nächste Agent blind. Das ist keine Konvention,
sondern hart erzwungen: Jeder Lauf endet mit einem vorgeschriebenen
Artefakt-Write, und ein Gate prüft dessen Existenz und Struktur vor dem
Übergang.

Die Task-Datei wächst abschnittsweise über ihre Lebenszeit:

```markdown
## Beschreibung        <- Mensch, beim Anlegen
## Akzeptanzkriterien  <- Mensch/Analyst
## Architektur-Notiz   <- geschrieben in `design`
## Umsetzungsnotiz     <- geschrieben in `doing`
## Review-Befund       <- geschrieben in `review`
```

Der Renderer wählt pro Zustand die sichtbaren Abschnitte.

### 4.9 Parallelität

**Parallele Reviews (kein Worktree nötig).** Mehrere Perspektiven lesen denselben
Stand, jede schreibt `tasks/<id>/review.<perspektive>.md`. Datei-Existenz ist der
Koordinationsmechanismus, keine Sperren nötig. `review` ist eine Spalte mit
Teilzuständen ("2 von 3"), nicht drei Spalten.

Wichtig: Jeder Reviewer bekommt seine Perspektive gerendert **ohne** die Befunde
der anderen. Sonst Ankereffekte — drei Varianten desselben Arguments statt drei
Perspektiven. Das ist der konkrete Qualitätsvorteil des orchestratorfreien
Ansatzes.

**Parallele Ausführung (Worktree nötig).** Sobald zwei Läufe schreiben, brauchen
sie Isolation. `isolation: worktree({...})` pro Rolle, Default ist `readonly()`.
Worktrees kosten Plattenplatz, Setup-Zeit (Dependency-Install pro Worktree) und
Debugging-Aufwand — nicht in den Kern legen, sondern als Eigenschaft der
Ausführungsschicht.

Für v1: Merge zurück ist **nicht** Agentensache. Entweder eigener Übergang mit
`requireHuman: true`, oder — billiger und passender zu "v1 bewusst dumm" —
parallele Dev-Läufe nur bei disjunkten Scopes erlauben und per Gate prüfen, dass
sich die `scope`-Pfade laufender Tasks nicht überschneiden.

## 5. CLI

### 5.1 Eine Registry, alle Oberflächen

Kommandos werden **einmal als Daten** definiert; daraus generiert werden:
CLI-Parser, MCP-Tool-Schema, HTTP-Routen der UI, Referenzdoku. Parität zwischen
UI und CLI ist damit eine Eigenschaft, kein Versprechen.

```ts
export const commands = {
  "task.move": {
    args: { task: taskRef(), to: stateRef(), note: str().optional() },
    effect: (ctx, a) => ctx.transition(a.task, a.to, a.note),
    agentVisible: true,
  },
  "board.export": { /* ... */ agentVisible: false },
};
```

### 5.2 Für Agenten ausgelegt

- `--json` überall, gleicher Envelope `{ok, data, error}`.
  stdout = Daten, stderr = für Menschen.
- Fehler mit Handlungsanweisung:
  `{ok:false, error:{code:"GATE_FAILED", gate:"npm-test", allowed_next:["doing"], hint:"..."}}`
- **6–8 Verben für Agenten**, nicht vierzig. `agentVisible` ist ernst gemeint;
  Trefferquote fällt mit der Größe der Werkzeugoberfläche.
- Einstiegskommando ist `gewerk next --role=dev --json` — gibt *einen* Task plus
  gerenderten Kontext. Nicht `list`. Der Agent bekommt eine Arbeitsanweisung,
  keine Auswahl.

### 5.3 Das Kommando, das das Produkt verkauft

```
$ gewerk context --task 104 --role frontend-dev --explain

docs/ux/checkout.md        ok  gewerk:frontend -> scope.ux        1.2k tok
docs/adr/0012-auth.md      ok  task.kb[]                          0.8k tok
brain/patterns/forms.md    --  nicht in scope (analysis-only)
src/web/**                 ok  gewerk:frontend -> write
                           !!  schreibgeschuetzt: state=review
.env.local                 --  deny: role.frontend-dev
```

Vorbild ist der CSS-Inspektor, **nicht** die Kaskade: berechnetes Ergebnis plus
jede Regel, die mitgesprochen hat, mit Verwerfungsgrund. Eine Zeile pro
Entscheidung. Das ist die erste Frage nach jedem schiefgelaufenen Lauf ("was hat
er eigentlich gesehen") und in orchestrierten Systemen praktisch unbeantwortbar.

## 6. Dokument vs. CLI — Konfliktauflösung

**Prosa gehört der Datei, Zustand gehört dem Log.**

Handedits werden nicht bekämpft, sondern aufgesogen: `gewerk reconcile` erkennt
eine Abweichung zwischen Frontmatter-Cache und Log-Projektion und schreibt einen
Event mit `actor: human, source: manual_edit`. Die Häufigkeit davon ist selbst
eine nützliche Prozesskennzahl ("wie oft wird am Prozess vorbeigearbeitet").

Durchsetzung, in dieser Reihenfolge:
1. CLI so gut machen, dass direkter Dateizugriff unattraktiv ist
2. Pi-Hook auf `write`/`edit` gegen `.gewerk/events/**` und Systemfelder, mit
   Meldung "nutze `gewerk task move`" — Agenten korrigieren sich dann meist selbst
3. `pre-commit` als Netz darunter

Hinweis: Ein Agent kann technisch nicht am Schreiben gehindert werden. Pi hat
kein eingebautes Permission-System und läuft mit den Rechten des startenden
Users. Punkt 1 ist deshalb der wichtigste.

## 7. Integration mit Pi

- **Tagging:** Hook `before_provider_request` patcht Stream-Optionen (Header,
  Metadata) pro Provider-Call. Dort Task-ID, Rolle und Lane anhängen, damit die
  Antwort zuordenbar zurückkommt.
- **Usage:** Pi legt Sessions als JSONL unter `~/.pi/agent/sessions` ab;
  Assistant-Messages tragen Usage-Daten. Die Extension `pi-token-usage` ist eine
  brauchbare Parser-Vorlage. Aber: **zur Laufzeit selbst emittieren**, nicht aus
  Sessions rekonstruieren — sonst fehlt die Task-Zuordnung.
- **Lanes:** Pis Lane-Konzept (benannte Position im Konversationsbaum, höchstens
  eine Operation, parallel lauffähig) ist die natürliche Einheit für parallele
  Läufe.
- Runner-Adapter halten: Claude Code und andere müssen später ohne Kernumbau
  anschließbar sein.

## 8. Meilensteine

**M1 — Kern schließt den Kreis**
`init`, Config laden, Task-Schema, Zustandsmaschine, Event-Log, genau *ein*
Gate-Typ (`cmd`). Kein UI, keine Agenten. Erfolg = `gewerk task move` läuft
durch ein Gate und schreibt korrekte Events.

**M2 — Kontext-Renderer**
`gewerk context --explain`, Layer, Scopes, `deny`. Erfolg = byte-identische
Ausgabe bei gleicher Eingabe, Golden-File-Tests.

**M3 — Agenten-Anbindung**
`gewerk next`, Pi-Adapter, Usage-Events, Artefakt-Write-Gate. Erfolg = ein Task
läuft ohne menschliches Zutun von `ready` nach `review`.

**M4 — Auswertung**
OCEL-Export, `gewerk cost`. Erfolg = pm4py öffnet den Export, Kosten pro Rolle
und Spalte sind abfragbar.

**M5 — Parallelität und UI**
Quorum-Gate, Worktree-Isolation, lokales Board-UI als Client der Registry.

**Ab Tag eins mitlaufen lassen:** `gewerk migrate`. Der Frontmatter-Vertrag wird
sich ändern, und wenn Nutzer das Log schon in Git haben, ist eine
nicht-migrierbare Version das Ende des Projekts.

## 9. Offene Fragen

Die zuvor hier geführten Fragen zu Judge-Budget, KB-Verweisen, Event-Log und
Rendering sind mit ADR 0024 und ADR 0030–0033 entschieden und umgesetzt.
Ihre bewussten Grenzen bleiben sichtbar:

- `kb suggest` schlägt Verweise offline und lesend vor; das Ranking ist
  lexikalisch, nicht semantisch, und die Übernahme entscheidet ein Mensch.
- `event compact` baut einen abgeleiteten Board-Snapshot, während die
  monatlichen JSONL-Dateien byte-identisch bleiben. Kompaktiert wird nur der
  Board-Lesepfad, nicht der Speicher; Stats, Export und Historie lesen weiter
  jedes Rohereignis (ADR 0031).
- `render.Messages` und `context --format messages` serialisieren dieselbe
  Blockliste wie Markdown (ADR 0032). Seit ADR 0033 liefert `next` die Liste
  auf Wunsch strukturiert zurück; `run` und `judge` übergeben sie über
  `runners.<name>.context_format=messages` an einen Adapter. Markdown bleibt
  der Standard. Der ausgelieferte Pi-Adapter bleibt vorerst Markdown-only und
  lehnt Messages ausdrücklich ab, bis eine strukturerhaltende Injektion
  nachgewiesen ist.

Offen bleibt die in ADR 0013 zurückgestellte Frage, ab welchem konkreten
Worktree-Kostenproblem ein Gate auf disjunkte Scopes gerechtfertigt ist. Die
Zusammenarbeit von `assign` an Kanten und `assignee` im Frontmatter ist mit
ADR 0039 entschieden (ein Übergang mit `assign` schreibt den assignee).

## 10. Arbeitsanweisung für Claude Code

1. Lies dieses Dokument vollständig, bevor du Code schreibst.
2. Beginne mit M1. Baue **nicht** vor auf M3 oder M5.
3. Bei jedem Designkonflikt gewinnen die Invarianten aus Abschnitt 2.
4. Wenn eine Anforderung aus diesem Dokument im Widerspruch zu einer anderen
   steht: nicht selbst entscheiden, sondern nachfragen und den Widerspruch
   benennen.
5. Schreibe das ADR mit: jede Entscheidung, die dieses Dokument offen lässt,
   gehört als ADR ins Repo — das Projekt handelt von Nachvollziehbarkeit und
   sollte sich daran selbst halten.
