package registry

import (
	"fmt"
	"strings"

	"github.com/easyt1ger/gewerk/internal/engine"
)

// ReconcileView ist die Antwort von `reconcile`.
type ReconcileView struct {
	Items []engine.ReconcileItem `json:"items"`
	Write bool                   `json:"write"`
}

func doReconcile(c *Ctx, a Args) (any, error) {
	items, err := c.Project.Reconcile(a.Flag("write"), c.Actor)
	if err != nil {
		return nil, err
	}
	return &ReconcileView{Items: items, Write: a.Flag("write")}, nil
}

func reconcileHuman(val any) string {
	v := val.(*ReconcileView)
	if len(v.Items) == 0 {
		return "Frontmatter und Log stimmen überein.\n"
	}
	var b strings.Builder
	offen := false
	for _, it := range v.Items {
		von := it.Log
		if von == "" {
			von = "—"
		}
		fmt.Fprintf(&b, "%-6s log %-10s datei %-10s %s\n", it.Task, von, it.File, it.Outcome)
		if len(it.Gates) > 0 {
			fmt.Fprintf(&b, "       gates: %s\n", strings.Join(it.Gates, ", "))
		}
		if it.Reason != "" {
			fmt.Fprintf(&b, "       %s\n", it.Reason)
		}
		if strings.HasPrefix(it.Outcome, "würde") {
			offen = true
		}
	}
	if offen {
		b.WriteString("\n`gewerk reconcile --write` zieht durch die Gates oder setzt das Frontmatter auf den Log-Stand zurück.\n")
	}
	return b.String()
}
