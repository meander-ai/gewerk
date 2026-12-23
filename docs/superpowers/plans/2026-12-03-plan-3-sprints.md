# Plan 3 — Sprints

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Anstehende Arbeit lässt sich in Sprints schneiden und per Knopfdruck abarbeiten. Gates und Router entscheiden, eine Aufgabe wird nach n vergeblichen Versuchen zurückgestellt, ein optionales Kostenlimit hält die Schleife an, und die App öffnet mit dem laufenden Sprint.

**Architecture:**
- Ein Sprint ist eine Datei unter `.gewerk/sprints/<name>.json`, also ein Planungsdokument wie die Config. Was in ihm passiert, steht als Ereignis im Log.
- Die Schleife `sprint run` ist ein gewöhnliches Registry-Kommando, das im Vordergrund läuft. `sprint start` startet sie als eigenen, losgelösten Prozess, damit der Sprint das Schließen der App überlebt. Eine Dateisperre verhindert zwei Schleifen für denselben Sprint.
- Jede Entscheidung der Schleife wird aus dem Log gelesen und ins Log geschrieben. Die Schleife verträgt deshalb einen Neustart.

**Tech Stack:** Go (Standardbibliothek, `syscall.Flock`, `os/exec` mit `Setsid`), `html/template`, htmx (eingebettet seit Plan 2).

**Spec:** `docs/superpowers/specs/2026-11-28-frontend-design.md` — §5.1, §5.2, §5.4 (Aufgaben-Ebene des Modells), §6.1 (Startseite), §6.3 (Probleme 1 und 3).

**Baut auf:** Plan 1 (#7) und Plan 2 (#8), Branch `frontend-plan-2`. Genutzt werden `ExecuteRun`, `RunDir`, `callFrom`, `stats.EventCost`, `problems`, `run.list`, das Seitengerüst mit Leiste und Live-Strom, `darfAktualisieren()` sowie die Vorlage `laufansicht`.

## Global Constraints

- **Invarianten aus HANDOVER §2.** Insbesondere: Nur die CLI schreibt Zustand. Die UI ruft `sprint.start` und die übrigen Kommandos über die Registry auf.
- **Kein Orchestrator (§1).** Die Schleife entscheidet nie über das Ziel einer Aufgabe; das tun Gates und Router, wie bisher. Sie entscheidet nur, *wer* als Nächstes läuft (dieselbe Regel wie `next`) und *wann sie aufhört*.
- **Keine Zeit-Trigger (§4.2).** Termine an einem Sprint sind reine Anzeige.
- **Neue Kommandos** sind Registry-Einträge mit `AgentVisible: false`; `TestJedesKommandoHatEineRoute` bleibt grün.
- **Kein Geldbetrag ins Log (§4.5).** Kosten entstehen beim Lesen über `stats.EventCost`.
- **Standardwerte** (Spec §5.2): `retries` **3**, `budget` keins, `parallel` **1**.
- **`parallel > 1`** nur mit eindeutigem `worktree`-Pfad und Branch mit `${id}`
  für jede arbeitende Rolle; reine Judge-Rollen ohne eigene Spalte sind ausgenommen.
- **Ebenen je Wert, die speziellere gewinnt** (ADR 0026):
  - `retries`: Projekt → Sprint → Spalte → Aufgabe
  - `budget`, `parallel`: Projekt → Sprint
  - `model`: Board → Gewerk → Spalte → Rolle → Aufgabe
- **Eine Aufgabe gehört höchstens einem offenen Sprint an.**
- Texte, Kommentare und Meldungen auf Deutsch, im Stil des Repos.
- Jede Task endet mit `go test ./...` grün und einem Commit. `.superpowers/` wird nie committet.

**Rulings dieses Plans:**
- **R-A: Neue Felder im Frontmatter (`model`, `retries`) brauchen keine Schemaversion 2.** Sie sind optional, und jede alte Datei bleibt ohne sie gültig; das ist dieselbe Haltung wie bei der Config („additiv statt migrationspflichtig“). Ältere Binaries lehnen eine Datei mit diesen Feldern ab, wie bei jedem neuen Systemfeld. ADR 0026 hält das fest.
- **R-B: Ein Versuch** ist ein Lauf einer Rolle an einer Aufgabe innerhalb eines Sprints. Sein Ausgang ist einer von vier Werten:
  - **`fortschritt`:** Die Aufgabe steht danach in einer Spalte mit höherem Rang (Position in `board.states`) oder im Endzustand.
  - **`wartet`:** Der Lauf war ok, die Aufgabe steht noch in ihrer Spalte, und *alle* vorwärts gerichteten Kanten aus dieser Spalte tragen `requireHuman`, oder in der Spalte gibt es für keine Rolle mehr Arbeit (Fanout geliefert). Das zählt nicht als Scheitern.
  - **`gescheitert`:** Der Lauf ist fehlgeschlagen.
  - **`kein_fortschritt`:** alles andere, also dieselbe Spalte oder ein niedrigerer Rang (Nacharbeit).

  Zurückgestellt wird nach **n Versuchen in Folge**, die `gescheitert` oder `kein_fortschritt` waren. Der Zähler beginnt bei 0 nach `fortschritt`, nach einem menschlichen Zug an der Aufgabe und nach `sprint retry`.
- **R-C: Zurückgestellt gilt nur im jeweiligen Sprint.** Es endet durch einen menschlichen Zug an der Aufgabe (`task_moved` mit `actor` = Mensch), durch `sprint retry <sprint> <task>` oder dadurch, dass der Sprint geschlossen wird.
- **R-D: Ein Sprint ist offen, bis er geschlossen wird** (`sprint close`) **oder alle seine Aufgaben im Endzustand stehen.** Ein Lauf der Schleife, der endet, schließt den Sprint nicht. Er lässt sich erneut starten, etwa nachdem ein Mensch eine wartende Aufgabe weitergeschoben hat.
- **R-E: `sprint stop`** legt eine Haltedatei an. Die Schleife prüft sie vor jedem neuen Lauf. Laufende Läufe werden nicht abgebrochen, genau wie beim Kostenlimit.
- **R-F: Zugeordnete Kosten.** Ein Lauf gehört zum Sprint, wenn sein `run_started` das Attribut `sprint` trägt. Die Schleife setzt `GEWERK_SPRINT` in der Umgebung des Runners. Ein Richterlauf, den der Agent über `task advance` auslöst, erbt die Variable und schreibt sie ebenfalls ins Log. Ist ein `budget` gesetzt und fehlt für einen Lauf des Sprints ein Preissatz, hält die Schleife mit dem Grund `budget_nicht_pruefbar` an; das ist dieselbe Strenge wie beim Richter-Budget.
- **R-G: `/` wird zur Sprint-Startseite.** Läuft ein Sprint, zeigt sie diesen. Sonst zeigt sie den zuletzt gestarteten mit Ergebnis und darüber „Sprint planen“. Gibt es keinen Sprint, steht dort ein kurzer Hinweis mit Verweis auf `/sprint/`. Das Board bleibt unter `/board`.
- **R-H: Offene Läufe werden nicht automatisch als abgestürzt behandelt.** Fehlt `run_finished`, lehnt ein Neustart mit `SPRINT_RUNNING` ab, bis Runner und Prozessgruppe manuell geklärt sind. Beendete Läufe ohne `sprint_attempt` werden dagegen rekonstruiert.

## Review Focus

1. **Die Schleife wird mitten im Sprint beendet** (Kill, Absturz, Rechner aus). Beim nächsten `sprint start` zählt sie die Versuche aus dem Log weiter, statt von vorn zu beginnen. Die Sperre des toten Prozesses blockiert nicht, weil `flock` sie mit dem Prozess freigibt. Test in Task 3.
2. **Zwei `sprint start` kurz hintereinander.** Genau eine Schleife läuft; der zweite Aufruf meldet „läuft bereits“. Test in Task 4.
3. **Eine Aufgabe, deren einzige Vorwärtskante `requireHuman` trägt.** Sie wird nach einem Lauf als „wartet“ geführt, nicht nach drei Läufen zurückgestellt. Test in Task 3.
4. **Das Kostenlimit wird mitten in einem Lauf überschritten.** Der Lauf endet normal, danach startet kein weiterer, und die Probleme-Spalte meldet das Limit. Test in Task 3 und 5.
5. **Eine Aufgabe wird in einen zweiten offenen Sprint aufgenommen.** Abgelehnt mit dem Namen des anderen Sprints. Test in Task 2.

---

### Task 1: Werte der Kaskade für Sprints, und das Modell an der Aufgabe

**Files:**
- Modify: `internal/config/config.go` (Abschnitt `Sprint` in `Config`)
- Modify: `internal/config/roles.go` (`StateScope.Retries`)
- Modify: `internal/config/kaskade.go` (`ModelFor` mit Aufgaben-Ebene, `RetriesFor`, `SprintDefaults`)
- Modify: `internal/task/task.go`, `internal/task/front.go` (`Model`, `Retries` als Systemfelder in `Canonical`)
- Modify: `internal/scaffold/templates/config.schema.json`, `internal/scaffold/templates/schema.json`
- Modify: alle Aufrufer von `ModelFor` (`internal/registry/run.go`, `judge.go`, `history.go`, `problems.go`)
- Modify: `docs/adr/0026-werte-ueberschreiben.md` (Aufgaben-Ebene, R-A, Sprint-Werte)
- Test: `internal/config/kaskade_test.go`, `internal/task/task_test.go`, `internal/registry/*_test.go`

**Interfaces:**
- Produces:

```go
// config
type SprintDefaults struct {
	Retries  *int     `json:"retries,omitempty"`  // nil → 3
	Budget   *float64 `json:"budget,omitempty"`   // nil → kein Limit; in der Währung der Preistabelle
	Parallel *int     `json:"parallel,omitempty"` // nil → 1
}
// Config.Sprint SprintDefaults `json:"sprint,omitempty"`
// StateScope.Retries *int `json:"retries,omitempty"`

const DefaultRetries, DefaultParallel = 3, 1

func (c *Config) ModelFor(role, state, taskModel string) (ModelChoice, error) // taskModel "" = Aufgabe sagt nichts; LevelTask gewinnt vor allem
func (c *Config) RetriesFor(sprintRetries *int, state string, taskRetries *int) (n int, level string) // Aufgabe > Spalte > Sprint > Projekt > 3
func (c *Config) ParallelFor(sprintParallel *int) int                                              // Sprint > Projekt > 1, mindestens 1
func (c *Config) BudgetFor(sprintBudget *float64) (budget float64, set bool)                       // Sprint > Projekt
```

```go
// task
// Task.Model   string `yaml:"model,omitempty"`
// Task.Retries *int   `yaml:"retries,omitempty"`
```

- [ ] **Step 1: Failing tests**

```go
func TestModellAufgabeGewinnt(t *testing.T)        // Fixture aus TestModellSpeziellereEbeneGewinnt; ModelFor("lektor","entwurf","m-aufgabe") → m-aufgabe, LevelTask
func TestModellAufgabeLeerAendertNichts(t *testing.T) // ModelFor(..., "") == bisheriges Ergebnis
func TestRetriesKaskade(t *testing.T)              // je Ebene gesetzt/ungesetzt: Aufgabe > Spalte > Sprint > Projekt > 3; level-Angabe stimmt
func TestRetriesNullIstUngueltig(t *testing.T)     // retries 0 → Config-Fehler beim Laden "retries muss mindestens 1 sein"
func TestParallelMindestensEins(t *testing.T)      // parallel 0 oder negativ → Config-Fehler beim Laden
func TestBudgetKaskade(t *testing.T)
func TestAufgabeKenntModellUndRetries(t *testing.T) // Frontmatter mit model und retries lädt; ohne beides lädt wie bisher; schema bleibt 1
```

`retries` und `parallel` werden beim Laden der Config und der Sprint-Datei geprüft (≥ 1); `budget` muss > 0 sein, wenn gesetzt.

- [ ] **Step 2: Laufen lassen.** Run: `go test ./internal/config/ ./internal/task/ -run 'Modell|Retries|Parallel|Budget|AufgabeKennt' -v`. Expected: FAIL.
- [ ] **Step 3: Implementieren.** `ModelFor` bekommt den Parameter `taskModel`. Alle Aufrufer übergeben die Aufgabe: `doRun` und der Richter aus `task.Find(...)`, `run.show` und `problems` aus der Task-Datei, falls vorhanden, sonst `""`. Die Rechte-Kaskade (`Access`) bleibt unberührt.
- [ ] **Step 4: Schemas** für `sprint`, `states.*.retries`, `model` und `retries` im Task-Schema ergänzen. Der Scaffold-Test validiert die Vorlage weiter.
- [ ] **Step 5: ADR 0026 ergänzen:** Aufgaben-Ebene, R-A und die Tabelle der Sprint-Werte.
- [ ] **Step 6: Grün.** Run: `go test ./...`. Expected: PASS.
- [ ] **Step 7: Commit:** `git commit -m "Kaskade: Sprint-Werte und das Modell an der Aufgabe"`.

---

### Task 2: Sprint-Dateien und die planenden Kommandos

**Files:**
- Create: `internal/sprint/sprint.go` (Datei, Laden, Speichern, Prüfen)
- Create: `internal/registry/sprint.go` (Kommandos)
- Modify: `internal/registry/registry.go` (Einträge)
- Modify: `internal/event/event.go` (Typen und `SprintObj`)
- Test: `internal/sprint/sprint_test.go`, `internal/registry/sprint_test.go`

**Interfaces:**
- Produces:

```go
package sprint

type Sprint struct {
	Name     string   `json:"name"`               // = Dateiname ohne .json; ^[a-z0-9][a-z0-9-]{0,63}$
	Tasks    []string `json:"tasks"`              // geordnet; die Reihenfolge ist die Abarbeitungsreihenfolge
	Retries  *int     `json:"retries,omitempty"`
	Budget   *float64 `json:"budget,omitempty"`
	Parallel *int     `json:"parallel,omitempty"`
	Start    string   `json:"start,omitempty"`    // Datum, nur Anzeige
	End      string   `json:"end,omitempty"`      // Datum, nur Anzeige
	Note     string   `json:"note,omitempty"`
	Closed   bool     `json:"closed,omitempty"`
}
func Dir(root string) string                          // <root>/.gewerk/sprints
func Path(root, name string) (string, error)          // Namensprüfung wie oben
func Load(root, name string) (*Sprint, error)
func (s *Sprint) Save(root string) error              // stabil formatiert, git-diffbar
func List(root string) ([]*Sprint, error)             // nach Name sortiert
```

```go
// event
TypeSprintStarted  = "sprint_started"   // attrs: retries, parallel; rel sprint-<name> subject
TypeSprintFinished = "sprint_finished"  // attrs: reason (fertig|nichts_lauffaehig|angehalten|kostenlimit|budget_nicht_pruefbar); rel sprint
TypeSprintAttempt  = "sprint_attempt"   // attrs: task, role, run, outcome (fortschritt|wartet|gescheitert|kein_fortschritt), from, to; rels sprint, task subject, run
TypeTaskDeferred   = "task_deferred"    // attrs: sprint, attempts; rels task subject, sprint
TypeTaskUndeferred = "task_undeferred"  // attrs: sprint, reason (retry|zug|geschlossen); rels task subject, sprint
TypeSprintClosed   = "sprint_closed"
func SprintObj(name string) string { return "sprint-" + name }
```

Kommandos (alle `NeedsProject: true`, `AgentVisible: false`):

| Name | Argumente | Wirkung |
|---|---|---|
| `sprint.create` | `name` (pflicht), `--retries`, `--budget`, `--parallel`, `--start`, `--end`, `--note` | legt die Datei an; vorhandener Name → Fehler |
| `sprint.add` | `name`, `task` (pflicht), `--before <task>` | hängt an (oder vor `before`); Aufgabe muss existieren; Ablehnung, wenn sie in einem anderen **offenen** Sprint steht (R-D), mit dessen Namen |
| `sprint.remove` | `name`, `task` | nimmt heraus; nicht erlaubt, solange die Schleife läuft (Task 4 liefert `Running`) |
| `sprint.set` | `name`, `--retries`, `--budget`, `--parallel`, `--start`, `--end`, `--note` | ändert Werte; leerer Wert setzt zurück |
| `sprint.close` | `name` | `Closed = true`, Ereignis `sprint_closed`, offene Zurückstellungen enden (`task_undeferred` reason `geschlossen`) |
| `sprint.list` | — | alle Sprints mit Kurzstatus (Task 3/4 ergänzen Felder) |

„Offen“ nach R-D: nicht `Closed` **und** nicht alle Aufgaben im Endzustand. Die Funktion dafür wird hier geschrieben (`registry.sprintOpen(board, cfg, s) bool`) und in Task 3 bis 6 wiederverwendet.

- [ ] **Step 1: Failing tests**

```go
func TestSprintNameWirdGeprueft(t *testing.T)    // "../x", "Gross", "" → Fehler
func TestSprintSpeichernIstStabil(t *testing.T)  // Save, Load, Save → byte-gleich
func TestSprintAddReihenfolge(t *testing.T)      // add 3, add 1, add 2 --before 1 → [3 2 1]
func TestSprintAddUnbekannteAufgabe(t *testing.T)
func TestAufgabeNurInEinemOffenenSprint(t *testing.T) // in "s1" (offen) → add zu "s2" scheitert, Meldung nennt "s1"; nach close s1 → geht
func TestSprintIstFertigWennAllesDone(t *testing.T)   // alle Aufgaben im Endzustand → nicht mehr offen, ohne close
func TestSprintSetSetztZurueck(t *testing.T)
func TestSprintCloseBeendetZurueckstellungen(t *testing.T) // task_deferred, dann close → task_undeferred reason geschlossen
```

- [ ] **Step 2: Laufen lassen.** Run: `go test ./internal/sprint/ ./internal/registry/ -run Sprint -v`. Expected: FAIL.
- [ ] **Step 3: Implementieren.** Die Sprint-Datei wird über `os.CreateTemp` + `os.Rename` geschrieben, damit sie nie halb auf der Platte steht.
- [ ] **Step 4: Grün.** Run: `go test ./...`. Expected: PASS, inklusive Routen-Test.
- [ ] **Step 5: Commit:** `git commit -m "Sprints: Datei und planende Kommandos"`.

---

### Task 3: Die Schleife `sprint run`

**Files:**
- Create: `internal/registry/sprintloop.go`
- Modify: `internal/registry/registry.go` (Eintrag `sprint.run`)
- Modify: `internal/runner/runner.go` (`Request.Sprint`, Env `GEWERK_SPRINT`)
- Modify: `internal/engine/run.go` (`run_started` bekommt `sprint`, wenn gesetzt, oder aus `GEWERK_SPRINT` im eigenen Prozess, für Richterläufe)
- Modify: `internal/registry/run.go` (`doRun` als Funktion `runOne(c *Ctx, task, role, sprint string) (*engine.RunResult, error)` herausziehen, die die Schleife nutzt; das Kommando `run` bleibt unverändert)
- Create: `docs/adr/0028-sprints-ohne-orchestrator.md`
- Test: `internal/registry/sprintloop_test.go`

**Interfaces:**
- Consumes: `sprint.Load`, `sprintOpen`, Ereignistypen (Task 2); `RetriesFor`, `ParallelFor`, `BudgetFor`, `ModelFor` (Task 1); `cfg.RoleActsIn`, `cfg.FanoutRole` und `delivered` (bestehend in `next.go`); `stats.EventCost`; `pricing.Load`.
- Produces:

```go
type LoopResult struct {
	Sprint   string        `json:"sprint"`
	Reason   string        `json:"reason"`   // wie sprint_finished
	Attempts []LoopAttempt `json:"attempts"`
	Deferred []string      `json:"deferred"` // in diesem Durchgang zurückgestellt
	Cost     float64       `json:"cost"`
	CostKnown bool         `json:"cost_known"`
}
type LoopAttempt struct{ Task, Role, Run, Outcome, From, To string }

// Testnaht: die Schleife ruft Läufe über diese Funktion auf (Standard: runOne).
var sprintRunOne = runOne

func sprintSpent(evs []event.Event, name string, table *pricing.Table) (spent float64, known bool)
func attemptsInRow(evs []event.Event, name, task string) int // R-B/R-C aus dem Log
func deferred(evs []event.Event, name, task string) bool     // R-C aus dem Log
```

Kommando `sprint.run <name>` (`NeedsProject: true`, `AgentVisible: false`) läuft im Vordergrund bis zum Ende und gibt `LoopResult` zurück.

Ablauf, als Algorithmus:

```
Sperre .gewerk/sprints/<name>.lock (flock LOCK_EX|LOCK_NB; besetzt → Fehler SPRINT_RUNNING); PID hineinschreiben
Haltedatei <name>.stop löschen, falls vom letzten Mal übrig
sprint_started schreiben
Schleife:
  Haltedatei da?                        → Ende "angehalten"
  Budget gesetzt: spent, known := sprintSpent
     !known                             → Ende "budget_nicht_pruefbar"
     spent >= budget                    → Ende "kostenlimit"
  Kandidaten = Aufgaben des Sprints in Dateireihenfolge, die
     nicht im Endzustand, nicht zurückgestellt (deferred) und lauffähig sind:
     lauffähig = es gibt eine Rolle r mit RoleActsIn(state, r) und
                 (keine Fanout-Rolle der Spalte oder delivered == false für r)
                 und nicht "wartet" laut letztem sprint_attempt seit dem letzten Zug
  keine Kandidaten                      → Ende: alle im Endzustand ? "fertig" : "nichts_lauffaehig"
  bis zu ParallelFor gleichzeitig: je Kandidat EINE Rolle (erste in RoleNames-Reihenfolge, die handelt und Arbeit hat)
     run := sprintRunOne(ctx, task, role, name)
     Ausgang nach R-B bestimmen (Spalte vor/nach, Rang, requireHuman-Kanten, Fanout geliefert)
     sprint_attempt schreiben
     attemptsInRow >= RetriesFor(...)   → task_deferred schreiben
sprint_finished(reason) schreiben, Sperre freigeben
```

Bei `parallel > 1` laufen Worker als Goroutinen, jede mit eigenem `engine.Open` (eigene Projektinstanz), nur mit eindeutiger Worktree-Isolation für arbeitende Rollen. Eine Aufgabe ist nie in zwei Workern zugleich. Ins Log geschrieben wird nur über `Events.Append`, das bereits mit `flock` gesperrt ist.

- [ ] **Step 1: Failing tests.** Sie setzen `sprintRunOne` auf eine Attrappe, die Ereignisse und Züge so schreibt, wie es ein Agent täte (über `engine`-Funktionen: `ExecuteRun` mit Shell-Runner, oder direkt `p.Events.Append` + `p.Move`).

```go
func TestSchleifeArbeitetBisFertig(t *testing.T)        // 2 Aufgaben, Attrappe schiebt je Lauf eine Spalte weiter → reason "fertig", Versuche alle fortschritt
func TestSchleifeStelltNachRetriesZurueck(t *testing.T) // Attrappe bewegt nie → nach 3 Versuchen task_deferred; andere Aufgabe läuft weiter
func TestRetriesAusDerAufgabe(t *testing.T)            // retries: 1 im Frontmatter → nach 1 Versuch zurückgestellt
func TestFortschrittSetztZaehlerZurueck(t *testing.T)  // kein_fortschritt, kein_fortschritt, fortschritt, kein_fortschritt ×2 → noch nicht zurückgestellt
func TestNacharbeitZaehltAlsKeinFortschritt(t *testing.T)
func TestRequireHumanIstWarten(t *testing.T)           // einzige Vorwärtskante requireHuman → nach 1 Lauf "wartet", kein task_deferred, reason "nichts_lauffaehig"
func TestFanoutAlleGeliefertIstWarten(t *testing.T)
func TestKostenlimitHaeltAn(t *testing.T)              // budget 1.0; Attrappe erzeugt llm_request mit Kosten > 1 → nach diesem Lauf Ende "kostenlimit"; Lauf selbst lief zu Ende
func TestBudgetOhnePreissatz(t *testing.T)             // budget gesetzt, Modell ohne Preis → "budget_nicht_pruefbar"
func TestHaltedatei(t *testing.T)                      // <name>.stop vorhanden → Ende "angehalten" vor dem nächsten Lauf
func TestNeustartZaehltWeiter(t *testing.T)            // 2 erfolglose Versuche, Schleife endet (stop), neu starten → 1 weiterer Versuch genügt zum Zurückstellen
func TestZweiteSchleifeWirdAbgewiesen(t *testing.T)    // Sperre von Hand halten → sprint.run liefert SPRINT_RUNNING
func TestSprintAttributImLauf(t *testing.T)            // echter ExecuteRun-Weg: run_started.Attrs["sprint"] == name; Runner sieht GEWERK_SPRINT
func TestRichterlaufErbtDenSprint(t *testing.T)        // GEWERK_SPRINT in der Umgebung des Prozesses (t.Setenv) → run_started des Richters trägt sprint
func TestParallelZwei(t *testing.T)                    // parallel 2, 3 Aufgaben, Attrappe mit kurzer Pause → nie dieselbe Aufgabe doppelt, alle fertig; mit -race
func TestZurueckgestelltEndetMitMenschlichemZug(t *testing.T) // deferred, dann task_moved mit actor human → wieder Kandidat
```

- [ ] **Step 2: Laufen lassen.** Run: `go test ./internal/registry/ -run 'Schleife|Retries|Fortschritt|Nacharbeit|RequireHuman|Fanout|Kosten|Budget|Haltedatei|Neustart|Zweite|SprintAttribut|Richterlauf|Parallel|Zurueckgestellt' -v`. Expected: FAIL.
- [ ] **Step 3: Implementieren.** `runOne` aus `doRun` herausziehen; `doRun` ruft `runOne(c, task, role, "")`.
- [ ] **Step 4: ADR 0028** `docs/adr/0028-sprints-ohne-orchestrator.md`:
  - warum die Schleife kein Orchestrator ist: Sie wählt nur wer und wann aufhören, die Gates wählen das Wohin
  - R-B bis R-F
  - Sperre und Haltedatei
  - warum alles aus dem Log gezählt wird (Neustart)
  - die Kostenzuordnung über `GEWERK_SPRINT`
- [ ] **Step 5: Grün.** Run: `go test ./...` und `go test -race ./internal/registry/ -run Parallel`. Expected: PASS.
- [ ] **Step 6: Commit:** `git commit -m "sprint run: die Schleife, die nur wählt, wer läuft (ADR 0028)"`.

---

### Task 4: Start, Halt, Wiederaufnahme und der Stand eines Sprints

**Files:**
- Modify: `internal/registry/sprint.go` (`sprint.start`, `sprint.stop`, `sprint.retry`, `sprint.show`; `sprint.list` um Status ergänzen)
- Test: `internal/registry/sprint_test.go`

**Interfaces:**
- Consumes: `sprint.run`, Sperrdatei, Haltedatei (Task 3).
- Produces:

```go
// Testnaht: startet `<exe> sprint run <name>` losgelöst (Setsid, stdin /dev/null, stdout/stderr nach .gewerk/sprints/<name>.log).
var spawnLoop = func(root, name string) (pid int, err error)

func sprintRunning(root, name string) (pid int, running bool) // flock LOCK_EX|LOCK_NB auf die Sperrdatei; gelingt er → läuft nicht (sofort wieder freigeben)

type SprintTaskView struct {
	Task, Title, State string
	Status   string  `json:"status"`   // "fertig" | "läuft" | "wartet" | "zurückgestellt" | "bereit" | "wartet auf Mensch"
	Attempts int     `json:"attempts"` // in Folge erfolglos
	Retries  int     `json:"retries"`
	Runs     int     `json:"runs"`     // Läufe dieses Sprints an der Aufgabe
	LastRun  string  `json:"last_run,omitempty"`
	Cost     float64 `json:"cost"`
}
type SprintView struct {
	Name     string
	Open     bool
	Running  bool
	PID      int    `json:"pid,omitempty"`
	Started  string `json:"started,omitempty"`  // letztes sprint_started
	Finished string `json:"finished,omitempty"` // letztes sprint_finished, falls nach Started
	Reason   string `json:"reason,omitempty"`
	Retries, Parallel int
	Budget    float64 `json:"budget,omitempty"`
	BudgetSet bool    `json:"budget_set"`
	Cost      float64 `json:"cost"`
	CostKnown bool    `json:"cost_known"`
	Currency  string  `json:"currency,omitempty"`
	Tasks     []SprintTaskView
	Start, End, Note string
}
```

| Name | Wirkung |
|---|---|
| `sprint.start <name>` | Fehler, wenn geschlossen oder nicht offen oder schon laufend (`SPRINT_RUNNING`); sonst `spawnLoop`, wartet bis zu 2 s, bis die Sperre gehalten wird, und gibt `SprintView` zurück |
| `sprint.stop <name>` | legt die Haltedatei an; läuft keine Schleife → Hinweis, kein Fehler |
| `sprint.retry <name> <task>` | `task_undeferred` reason `retry`; Fehler, wenn nicht zurückgestellt |
| `sprint.show <name>` | `SprintView` |

`Status` „läuft“: Es gibt ein `run_started` dieses Sprints an der Aufgabe ohne `run_finished`. „wartet auf Mensch“: Der letzte `sprint_attempt` seit dem letzten Zug war `wartet`.

- [ ] **Step 1: Failing tests** (`spawnLoop` durch eine Attrappe ersetzt, die die Sperre in einer Goroutine hält):

```go
func TestStartStartetEineSchleife(t *testing.T)
func TestStartZweimalNurEine(t *testing.T)           // zweiter Start → SPRINT_RUNNING
func TestStartGeschlossenerSprint(t *testing.T)
func TestStopLegtHaltedateiAn(t *testing.T)
func TestRetryHebtZurueckstellungAuf(t *testing.T)
func TestShowZeigtStatusJeAufgabe(t *testing.T)      // fertig, zurückgestellt (mit Attempts/Retries), wartet auf Mensch, bereit, läuft
func TestShowKosten(t *testing.T)                    // Cost, CostKnown, Currency aus der Preistabelle
func TestRemoveWaehrendLauf(t *testing.T)            // Schleife läuft → sprint.remove scheitert
func TestSpawnLoopEcht(t *testing.T)                 // mit echtem Binary: go build in t.TempDir, sprint mit leerer Aufgabenliste → Schleife endet "fertig", Log enthält sprint_started und sprint_finished (-short überspringt)
```

- [ ] **Step 2: Laufen lassen.** Run: `go test ./internal/registry/ -run 'Start|Stop|Retry|Show|Remove|Spawn' -v`. Expected: FAIL.
- [ ] **Step 3: Implementieren.** `spawnLoop` nutzt `os.Executable()`, `exec.Command(exe, "-C", root, "sprint", "run", name)`, `SysProcAttr{Setsid: true}` und `cmd.Start()` ohne `Wait` (der Prozess gehört nicht mehr uns; `cmd.Process.Release()`).
- [ ] **Step 4: Grün.** Run: `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Sprints starten, anhalten, wieder aufnehmen — und ihr Stand"`.

---

### Task 5: Probleme 1 und 3

**Files:**
- Modify: `internal/registry/problems.go`
- Modify: `internal/ui/probleme.go` (Symbol und Verweis)
- Test: `internal/registry/problems_test.go`, `internal/ui/ui_test.go`

**Interfaces:**
- Consumes: `task_deferred`, `task_undeferred`, `sprint_finished`, `sprint_started` (Tasks 2 und 3), `deferred()` (Task 3).
- Produces:

```go
ProblemDeferred    = "deferred"     // Schwere 1; Task, Summary "zurückgestellt nach N Versuchen im Sprint S"
ProblemBudgetLimit = "budget_limit" // Schwere 3; ohne Task; Summary "Kostenlimit erreicht: X von Y" oder "Kostenlimit nicht prüfbar"
// Problem bekommt Sprint string `json:"sprint,omitempty"`
```

Regeln:
- `deferred` ist offen, solange `deferred(evs, sprint, task)` gilt (R-C).
- `budget_limit` ist offen, wenn das **letzte** `sprint_finished` des Sprints den Grund `kostenlimit` oder `budget_nicht_pruefbar` hat und danach kein `sprint_started` und kein `sprint_closed` folgte.
- Verweise in der UI: `deferred` führt zu `/sprint/<sprint>#aufgabe-<task>`, `budget_limit` zu `/sprint/<sprint>`.

- [ ] **Step 1: Failing tests:** `TestProblemZurueckgestellt`, `TestProblemZurueckgestelltEndetMitRetry`, `TestProblemKostenlimit`, `TestProblemKostenlimitEndetMitNeustart`, `TestProblemReihenfolgeMitSprints` (deferred vor run_failed vor budget_limit vor gate_rejected) und `TestProblemVerweistAufSprint` (UI).
- [ ] **Step 2: Laufen lassen.** Expected: FAIL.
- [ ] **Step 3: Implementieren.**
- [ ] **Step 4: Grün.** Run: `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit:** `git commit -m "Probleme: zurückgestellt und Kostenlimit"`.

---

### Task 6: Sprints in der App, und `/` wird die Sprint-Startseite

**Files:**
- Create: `internal/ui/sprints.go`, `internal/ui/sprints.html`
- Modify: `internal/ui/ui.go` (Routen `/`, `/sprint/`, `/sprint/<name>`), `internal/ui/board.go` (nur noch `/board`), `internal/ui/chrome.html` (Leiste: **▶ Sprint** `/` als erster Punkt)
- Modify: `README.md` (Abschnitt zu Sprints: CLI und App; Abschnitt „Das Board im Browser“: Startseite)
- Test: `internal/ui/ui_test.go`

**Interfaces:**
- Consumes: `sprint.list`, `sprint.show`, `sprint.create`, `sprint.add`, `sprint.remove`, `sprint.set`, `sprint.start`, `sprint.stop`, `sprint.retry`, `sprint.close` über die erzeugten `/api/sprint/...`-Routen; `board.show` für die Auswahl der Aufgaben.
- Produces:
  - **`GET /`** (R-G). Läuft ein Sprint, steht dort die Sprint-Ansicht. Sonst steht dort der zuletzt gestartete Sprint mit seinem Ergebnis, darüber der Knopf „Sprint planen“ (→ `/sprint/`). Gibt es keinen Sprint, ein Satz mit Verweis.
  - **`GET /sprint/`**: Liste aller Sprints (Name, offen/geschlossen, läuft, Fortschritt „5 / 8“, Kosten) und ein Formular zum Anlegen (Name, retries, budget, parallel).
  - **`GET /sprint/<name>`**: die Sprint-Ansicht.
    - **Kopf:** Name, Status (läuft seit / beendet: Grund), Kosten (mit Limit, falls gesetzt), Knöpfe **Starten** / **Anhalten** / **Schließen**.
    - **Liste:** je Aufgabe eine Zeile mit `id="aufgabe-<task>"`, Status-Symbol (✓ fertig, ⟳ läuft, ⏸ wartet auf Mensch, ✗ zurückgestellt, · bereit), Spalte, Läufe, Kosten, Verweis auf `/aufgabe/<task>`. Bei „zurückgestellt“ steht ein Knopf **Erneut versuchen**.
    - **Planen:** Steht der Sprint nicht im Lauf, gibt es darunter „Aufgaben hinzufügen“: Kontrollkästchen für alle Aufgaben, die nicht im Endzustand und in keinem anderen offenen Sprint stehen, sowie „Entfernen“ je Zeile. Drag & Drop gibt es nicht; die Reihenfolge ergibt sich aus der Reihenfolge des Hinzufügens. Werte (retries/budget/parallel) lassen sich als kleines Formular ändern.
  - Alle drei Seiten sind live (`Live: true`), außer während ein Formularfeld Fokus oder ungespeicherte Änderungen hat; dafür sorgt `darfAktualisieren()` bereits.
  - In der Leiste steht ▶ Sprint als erster Punkt, aktiv bei Nav `sprint`.

- [ ] **Step 1: Failing tests**

```go
func TestStartseiteOhneSprint(t *testing.T)        // "/" zeigt Hinweis und Verweis /sprint/
func TestStartseiteZeigtLaufendenSprint(t *testing.T) // spawnLoop-Attrappe hält Sperre → "/" zeigt Sprintname und "läuft"
func TestStartseiteZeigtLetztenSprint(t *testing.T)   // sprint_started + sprint_finished(fertig) → Name, Grund, "Sprint planen"
func TestBoardUnterBoard(t *testing.T)              // /board zeigt das Board; "/" zeigt es nicht mehr
func TestSprintListeUndAnlegen(t *testing.T)        // POST /api/sprint/create, dann /sprint/ listet ihn
func TestSprintAnsichtStatus(t *testing.T)          // je Status das Symbol; zurückgestellt hat "Erneut versuchen"
func TestSprintPlanenNurFreieAufgaben(t *testing.T) // Aufgabe in anderem offenem Sprint und Aufgabe im Endzustand fehlen in der Auswahl
func TestSprintSeitenSindLive(t *testing.T)
func TestLeisteHatSprint(t *testing.T)              // erster Punkt href="/" mit ▶
```

`TestLeisteAufJederSeite` und alle Tests, die heute `/` als Board voraussetzen, auf `/board` umstellen.

- [ ] **Step 2: Laufen lassen.** Run: `go test ./internal/ui/ -v`. Expected: FAIL.
- [ ] **Step 3: Implementieren.** Die Knöpfe nutzen das bestehende `post(route, body)` → `done(res)`.
- [ ] **Step 4: Von Hand ansehen.**
  - Binary bauen, in einem Testprojekt einen Runner anlegen, der als Agent ohne Modell mit einem Skript eine Spalte weiterschiebt (`gewerk task advance $GEWERK_TASK --actor $GEWERK_ROLE`).
  - Sprint mit zwei Aufgaben anlegen und in der App starten.
  - Beobachten: Die Aufgaben wandern ohne Neuladen, das Ende erscheint, `/` zeigt das Ergebnis.
  - Geht es ohne Browser nicht, den Ablauf mit `gewerk sprint start` und `gewerk sprint show` auf der Kommandozeile zeigen und das im Bericht sagen.
- [ ] **Step 5: README.**
  - Neuer Abschnitt „Sprints“: Anlegen, Hinzufügen, Start und Halt, Werte und ihre Ebenen, was „zurückgestellt“ heißt, das Kostenlimit, warum das kein Orchestrator ist.
  - Im Abschnitt zur App: die Startseite.
- [ ] **Step 6: Grün.** Run: `go test ./...`. Expected: PASS.
- [ ] **Step 7: Commit:** `git commit -m "Sprints in der App, und / ist der Sprint"`.
