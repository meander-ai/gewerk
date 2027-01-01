# Glossar

Das Vokabular von gewerk. Jeder Eintrag nennt, was der Begriff bedeutet, wo er
im HANDOVER.md herkommt, und — wo es nicht offensichtlich ist — warum er so
und nicht anders geschnitten ist.

Nicht zu verwechseln mit `docs/glossary/`: dort steht laut §3 die Ubiquitous
Language *deines* Projekts, ein Term pro Datei, und der Kontext-Renderer sammelt
sie per `kb("docs/glossary/**")` ein. Hier steht das Vokabular des Werkzeugs.

---

## Board und Zustand

### Board
Die geordnete Folge von Spalten, durch die eine Aufgabe wandert. Steht in
`config.json` unter `board.states`. Genau ein Start- und ein Endzustand (§4.2).

Das Board ist **kein gespeicherter Zustand**, sondern eine → Projektion über
dem → Event-Log.

### Spalte (state)
Eine Position im Board. In OCEL-Begriffen ausdrücklich **kein Objekt**, sondern
ein zeitveränderliches Attribut der Aufgabe (§4.4) — nur so lässt sich später
beantworten, in welcher Spalte eine Aufgabe zum Zeitpunkt eines Modellaufrufs
stand.

### Übergang (transition)
Eine erlaubte Kante zwischen zwei Spalten, plus → Gates. §4.2: „Ein Übergang
ist ein Kantenpaar plus Gates. Mehr nicht." Keine Bedingungen, keine Schleifen,
keine Zeit-Trigger.

Was das ausschließt, wird beim Laden der Config abgelehnt statt stillschweigend
ignoriert — siehe [ADR 0003](adr/0003-strenge-der-zustandsmaschine.md).

### Startzustand, Endzustand
Die erste und letzte Spalte. Ohne Angabe der erste und letzte Eintrag aus
`board.states`. Der Endzustand darf **keine ausgehende Kante** haben; sonst
wäre er keiner.

Beide lassen sich nicht mit `board remove` entfernen — §4.2 verlangt genau
einen von jedem, und welcher der nächste sein soll, weiß nur der Nutzer.

### Abschnitt (section) — Nachtrag
Zu schreiben über `gewerk task edit <task> --section <name> --text ...` oder auf
der Aufgabenseite der UI. Geändert werden nur die Zeilen dieses Abschnitts; der
Rest der Datei bleibt unangetastet.

Ein Abschnitt, den ein `taskSections`-Layer anfordert und den es nicht gibt,
erscheint im Prompt als `(noch nicht geschrieben)` — eine Aufforderung, keine
Lücke. Die Aufgabenseite führt ihn deshalb mit auf, obwohl er in der Datei
fehlt.

### Titel
Steht im Frontmatter der Task-Datei und gilt dort. Im → Event-Log steht
zusätzlich der Titel, den die Aufgabe beim Anlegen trug; er bleibt, was er war.
Board und `task show` zeigen den aus der Datei — sonst sähe ein Umbenennen wie
ein Fehlschlag aus. Invariante 2 steht dem nicht entgegen: sie handelt vom
`state`.

### Rollenbeschreibung (roleBrief)
Die Datei, auf die der `roleBrief`-Layer einer → Rolle zeigt. Sie ist der Teil
des Prompts, den ein Mensch schreibt — der Rest wird erzeugt (`workflow`) oder
eingesammelt (`kb`, `taskSections`).

Zu lesen und zu schreiben über `gewerk role brief <rolle>`; der Pfad kommt aus
der Config und nicht vom Aufrufer. Liegt die Datei in keinem → Scope der Rolle,
ist sie da und trotzdem unsichtbar — der häufigste Fehler beim Einrichten, und
einer, den sonst nur `context --explain` meldet.

### Gewerk
Eine Gruppe von **Agenten**, die für bestimmte Spalten zuständig ist. Die Ebene
zwischen Board und Agent (ADR 0017). Sie beantwortet zwei Fragen auf einmal:
wer hier arbeitet, und was hier gilt.

**Achtung, doppelt belegt.** HANDOVER.md §4.6 nennt eine Gruppe von → Scopes
„Gewerk" (`gewerk.frontend = [scope.adr, scope.ux]`). Die heißt in dieser
Config → Bundle. Ab ADR 0017 meint „Gewerk" die Agentengruppe.

Ein Gewerk wirkt nur, wo es zuständig ist: eines, in dem die Rolle zwar steht,
das aber für eine andere Spalte gilt, trägt weder Text noch Einschränkung bei.
Und es **gewährt nichts** — es schneidet. Wer einer Gruppe etwas geben will,
gibt es den Rollen oder dem Board.

### Kaskade
Board → Gewerk → Spalte → Rolle → Aufgabe. Jede Ebene trägt zum Prompt bei und
zu den Rechten. Die Regel in einem Satz: **nur die Rolle gewährt, alle anderen
verengen.** Wer nichts sagt, ist das Universum.

Beim Prompt ist die Reihenfolge Leseordnung (allgemein nach speziell), bei den
Rechten ist sie bedeutungslos — eine Schnittmenge ist kommutativ, und §2
Invariante 5 verlangt genau das.

### Brief
Der Beitrag einer Ebene zum Prompt: `board.brief`, `gewerke.<name>.brief`,
`states.<spalte>.brief` und der `roleBrief`-Layer. Eine Datei, kein Text in der
Config — sie soll sich schreiben lassen wie jede andere Prosa im Repo.

### Router
Ein Prozess, der beim Verlassen einer Spalte entscheidet, wohin die Aufgabe
geht. Er hängt an der **Spalte**, nicht an einer → Kante: zu dem Zeitpunkt ist
noch keine gewählt, das ist ja die Frage.

Anders als ein `cmd`-Gate ist er ein Protokoll-Prozess nach §4.3 — stdout ist
das Urteil, ein Exitcode != 0 ein Defekt. Er bekommt `allowed_next` und
antwortet `{pass, reason, next?}`. `pass: false` hält die Aufgabe zurück,
`next` wählt, ein fehlendes `next` heißt „entscheide du". Nur → `advance` ruft
ihn auf. Siehe [ADR 0016](adr/0016-advance-das-gate-entscheidet-wohin.md).

### advance
`gewerk task advance <task>` — die Meldung „fertig", ohne Ziel. Für Agenten an
die Stelle von `task move` getreten (§5.2: „eine Arbeitsanweisung, keine
Auswahl"). Das Ziel bestimmen → Router und die Kantenreihenfolge.

### Zustandsblock (states) — Nachtrag
Zu schreiben über `gewerk config set states <spalte> --spec '{"readonly": true}'`
oder auf der Team-Seite. Auf ihn zeigt nichts, er ist eine Einschränkung und
keine Zusage — ihn wegzunehmen weitet, statt zu brechen.

Eine Spalte lässt sich nicht entfernen, solange ein Block auf sie zeigt: das
Ergebnis wäre eine Regel für eine Spalte, die es nicht mehr gibt.

### Verzweigung
Zwei oder mehr ausgehende → Kanten aus derselben Spalte. Sie ist die Grundlage
der → Routing-Tabelle und entsteht **nicht** durch `board add`: das hängt beim
Einfügen die vorhandenen Kanten um und baut damit immer eine Kette. Eine zweite
Kante schreibt `gewerk transition set` — oder die Workflow-Seite.

### Routing-Tabelle
Die Reihenfolge in `transitions`, gelesen als das, was → `advance` daraus
macht: erste Kante, deren Gates alle bestehen, gewinnt. Eine Kante ohne Gates
fängt alles ab, was hinter ihr steht — sie gehört ans Ende.

Rückwärtskanten stehen nicht in der Tabelle: Nacharbeit ist eine Entscheidung,
kein Standardweg. Ein Router darf sie trotzdem wählen.

### Gestrandet (stranded)
Eine Aufgabe in einer Spalte, die `board.states` nicht mehr kennt. Entsteht,
wenn jemand die Config von Hand kürzt, ohne die Aufgaben darin abzuräumen: sie
stehen im → Event-Log, aber auf keinem Board, und aus einem unbekannten Zustand
führt keine → Kante.

`board show` meldet sie unter dem Board, `task move` antwortet mit
`TASK_STRANDED`. Zurück führen zwei Wege, beide in der Handlungsanweisung:
`board add <spalte>` holt die Spalte wieder, `board remove <spalte> --to
<ziel>` räumt sie ab. Siehe
[ADR 0015](adr/0015-spalten-aendern-ohne-die-config-zu-verlieren.md).

### Eigenschaften wandern mit dem Ziel
Die Regel, nach der `board add` und `board remove` fremde Kanten umhängen.
Gates, `assign` und `requireHuman` beschreiben, was beim *Ankommen* gilt, und
bleiben deshalb an der Kante, die ihr ursprüngliches Ziel behält:
`review --requireHuman--> done` wird durch `board add deploy` zu
`review --> deploy --requireHuman--> done`. Beim Entfernen gilt dieselbe Regel
rückwärts, weshalb sich `add x` und `remove x` byteweise aufheben.

### Aufgabe (task)
Eine Arbeitseinheit. Besteht aus einer Datei
(`.gewerk/tasks/104-oauth-refresh.md`) und einem Verzeichnis für ihre
Ergebnisse (`.gewerk/tasks/104/`).

Die Kennung ist der Präfix des Dateinamens. Sie muss nicht numerisch sein.

### Task-Datei
Markdown mit YAML-Frontmatter. Die Prosa gehört dem Menschen, der Zustand dem
Log (§6).

Sie **wächst abschnittsweise** über die Lebenszeit der Aufgabe (§4.8):
`## Beschreibung` beim Anlegen, `## Architektur-Notiz` im Zustand `design`,
`## Umsetzungsnotiz` in `doing`, und so fort.

Ihr **Name trägt die Kennung** (`104-oauth-refresh.md`, §3): darüber sucht die
Zustandsmaschine sie. Trägt er sie nicht, ist die Karte für jeden Zug
unerreichbar, und `gewerk task rename` stellt den Namen her — aber nur für
Dateien, die unauffindbar sind. Ein Slug, der nicht mehr zum Titel passt, ist
kein Mangel: auffindbar genügt (ADR 0023).

### Frontmatter
Der YAML-Block am Kopf der Task-Datei. §2, Invariante 1: „Der Framework besitzt
das Schema." Ein unbekanntes Feld auf oberster Ebene wird **abgelehnt**, mit
Verweis auf → `meta`. Ein stillschweigend ignoriertes Feld wäre die schlechtere
Antwort — der Nutzer glaubte dann, es hätte eine Wirkung.

### Systemfeld
`id`, `title`, `state`, `kb`, `schema`, `meta`. Mehr gibt es nicht. Der Vertrag
darüber steht in `.gewerk/schema.json` und trägt eine → Schemaversion, an der
sich `gewerk migrate` orientiert.

### Schemaversion
`schema` im Frontmatter, `version` in der Config. Zwei Linien, nicht eine: eine
Änderung am Frontmatter-Vertrag muss die Config nicht berühren.

**0 heißt unversioniert** — eine Datei, die nie durch die Hand des Frameworks
ging. Das ist eine Angabe und keine fehlende: `gewerk migrate` hebt sie auf 1.

Ein Migrationsschritt führt um genau eine Version weiter; der Weg von 1 nach 3
ist die Kette 1→2→3, und eine Lücke heißt „kein Weg" (ADR 0020). Das Ziel ist
immer die Version des laufenden Programms — ein Dokument, das neuer ist, wird
gemeldet und nicht angefasst.

### meta
Der Block im Frontmatter, der dir gehört. Das Framework liest hier nichts und
schreibt hier nichts — es reicht ihn unverändert durch.

### Fremdfeld
Ein Feld auf der obersten Ebene des → Frontmatters, das das Framework nicht
kennt. `Load` lehnt es ab — die Datei lädt dann überhaupt nicht, und weder
`migrate` noch `task adopt` noch `reconcile` kommen weiter.

`gewerk task import` legt es unter → `meta`, mit seinem Wortlaut: Listen,
Verschachtelung und Kommentare bleiben, die Einrückung kommt aus dem
vorhandenen Block (ADR 0022). Mehr tut es nicht — Namen umbenennen und Werte
abbilden ist eine Abbildung zwischen zwei Prozessmodellen, und die erfindet
kein Framework.

### Abschnitt (section)
Eine `##`-Überschrift in der Task-Datei oder in einem → Artefakt. Der
Kontext-Renderer wählt pro Zustand die sichtbaren Abschnitte; das
→ artifact-Gate verlangt bestimmte.

Eine vorhandene, aber leere Überschrift zählt als **fehlend**: sie erfüllt die
Bedingung aus §4.8 nicht, dass das Ergebnis im Dokument steht.

---

## Das Log

### Event
Ein Eintrag im Log. Trägt Kennung, Typ, Zeit, Attribute und → Relationen. Eine
Zeile JSON, angehängt, nie geändert.

Die Kennung ist ein Hash über Inhalt **und** Schreibversatz — inhaltsgleiche
Ereignisse in derselben Millisekunde bekämen sonst dieselbe.

### Event-Log
`.gewerk/events/2026-08.jsonl`, monatlich rotiert, append-only, git-diffbar.

§2, Invariante 2: **das Log ist die Wahrheit.** Nicht ein Protokoll neben dem
Zustand, sondern der Zustand selbst.

### Board-Snapshot
`.gewerk/events/compact/board.json` ist ein abgeleiteter, jederzeit löschbarer
Cache der Board-Projektion. `gewerk event compact` berichtet nur; `--write`
schreibt ihn atomar. Die monatlichen Rohdateien bleiben byte-identisch und
`Stamp` unverändert. Kompaktiert wird nur der Board-Lesepfad, nicht der
Speicher; Stats, Export und Historie lesen weiter das volle Rohlog. Bei einem
unbrauchbaren Snapshot fällt der Leser auf die volle Projektion zurück
([ADR 0031](adr/0031-event-log-lesepfad-mit-snapshots-kompaktieren.md)).

### Projektion
Die reine Funktion, die das Log zum Board-Zustand faltet. Keine Dateien, keine
Uhr, kein Zufall: dieselben Ereignisse ergeben immer dasselbe Board.

Wer den Ist-Zustand einer Aufgabe wissen will, fragt hier — nie das
→ Frontmatter.

### Cache
Der `state` im Frontmatter. Eine Bequemlichkeit für Menschen und `grep`, keine
Quelle. Wer ihn von Hand ändert, ändert nichts.

### Abweichung (drift)
Wenn Frontmatter und Projektion auseinanderlaufen. Wird als Ereignis
festgehalten, weil §6 die Häufigkeit davon selbst eine nützliche Prozesskennzahl
nennt: „wie oft wird am Prozess vorbeigearbeitet".

Aufgesogen wird sie von `gewerk reconcile` (§6), und zwar in genau eine
Richtung: die Datei folgt dem Log. Aus einem von Hand geschriebenen `state`
wird kein Zug — das wäre ein Weg um jedes Gate (ADR 0019). Ausnahme auf
ausdrücklichen Zuruf: `reconcile --move` versucht den Handedit als Zug *durch*
die Gates und lässt die Datei nur dann dem Log folgen, wenn er nicht durchgeht.

### Aufnehmen (adopt)
Eine vorhandene Task-Datei ins Log heben: ein `task_created` mit `title` und
`state` aus dem Frontmatter, `actor: human`, `source: manual_edit`. Die Datei
wird nicht angefasst.

Der eine Fall, in dem eine Datei einen Zustand **bestimmt** — weil es keine
Projektion gibt, der sie widerspräche. Aufgenommen wird eine Karte genau
einmal; danach gilt das Log, und ein Handedit ist wieder eine → Abweichung.

Eng begrenzt: nur Menschen, nur Spalten, die das Board kennt, nur Karten ohne
Log-Geschichte (ADR 0021). `task create` dagegen legt eine *neue* Aufgabe an
und lehnt ab, wenn zu der Kennung schon eine Datei liegt.

### Objekt
Ein Ding, auf das sich Ereignisse beziehen: `task-104`, `role-dev`, `run-3c1`,
`gate-tests`. §4.4 nennt als Typen task, role, run, gate, artifact, context.

Die → Spalte ist ausdrücklich **keines**.

### Relation, Qualifier
Die Verbindung eines Ereignisses zu einem Objekt, mit einem benannten
Verhältnis. §4.4: „Qualifier sind bedeutungstragend: `charged_to` vs. `subject`
löst später Divergenz auf, ohne die Rohdaten anzufassen."

Verwendete Qualifier:

| Qualifier | Bedeutung |
|---|---|
| `subject` | die Aufgabe, um die es geht — **nur diese** bewegt das Board |
| `charged_to` | die Aufgabe, der ein Verbrauch zugerechnet wird |
| `works_on` | die Aufgabe, an der ein Lauf arbeitet |
| `acting_as` | die handelnde Rolle |
| `emitted_by` | der Lauf, aus dem ein Ereignis stammt |
| `evaluated_by` | das Gate, das geurteilt hat |
| `assigned_to` | die Rolle, der ein Übergang zufällt |

---

## Gates

### Gate
Eine Bedingung an einer Kante. §4.3: „Ein Gate ist ein **Prozess**, kein
Plugin. Damit muss das Framework nichts über Sprachen, Frameworks oder Modelle
wissen."

Gates laufen in der angegebenen Reihenfolge; das erste, das ablehnt, bricht ab.

### Urteil vs. Defekt
Zwei verschiedene Fehlschläge, mit zwei verschiedenen Fehlercodes:

- **`GATE_FAILED`** — das Gate hat entschieden. Die Aufgabe erfüllt die
  Bedingung nicht.
- **`GATE_BROKEN`** — das Gate selbst ist kaputt (nicht startbar,
  Zeitüberschreitung).

Die Unterscheidung ist nicht kosmetisch: ein hängendes Gate als „abgelehnt" zu
melden schickt dich in die falsche Richtung — du suchst den Fehler in deiner
Aufgabe, während das Gate kaputt ist.

### cmd-Gate
Eine Shell-Zeile. Exitcode 0 heißt bestanden, alles andere abgelehnt.

Das weicht vom Protokoll in §4.3 ab, das „exit != 0 = Gate ist kaputt" sagt.
Der Widerspruch ist benannt und aufgelöst in
[ADR 0004](adr/0004-cmd-gate-exitcode.md): `cmd` ist ein Adapter auf
Shell-Konventionen, kein Protokoll-Gate — `npm test` gibt kein JSON aus, und
ein fehlgeschlagener Test ist sein Befund, nicht sein Versagen.

### artifact-Gate
Prüft die Ergebnisdatei eines Laufs auf Existenz und Struktur. §4.8 nennt das
die tragende Bedingung des orchestratorfreien Ansatzes.

### quorum-Gate
Fasst die Ergebnisse mehrerer → Perspektiven zusammen. Braucht einen → Fanout
an derselben Kante.

`require: "all"` meint die Rollen, die **heute** im Fanout stehen — die Config
ist der Vertrag, die Dateien auf der Platte sind ihr Niederschlag.

`blockOn: "any_reject"` heißt: eine einzelne Ablehnung hält auf, auch wenn die
Zahl erreicht ist. Sonst ließe sich ein Einwand überstimmen, und eine
Perspektive, die überstimmt werden kann, ist keine.

### Gate-Protokoll
```
stdin:   { task, from, to, workspace, event_log_tail }
stdout:  { pass: bool, reason: string, evidence?: [...] }
exit:    0 = Gate hat entschieden, != 0 = Gate selbst ist kaputt
```
Zusätzlich stehen `GEWERK_TASK`, `GEWERK_FROM`, `GEWERK_TO` und `GEWERK_GATE`
in der Umgebung, damit ein Shell-Gate ohne JSON-Parsing auskommt.

---

## Rollen und Rechte

### Rolle
Wer arbeitet. Komponiert → Scopes, nennt ihre → Kommandofläche, ihre → Layer
und optional einen → Runner und → Isolation.

Rollen **erben nicht**. §4.6 begründet das: sonst braucht man
`backend-reviewer-in-review` als eigene Klasse und hat nach vier Wochen
dreißig davon.

### Die drei Achsen
§4.6: **Gewerk** (frontend/backend/infra) × **Funktion**
(analyst/dev/reviewer) × **Zustand**. Sie werden komponiert, nicht vererbt.

In der Config: die ersten beiden als → Bundles, die dritte als `states`-Eintrag.

### Scope
Eine benannte Pfadmenge mit `read` und/oder `write`. Flach — ein Scope verweist
nie auf einen anderen.

Zweck ist **Relevanz, Kontextkuration** (§4.6). Nicht Sicherheit; dafür gibt es
→ Deny.

### Bundle
Eine benannte Zusammenstellung von Scopes. Innerhalb eines Bundles werden sie
**vereinigt**; verengt wird erst zwischen den Achsen.

### Grant
Was eine Rolle bekommt: eine Liste von Scope- oder Bundle-Namen. Standard ist
**eng** — wer nichts nennt, bekommt nichts.

### Deny
Die Sicherheitsgrenze. §4.6 trennt sie scharf von → Scope:

| | `scope` | `deny` |
|---|---|---|
| Zweck | Relevanz, Kontextkuration | echte Sicherheitsgrenze |
| Standard | eng | projektweit |
| Änderbar durch | jede Ebene | nur zentral |
| Bei Konflikt | verengt | überstimmt alles |

Der Grund für die Trennung steht ebenfalls dort: „Wenn beides derselbe
Mechanismus ist, lockert jemand eine Regel wegen zu wenig Kontext und lockert
dabei versehentlich eine echte Grenze."

Es gibt **kein** `allow` und **kein** `widen`. Dass es sie nicht gibt, ist die
Zusage aus Invariante 5.

### Auflösung
Wie aus den Achsen die tatsächlichen Rechte werden. §2, Invariante 5:
„Schnittmenge, kommutativ, ohne Spezifitätsregeln."

Der Nullwert einer Pfadmenge ist deshalb das **Universum**, nicht die leere
Menge — nur so ist er das neutrale Element und der Operator braucht keine
Fallunterscheidung. „Abwesend heißt überspringen" wäre genau die
Spezifitätsregel, die der Satz ausschließt. Siehe
[ADR 0006](adr/0006-berechtigungen.md).

### Kommandofläche (commands)
Die Kommandos, die eine Rolle aufrufen darf. §5.2: „6–8 Verben für Agenten,
nicht vierzig. `agentVisible` ist ernst gemeint; Trefferquote fällt mit der
Größe der Werkzeugoberfläche."

Geprüft an **einer** Stelle, vor jedem Kommando — ein neu hinzugefügtes
Kommando ist damit standardmäßig geschützt statt standardmäßig offen. Gilt nur
für Agenten; sie beschränkt die Werkzeugoberfläche, nicht Personen.

---

## Kontext

### Kontext-Renderer
Baut aus Aufgabe, Zustand, Rolle und Wissensbasis den Prompt eines Laufs.

§2, Invariante 4: eine **reine Funktion**. Gleiche Eingabe → byte-identischer
Prompt. Keine Suche, keine LLM-Aufrufe, keine Zeitabhängigkeit.

Erzwungen über die Paketgrenze: `internal/render` liest keine Datei, kennt
keine Uhr und fragt kein Log. Alles Unreine liegt in `internal/assemble`.

### Layer
Ein Baustein des Kontexts. Sechs Typen (§4.7):

| Typ | Inhalt |
|---|---|
| `kb` | Dokumente nach Glob-Muster |
| `workflow` | Spalten, erlaubte Übergänge, Bedingungen |
| `roleBrief` | die Rollenbeschreibung |
| `taskSections` | benannte Abschnitte der Task-Datei |
| `taskRefs` | die `kb:`-Einträge aus dem Frontmatter |
| `lastRejection` | die letzte Rückweisung, falls die Aufgabe rückwärts kam |

### stabil → flüchtig
Die Reihenfolge der Layer. §4.7: „Nicht kosmetisch: identisches Präfix über
viele Läufe lässt den Prompt-Cache greifen. Das ist der größte einzelne
Kostenhebel im System."

`kb`, `workflow` und `roleBrief` sind stabil; der Rest hängt an der Aufgabe.
Deshalb steht auch die Aufgabenkennung **am Ende** des gerenderten Kontexts und
nicht als Überschrift.

### cachefähiges Präfix
Der zusammenhängende stabile Teil am Anfang. `context --explain` weist aus, wie
groß er tatsächlich ist.

### Block
Ein gerenderter Abschnitt. Die Blockliste ist die stabile Schnittstelle;
Markdown und die Message-Liste sind zwei Serialisierungen davon
([ADR 0005](adr/0005-rendering-format.md),
[ADR 0032](adr/0032-message-liste-als-zweite-serialisierung.md)).
`context --format messages` gibt die zweite Form aus. Markdown bleibt Standard;
`next` liefert die Liste seit [ADR 0033](adr/0033-runner-integration-der-message-liste.md)
auf Wunsch strukturiert zurück, `run` und `judge` übergeben sie über
`runners.<name>.context_format=messages` an einen Adapter. Der ausgelieferte
Pi-Adapter bleibt vorerst Markdown-only.

### Wissensbasis (kb)
Dokumente, die in den Kontext wandern. Auswahl in dieser Priorität (§4.7):
1. explizit im Task (`kb: [...]`)
2. Rollen-Scope
3. Zustands-Scope

**Kein Agent durchsucht die KB zur Prompt-Bauzeit** — das würde die
Nicht-Determiniertheit durch die Hintertür einführen.

Was deterministisch ist, ist die *Kontextzusammenstellung*, nicht die
*Exploration*: welche Quelldateien relevant sind, findet der Agent selbst über
`read` und `bash` heraus.

### kb suggest
`gewerk kb suggest <task> <role>` — der Offline-Gegenpart zum Verbot oben
(§4.7, [ADR 0030](adr/0030-kb-verweise-offline-vorschlagen.md)). Das Kommando
ist strikt lesend (kein `--write`, kein LLM, kein Netz) und schlägt einem
**Menschen** Verweise für das `kb:`-Frontmatter vor; die Entscheidung landet im
Dokument, nicht im Lauf. Vorgeschlagen wird nur, was die Rolle in der Spalte der
Aufgabe über dieselbe Kaskade wie `context` lesen darf (inklusive `deny` und
task `grant`). Das Ranking ist deterministisch: gemeinsame Begriffe aus
Task-Titel/-Text und Dokumentpfad/-titel/-inhalt, stabil sortiert, jeder
Treffer mit Begründung. Bereits in `kb:` referenzierte Dokumente werden nicht
doppelt vorgeschlagen; die sichtbare Referenzliste nennt nur für die Rolle
lesbare Pfade. Treffer, die die Rolle über ihre Layer ohnehin im Kontext hat,
werden nicht pauschal als wertlos einsortiert: Der Kontext wird mit und ohne
den zusätzlichen Verweis gerendert und verglichen (Blöcke inkl.
Kind/Stable/Reihenfolge und Markdown). Byte-gleicher Kontext bleibt als
`already_in_context` gekennzeichnet; eine echte Änderung — etwa eine
Verschiebung in ein früher stehendes `taskRefs` — wird ein Vorschlag mit
Begründung, deren Stable-/Cache-Präfix-Aussagen aus dem Vergleich stammen.
Schlägt der Vergleich fehl, bricht das Kommando mit Fehler ab. Die Übernahme
nennt nur die neuen Pfade: Bei vorhandenem `kb:`-Schlüssel (auch leerem,
erkannt am Frontmatter) verweist `take_over.mode: "append"` auf die manuelle
Übernahme in die vorhandene Liste, ohne Originale zu wiederholen oder einen
für Flow-Stil beziehungsweise Einrückung ungültigen YAML-Block vorzugeben.
Ohne Schlüssel gibt es einen vollständigen neuen Block (`mode: "create"`).
Dieselbe Struktur liegt als `take_over` im JSON.
Keine Treffer sind ein normaler leerer Bericht. `--json`
liefert denselben Bericht über den normalen Envelope.

---

## Läufe und Agenten

### Lauf (run)
Eine Ausführung eines Agenten für eine Aufgabe in einer Rolle. Ein Objekt im
Log, mit Anfang und Ende.

`gewerk run` **bewegt nichts.** §4.8: es gibt keinen Orchestrator. Der Lauf
startet und protokolliert; den Übergang löst der Agent selbst über die CLI aus,
und dort prüfen die Gates.

### Runner
Ein Prozess, der einen Agenten startet. Dieselbe Bauform wie ein Gate, aus
demselben Grund — das Framework soll nichts über Modelle wissen.

```
stdin markdown: { run, task, role, state, context, context_file, allowed_next, ... }
stdin messages: { run, task, role, state, context_format: "messages", messages, context_file, ... }
stdout:         { usage: [...], compactions: [...], errors: [...], note }
exit:           0 = gelaufen, != 0 = der Runner ist kaputt
```

Die beiden stdin-Formen sind Alternativen, nicht zwei Kontextkopien: Markdown
nutzt `context` und `prompt.md`, Messages nutzt `messages` und `messages.json`.
`context_file` zeigt jeweils auf die ausgewählte Datei.

Anders als bei einem cmd-Gate ist ein Exitcode ungleich null hier **kein
Urteil**: ein Runner entscheidet nichts über die Aufgabe.

### Adapter
Das Skript, das einen bestimmten Agenten anspricht — `.gewerk/runners/pi.sh`.
Es gehört dir; `init` legt es an und überschreibt es nie.

Umgebung, die es vorfindet: `GEWERK_ROOT`, `GEWERK_WORKSPACE`, `GEWERK_RUN`,
`GEWERK_TASK`, `GEWERK_ROLE`, `GEWERK_STATE`, `GEWERK_CONTEXT_FILE`,
`GEWERK_CONTEXT_FORMAT`, `GEWERK_ALLOWED_NEXT`, `GEWERK_ARTIFACT`,
`GEWERK_ARTIFACT_SECTIONS`. `GEWERK_CONTEXT_FORMAT` ist leer oder `markdown`
für den alten Pfad und `messages` für die strukturierte Form.

In der Befehlszeile werden `${root}` und `${workspace}` eingesetzt.

### Artefakt
Die Ergebnisdatei eines Laufs, in `.gewerk/tasks/<id>/`.

§2, Invariante 6: **ein Lauf schreibt genau eine**, die kein anderer anfasst.
Datei-Existenz ist damit ein Koordinationsmechanismus, der ohne Sperren
auskommt.

### Artefakt-Write
Die Pflicht jedes Laufs, sein Ergebnis ins Dokument zu schreiben. §4.8 nennt
das die tragende Bedingung: „Ohne Orchestrator muss das Ergebnis jedes Laufs
ins Dokument geschrieben werden, sonst startet der nächste Agent blind. Das ist
keine Konvention, sondern hart erzwungen."

Erzwungen vom → artifact-Gate.

### Isolation
Wo ein Lauf arbeitet. Standard: im Projekt selbst (§4.9 nennt das
`readonly()`). Mit `worktree` in einem eigenen Git-Worktree.

### Worktree
Ein zweiter Auscheckstand desselben Repositorys. Der **Code** wandert mit, der
**Zustand** nicht: Event-Log, Config und Artefakte bleiben im echten Projekt.

Andernfalls gäbe es nach drei parallelen Läufen vier Logs, die nichts
voneinander wissen — und keine Wahrheit mehr, sondern vier. Siehe
[ADR 0013](adr/0013-worktrees-trennen-code-vom-zustand.md).

Zurückführen ist **Menschensache** (§4.9). Der Worktree bleibt stehen.

---

## Fanout

### Fanout
Mehrere Rollen, die vor einem Übergang jede für sich ein Ergebnis schreiben.
Steht an der Kante, nicht am Gate.

§4.9: `review` bleibt **eine Spalte mit Teilzuständen**, nicht drei Spalten.

### Perspektive
Eine Rolle im Fanout. Schreibt ihre eigene Datei
(`review.sec.md`, `review.a11y.md`).

### Teilzustand
Der Stand einer Fanout-Spalte: „2 von 3". `task show`, `next` und `board show`
zeigen ihn samt der offenen Namen.

### Ankereffekt
Was passiert, wenn eine Perspektive die Befunde der anderen sieht: §4.9 — „drei
Varianten desselben Arguments statt drei Perspektiven".

Die Sperre dagegen ist **nicht abschaltbar** und läuft über → Deny, nicht über
den Scope: wer seinen Scope weitstellt, weil ihm Kontext fehlt, holte sich die
Nachbarbefunde sonst versehentlich zurück. Siehe
[ADR 0012](adr/0012-fanout-und-quorum.md).

`context --explain` nennt den Grund, statt die Datei nur wegzulassen:
```
.gewerk/tasks/104/review.a11y.md  --  deny: fanout: fremde Perspektive
```

---

## Kosten und Auswertung

### Nutzungsereignis (llm_request)
Ein Provider-Aufruf im Log. §4.5: **Token sind Fakten, Geld ist abgeleitet.**

### Token-Klassen
`input`, `output`, `cache_read`, `cache_write`, `cache_write_1h`, `reasoning` —
einzeln geführt, weil sie einzeln kosten. §4.5: „Cache-Reads kosten grob ein
Zehntel, Cache-Writes ein Vielfaches — eine naive Input-Summe liegt bei
agentischen Workloads systematisch daneben."

Zwei davon sind **Teilmengen**, keine Zusätze: `reasoning` steckt in `output`,
`cache_write_1h` in `cache_write`. Aufsummieren zählte doppelt.

### Preistabelle
`.gewerk/pricing.json`, versioniert im Repo. Jedes Nutzungsereignis stempelt
ihre Version, damit später nachvollziehbar bleibt, welche Sätze galten.

Ein `null`-Satz heißt „nicht nachgeschlagen". Die Auswertung rechnet nicht
darüber hinweg, sondern meldet die Lücke.

### Anbieterkosten
Der vom Anbieter gemeldete Betrag, als `provider_cost_*_micros` im Log — unter
einem Namen, der seine Herkunft trägt, und als ganze Mikroeinheit, damit das Log
git-diffbar bleibt.

Er ist die **Gegenprobe**, nie die Quelle: er entstand mit der Preistabelle des
Anbieters zum Zeitpunkt des Laufs. Weicht die eigene Rechnung ab, hat sich ein
Preis geändert. Siehe [ADR 0009](adr/0009-anbieterkosten-als-gegenprobe.md).

### Divergenz
Ein Lauf, der mehrere Aufgaben berührt. §4.5: **nicht beim Schreiben
auflösen** — alle Relationen eintragen, die Aufteilungsregel gehört in den
Analyseschritt.

`gewerk stats` nennt die gewählte Regel deshalb in der Ausgabe, statt sie
erraten zu lassen.

### Compaction
Ein Kontext-Zusammenzug. Eigener Ereignistyp mit Relation **nur zum Lauf**, nie
zur Aufgabe — sonst verzerrte Kontext-Management die Task-Kosten (§4.5).

### OCEL
Object-Centric Event Log, ein Standard für ereignisorientierte Prozessdaten.
gewerk exportiert dorthin, schreibt aber nie von dort — §4.4: „OCEL nicht als
Schreibformat verwenden."

JSON ist der Standard; SQLite liegt hinter `-tags sqlite`, weil der Treiber das
Binary verdoppelt. Siehe [ADR 0011](adr/0011-ocel-export.md).

### E2O, O2O
Ereignis-zu-Objekt und Objekt-zu-Objekt. Ersteres sind die → Relationen der
Ereignisse; letzteres dauerhafte Bindungen zwischen Objekten — etwa ein Lauf,
der zu seiner Aufgabe gehört.

### Verweildauer, Nacharbeit
Kennzahlen aus `gewerk stats`. Verweildauer: wie lange Aufgaben in einer Spalte
liegen. Nacharbeit: Rückwärtsschritte, also Arbeit, die noch einmal gemacht
wird.

---

## CLI

### Registry
Die Kommandos, einmal als Daten definiert. §5.1: „daraus generiert werden:
CLI-Parser, MCP-Tool-Schema, HTTP-Routen der UI, Referenzdoku. Parität zwischen
UI und CLI ist damit eine **Eigenschaft, kein Versprechen**."

Deshalb steht sie ab dem ersten Kommando und nicht erst ab der zweiten
Oberfläche.

### Kommando
Ein Eintrag in der Registry: Name, Zusammenfassung, Argumente, ob es Agenten
sichtbar ist, und die Wirkung.

Aufrufform: erforderliche Argumente positionell, optionale als Flags. Das ist
eine Regel über den Daten, keine Sonderbehandlung pro Kommando — erforderliche
dürfen zusätzlich benannt werden (`context --task 104 --role dev`).

### Envelope
Die Antwortform mit `--json`: `{ok, data, error}`. Auch im Fehlerfall auf
stdout, damit ein Agent genau einen Strom liest.

Fehler tragen eine **Handlungsanweisung** (§5.2): Code, Meldung, `allowed_next`
und ein Hinweis.

### agentensichtbar
Ob ein Kommando Agenten angeboten wird. Derzeit drei: `next`, `task move`,
`task show`.

`board show` ausdrücklich **nicht** — §5.2 lehnt eine Auswahl ab: „Der Agent
bekommt eine Arbeitsanweisung, keine Auswahl."

### Akteur
Wer einen Aufruf auslöst. Ohne `--actor` ein Mensch. Wer sich als Rolle
ausweist, unterliegt der → Kommandofläche dieser Rolle und darf keine Übergänge
mit `requireHuman` auslösen.

### Board-UI
`gewerk ui` — ein lokales Board. Es hat **keinen eigenen Schreibpfad**: jede
Route entsteht aus der Registry, und ein Test verlangt, dass keine fehlt. Siehe
[ADR 0014](adr/0014-ui-ist-ein-client.md).

Bindet nur auf die Rückschleife: keine Anmeldung, jeder Aufruf schreibt
Zustand.

---

## Begriffe, die es bewusst nicht gibt

| Nicht vorhanden | Warum |
|---|---|
| `allow`, `widen` | Berechtigungen verengen sich nur (Invariante 5) |
| Orchestrator | §4.8 — Läufe löst ein Mensch aus, Ergebnisse stehen im Dokument |
| Sperren beim Fanout | Datei-Existenz koordiniert (§4.9) |
| Schalter für Ankereffekte | wäre eine Einladung, den Vorteil wegzukonfigurieren |
| bedingte Übergänge, Schleifen | §4.2 — sonst ist es eine Programmiersprache |
| Geldbetrag als einzige Kostenangabe | §4.5 — Token sind Fakten |

---

## Noch nicht gebaut

- **Gate-Typen `schema` und `judge`** (§4.3).
- **Das Gate auf disjunkte Scopes** (§4.9) — die billigere Alternative zu
  Worktrees.
