package engine

// Das judge-Gate (§4.3, ADR 0019).
//
// Ein Richter ist eine andere Rolle, die über die Arbeit urteilt, bevor der
// Übergang durchgeht. Anders als `cmd` oder `quorum` ist das kein Prozess mit
// einem Urteil auf stdout, sondern ein Lauf: gerenderter Kontext, eigener
// Runner, eigener Käfig, Nutzung im Log. Deshalb steht es hier und nicht im
// Paket gate — das kann keinen Kontext rendern und keinen Lauf starten.
//
// §4.8 sagt, ein Mensch löse Läufe aus. Ein judge-Gate weicht davon an genau
// einer Stelle ab, und nur so weit: der Lauf steht fest in der Config, an
// einer Kante, für eine Rolle. Kein Agent wählt ihn, keiner kann ihn
// auslassen. Die Abwägung steht in ADR 0019.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/easyt1ger/gewerk/internal/config"
	"github.com/easyt1ger/gewerk/internal/event"
	"github.com/easyt1ger/gewerk/internal/gate"
	"github.com/easyt1ger/gewerk/internal/pricing"
	"github.com/easyt1ger/gewerk/internal/stats"
)

// JudgeCall ist der Auftrag an den Lauf eines Richters.
type JudgeCall struct {
	Task  string
	Role  string
	State string
	Gate  config.Gate
	// Run ist die vorab vergebene Kennung des Laufs.
	Run string
	// Verdict ist der absolute Pfad der Urteilsdatei. Je Lauf eine eigene —
	// Invariante 6: kein anderer Lauf fasst sie an.
	Verdict string
	// Workspace ist der Stand, über den geurteilt wird.
	Workspace string
	Actor     Actor
}

// JudgeFunc startet den Lauf eines Richters.
//
// Gesetzt vom Paket registry, das Kontext rendern und Läufe vorbereiten kann
// (registry importiert engine, nicht umgekehrt). Ist sie nicht gesetzt, ist
// das Gate defekt — niemals bestanden.
type JudgeFunc func(p *Project, call JudgeCall) (*RunResult, error)

// Judge ist die eine Stelle, an der die Fähigkeit hereingereicht wird.
// Paketweit statt je Projekt: Projekte werden an mehreren Stellen geöffnet
// (CLI, UI), und eine davon zu vergessen machte das Gate dort stumm defekt.
var Judge JudgeFunc

// runJudge führt ein judge-Gate aus.
//
// Drei Ausgänge, wie bei jedem Gate (ADR 0004), und die Grenze ist hier
// wichtiger als sonst, weil `advance` eine Ablehnung als „nächste Kante
// versuchen" liest:
//
//   - bestanden oder abgelehnt — nur, wenn die Urteilsdatei *dieses* Laufs
//     eines der beiden Worte aus der Config trägt;
//   - defekt (Fehler) — alles andere: kein Hook, Runner gescheitert, keine
//     oder unlesbare Urteilsdatei, Budget nicht berechenbar;
//   - Budget erschöpft — ein eigener Fehlercode. Kein Urteil über die
//     Aufgabe, also auch kein Grund, eine andere Kante zu nehmen.
func (p *Project) runJudge(s *step, tr *config.Transition, g config.Gate, actor Actor) (gate.Result, error) {
	res := gate.Result{Gate: g.ID()}
	if Judge == nil {
		return res, fmt.Errorf("judge: kein Lauf-Starter eingehängt")
	}
	// §4.3: zwingend eine andere Rolle als die ausführende. Die Config
	// prüft das schon; hier steht der Akteur fest. Zugleich die Sperre
	// gegen Rekursion: ein Richter, der aus seinem Lauf heraus übergäbe,
	// käme genau hier an.
	if actor.Role == g.Role {
		return res, fmt.Errorf("judge: %q kann nicht über die eigene Arbeit urteilen", g.Role)
	}

	if err := p.checkJudgeBudget(s.id, g); err != nil {
		return res, err
	}

	run := mintRunID(s.id, g.Role, p.now())
	dir := ArtifactDir(p.TasksDir(), s.id)
	// Das Verzeichnis gibt es erst, wenn ein Lauf etwas abgelegt hat. Ein
	// Richter, der als Erster urteilt, fände sonst keinen Ort für sein Urteil.
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return res, fmt.Errorf("judge: artefaktverzeichnis: %w", err)
	}
	verdict := filepath.Join(dir, "judge."+g.ID()+"."+run+".md")

	// Der Stand, über den geurteilt wird: wo der Akteur gearbeitet hat. Unter
	// Isolation ist das der Worktree; die Wurzel wäre der alte Stand.
	workspace := p.Root
	if ws := os.Getenv("GEWERK_WORKSPACE"); ws != "" {
		if st, err := os.Stat(ws); err == nil && st.IsDir() {
			workspace = ws
		}
	}

	rr, err := Judge(p, JudgeCall{
		Task: s.id, Role: g.Role, State: tr.From, Gate: g,
		Run: run, Verdict: verdict, Workspace: workspace, Actor: actor,
	})
	if err != nil {
		// %v, nicht %w: für den Übergang ist ein gescheiterter Richter ein
		// Defekt des Gates. Mit %w schlüge der Code des Laufs (RUN_FAILED)
		// durch, und die Hälfte der Auskunft — welches Gate — ginge verloren.
		return res, fmt.Errorf("judge: lauf %s von %q gescheitert: %v", run, g.Role, err)
	}

	raw, err := os.ReadFile(verdict)
	if err != nil {
		return res, fmt.Errorf("judge: %q hat kein Urteil geschrieben (%s erwartet)", g.Role, relTo(p.Root, verdict))
	}
	body := string(raw)
	rel := relTo(p.Root, verdict)
	res.Evidence = []any{map[string]any{"run": rr.Run, "verdict": rel}}
	switch {
	// Ablehnung zuerst: steht beides da, gilt der Einwand (ADR 0012,
	// „Ablehnung schlägt Zahl").
	case strings.Contains(body, g.Reject):
		res.Reason = fmt.Sprintf("%s lehnt ab (%s): %s", g.Role, rel, firstLines(body, 3))
	case strings.Contains(body, g.Accept):
		res.Pass = true
		res.Reason = fmt.Sprintf("%s stimmt zu (%s)", g.Role, rel)
	default:
		return res, fmt.Errorf("judge: das Urteil in %s enthält weder %q noch %q", rel, g.Accept, g.Reject)
	}
	return res, nil
}

// checkJudgeBudget prüft, ob noch ein Richterlauf bezahlt ist.
//
// Gerechnet wird über alle bisherigen Läufe dieses Gates für diese Aufgabe —
// erkennbar an `gate` im run_started-Ereignis —, nach der Preistabelle zum
// Zeitpunkt der Prüfung. Token sind Fakten, Geld ist abgeleitet (§4.5): das
// Log speichert keinen Betrag, er entsteht hier.
//
// Geprüft wird *vor* dem Lauf. Einen Richter, der schon läuft, hält das Budget
// nicht an; es verhindert nur den nächsten.
func (p *Project) checkJudgeBudget(task string, g config.Gate) error {
	if g.Budget <= 0 {
		return nil
	}
	table, err := pricing.Load(p.Root)
	if err != nil {
		return fmt.Errorf("judge: budget nicht prüfbar: %w", err)
	}
	if table == nil {
		return fmt.Errorf("judge: budget nicht prüfbar: keine Preistabelle")
	}
	evs, err := p.Events.All()
	if err != nil {
		return err
	}

	runs := map[string]bool{}
	for _, e := range evs {
		if e.Type != event.TypeRunStarted || e.Attrs["gate"] != g.ID() {
			continue
		}
		var mine bool
		var id string
		for _, r := range e.Rel {
			if r.Object == event.TaskObj(task) {
				mine = true
			}
			if r.Qualifier == "subject" && strings.HasPrefix(r.Object, "run-") {
				id = r.Object
			}
		}
		if mine && id != "" {
			runs[id] = true
		}
	}

	var spent float64
	for _, e := range evs {
		if e.Type != event.TypeLLMRequest {
			continue
		}
		var counts bool
		for _, r := range e.Rel {
			if r.Qualifier == "emitted_by" && runs[r.Object] {
				counts = true
			}
		}
		if !counts {
			continue
		}
		amount, missing := stats.EventCost(e, table)
		if len(missing) > 0 {
			// Unbekannt ist nicht null. Ein Budget, das bei fehlendem Satz
			// aufgeht, ist keines.
			return fmt.Errorf("judge: budget nicht prüfbar — für %v fehlt in der Preistabelle: %s",
				e.Attrs["model"], strings.Join(missing, ", "))
		}
		spent += amount
	}

	if spent >= g.Budget {
		return &Error{
			Code: CodeBudgetExhausted,
			Message: fmt.Sprintf("gate %q: %d Richterläufe für Aufgabe %s haben %.4f %s gekostet, das Budget ist %.4f",
				g.ID(), len(runs), task, spent, table.Currency, g.Budget),
			Gate: g.ID(),
			Hint: "die Aufgabe bleibt stehen; ein Mensch entscheidet, ob das Budget in der Config erhöht wird",
		}
	}
	return nil
}

func firstLines(s string, n int) string {
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		out = append(out, l)
		if len(out) == n {
			break
		}
	}
	return strings.Join(out, " / ")
}
