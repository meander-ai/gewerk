package engine

// `gewerk reconcile` — Handedits aufsaugen statt bekämpfen (§6).
//
// „Prosa gehört der Datei, Zustand gehört dem Log." Wer `state:` im
// Frontmatter von Hand ändert, ändert damit nichts — das Log gilt. reconcile
// nimmt die Änderung trotzdem ernst: als Absicht eines Menschen, die Aufgabe
// dorthin zu bewegen. Versucht wird sie als gewöhnlicher Zug, mit denselben
// Gates wie `task move`, nur mit source manual_edit (ADR 0020).
//
// Geht der Zug durch, steht er im Log. Geht er nicht durch — keine Kante,
// ein Gate lehnt ab, eine Spalte, die es nicht gibt —, bleibt das Log, wie es
// ist, und das Frontmatter folgt ihm wieder. Die Abweichung ist in beiden
// Fällen protokolliert; ihre Häufigkeit ist die Kennzahl aus §6.

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/easyt1ger/gewerk/internal/config"
	"github.com/easyt1ger/gewerk/internal/event"
	"github.com/easyt1ger/gewerk/internal/task"
)

// ReconcileItem ist eine abweichende Aufgabe.
type ReconcileItem struct {
	Task string `json:"task"`
	// Log ist die Spalte laut Log, File die laut Frontmatter. Bei einer
	// Aufgabe, die das Log nicht kennt, ist Log leer.
	Log  string `json:"log"`
	File string `json:"file"`
	// Outcome: "aufgesogen", "zurückgesetzt", "angelegt" oder — ohne
	// --write — "würde ziehen" / "würde zurücksetzen" / "würde anlegen".
	Outcome string `json:"outcome"`
	Reason  string `json:"reason,omitempty"`
	// Gates nennt, was ein Zug prüfen würde. Ein judge-Gate startet einen
	// Richterlauf und kostet; das soll vor --write sichtbar sein.
	Gates []string `json:"gates,omitempty"`
}

// Reconcile gleicht Frontmatter und Log ab.
//
// Ohne write wird nur berichtet. Mit write wird gezogen oder zurückgesetzt.
func (p *Project) Reconcile(write bool, actor Actor) ([]ReconcileItem, error) {
	files, err := taskFiles(p.TasksDir())
	if err != nil {
		return nil, err
	}
	board, err := p.Board()
	if err != nil {
		return nil, err
	}

	var out []ReconcileItem
	for _, path := range files {
		t, err := task.Load(path)
		if err != nil {
			out = append(out, ReconcileItem{Task: filepath.Base(path), Outcome: "unlesbar", Reason: err.Error()})
			continue
		}
		cur, known := board.Task(t.ID)

		// Eine Aufgabe, die nur als Datei existiert: von Hand angelegt.
		// Aufgesogen heißt hier: angelegt, in der Startspalte — Anlegen hat
		// keine Gates. Weicht ihr Frontmatter davon ab, folgt danach der
		// gewöhnliche Abgleich.
		if !known {
			start := p.Config.Board.Start
			it := ReconcileItem{Task: t.ID, File: t.State, Outcome: "würde anlegen",
				Reason: fmt.Sprintf("nur als Datei vorhanden; wird in %q angelegt", start)}
			if !write {
				out = append(out, it)
				continue
			}
			if _, err := p.Events.Append(event.TypeTaskCreated, map[string]any{
				"title": t.Title, "state": start, "actor": actor.Name, "source": event.SourceManualEdit,
			}, relFor(t.ID, actor)); err != nil {
				return out, err
			}
			it.Outcome = "angelegt"
			out = append(out, it)
			if t.State == start {
				continue
			}
			cur = nil
			if b, err := p.Board(); err == nil {
				cur, _ = b.Task(t.ID)
			}
			if cur == nil {
				continue
			}
		}

		if t.State == cur.State {
			continue
		}
		out = append(out, p.reconcileOne(t, cur.State, write, actor))
	}
	return out, nil
}

func (p *Project) reconcileOne(t *task.Task, logState string, write bool, actor Actor) ReconcileItem {
	it := ReconcileItem{Task: t.ID, Log: logState, File: t.State}
	want := t.State

	// Was ein Zug prüfen würde — oder warum es keinen gibt.
	var reason string
	tr, ok := p.Config.Transition(logState, want)
	switch {
	case !p.Config.HasState(want):
		reason = fmt.Sprintf("%q ist keine Spalte dieses Boards", want)
	case !ok:
		reason = fmt.Sprintf("kein Übergang von %q nach %q", logState, want)
	default:
		for _, g := range tr.Gates {
			label := g.ID()
			if g.Type == config.GateTypeJudge {
				label += " (startet einen Richterlauf)"
			}
			it.Gates = append(it.Gates, label)
		}
	}

	if !write {
		if reason != "" {
			it.Outcome, it.Reason = "würde zurücksetzen", reason
		} else {
			it.Outcome = "würde ziehen"
		}
		return it
	}

	if reason == "" {
		_, err := p.move(t.ID, want, "aus dem Frontmatter übernommen", actor, event.SourceManualEdit)
		if err == nil {
			it.Outcome = "aufgesogen"
			return it
		}
		reason = err.Error()
	} else {
		// Ohne Zug schreibt prepare die Abweichung nicht; hier geschieht es,
		// damit sie in der Kennzahl aus §6 mitzählt.
		if _, err := p.Events.Append(event.TypeDriftDetected, map[string]any{
			"cached": want, "actual": logState, "actor": actor.Name,
			"source": event.SourceManualEdit, "reason": reason,
		}, relFor(t.ID, actor)); err != nil {
			fmt.Fprintf(os.Stderr, "warnung: abweichung nicht protokolliert: %v\n", err)
		}
	}

	// Das Log gilt: das Frontmatter folgt ihm wieder.
	t.State = logState
	if err := t.Save(); err != nil {
		it.Outcome, it.Reason = "abweichend", "zurücksetzen gescheitert: "+err.Error()
		return it
	}
	it.Outcome, it.Reason = "zurückgesetzt", reason
	return it
}

func taskFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(out)
	return out, nil
}
