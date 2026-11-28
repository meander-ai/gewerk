package scaffold

import (
	"fmt"
	"strings"
)

// Diff zeigt zeilenweise, was aus alt neu wird — im Format von `diff -u`,
// mit drei Zeilen Umgebung.
//
// Eigenes statt einer Abhängigkeit: die Dateien sind ein paar hundert Zeilen,
// und eine LCS-Tabelle darüber ist schneller geschrieben als geprüft, ob eine
// Bibliothek dieselben Hunks erzeugt. Leer heißt: gleich.
func Diff(alt, neu, nameAlt, nameNeu string) string {
	a, b := zeilen(alt), zeilen(neu)
	ops := lcsOps(a, b)

	const umgebung = 3
	var out strings.Builder
	for i := 0; i < len(ops); {
		// Nächste Änderung suchen.
		for i < len(ops) && ops[i].art == ' ' {
			i++
		}
		if i == len(ops) {
			break
		}
		start := max(0, i-umgebung)
		// Den Hunk ausdehnen, solange Änderungen dichter als 2×Umgebung liegen.
		ende := i
		for j := i; j < len(ops); j++ {
			if ops[j].art != ' ' {
				ende = j
			} else if j-ende > 2*umgebung {
				break
			}
		}
		ende = min(len(ops)-1, ende+umgebung)

		aStart, bStart, aLen, bLen := ops[start].ai, ops[start].bi, 0, 0
		var hunk strings.Builder
		for _, op := range ops[start : ende+1] {
			switch op.art {
			case ' ':
				aLen++
				bLen++
				hunk.WriteString(" " + a[op.ai] + "\n")
			case '-':
				aLen++
				hunk.WriteString("-" + a[op.ai] + "\n")
			case '+':
				bLen++
				hunk.WriteString("+" + b[op.bi] + "\n")
			}
		}
		if out.Len() == 0 {
			fmt.Fprintf(&out, "--- %s\n+++ %s\n", nameAlt, nameNeu)
		}
		fmt.Fprintf(&out, "@@ -%d,%d +%d,%d @@\n", aStart+1, aLen, bStart+1, bLen)
		out.WriteString(hunk.String())
		i = ende + 1
	}
	return out.String()
}

type diffOp struct {
	art    byte // ' ', '-', '+'
	ai, bi int  // Position in a bzw. b (für '+' zeigt ai auf die Einfügestelle)
}

func lcsOps(a, b []string) []diffOp {
	n, m := len(a), len(b)
	// l[i][j] = Länge der LCS von a[i:] und b[j:].
	l := make([][]int, n+1)
	for i := range l {
		l[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				l[i][j] = l[i+1][j+1] + 1
			} else {
				l[i][j] = max(l[i+1][j], l[i][j+1])
			}
		}
	}
	var ops []diffOp
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			ops = append(ops, diffOp{' ', i, j})
			i++
			j++
		case l[i+1][j] >= l[i][j+1]:
			ops = append(ops, diffOp{'-', i, j})
			i++
		default:
			ops = append(ops, diffOp{'+', i, j})
			j++
		}
	}
	for ; i < n; i++ {
		ops = append(ops, diffOp{'-', i, j})
	}
	for ; j < m; j++ {
		ops = append(ops, diffOp{'+', i, j})
	}
	return ops
}

func zeilen(s string) []string {
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}
