package registry

import (
	"fmt"
	"strings"

	"github.com/meander-ai/gewerk/internal/event"
	"github.com/meander-ai/gewerk/internal/pricing"
)

// RunSummary ist eine Zeile der Laufliste.
type RunSummary struct {
	Run      string   `json:"run"`
	Task     string   `json:"task"`
	Role     string   `json:"role"`
	State    string   `json:"state"`
	Kind     string   `json:"kind,omitempty"` // "judge" bei Richterläufen
	Gate     string   `json:"gate,omitempty"`
	Started  string   `json:"started"`
	Status   string   `json:"status"` // "ok" | "gescheitert" | "offen"
	Planned  string   `json:"planned,omitempty"`
	Models   []string `json:"models"` // benutzte Modelle, eindeutig, in Reihenfolge
	Mismatch bool     `json:"mismatch"`
}

// RunListView ist die Antwort von run.list.
type RunListView struct {
	Runs []RunSummary `json:"runs"` // jüngster zuerst, nie nil
}

// runList faltet das Log zu einer Zeile je Lauf. Nur das Log wird gelesen,
// keine Laufdateien — die Liste soll auch bei vielen Läufen billig bleiben.
func runList(c *Ctx, a Args) (*RunListView, error) {
	evs, err := c.Project.Events.All()
	if err != nil {
		return nil, err
	}
	// Eine fehlende Preistabelle ist kein Fehler (Load liefert nil); die
	// Liste braucht von callFrom nur Modell und Anbieter, nicht die Kosten.
	table, err := pricing.Load(c.Project.Root)
	if err != nil {
		return nil, err
	}
	var rows []*RunSummary
	idx := map[string]*RunSummary{}
	calls := map[string][]RunCall{}
	for _, e := range evs {
		run := runOf(e)
		if run == "" {
			continue
		}
		switch e.Type {
		case event.TypeRunStarted:
			if _, dup := idx[run]; dup {
				continue
			}
			r := &RunSummary{Run: run, Task: taskOf(e), Role: attrStr(e, "role"), State: attrStr(e, "state"),
				Kind: attrStr(e, "kind"), Gate: attrStr(e, "gate"), Started: e.Time,
				Status: "offen", Planned: attrStr(e, "model_planned"), Models: []string{}}
			idx[run] = r
			rows = append(rows, r)
		case event.TypeRunFinished:
			if r := idx[run]; r != nil {
				if ok, _ := e.Attrs["ok"].(bool); ok {
					r.Status = "ok"
				} else {
					r.Status = "gescheitert"
				}
			}
		case event.TypeLLMRequest:
			calls[run] = append(calls[run], callFrom(e, table))
		}
	}

	out := []RunSummary{}
	for i := len(rows) - 1; i >= 0; i-- {
		r := rows[i]
		if t := a.Str("task"); t != "" && r.Task != t {
			continue
		}
		if ro := a.Str("role"); ro != "" && r.Role != ro {
			continue
		}
		if a.Flag("failed") && r.Status != "gescheitert" {
			continue
		}
		seen := map[string]bool{}
		for _, call := range calls[r.Run] {
			if !seen[call.Model] {
				seen[call.Model] = true
				r.Models = append(r.Models, call.Model)
			}
			if r.Planned != "" && !call.matchesModel(r.Planned) {
				r.Mismatch = true
			}
		}
		out = append(out, *r)
	}
	return &RunListView{Runs: out}, nil
}

func runListHuman(v any) string {
	l := v.(*RunListView)
	if len(l.Runs) == 0 {
		return "keine Läufe\n"
	}
	var b strings.Builder
	for _, r := range l.Runs {
		art := ""
		if r.Kind == "judge" {
			art = "  Richter · " + r.Gate
		}
		fmt.Fprintf(&b, "%s  %-12s task %s  %s  %s%s  %s\n", r.Started, r.Run, r.Task, r.Role, r.Status, art,
			strings.Join(r.Models, ", "))
	}
	return b.String()
}
