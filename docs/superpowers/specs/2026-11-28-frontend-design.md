# Frontend — Design

- Datum: 2026-11-28
- Status: Entwurf, zur Freigabe
- Betrifft: `internal/ui`, Runner-Protokoll, Config-Kaskade, Event-Log, CLI
- Bezieht sich auf: HANDOVER §1, §2, §4.5, §7; ADR 0001, 0009, 0010, 0013, 0014, 0017, 0018, 0024

## 1. Wozu

Der Entwickler, der gewerk in seinem Repo betreibt, soll **sein Agenten-Team aus
einer App heraus steuern und beobachten** können, ohne für die tägliche Arbeit
ins Terminal zu wechseln. Konkret will er:

1. sehen, wo das Projekt steht,
2. sehen, wie der Workflow aussieht (Spalten, Kanten, Gates),
3. sehen, welche Agenten es gibt und was sie dürfen,
4. sehen, welche Kosten entstehen,
5. anstehende Arbeit in **Sprints** schneiden und per Knopfdruck automatisch
   abarbeiten lassen,
6. vor allem **sehen, was schief läuft**: Fehler, Ablehnungen, Nacharbeit, und
   je Lauf, welcher Prompt wann an wen ging, über welches Modell und welche API,
   und wie der „Chat“ des Agenten verlief.

Heute gibt es ein Board-UI (`gewerk ui`) mit Board, Aufgaben und Einstellungen.
Es deckt die Einrichtung gut ab, die Beobachtung kaum. Mehrere Daten, die die
Punkte 5 und 6 brauchen, gibt es noch gar nicht (siehe §5).

## 2. Ziele, Nicht-Ziele, Anti-Ziele

**Ziele — Schritt 1 (dieses Design)**

- Sprints anlegen, befüllen, starten und anhalten — in CLI und App.
- Volle Sichtbarkeit je Aufgabe: Zeitleiste aus Zügen, Läufen, Gate-Urteilen,
  Kosten; je Lauf Prompt, Chat-Verlauf, Werkzeugaufrufe, Käfig-Ablehnungen,
  Modell und Provider (tatsächlich und laut Config).
- Probleme an einer Stelle, immer sichtbar.
- Workflow als Graph mit Zahlen aus dem Log; Bearbeiten in der Tabelle.
- Kostenansicht und erweiterte Team-Ansicht.
- Live-Aktualisierung: was ins Log kommt, erscheint ohne Neuladen.
- Die Werte, die das Verhalten steuern, sind **konfigurierbar** mit sinnvollen
  Standards (ausdrücklicher Wunsch).

**Nicht-Ziele für Schritt 1 — aber nicht verbauen**

- Rückfragen beantworten und Rechte freigeben (live oder nachträglich). Kommt in
  Schritt 2. Schritt 1 sieht die Datenform schon vor und zeigt die Einträge an.
- Roadmap. Auf später verschoben; braucht vermutlich neue Task-Felder
  (Abhängigkeiten, Meilensteine) und berührt die Grenze „kein Issue-Tracker“.

**Anti-Ziele — würde das Projekt beschädigen, auch wenn es funktioniert**

- Ein eigener Schreibpfad der App (bricht Invariante 3 / ADR 0014).
- Ein planender oder verteilender Agent (der Orchestrator, den §1 ausschließt).
- Zeitgesteuerte Sprints (§4.2: keine Zeit-Trigger).
- Process Mining / Prozessentdeckung (ADR 0010).
- Ein Build-Schritt mit Node oder ein Binary, das deutlich wächst (ADR 0001).
- Ein Sprint, der unbemerkt Geld verbrennt oder an einer Aufgabe endlos dreht.

## 3. Randbedingungen

- **Invarianten aus HANDOVER §2 gelten unverändert.** Insbesondere: das
  Event-Log ist die Wahrheit, nur die CLI schreibt Zustand, Rendern ist rein.
- **Jede neue Fähigkeit entsteht als Registry-Kommando.** Die App ruft sie über
  die erzeugten `/api/*`-Routen auf; der Routentest aus ADR 0014 deckt sie damit
  automatisch ab.
- **Lesende Seiten gehen ebenfalls durch die Registry** (`s.run(...)`, wie heute
  in `pages.go`).
- Nur `127.0.0.1`, keine Anmeldung (ADR 0014).
- Ein Binary, statisch, klein (ADR 0001).
- Runner bleiben anbieterneutral (§7); was ein Anbieter liefert, übersetzt sein
  Adapter.

## 4. Ansätze

| | Ansatz | Abwägung |
|---|---|---|
| **A** ✔ | **Go-Vorlagen wie heute + htmx + Server-Sent Events** | Eine Sprache, kein Node-Build, Binary bleibt klein, vorhandene UI-Tests laufen weiter, ADR 0014 unberührt. Reiche Client-Interaktion ist mühsamer; Drag & Drop braucht eine kleine eingebettete Bibliothek. |
| B | Eigene SPA (Svelte/React), gebaut und per `go:embed` eingebettet | Viel Interaktion leichter, große Bibliotheken. Aber zweite Sprache, Node im Build, bestehende Seiten neu, und die Gefahr, dass Logik in den Client wandert. |
| — | Desktop-App (Electron/Tauri) | Verworfen: passt nicht zu einem Werkzeug, das ins Repo wandert und auf der Rückschleife läuft. |

**Gewählt: A** — der Entwickler hat die technische Wahl überlassen; das ist die
Empfehlung. Sollte eine einzelne Ansicht später mehr brauchen, kann sie durch
eine eingebettete Komponente ersetzt werden, ohne den Rest umzubauen.

Konkret für A:
- **htmx** (eine Datei, ~15 KB) wird eingebettet und tauscht Seitenteile aus.
- **SSE-Route** `/events` schiebt neue Log-Ereignisse; Seiten abonnieren, was sie
  betrifft, und laden ihre Teile über htmx nach.
- **Workflow-Graph** wird serverseitig in Go als SVG gezeichnet (geschichtetes
  Layout; Workflows sind klein und meist kettenförmig). Keine Graph-Bibliothek.
- **Sprint-Planung per Drag & Drop**: SortableJS (klein, eingebettet) oder
  schlichtes Auswählen mit Kontrollkästchen — Wahl des Bauenden.

## 5. Was darunter fehlt (die eigentliche Arbeit)

Der größere Teil liegt nicht in der Oberfläche. Diese Bausteine braucht jeder
Ansatz gleich.

### 5.1 Sprints

- **Ein Sprint ist eine benannte, geordnete Auswahl von Aufgaben**, gespeichert
  als Datei unter `.gewerk/` (lesbar, diffbar, in Git). Termine nur als Anzeige,
  nie als Auslöser.
- Kommandos (Namen sind Vorschlag): `sprint create`, `sprint add`,
  `sprint remove`, `sprint show`, `sprint start`, `sprint stop`.
- Ereignisse ins Log: `sprint_started`, `sprint_finished` (mit Grund: fertig,
  angehalten, Kostenlimit), dazu Zurückstellen einer Aufgabe. Damit kann `stats`
  je Sprint auswerten.
- **Die Schleife** (Variante A aus dem Gespräch: ein Mensch drückt den Knopf,
  danach entscheiden nur Gates und Router):
  - Für jede Aufgabe des Sprints, die nicht `done` ist: die Rollen, die in ihrer
    Spalte handeln (`cfg.RoleActsIn`, dieselbe Regel wie `next`), bekommen einen
    `run`. Bei `fanout` läuft jede Perspektive, die noch nicht geliefert hat
    (`delivered`, wie bei `next`); eine gelieferte läuft nicht erneut.
  - **Wartet auf einen Menschen** ist eine Aufgabe, wenn in ihrer Spalte keine
    Rolle (mehr) etwas zu tun hat: keine zugewiesene Rolle, oder alle
    Perspektiven haben geliefert, oder der Agent hat übergeben und die einzig
    verbleibende Kante trägt `requireHuman`. **`requireHuman` verhindert also
    nicht, dass die Agenten der Spalte arbeiten** — Reviewer laufen, danach wartet
    die Aufgabe auf den Menschen. *(Unsere Wahl.)*
  - Der Agent bewegt die Aufgabe selbst (`task advance` im Lauf); `run` bewegt
    nichts. Gates und Router entscheiden über das Ziel, wie bisher.
  - **Versuch und Scheitern** *(unsere Wahl)*: Ein Versuch ist ein Lauf einer
    Rolle an einer Aufgabe. Er gilt als **gescheitert, wenn die Aufgabe danach
    keinen Fortschritt gemacht hat** — sie steht noch in derselben Spalte (der
    Agent hat nicht oder erfolglos übergeben) oder ist über eine Rückwärtskante
    zurück, oder der Lauf selbst ist fehlgeschlagen. Daraus folgt:
    - eine Gate-Ablehnung *innerhalb* eines Laufs, nach der ein späteres
      `advance` durchgeht, zählt nicht;
    - ein Quorum, das auf ausstehende Perspektiven wartet, zählt nicht — die
      Perspektive, die geliefert hat, hat Fortschritt gemacht;
    - eine Richter-Ablehnung zählt, wenn die Aufgabe dadurch nicht vorankommt;
    - ein Lauf, der ohne Übergabe endet, zählt — das verhindert die Endlosschleife.
  - Eine Aufgabe wird nach **n gescheiterten Versuchen in Folge** zurückgestellt
    und als Problem gemeldet; die übrigen laufen weiter. Fortschritt setzt den
    Zähler zurück.
  - **Zurückgestellt** *(unsere Wahl)* gilt nur innerhalb dieses Sprints. Jeder
    menschliche Zug an der Aufgabe hebt es auf und setzt den Zähler zurück;
    Prosa-Bearbeitungen ohne `task_moved` sind nicht Teil dieses Log-Vertrags.
    Außerdem gibt es ein Kommando zum Aufheben. Ein neuer Sprint beginnt mit
    frischem Zähler.
  - Ein **optionales Kostenlimit** verhindert den nächsten Lauf, bricht aber
    keinen laufenden ab (wie das Richter-Budget, ADR 0024).
  - Der Sprint endet, wenn keine Aufgabe mehr lauffähig ist.
  - **Eine Aufgabe gehört höchstens einem offenen Sprint an** *(unsere Wahl)*;
    `sprint add` lehnt sonst ab. Damit bearbeiten nie zwei Schleifen dieselbe
    Aufgabe, und Kosten lassen sich eindeutig zuordnen.
- **Wo die Schleife läuft:** `sprint start` startet einen eigenen Prozess
  (etwa `gewerk sprint run <name>`), damit der Sprint das Schließen der App
  überlebt und genauso aus dem Terminal funktioniert. Eine Sperre verhindert zwei
  Schleifen für denselben Sprint; `sprint stop` hält ihn an. *(Unsere Wahl; Form
  der Sperre und des Anhaltens ist dem Bauenden überlassen.)*
- „Gescheitert“ heißt für den Versuchszähler: Lauf fehlgeschlagen **oder** Gate
  hat abgelehnt **oder** die Aufgabe ist über eine Rückwärtskante zurück. *(Unsere
  Wahl.)*

### 5.2 Konfigurierbare Werte

| Wert | Standard | Bedeutung |
|---|---|---|
| `retries` | `3` | Versuche je Aufgabe, bevor sie zurückgestellt wird |
| `budget` | keins | Kostenlimit je Sprint |
| `parallel` | `1` | gleichzeitige Läufe; >1 sinnvoll mit Worktree-Isolation (ADR 0013) |
| `model` | keins | vorgesehenes Modell (siehe 5.4) |
| `ask` | `deferred` | Rückfragen-Modus, `deferred` oder `live` — **in Schritt 1 nur gelesen und angezeigt** |

Gesetzt werden sie über Ebenen; **die speziellere gewinnt** *(Ebenen je Wert:
unsere Wahl)*:

- `retries`: Projekt → Sprint → Spalte → Aufgabe.
- `budget`, `parallel`: nur Projekt → Sprint. Ein Teil-Limit je Spalte oder
  Aufgabe gibt es nicht; `parallel` je Aufgabe hätte keine Bedeutung.
- `model`, `ask`: Board → Gewerk → Spalte → Rolle → Aufgabe (die Kaskade aus
  ADR 0017).

Das ist eine **dritte Verknüpfungsregel** neben „Rechte schneiden“ und „Prompts
reihen“: *Werte überschreiben*. Sie bekommt ein eigenes ADR, damit sie nicht mit
der Schnittmengenregel für Rechte verwechselt wird — Rechte verengen weiterhin
nur.

### 5.3 Verlauf (Chat) und Prompt je Lauf

Heute: `run` schreibt den Kontext in eine Temp-Datei und löscht sie; `pi.sh`
schreibt den vollständigen Pi-Strom in eine Temp-Datei und löscht sie; vom Lauf
bleiben Nutzung und die letzten 20 Zeilen Ausgabe.

Neu:
- **Jeder Lauf hält seinen Kontext fest**: gewerk schreibt den gerenderten
  Kontext nach `.gewerk/runs/<lauf>/prompt.md`, dazu ein Hash im
  `run_started`-Ereignis. Der Hash im Log (in Git) macht prüfbar, dass die Datei
  der übergebene Kontext ist.
- **Was tatsächlich ans Modell ging**, steht am Anfang des Verlaufs: Der Runner
  schreibt die Nachrichten, die *er* hinzufügt (Arbeitsanweisung, eigener
  System-Prompt des Agenten, soweit er ihn kennt), als `message`-Einträge mit
  Rolle `system` bzw. `user` in den Verlauf. Die Laufansicht zeigt beides: den
  Kontext von gewerk und die Zusätze des Runners. Kein eigenes Protokollfeld
  dafür. *(Unsere Wahl.)*
- **Anbieterneutrales Verlaufsformat** im Runner-Protokoll: JSONL mit Einträgen
  `message` (Rolle, Text), `tool_call` (Werkzeug, Eingabe), `tool_result`,
  `tool_denied` (mit der Regel, die abgelehnt hat), `question` und
  `permission_request` — die letzten beiden **in Schritt 1 nur angezeigt**, damit
  Schritt 2 nichts umbauen muss. Der Runner meldet den Pfad seiner Verlaufsdatei
  in seinem stdout-Bericht (neues Feld), gewerk legt sie unter
  `.gewerk/runs/<lauf>/transcript.jsonl` ab.
- Der **Pi-Adapter** (`pi.sh`, `runner/pi.go`) übersetzt Pis `--mode json`-Strom
  in dieses Format, statt ihn zu löschen.
- **`.gewerk/runs/` ist standardmäßig nicht in Git** (Eintrag durch `init` und
  `migrate`; abschaltbar). Verläufe können Dateiinhalte und Geheimnisse enthalten
  und werden groß. Ins Log kommt nur der Verweis.
- Fehlt ein Verlauf (alter Lauf, anderer Runner), zeigt die App das ausdrücklich
  an, statt eine leere Fläche.

Neue Fassung des Runner-Protokolls → ADR; ältere Runner ohne das neue Feld
bleiben gültig.

### 5.4 Modell: vorgesehen und benutzt

- **Benutzt** steht schon im Log (`llm_request.model`, `.provider`).
- **Vorgesehen** ist neu: Feld `model` (und optional `provider`) in der Kaskade.
  gewerk reicht es dem Runner herein (stdin-Feld und `GEWERK_MODEL`); `pi.sh`
  nimmt es vor seinem eingebauten Standard.
- Weichen vorgesehen und benutzt ab, ist das ein Problem (siehe 6.3).

### 5.5 Live-Strom

- Eine Möglichkeit, neue Ereignisse zu beobachten, ohne das Log wiederholt ganz
  zu lesen (der `Store` hat heute `All` und `Tail`). Ob über Dateibeobachtung oder
  Abfragen in kurzen Abständen, entscheidet der Bauende. Schreiber sind mehrere
  Prozesse (CLI, Sprint-Prozess, App), also muss der Strom vom Dateisystem kommen,
  nicht aus dem Speicher eines Prozesses.

## 6. Die App

### 6.1 Gliederung (gewählt: Variante C)

```
┌──┬───────────────────────────────────────────┬──────────────────┐
│▶ │ Sprint 3 · läuft seit 14:02 · 4,12 €  [⏸] │ Probleme · 3     │
│▦ │  ✓ 104 Login-Formular        done         │ ✗ 108 Gate 3×    │
│☰ │  ⟳ 105 Passwort vergessen    läuft        │ ! 113 Modell ≠   │
│⟳ │  ⏸ 107 Mail-Templates        wartet       │ ~ Drift: 2 Edits │
│€ │  ✗ 108 Rate-Limit            zurückgest.  │                  │
│⚙ │  · 109 Logout                wartet       │                  │
└──┴───────────────────────────────────────────┴──────────────────┘
```

- **Links** eine schmale Leiste: Sprint (Start), Board, Aufgaben, Läufe, Kosten,
  Einrichten (Workflow, Team, Einstellungen).
- **Mitte**: Startseite ist der laufende Sprint. Läuft keiner: der zuletzt
  gelaufene mit Ergebnis und darüber „nächsten Sprint planen“. *(Unsere Wahl.)*
- **Rechts** dauerhaft die Probleme-Spalte; auf schmalen Bildschirmen klappt sie
  ein.

Navigationsbaum:

```
▶  Sprint          /                 laufender oder letzter Sprint
                   /sprint/          Liste, anlegen, planen
                   /sprint/{name}
▦  Board           /board
☰  Aufgaben        /aufgabe/
                   /aufgabe/{id}     Reiter: Verlauf · Beschreibung · Kontext
⟳  Läufe           /lauf/            alle Läufe, filterbar
                   /lauf/{id}        (dieselbe Laufansicht wie in der Aufgabe)
€  Kosten          /kosten
⚙  Einrichten      /workflow         Graph, Klick auf Kante → Tabelle
                   /team
                   /einstellungen/…  wie heute
   Probleme        rechte Spalte, zusätzlich /probleme als volle Liste
```

Die genauen Pfade sind dem Bauenden überlassen; die heutigen Pfade (`/`,
`/aufgabe/`, `/einstellungen/…`) sollen weiter funktionieren oder umleiten.

### 6.2 Aufgabe (gewählt: Zeitleiste links, Lauf rechts)

- Kopf: Kennung, Titel, Spalte, Sprint, Anzahl Läufe, Kosten, Status
  (z. B. „zurückgestellt nach 3 Versuchen“).
- Reiter **Verlauf** (neu, Standard), **Beschreibung**, **Kontext** (wie heute).
- Verlauf links: chronologisch alle Ereignisse der Aufgabe — angelegt, Züge,
  Läufe, Gate-Urteile (mit Meldung), Käfig-Ablehnungen, Drift, Zurückstellung.
- Rechts der gewählte Lauf: Rolle, Runner, **Modell und Provider benutzt vs.
  laut Config**, Dauer, Kosten; darunter der **Prompt** (aufklappbar, mit
  Tokenzahl) und der **Chat**: Nachrichten, Werkzeugaufrufe aufklappbar,
  Ablehnungen rot mit der Regel (wie `--explain`).
- Ein laufender Lauf aktualisiert sich live.
- Schritt 2 hängt Aktionen an einzelne Einträge der Zeitleiste; die Seite bleibt.

### 6.3 Probleme

Alles, was ein Mensch ansehen sollte, nach Schwere:

1. Aufgabe zurückgestellt nach n Versuchen
2. Lauf gescheitert (Runner kaputt, Modell antwortet nicht, Zeitlimit)
3. Kostenlimit eines Sprints erreicht
4. Gate lehnt ab (mit Anzahl)
5. Käfig-Ablehnung (`tool_denied`)
6. Modell benutzt ≠ Modell laut Config
7. Drift / `reconcile` meldet Ungelöstes

Jeder Eintrag springt in die Zeitleiste der Aufgabe an die Stelle. Woraus die
Liste berechnet wird (neues Kommando oder Teil von `stats`) und wann ein Problem
als erledigt gilt (z. B. Aufgabe hat sich danach weiterbewegt), entscheidet der
Bauende — aber es muss ein Registry-Kommando sein.

### 6.4 Workflow (gewählt: Graph zum Ansehen, Tabelle zum Ändern)

- Graph: Spalten als Knoten, Kanten mit Routing-Nummer und Marken für Gates,
  Richter, `fanout`, `requireHuman`; Rückwärtskanten gestrichelt als Nacharbeit;
  geschützte Spalten markiert.
- Darüber Zahlen aus dem Log: wie oft eine Kante genommen wurde, Ablehnungsquote
  je Gate, mittlere Liegezeit je Spalte (Quelle: `stats`).
- Klick auf eine Kante öffnet ihre Zeile in der Tabelle (heutige
  Workflow-Ansicht) zum Bearbeiten.
- **Das ist die Antwort auf „wie nutzen wir OCEL“:** gar nicht in der App. Die
  App wertet das eigene Log aus; der OCEL-Export bleibt für fremde Werkzeuge
  (ADR 0010/0011) und bekommt auf der Kostenseite einen Knopf.

### 6.5 Kosten

Summen und Verlauf über die Zeit, umschaltbar nach Sprint, Aufgabe, Rolle,
Spalte, Modell. Geld wird erst bei der Auswertung aus Tokens und Preistabelle
berechnet (§4.5); gemeldete Anbieterbeträge als Gegenprobe daneben (ADR 0009).

### 6.6 Team

Wie heute, je Agent ergänzt um das vorgesehene Modell samt Provider und seine
Bilanz aus dem Log: Läufe, Anteil, der beim Gate durchkommt, Kosten.

## 7. ADRs, die dabei entstehen

- Sprints und die Sprint-Schleife — und warum sie kein Orchestrator ist.
- Werte überschreiben als dritte Regel der Kaskade.
- Runner-Protokoll: Verlauf und Prompt je Lauf; `.gewerk/runs/` außerhalb von Git.
- Live-Strom aus dem Log.
- htmx + SSE in der App (Ergänzung zu ADR 0014).

## 8. Dem Bauenden überlassen

- Reihenfolge der Umsetzung. Naheliegend: Verlauf/Prompt je Lauf → Zeitleiste
  der Aufgabe → Probleme → Live-Strom → Sprints → Workflow-Graph → Kosten/Team.
- Dateiformat der Sprints, Kommandonamen im Einzelnen.
- Wie die Schleife gesperrt und angehalten wird.
- Graph-Layout, Diagrammdarstellung auf der Kostenseite, Drag & Drop oder
  Auswahl beim Planen.
- Genaue URL-Pfade.
- Gestaltung im Detail (Farben folgen weiter `farbe(name)` aus `pages.go`).
