package config

import "testing"

// TestBashMatcher: die Liste aus dem Plan, Zeile für Zeile.
//
// Die Hälfte der Fälle scheitert nicht am Muster, sondern an den Metazeichen —
// und genau das ist der Punkt: eine Musterprüfung ohne dieses Verbot wäre
// Theater, weil die Shell den Aufruf nachträglich umschreibt.
func TestBashAllowed(t *testing.T) {
	terme := [][]string{{"go test *", "go build *"}}
	faelle := []struct {
		cmd string
		ok  bool
	}{
		{"go test ./...", true},
		{"go test -race ./pkg", true},
		{"go build ./...", true},
		{"go test", true}, // `*` heißt auch: keine weiteren
		{"rm -rf /", false},
		{"go test; rm -rf /", false},
		{"$(echo go) test", false},
		{"g''o test", false},
		{"grep foo *.go", false},
		{"gotest ./...", false},
		{"go test ./... && rm -rf /", false},
		{"go test ./... > /dev/null", false},
		{"go", false}, // Präfix des Musters, kein Treffer
	}
	for _, f := range faelle {
		grund, ok := BashAllowed(terme, f.cmd)
		if ok != f.ok {
			t.Errorf("%q: erlaubt=%v, erwartet %v (%s)", f.cmd, ok, f.ok, grund)
		}
		if !ok && grund == "" {
			t.Errorf("%q: abgelehnt ohne Begründung", f.cmd)
		}
	}
}

// TestSchweigenIstKeinFreibrief: ohne einen einzigen Term ist nichts erlaubt.
// Der umgekehrte Standard wäre bequem und wäre kein Käfig.
func TestSchweigenIstKeinFreibrief(t *testing.T) {
	if _, ok := BashAllowed(nil, "go test ./..."); ok {
		t.Error("ohne Term ist eine Kommandozeile erlaubt")
	}
}

// TestJederTermMussTreffen: die Terme sind eine Konjunktion, ein Term je
// Ebene, die etwas gesagt hat — dieselbe Struktur wie scope.Set.
func TestJederTermMussTreffen(t *testing.T) {
	terme := [][]string{{"go test *", "go build *"}, {"go test *"}}
	if _, ok := BashAllowed(terme, "go test ./..."); !ok {
		t.Error("was in beiden Termen steht, ist verboten")
	}
	if _, ok := BashAllowed(terme, "go build ./..."); ok {
		t.Error("die zweite Ebene hat go build nicht weggenommen")
	}
}

// TestSternNurAmEnde: `*` in der Mitte hätte keine eindeutige Bedeutung —
// wie viele Token überspringt es? Die Validierung weist es ab; der Matcher
// hört an dieser Stelle auf zu prüfen und darf deshalb nicht zu viel erlauben.
func TestSternNurAmEnde(t *testing.T) {
	// Der Matcher lehnt ein solches Muster ab, statt zu raten, wie viele
	// Token der Stern verschluckt. Raten hieße hier: mehr erlauben.
	if BashMatch("go * ./...", "go test ./...") {
		t.Error("ein `*` in der Mitte hat getroffen")
	}
	c := laden(t, kaskadeWerkzeug)
	_, err := c.WithEntry("toolsets", "krumm", `{"tools":["bash"],"bash":["go * ./..."]}`)
	if err == nil {
		t.Fatal("ein Muster mit `*` in der Mitte wurde angenommen")
	}
}
