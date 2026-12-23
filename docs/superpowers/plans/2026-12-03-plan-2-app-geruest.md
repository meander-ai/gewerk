# Plan 2 — App-Gerüst: Layout, Live-Strom, Probleme, Läufe

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Die App bekommt die gewählte Gliederung (schmale Leiste links, Inhalt Mitte, Probleme rechts), aktualisiert sich live aus dem Event-Log, zeigt alle Probleme an einer Stelle und hat eine eigene Seite für Läufe.

**Architecture:** Weiter Go-Vorlagen; dazu **htmx** und dessen **SSE-Erweiterung**, beide ins Binary eingebettet (kein CDN). Eine SSE-Route meldet „im Log hat sich etwas getan“, sobald die Gesamtgröße der Logdateien wächst; Seitenteile laden sich daraufhin über htmx neu. Die Probleme-Liste ist ein Registry-Kommando (`problems`), ebenso die Laufliste (`run.list`); die UI liest nur über die Registry.

**Tech Stack:** Go (Standardbibliothek), `html/template`, htmx 2.x + htmx-ext-sse 2.x (eingebettet).

**Spec:** `docs/superpowers/specs/2026-11-28-frontend-design.md` — dieser Plan setzt §4 (Ansatz A), §5.5, §6.1 und §6.3 um, dazu die Lauf-Seite aus dem Navigationsbaum.

**Baut auf:** Plan 1 (Branch `frontend-design`, PR #7): `task.history`, `run.show`, `RunView`, `RunCall.matchesModel`, Vorlage `verlauf.html`.

Folgepläne (nicht hier): Plan 3 Sprints (dann wird `/` zur Sprint-Startseite, und die Probleme „zurückgestellt“ und „Kostenlimit erreicht“ kommen dazu), Plan 4 Workflow-Graph/Kosten/Team.

## Global Constraints

- Invarianten HANDOVER §2 gelten. Die UI schreibt nichts an der Registry vorbei; neue lesende Seiten und Teilstücke holen ihre Daten über `s.run`/`s.runWith`.
- Neue Kommandos sind Registry-Einträge mit `AgentVisible: false`; `TestJedesKommandoHatEineRoute` bleibt grün.
- Ein Binary, statisch, kein Build-Schritt mit Node, keine Laufzeit-Abhängigkeit auf ein CDN (ADR 0001). htmx-Dateien liegen im Repo und werden per `go:embed` ausgeliefert.
- Nur `127.0.0.1` (ADR 0014) — unverändert.
- Agenten- und modellgesteuerter Text (Gate-Begründungen, Fehlermeldungen, Pfade) wird immer über `html/template` maskiert; kein `template.HTML` auf solchen Daten.
- Bestehende Pfade (`/`, `/aufgabe/…`, `/einstellungen/…`) funktionieren weiter.
- Texte, Kommentare und Meldungen auf Deutsch, im Stil des Repos.
- Jede Task endet mit `go test ./...` grün und einem Commit. Nie `.superpowers/` committen.

**Rulings dieses Plans (aus dem Design abgeleitet):**
- `/` zeigt bis Plan 3 weiter das Board; zusätzlich ist es unter `/board` erreichbar. Plan 3 macht `/` zur Sprint-Startseite. Die Leiste verlinkt deshalb schon jetzt `/board`.
- Ein Problem an einer Aufgabe gilt als **erledigt, sobald sich die Aufgabe danach bewegt hat** (ein `task_moved` später als das Problem) oder sie im Endzustand steht. Drift gilt als erledigt, wenn `reconcile` ihn nicht mehr meldet.
- Schweregrade tragen die Nummern aus Spec §6.3, damit Plan 3 die Stufen 1 und 3 einfügt, ohne umzunummerieren.
- Live-Aktualisierung gilt für Board, Aufgaben, Läufe und Probleme — **nicht** für Einstellungen (dort wird getippt), und nie, während ein Formularfeld im aktualisierten Bereich den Fokus hat.
- Der Live-Strom beobachtet die Dateigröße des Logs statt fsnotify: keine neue Abhängigkeit, und mehrere Prozesse (CLI, Läufe, App) schreiben ins Log.

## Review Focus

1. **Browser-Tab geschlossen** — der SSE-Handler endet, sobald der Client weg ist (kein hängender Goroutine); Test in Task 2.
2. **Monatswechsel im Log** (neue Datei `2026-12.jsonl`) — der Live-Strom meldet die Änderung trotzdem; Test in Task 2.
3. **Leeres oder frisch angelegtes Projekt** — `problems` liefert eine leere Liste (`[]`, nicht `null`), die Probleme-Spalte zeigt „Keine Probleme“; Test in Task 3 und 4.
4. **Feindseliger Text in einer Gate-Begründung** (`<script>…`) — erscheint maskiert in Spalte und Liste; Test in Task 4.
5. **Jemand tippt im Board-Formular, während ein Agent läuft** — der Live-Austausch greift nicht, solange ein Feld darin den Fokus hat; die Bedingung steht im Markup, Test in Task 6.

---

### Task 1: htmx einbetten und das neue Seitengerüst

**Files:**
- Create: `internal/ui/static/htmx.min.js`, `internal/ui/static/sse.js`, `internal/ui/static/HERKUNFT.md`
- Create: `internal/ui/static.go`
- Modify: `internal/ui/chrome.html` (Gliederung C)
- Modify: `internal/ui/ui.go` (Routen `/static/`, `/board`)
- Modify: `internal/ui/pages.go` (`chrome` um `Pfad` und `Live` ergänzen)
- Test: `internal/ui/ui_test.go`

**Interfaces:**
- Produces:
  - `GET /static/htmx.min.js`, `GET /static/sse.js` (Content-Type `text/javascript; charset=utf-8`, `Cache-Control: max-age=86400`)
  - `GET /board` = dieselbe Seite wie `/`
  - Vorlagenblöcke in `chrome.html`: `kopf` (öffnet `<body hx-ext="sse" sse-connect="/events">`, Leiste links, `<main id="inhalt">`) und `fuss` (schließt `main`, rendert die Probleme-Spalte als `<aside id="probleme">`, lädt die Skripte). Der Inhalt der Spalte kommt in Task 4; hier steht ein leerer Platzhalter.
  - `chrome` bekommt `Pfad string` (der angefragte Pfad mit Query, für die Live-Aktualisierung in Task 6) und `Live bool` (ob die Seite live aktualisiert wird).

Die Leiste links (schmal, Symbol + `title`/`aria-label`), in dieser Reihenfolge: **▦ Board** `/board` · **☰ Aufgaben** `/aufgabe/` · **⟳ Läufe** `/lauf/` · **! Probleme** `/probleme` · Trenner · **⚙ Einrichten** `/einstellungen`. Der aktive Punkt nach `Nav` hervorgehoben. Darüber der Projektname (`.Brand`) und `.Root` als `title`.

- [ ] **Step 1: htmx holen und festhalten.** htmx **2.0.4** (`https://unpkg.com/htmx.org@2.0.4/dist/htmx.min.js`) und htmx-ext-sse **2.2.2** (`https://unpkg.com/htmx-ext-sse@2.2.2/sse.js`) herunterladen, in `internal/ui/static/` ablegen und in `HERKUNFT.md` Version, URL, SHA-256 und Lizenz (BSD-2/0BSD laut Paket) festhalten. Ist eine dieser Versionen nicht erreichbar, die nächstneuere 2.x nehmen und das im Bericht sagen.
- [ ] **Step 2: Failing tests**

```go
func TestStatischeDateienSindEingebettet(t *testing.T) {
	s, _ := server(t)
	for _, p := range []string{"/static/htmx.min.js", "/static/sse.js"} {
		resp, err := http.Get(s.URL + p)
		if err != nil { t.Fatal(err) }
		if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/javascript") { t.Fatalf("%s: %d %s", p, resp.StatusCode, resp.Header.Get("Content-Type")) }
	}
}
func TestKeinCDN(t *testing.T) {
	s, _ := server(t)
	html := seite(t, s, "/board")
	if strings.Contains(html, "unpkg.com") || strings.Contains(html, "http://") || strings.Contains(html, "https://") { t.Fatal("externe Quelle im Markup") }
	if !strings.Contains(html, `src="/static/htmx.min.js"`) { t.Fatal("htmx fehlt") }
}
func TestLeisteAufJederSeite(t *testing.T) {
	s, _ := server(t)
	for _, p := range []string{"/", "/board", "/aufgabe/", "/einstellungen/projekt"} {
		html := seite(t, s, p)
		for _, want := range []string{`href="/board"`, `href="/aufgabe/"`, `href="/lauf/"`, `href="/probleme"`, `href="/einstellungen"`, `id="probleme"`, `id="inhalt"`} {
			if !strings.Contains(html, want) { t.Errorf("%s: fehlt %s", p, want) }
		}
	}
}
```

`TestJedeSeiteTraegtDieNavigation` und `TestInhaltUndEinstellungenSindGetrennt` an die neue Leiste anpassen (sie prüfen heute `nav.oben`).

- [ ] **Step 3: Laufen lassen** — Run: `go test ./internal/ui/ -run 'Statisch|CDN|Leiste|Navigation|Getrennt' -v` — Expected: FAIL.
- [ ] **Step 4: Implementieren.** `static.go`: `//go:embed static/*.js` in ein `embed.FS`, Handler mit festem Content-Type (nicht `http.FileServer` raten lassen). `chrome.html`: Grid mit drei Spalten (`3rem | 1fr | 16rem`), unter 900px Breite fällt die rechte Spalte unter den Inhalt; `max-width: 1100px` von `body` entfernen, die Breite trägt `main`. Bestehende Stilregeln bleiben.
- [ ] **Step 5: Grün** — Run: `go test ./...` — Expected: PASS.
- [ ] **Step 6: Commit** — `git commit -m "UI: htmx eingebettet, Leiste links, Platz für Probleme rechts"`.

---

### Task 2: Der Live-Strom

**Files:**
- Modify: `internal/event/event.go` (`Store.Stamp`)
- Create: `internal/ui/live.go`
- Modify: `internal/ui/ui.go` (Route `/events`, Feld `Poll` am `Server`)
- Create: `docs/adr/0027-die-app-lebt-mit-dem-log.md`
- Test: `internal/event/event_test.go`, `internal/ui/live_test.go`

**Interfaces:**
- Produces:
  - `func (s *Store) Stamp() (int64, error)` — Summe der Größen aller `*.jsonl` im Logverzeichnis; fehlendes Verzeichnis → `0, nil`. Das Log ist append-only, die Zahl wächst also mit jedem Ereignis und mit jeder neuen Monatsdatei.
  - `Server.Poll time.Duration` — Abfrageabstand; `0` heißt 1 s.
  - `GET /events` — `Content-Type: text/event-stream`. Beim Verbinden sofort ein Kommentar `: verbunden\n\n`. Bei jeder Änderung von `Stamp`: `event: log\ndata: <stamp>\n\n`, danach `Flush`. Alle 15 s ein Kommentar `: ping\n\n`. Endet, sobald `r.Context()` erledigt ist. Liest `Stamp` über `engine.FindRoot(s.Root)` und `event.NewStore(<root>/.gewerk/events, nil)` — **kein** Registry-Kommando, weil der Strom nichts als eine Zahl ausliefert und nichts schreibt; im ADR begründen.

- [ ] **Step 1: Failing tests**

```go
// internal/event/event_test.go
func TestStampWaechstMitJedemEreignis(t *testing.T) {
	s := NewStore(t.TempDir(), nil)
	a, _ := s.Stamp()
	if a != 0 { t.Fatal(a) }
	s.Append("x", nil, nil)
	b, _ := s.Stamp()
	if b <= a { t.Fatal(a, b) }
}
func TestStampKenntDenMonatswechsel(t *testing.T) {
	dir := t.TempDir()
	nov, _ := time.Parse(time.RFC3339, "2026-11-30T23:59:00Z")
	cur := nov
	s := NewStore(dir, func() time.Time { return cur })
	s.Append("x", nil, nil)
	a, _ := s.Stamp()
	cur = nov.Add(2 * time.Minute) // Dezember
	s.Append("x", nil, nil)
	b, _ := s.Stamp()
	if b <= a { t.Fatal(a, b) }
}

// internal/ui/live_test.go
func TestLiveMeldetNeueEreignisse(t *testing.T) {
	// Server mit Poll: 20*time.Millisecond; GET /events mit Kontext; ein Ereignis per engine.Open(root,…).Events.Append schreiben;
	// innerhalb von 2 s muss "event: log" im Strom stehen.
}
func TestLiveEndetMitDemClient(t *testing.T) {
	// Handler direkt mit httptest.NewRecorder-Ersatz aufrufen, der Flush kann; Kontext abbrechen;
	// der Handler muss binnen 1 s zurückkehren (Kanal + time.After).
}
func TestLiveSchweigtOhneAenderung(t *testing.T) {
	// 200 ms lesen ohne Ereignis: kein "event: log".
}
```

- [ ] **Step 2: Laufen lassen** — Run: `go test ./internal/event/ ./internal/ui/ -run 'Stamp|Live' -v` — Expected: FAIL.
- [ ] **Step 3: Implementieren.** `Stamp` per `os.ReadDir` + `Info().Size()`. `live.go`: `time.Ticker` mit `s.Poll`, `select` auf `r.Context().Done()`, Ticker, Ping-Ticker. Fehler beim Lesen des Stamps: Kommentar `: fehler <text>\n\n` (ohne Zeilenumbrüche im Text) und weiter.
- [ ] **Step 4: ADR 0027** `docs/adr/0027-die-app-lebt-mit-dem-log.md`: htmx + SSE als Ergänzung zu ADR 0014 (Schreiben bleibt bei der Registry, der Strom ist nur ein Weckruf); warum Dateigröße statt fsnotify (keine Abhängigkeit, mehrere schreibende Prozesse, Monatsdateien); warum eingebettet statt CDN (ADR 0001, Rückschleife ohne Netz); Version und Herkunft verweisen auf `internal/ui/static/HERKUNFT.md`; wo nicht live aktualisiert wird und warum (Einstellungen, fokussierte Formulare).
- [ ] **Step 5: Grün** — Run: `go test ./...` — Expected: PASS (auch mit `-race` für `./internal/ui/`: `go test -race ./internal/ui/ -run Live`).
- [ ] **Step 6: Commit** — `git commit -m "Live-Strom: die App erfährt, wenn das Log wächst (ADR 0027)"`.

---

### Task 3: Das Kommando `problems`

**Files:**
- Create: `internal/registry/problems.go`
- Modify: `internal/registry/registry.go` (Eintrag)
- Modify: `internal/registry/history.go` (gemeinsamen Helfer herausziehen, s. u.)
- Test: `internal/registry/problems_test.go`

**Interfaces:**
- Consumes: `RunCall`, `RunCall.matchesModel` (Plan 1); `(*engine.Project).Reconcile(false)` → `*engine.ReconcileReport` mit `Findings` und `Open()`; `(*config.Config).ModelFor`, `RoleNames`, `RoleActsIn`; `p.Events.All()`; `Board()` für den Endzustand.
- Produces:

```go
const (
	ProblemRunFailed     = "run_failed"     // Schwere 2
	ProblemGateRejected  = "gate_rejected"  // Schwere 4
	ProblemToolDenied    = "tool_denied"    // Schwere 5
	ProblemModelMismatch = "model_mismatch" // Schwere 6
	ProblemModelConflict = "model_conflict" // Schwere 6 — Konfiguration, keine Aufgabe
	ProblemDrift         = "drift"          // Schwere 7
)

type Problem struct {
	Kind     string `json:"kind"`
	Severity int    `json:"severity"`
	Task     string `json:"task,omitempty"`
	Run      string `json:"run,omitempty"`
	Role     string `json:"role,omitempty"`
	State    string `json:"state,omitempty"`
	Gate     string `json:"gate,omitempty"`
	At       string `json:"at,omitempty"`
	Count    int    `json:"count"`
	Summary  string `json:"summary"`
}
type ProblemsView struct {
	Problems []Problem `json:"problems"` // nie nil
}
```

Kommando `problems` (keine Argumente), `NeedsProject: true`, `AgentVisible: false`, `Human`: eine Zeile je Problem, `keine Probleme` bei leerer Liste.

Regeln:
- **run_failed:** je `run_finished` mit `ok == false`; Summary = erste Zeile von `error`.
- **gate_rejected:** `gate_evaluated` mit `pass == false`, **zusammengefasst je (Aufgabe, Gate)**: `Count` = Zahl der offenen Ablehnungen, `At`/`Summary` von der jüngsten (Summary = `reason`, erste Zeile).
- **tool_denied:** zusammengefasst je (Aufgabe, Lauf); Summary nennt Werkzeug und Pfad der jüngsten, `Count` die Zahl.
- **model_mismatch:** je Lauf mit `model_planned`, dessen `llm_request`-Aufrufe ein nicht passendes Modell enthalten (`matchesModel`); Summary „vorgesehen X, benutzt Y“.
- **model_conflict:** für jede Rolle und jede Spalte, in der sie handelt (`RoleActsIn`), deren `ModelFor` einen Fehler liefert — einmal je (Rolle, Spalte); Summary = Fehlertext. Gilt, solange die Config so ist.
- **drift:** je offenem Befund aus `Reconcile(false)` (der schreibt nichts); `Task`, Summary = `Kind` + `Detail`.
- **Offen** (gilt für alle mit Aufgabe außer drift): die Aufgabe steht nicht im Endzustand **und** es gibt kein `task_moved` dieser Aufgabe, das später ist als das Problem. Erledigte erscheinen nicht.
- **Reihenfolge:** Schwere aufsteigend, dann `At` absteigend, dann Aufgabe, dann Lauf.

Den Aufbau eines `RunCall` aus einem `llm_request`-Ereignis gibt es in `history.go` schon für `run.show`; als `callFrom(e event.Event, table *pricing.Table) RunCall` herausziehen und an beiden Stellen nutzen (kein zweiter Weg).

- [ ] **Step 1: Failing tests** (Projekt wie in `history_test.go`; Ereignisse über `ExecuteRun`, `p.Events.Append` und `engine`-Funktionen erzeugen):

```go
func TestProblemeLeeresProjekt(t *testing.T)        // Problems != nil, len 0; JSON enthält "problems":[]
func TestProblemGescheiterterLauf(t *testing.T)     // Kind run_failed, Severity 2, Run gesetzt, Summary = erste Fehlerzeile
func TestProblemGateZusammengefasst(t *testing.T)   // drei Ablehnungen desselben Gates → ein Problem, Count 3, Summary der jüngsten
func TestProblemErledigtNachZug(t *testing.T)       // Ablehnung, danach task_moved → kein Problem mehr
func TestProblemErledigtImEndzustand(t *testing.T)  // Aufgabe im End-Zustand → keine Probleme an ihr
func TestProblemKaefig(t *testing.T)                // zwei LogDenied im selben Lauf → ein Problem, Count 2, Werkzeug+Pfad
func TestProblemModellAbweichung(t *testing.T)      // planned "anthropic/m1", benutzt {anthropic, m2} → Problem; benutzt {anthropic, m1} → keins
func TestProblemModellKonflikt(t *testing.T)        // zwei Gewerke widersprechen sich für (setzer, review) → model_conflict ohne Task
func TestProblemDrift(t *testing.T)                 // Frontmatter-state von Hand ändern → drift; nach reconcile --write → weg
func TestProblemReihenfolge(t *testing.T)           // run_failed vor gate_rejected vor tool_denied …; bei gleicher Schwere jüngstes zuerst
```

- [ ] **Step 2: Laufen lassen** — Run: `go test ./internal/registry/ -run Problem -v` — Expected: FAIL.
- [ ] **Step 3: Implementieren** in `problems.go`; `callFrom` herausziehen, `runShow` darauf umstellen (bestehende `run.show`-Tests bleiben grün).
- [ ] **Step 4: Grün** — Run: `go test ./...` — Expected: PASS, inkl. `TestJedesKommandoHatEineRoute` (`/api/problems`).
- [ ] **Step 5: Commit** — `git commit -m "problems: was ein Mensch ansehen sollte, an einer Stelle"`.

---

### Task 4: Probleme in der App

**Files:**
- Create: `internal/ui/probleme.go`, `internal/ui/probleme.html`
- Modify: `internal/ui/chrome.html` (Spalte rechts lädt das Teilstück)
- Modify: `internal/ui/ui.go` (Routen `/teil/probleme`, `/probleme`)
- Test: `internal/ui/ui_test.go`

**Interfaces:**
- Consumes: Kommando `problems`, `registry.ProblemsView` (Task 3); SSE-Ereignis `log` (Task 2).
- Produces:
  - `GET /teil/probleme` — HTML-Fragment ohne `kopf`/`fuss`: Überschrift „Probleme · N“, je Problem eine Karte (Symbol nach Art, Aufgabe, Summary, bei `Count > 1` „3×“), höchstens 8 Karten, darunter „alle N ansehen“ → `/probleme`. Leer: „Keine Probleme.“
  - `GET /probleme` — volle Seite (Nav `probleme`) mit allen Problemen als Tabelle: Schwere, Art, Aufgabe, Lauf, Rolle, Zeit, Summary, Anzahl.
  - Verweise je Art: Aufgabe+Lauf → `/aufgabe/<task>?lauf=<run>`; Aufgabe ohne Lauf → `/aufgabe/<task>`; `model_conflict` → `/einstellungen/agent/<role>`.
  - In `chrome.html`: `<aside id="probleme" hx-get="/teil/probleme" hx-trigger="load, sse:log" hx-swap="innerHTML">`. Auf schmalen Bildschirmen zeigt die Leiste links beim Punkt „Probleme“ die Zahl als Plakette (aus demselben Fragment per `hx-swap-oob` aktualisiert: `<span id="probleme-zahl" hx-swap-oob="true">N</span>`).

Die Verweise baut die UI (nicht die Registry — sie kennt keine URLs), in einer Funktion `problemLink(p registry.Problem) string` in `probleme.go`.

- [ ] **Step 1: Failing tests**

```go
func TestProblemeFragmentLeer(t *testing.T)            // /teil/probleme enthält "Keine Probleme." und kein "<html"
func TestProblemeFragmentVerlinktDenLauf(t *testing.T) // gescheiterter Lauf → href="/aufgabe/1?lauf=<run>"
func TestProblemeSindMaskiert(t *testing.T)            // Gate-Begründung "<script>alert(1)</script>" → "&lt;script&gt;" in Fragment und Seite, nie "<script>alert"
func TestProblemeSeiteZeigtAlle(t *testing.T)          // 10 Probleme: Fragment zeigt 8 + "alle 10 ansehen", /probleme zeigt 10 Zeilen
func TestProblemeSpalteLaedtLive(t *testing.T)         // jede Seite: id="probleme" mit hx-get="/teil/probleme" und hx-trigger, das "sse:log" enthält
func TestModellKonfliktVerweistAufDenAgenten(t *testing.T) // href="/einstellungen/agent/setzer"
```

- [ ] **Step 2: Laufen lassen** — Run: `go test ./internal/ui/ -run Probleme -v` — Expected: FAIL.
- [ ] **Step 3: Implementieren.**
- [ ] **Step 4: Grün** — Run: `go test ./...` — Expected: PASS.
- [ ] **Step 5: Commit** — `git commit -m "Probleme: rechts immer sichtbar, als Liste unter /probleme"`.

---

### Task 5: Läufe — Liste und Einzelansicht, Richterläufe erkennbar

**Files:**
- Create: `internal/registry/runlist.go`
- Modify: `internal/registry/registry.go` (Eintrag `run.list`)
- Create: `internal/ui/laeufe.go`, `internal/ui/laeufe.html`
- Modify: `internal/ui/verlauf.html` (Laufansicht als eigener Block `{{define "laufansicht"}}`, von Verlauf und `/lauf/<id>` genutzt; Richterläufe kennzeichnen; Hinweis auf `runners update`)
- Modify: `internal/ui/ui.go` (Route `/lauf/`)
- Test: `internal/registry/runlist_test.go`, `internal/ui/ui_test.go`

**Interfaces:**
- Consumes: `run.show`/`RunView`, `callFrom` (Task 3), `matchesModel`.
- Produces:

```go
type RunSummary struct {
	Run      string   `json:"run"`
	Task     string   `json:"task"`
	Role     string   `json:"role"`
	State    string   `json:"state"`
	Kind     string   `json:"kind,omitempty"` // "judge" bei Richterläufen
	Gate     string   `json:"gate,omitempty"`
	Started  string   `json:"started"`
	Status   string   `json:"status"`         // "ok" | "gescheitert" | "offen"
	Planned  string   `json:"planned,omitempty"`
	Models   []string `json:"models"`         // benutzte Modelle, eindeutig, in Reihenfolge
	Mismatch bool     `json:"mismatch"`
}
type RunListView struct {
	Runs []RunSummary `json:"runs"` // jüngster zuerst, nie nil
}
```

  Kommando `run.list` mit optionalen Argumenten `task` (TypeTaskRef), `role` (TypeStr), `failed` (TypeFlag: nur gescheiterte); `NeedsProject: true`, `AgentVisible: false`.
  - `GET /lauf/` — Tabelle: Zeit, Aufgabe (Link), Rolle, Art (Richter · Gate), Modell(e), Status (✓/✗/läuft); Filter als einfache GET-Formularfelder (`?task=&role=&failed=1`).
  - `GET /lauf/<id>` — dieselbe Laufansicht wie im Verlauf (Block `laufansicht`), mit Verweis „zur Aufgabe“. Ungültige oder unbekannte Kennung → Fehlermeldung der Registry, keine Dateiinhalte.
  - Richterläufe: in Zeitleiste, Laufliste und Laufansicht als „Richter · <gate>“ gekennzeichnet (Plan-1-Restpunkt).
  - Text bei `TranscriptState == "fehlt"` ergänzen: „… Ist der Runner aktuell? `gewerk runners update` zeigt, ob eine neuere Fassung bereitliegt.“ (Plan-1-Restpunkt).

- [ ] **Step 1: Failing tests**

```go
// registry
func TestRunListJuengsterZuerst(t *testing.T)
func TestRunListFilter(t *testing.T)            // task, role, failed einzeln und kombiniert
func TestRunListStatus(t *testing.T)            // ok, gescheitert, offen (nur run_started)
func TestRunListRichterlauf(t *testing.T)       // Kind "judge", Gate gesetzt
func TestRunListAbweichung(t *testing.T)        // Mismatch true/false wie matchesModel
// ui
func TestLaufSeiteListe(t *testing.T)           // /lauf/ zeigt Lauf und Link /aufgabe/1?lauf=<run>
func TestLaufSeiteEinzeln(t *testing.T)         // /lauf/<run> zeigt Modell, API und "zur Aufgabe"
func TestLaufSeiteFremdeKennung(t *testing.T)   // /lauf/..%2Fconfig → Fehler, kein Config-Inhalt
func TestRichterlaufIstGekennzeichnet(t *testing.T) // "Richter" in Zeitleiste und Laufansicht
func TestHinweisAufRunnersUpdate(t *testing.T)  // Lauf ohne Verlauf → "runners update"
```

- [ ] **Step 2: Laufen lassen** — Run: `go test ./internal/registry/ ./internal/ui/ -run 'RunList|LaufSeite|Richterlauf|RunnersUpdate' -v` — Expected: FAIL.
- [ ] **Step 3: Implementieren**; `verlauf.html` so aufteilen, dass die Aufgabenseite unverändert aussieht (bestehende Verlauf-Tests bleiben grün).
- [ ] **Step 4: Grün** — Run: `go test ./...` — Expected: PASS.
- [ ] **Step 5: Commit** — `git commit -m "Läufe: Liste und Einzelansicht, Richterläufe erkennbar"`.

---

### Task 6: Seiten aktualisieren sich live

**Files:**
- Modify: `internal/ui/chrome.html` (`<main id="inhalt">` mit htmx-Attributen, wenn `.Live`)
- Modify: `internal/ui/board.go`, `aufgaben.go`, `laeufe.go`, `probleme.go` (`Live: true`, `Pfad`)
- Modify: `README.md` (Abschnitt „Das Board im Browser“: neue Gliederung, Läufe, Probleme, Live)
- Test: `internal/ui/ui_test.go`

**Interfaces:**
- Consumes: SSE-Ereignis `log` (Task 2), `chrome.Pfad`/`chrome.Live` (Task 1).
- Produces: Wenn `.Live`, trägt `main`:

```html
<main id="inhalt"
      hx-get="{{.Pfad}}" hx-select="#inhalt" hx-target="this" hx-swap="outerHTML"
      hx-trigger="sse:log[!document.activeElement || !document.activeElement.closest('#inhalt form')]">
```

  Einstellungen setzen `Live: false` und tragen keine dieser Attribute. Bestehende Knöpfe (`post(...)` → `location.reload()`) bleiben, wie sie sind.

- [ ] **Step 1: Failing tests**

```go
func TestLiveSeitenTragenDenAusloeser(t *testing.T) {
	// /board, /aufgabe/1, /lauf/, /probleme: main enthält hx-trigger mit "sse:log" und die Fokus-Bedingung "closest('#inhalt form')"
	// und hx-get = eigener Pfad inkl. Query (z. B. /aufgabe/1?lauf=<run>)
}
func TestEinstellungenSindNichtLive(t *testing.T) {
	// /einstellungen/projekt: main ohne hx-trigger
}
```

- [ ] **Step 2: Laufen lassen** — Run: `go test ./internal/ui/ -run 'Live|NichtLive' -v` — Expected: FAIL.
- [ ] **Step 3: Implementieren.** `Pfad` aus `r.URL.RequestURI()`; im Template über `html/template` (Attribut-Kontext maskiert).
- [ ] **Step 4: Von Hand ansehen.** Binary bauen, in einem Testprojekt `gewerk ui` starten, im Browser `/board` öffnen, in einem zweiten Terminal `gewerk task create …` ausführen: die Karte erscheint ohne Neuladen; die Probleme-Spalte aktualisiert sich nach einem `gewerk task move` gegen ein ablehnendes Gate. Ergebnis im Bericht beschreiben. Geht das in der Umgebung nicht, sagen.
- [ ] **Step 5: README** — Gliederung (Leiste, Probleme rechts), `/lauf/`, `/probleme`, Live-Aktualisierung und wo sie nicht greift, `gewerk problems` und `gewerk run list` auf der Kommandozeile.
- [ ] **Step 6: Grün** — Run: `go test ./...` — Expected: PASS.
- [ ] **Step 7: Commit** — `git commit -m "Board, Aufgaben, Läufe und Probleme folgen dem Log"`.
