# ADR 0032 — Message-Liste als zweite Serialisierung

- Status: akzeptiert
- Datum: 2026-12-31
- Betrifft: HANDOVER.md §4.7, §9, [ADR 0005](0005-rendering-format.md)
- Setzt um, was ADR 0005 als zweite Serialisierung offen ließ

## Kontext

ADR 0005 hat die Formatfrage verlagert statt entschieden: `render.Blocks(Input)
[]Block` ist die stabile Schnittstelle, `render.Markdown` die erste
Serialisierung — "eine Message-Liste wäre eine zweite Funktion über
derselben Liste, kein Umbau". §9 lässt offen, ob am Ende ein Markdown-Block
oder eine strukturierte Message-Liste steht, weil manche Anbieter feineres
Cachen erlauben und welche Variante billiger ist, am Anbieter hängt.

Die zweite Serialisierung wird jetzt gebaut, damit die Wahl des Formats nicht
mehr am Renderer, sondern am Aufruf hängt.

## Entscheidung

`render.Messages(Input) []Message` serialisiert genau dieselbe Blockliste wie
`render.Markdown`. Kein Umbau von `Blocks`, keine Änderung an den Aufrufern,
keine Änderung der bisherigen Markdown-Bytes — die bestehenden
Markdown-Golden-Files bleiben unangetastet grün.

### Schema

`Message` ist eine kleine Struktur **ohne Maps**: `encoding/json` schreibt
Structs in Deklarationsreihenfolge, die Feldreihenfolge ist damit Teil der
Schnittstelle und die JSON-Ausgabe deterministisch (Invariante 4).

| Feld | JSON | Inhalt |
|---|---|---|
| `Role` | `role` | `system` oder `user` (Rollenmapping, siehe unten) |
| `Content` | `content` | Text: Block-Body, bzw. Kopf (Rolle) und Auftrag (Task-ID und Titel) |
| `Kind` | `kind` | Layer-Typ des Blocks; `role` für den Kopf, `auftrag` für den Schluss |
| `Title` | `title` | Block-Titel; entfällt bei Kopf und Auftrag (`omitempty`) |
| `Stable` | `stable` | `true` nur am stabilen Präfix; entfällt sonst (`omitempty`) |

`title` und `stable` sind bewusst optional: Der Kopf und der Auftrag haben
keinen Titel, und `stable` erscheint nur dort, wo es wahr ist. Die Rolle
trägt dieselbe Stabilitätsinformation für jede Message, es geht also nichts
verloren.

### Abbildung

1. **Ein einleitender stabiler System-Eintrag für die Rolle** (`kind:
   role`, Inhalt `Rolle: <name>`). Er hängt nur an der Rolle und gehört zum
   stabilen Präfix — wie die `# Rolle:`-Überschrift in Markdown.
2. **Genau eine Message pro Block, in unveränderter Blockreihenfolge.**
   Stabile Blöcke werden `system`, flüchtige `user`. `Kind`, `Title` und
   `Stable` bleiben als Metadaten erhalten. Es wird nichts umsortiert,
   zusammengefasst oder doppelt ausgegeben; ein Dokument, das in `Blocks`
   bereits dedupliziert ist, erscheint auch hier genau einmal.
3. **Ein abschließender flüchtiger User-Eintrag für den Auftrag** (`kind:
   auftrag`, Inhalt `Aufgabe <id> — <titel>`). Am Ende wie in Markdown,
   weil die Aufgabenkennung der flüchtigste Teil ist und vorn das
   cachefähige Präfix zerschlagen würde (ADR 0005).

### Cache-Präfix

Der Kopf ist stabil, und die stabilen Blöcke bilden laut ADR 0005 ein
zusammenhängendes Präfix. Damit lässt sich das stabile Präfix der
Message-Liste als **zusammenhängendes führendes System-Präfix** abbilden: es
ist genau um eins länger als `StablePrefix(Blocks)` — Kopf plus stabile
Blöcke. Ein Test prüft die Zusammenhängendheit und dass eine andere Aufgabe
das Präfix nicht verändert.

### CLI

`gewerk context <task> <role> --format messages` gibt die Message-Liste als
deterministisches, eingerücktes JSON aus (`render.MessagesJSON`). Standard
und `--format markdown` bleiben byte-identisch zur bisherigen Human-Ausgabe.
Die `--json`-Envelope enthält `messages` additiv (nur wenn `--format
messages` gefragt war); bestehende Felder wie `markdown` und `blocks`
bleiben. Unbekannte Formate und die unsinnige Kombination `--format messages
--explain` (--explain ersetzt den Kontext durch den Entscheidungsbericht)
werden mit Fehler und Handlungsanweisung abgelehnt.

Golden-Files prüfen die Message-JSON-Ausgabe für die Fälle voll, minimal und
ohne Rückweisung; Wiederholbarkeit, Reihenfolge, Rollenwechsel, stabile
Präfixe, leere Abschnitte und Informationserhalt gegenüber
Blocks/Markdown sind getrennt getestet.

## Was bewusst nicht Teil ist

- **Keine provider-spezifische Runner-Integration.** Die strukturierte
  Bereitstellung in `next` und Übergabe in `run` und `judge` ist seit
  [ADR 0033](0033-runner-integration-der-message-liste.md) als Opt-in
  `context_format=messages` umgesetzt. Der ausgelieferte Pi-Adapter
  bleibt bewusst beim Markdown-Pfad und lehnt Messages ausdrücklich ab, bis
  eine strukturerhaltende Pi-Injektion nachgewiesen ist.
- **Keine provider-spezifischen Umbauten.** `cache_control`-Markierungen,
  Anthropic-Beta-Header oder sonstige API-Anpassungen sind ausdrücklich
  nicht Teil dieses Features. Sie wären ein eigenes ADR, sobald ein Runner
  die Liste tatsächlich annimmt.
- **Keine echten Modellläufe.** Die Verifikation läuft über Golden-Files und
  Tests, nicht über GEWERK_LIVE; es entstehen keine Modellkosten.

## Konsequenzen

- Der Wechsel des Formats kostet am Aufruf ein Flag, am Renderer eine neue
  Funktion und neue Golden-Files — aber keine Änderung an `Blocks` und
  keine an den bestehenden Serialisierungen.
- Markdown bleibt der Standard-Ausführungspfad. Wer die Message-Liste im Lauf
  nutzen will, wählt seit ADR 0033 am Runner `context_format=messages`; die
  Liste ist dann nicht mehr nur eine Ausgabeperspektive, sondern ein geprüfter
  Transport über denselben Bundle der Blockliste.
