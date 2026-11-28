package gate

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/meander-ai/gewerk/internal/config"
)

// Verdict ist das Urteil einer Perspektive.
type Verdict struct {
	Role     string `json:"role"`
	Present  bool   `json:"present"`
	Rejected bool   `json:"rejected"`
	Path     string `json:"path"`
}

// runQuorum fasst die Ergebnisse mehrerer Perspektiven zusammen.
//
// HANDOVER.md §4.3 beschreibt den Typ als "aggregiert vorhandene
// Ergebnisdateien mehrerer Perspektiven", §4.9 die Arbeitsweise:
//
//	Mehrere Perspektiven lesen denselben Stand, jede schreibt
//	tasks/<id>/review.<perspektive>.md. Datei-Existenz ist der
//	Koordinationsmechanismus, keine Sperren nötig.
//
// Genau das steht hier: es wird nichts gesperrt und nichts abgestimmt, es wird
// nachgesehen, welche Dateien da sind.
func runQuorum(g config.Gate, tr config.Transition, req Request) (Result, error) {
	res := Result{Gate: g.ID()}
	dir := artifactDir(req)
	if dir == "" {
		return Result{}, fmt.Errorf("gate %q: kein Artefaktverzeichnis in der Eingabe", g.ID())
	}

	verdicts := Tally(g, tr, req.Workspace, dir)
	have, rejected := 0, []string{}
	var missing []string
	for _, v := range verdicts {
		if !v.Present {
			missing = append(missing, v.Role)
			continue
		}
		have++
		if v.Rejected {
			rejected = append(rejected, v.Role)
		}
	}

	// Eine Ablehnung hält auf, auch wenn die Zahl erreicht wäre. §4.1 zeigt
	// beides nebeneinander: `require: "all", blockOn: "any_reject"`.
	if g.BlockOn == config.BlockOnAnyReject && len(rejected) > 0 {
		sort.Strings(rejected)
		res.Reason = fmt.Sprintf("abgelehnt von: %s", strings.Join(rejected, ", "))
		res.Evidence = []any{evidenceOf(verdicts)}
		return res, nil
	}

	need := g.Needed(len(tr.Fanout))
	if have < need {
		sort.Strings(missing)
		res.Reason = fmt.Sprintf("%d von %d Ergebnissen da; es fehlen: %s",
			have, need, strings.Join(missing, ", "))
		res.Evidence = []any{evidenceOf(verdicts)}
		return res, nil
	}

	res.Pass = true
	res.Reason = fmt.Sprintf("%d von %d Ergebnissen, keine Ablehnung", have, need)
	return res, nil
}

// Tally sieht nach, welche Perspektiven geliefert haben und wie sie urteilen.
//
// Auch außerhalb des Gates gebraucht: die Teilzustände einer Spalte ("2 von
// 3") stehen in derselben Auskunft.
func Tally(g config.Gate, tr config.Transition, workspace, artifactDir string) []Verdict {
	out := make([]Verdict, 0, len(tr.Fanout))
	for _, role := range tr.Fanout {
		rel := filepath.Join(artifactDir, g.ArtifactFor(role))
		v := Verdict{Role: role, Path: filepath.ToSlash(rel)}
		raw, err := os.ReadFile(filepath.Join(workspace, rel))
		if err == nil && strings.TrimSpace(string(raw)) != "" {
			v.Present = true
			if g.Reject != "" {
				v.Rejected = strings.Contains(string(raw), g.Reject)
			}
		}
		out = append(out, v)
	}
	return out
}

// Progress sagt, wie viele Perspektiven geliefert haben.
func Progress(vs []Verdict) (have, total int) {
	for _, v := range vs {
		total++
		if v.Present {
			have++
		}
	}
	return have, total
}

func evidenceOf(vs []Verdict) string {
	var b strings.Builder
	for _, v := range vs {
		mark := "fehlt"
		switch {
		case v.Present && v.Rejected:
			mark = "abgelehnt"
		case v.Present:
			mark = "angenommen"
		}
		fmt.Fprintf(&b, "%s: %s (%s)\n", v.Role, mark, v.Path)
	}
	return strings.TrimRight(b.String(), "\n")
}
