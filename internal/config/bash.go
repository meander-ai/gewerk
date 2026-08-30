package config

import "strings"

// Metazeichen, die eine Kommandozeile ablehnen.
//
// Ohne dieses Verbot wäre die Musterprüfung Theater: `g”o test` umgeht jedes
// Muster durch Quoting, `$(echo go) test` durch Substitution, `go test; rm -rf /`
// durch Verkettung. Ein Muster ohne Metazeichen-Verbot verspricht eine Grenze,
// die es nicht gibt — und §4.6 verbietet ausdrücklich, Relevanz und echte
// Grenze über denselben Mechanismus laufen zu lassen.
//
// `*` und `?` stehen mit auf der Liste: Shell-Globbing ist auch Expansion, und
// `rm *` ist von `rm datei` nicht mehr zu unterscheiden, sobald die Shell es
// auflöst.
const bashMeta = ";|&$`()<>{}\\\n\r\t*?!#~"

// Anführungszeichen sind gesondert verboten. Sie sind nicht gefährlich, aber
// sie machen die Tokenzerlegung mehrdeutig — und was mehrdeutig ist, lässt sich
// nicht prüfen.
const bashQuotes = "'\""

// BashClean sagt, ob eine Kommandozeile überhaupt prüfbar ist.
//
// Der Rückgabewert nennt das erste beanstandete Zeichen, damit die Ablehnung
// sagen kann, woran es lag.
func BashClean(cmd string) (string, bool) {
	for _, r := range cmd {
		if strings.ContainsRune(bashMeta, r) || strings.ContainsRune(bashQuotes, r) {
			return string(r), false
		}
	}
	return "", true
}

// BashMatch sagt, ob eine Kommandozeile ein Muster trifft.
//
// Muster sind Tokenlisten. Jedes Token muss wörtlich übereinstimmen; ein `*`
// als **letztes** Token heißt "beliebig viele weitere, auch keine". Kein Glob
// im Pfadsinn, keine Teiltreffer.
//
//	"go test *"  trifft  "go test ./..."  und  "go test -race ./pkg"
//	             nicht   "gotest ./..."   und  "go build ./..."
//
// Bewusst nicht über scope.Set: dessen Matcher ist doublestar, und dort
// überquert `*` keinen Schrägstrich — `go test *` träfe `go test ./...` nicht.
func BashMatch(pattern, cmd string) bool {
	p, c := strings.Fields(pattern), strings.Fields(cmd)
	for i, tok := range p {
		if tok == "*" {
			// Nur als letztes Token; sonst wäre die Bedeutung ("wie viele
			// Token überspringt es") nicht mehr eindeutig.
			return i == len(p)-1
		}
		if i >= len(c) || c[i] != tok {
			return false
		}
	}
	return len(c) == len(p)
}

// BashAllowed prüft eine Kommandozeile gegen die Terme der Kaskade.
//
// Ein Term je Ebene, die etwas gesagt hat; die Kommandozeile muss in *jedem*
// Term mindestens ein Muster treffen. Dieselbe Konjunktionsstruktur wie
// scope.Set — nur mit einem Matcher, der zu Kommandozeilen passt.
//
// Keine Terme heißt: keine Ebene hat etwas gesagt. Dann ist auch nichts
// erlaubt — für einen Käfig ist Schweigen kein Freibrief.
func BashAllowed(terme [][]string, cmd string) (string, bool) {
	if zeichen, ok := BashClean(cmd); !ok {
		return "die Kommandozeile enthält " + zeichen + " — erlaubt sind nur einfache Aufrufe ohne Verkettung, Substitution und Globbing", false
	}
	if len(terme) == 0 {
		return "für diese Rolle ist keine Kommandozeile freigegeben", false
	}
	for _, term := range terme {
		if len(term) == 0 {
			return "für diese Rolle ist keine Kommandozeile freigegeben", false
		}
		treffer := false
		for _, muster := range term {
			if BashMatch(muster, cmd) {
				treffer = true
				break
			}
		}
		if !treffer {
			return "kein freigegebenes Muster trifft zu (" + strings.Join(term, ", ") + ")", false
		}
	}
	return "", true
}
