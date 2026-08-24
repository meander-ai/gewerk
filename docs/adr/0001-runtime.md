# ADR 0001 — Implementierungssprache: Go

- Status: akzeptiert
- Datum: 2026-08-24
- Betrifft: HANDOVER.md §4.1, §4.3, §5, §7

## Kontext

Das Handover lässt die Implementierungssprache offen. Die einzige Stelle, die
eine Sprache nennt, ist §4.1 (typisierte TypeScript-Config im Stil von
`vite.config.ts`) — und die relativiert sich im selben Absatz selbst:

> `defineProject()` gibt eine reine Datenstruktur zurück; die wird nach JSON
> serialisiert, und alles Weitere im System arbeitet ausschließlich mit dem
> JSON. Die TS-Datei ist Bequemlichkeit (Autovervollständigung, Typprüfung),
> **nicht die einzige Eingangstür.**

Der kanonische Eingang ist also JSON, nicht TypeScript. Zwei weitere Stellen
bestätigen, dass das System bewusst sprachagnostisch entworfen ist:

- §4.3 macht Gates zu **Prozessen** statt Plugins, ausdrücklich „damit das
  Framework nichts über Sprachen, Frameworks oder Modelle wissen muss".
- §7 verlangt austauschbare Runner-Adapter („Claude Code und andere müssen
  später ohne Kernumbau anschließbar sein").

Die Sprachwahl ist damit eine offene Entscheidung im Sinne von §10.5 und gehört
als ADR ins Repo.

## Entscheidungstreiber

Das ausschlaggebende Kriterium ist **Distribution und Startzeit pro Aufruf**,
nicht Config-Ergonomie:

1. **Fremdes Repo.** Das Werkzeug wird in das Repo eines Nutzers installiert.
   Alles, was dort einen Runtime-Manager, ein `node_modules/` oder ein venv
   hinterlässt, konkurriert mit dem Toolchain-Setup des Nutzerprojekts.
2. **Aufrufhäufigkeit.** Die CLI läuft bei jedem Agenten-Zug (`next`,
   `task move`, `context`), in jedem Gate-Subprozess (§4.3) und im
   `pre-commit`-Hook (§6.3). Interpreter-Startzeit summiert sich hier
   spürbar; eine statische Binary startet in wenigen Millisekunden.
3. **Arbeitsinhalt von M1.** Frontmatter parsen, JSONL anhängen, Prozesse
   starten, Golden-File-Tests. Das ist ohne Ausnahme Standardbibliothek.

## Entscheidung

**Go.** Ausgeliefert als einzelne statisch gelinkte Binary, ohne Runtime beim
Nutzer, cross-kompilierbar.

## Alternativen

**Rust** — dieselben Distributionsvorteile, gleichwertig belastbar. Verworfen,
weil M1 im Kern Textparsing und Dateianhänge ist; der Mehraufwand kauft hier
keine Eigenschaft, die das Handover verlangt. Bleibt die vertretbare Alternative,
falls Go sich später als zu grob erweist.

**Python** — einziges echtes Argument ist §8/M4 (pm4py). Verworfen: §4.4
definiert den OCEL-Export als **reine Leseprojektion**. Der Konverter darf ein
separates Python-Skript sein, unabhängig von der Sprache des Kerns. Die
Distribution eines in fremde Repos installierten Werkzeugs wiegt schwerer.

**Node/TypeScript** — nächstliegend zum Wortlaut von §4.1, verliert aber an
Punkt 1 und 2 oben, und §4.1 gibt den Wortlaut selbst frei.

**Deno** — zunächst attraktiv, weil sein Permission-System die `deny`-Achse aus
§4.6 auf Runtime-Ebene erzwingen könnte. **Das ist falsch** und war der
Hauptgrund, warum Deno zunächst in der engeren Wahl war. §6 stellt fest:

> Ein Agent kann technisch nicht am Schreiben gehindert werden. Pi hat kein
> eingebautes Permission-System und läuft mit den Rechten des startenden Users.

Der Agent läuft **neben** unserer Binary, nicht **in** ihr. `deny` wird über
Hook (§6.2) und `pre-commit` (§6.3) durchgesetzt. Denos Sandbox schützt hier
nichts.

## Konsequenzen

- Ein Nutzer installiert eine Binary, keine Toolchain. Das ist der Hauptgewinn.
- Die typisierte Config entfällt nicht, sie wechselt den Mechanismus — siehe
  [ADR 0002](0002-config-json-schema.md).
- **Determinismus-Falle:** Go randomisiert Map-Iterationsreihenfolge. §4.4
  (Invariante 4) und das Erfolgskriterium von M2 verlangen byte-identische
  Ausgabe bei gleicher Eingabe. Überall dort, wo Rendering oder Serialisierung
  eine Map berührt, müssen Schlüssel **explizit sortiert** werden. Das gilt ab
  M1, nicht erst ab M2 — sonst sind die Golden-File-Tests später flatterhaft.
- §7 (Pi-Hooks) ist ein M3-Thema. Sollten Pi-Extensions JS-only sein, ist der
  Adapter ein Shim, der `gewerk event append --json` aufruft. Das ist genau der
  Fall, für den §7 „Runner-Adapter halten" fordert, und beeinflusst M1 nicht.
