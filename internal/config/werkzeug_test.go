package config

import (
	"strings"
	"testing"
)

// kaskadeWerkzeug besetzt jede Ebene mit Werkzeugen — sonst ließe sich nicht
// zeigen, dass jede einzelne verengt.
const kaskadeWerkzeug = `{
  "board": {
    "states": ["backlog", "entwurf", "review", "done"],
    "grant": ["projekt"],
    "tools": ["lesen", "schreiben", "bauen"]
  },
  "transitions": [
    {"from": "backlog", "to": "entwurf"},
    {"from": "entwurf", "to": "review"},
    {"from": "review", "to": "done"}
  ],
  "scopes": {
    "projekt": {"read": ["src/**"], "write": ["src/**"]}
  },
  "toolsets": {
    "lesen":     {"tools": ["read", "grep"]},
    "schreiben": {"tools": ["edit", "write"]},
    "bauen":     {"tools": ["bash"], "bash": ["go test *", "go build *"]},
    "testen":    {"tools": ["bash"], "bash": ["go test *"]}
  },
  "states": {
    "review": {"readonly": true, "tools": ["lesen"]}
  },
  "gewerke": {
    "redaktion": {"roles": ["lektor"], "states": ["entwurf", "review"],
                  "tools": ["lesen", "schreiben", "testen"]}
  },
  "roles": {
    "lektor": {"grant": ["projekt"], "commands": ["next"],
               "tools": ["lesen", "schreiben", "bauen"]},
    "stumm":  {"grant": ["projekt"], "commands": ["next"]}
  }
}`

func werkzeuge(t *testing.T, c *Config, s Subject) ToolAccess {
	t.Helper()
	ta, err := c.Tools(s)
	if err != nil {
		t.Fatal(err)
	}
	return ta
}

// TestRolleOhneToolsHatKeine: der Standard ist Ablehnung. Eine Rolle, die
// nichts nennt, bekommt nichts — nicht alles.
func TestRolleOhneToolsHatKeine(t *testing.T) {
	c := laden(t, kaskadeWerkzeug)
	ta := werkzeuge(t, c, Subject{Role: "stumm", State: "entwurf"})
	if len(ta.Names) != 0 {
		t.Errorf("eine Rolle ohne tools hat %v", ta.Names)
	}
	// Und sie erbt auch keine Kommandomuster von den Ebenen darüber: das
	// Board nennt `bauen`, aber gewähren tut nur die Rolle.
	if _, ok := BashAllowed(ta.Bash, "go test ./..."); ok {
		t.Errorf("eine Rolle ohne tools erbt Kommandomuster: %v", ta.Bash)
	}
}

// TestJedeEbeneVerengtWerkzeuge prüft Gewerk und Spalte einzeln.
func TestJedeEbeneVerengtWerkzeuge(t *testing.T) {
	c := laden(t, kaskadeWerkzeug)

	// Das Gewerk lässt statt `bauen` nur `testen` zu: `bash` bleibt, aber der
	// Term verengt sich.
	ta := werkzeuge(t, c, Subject{Role: "lektor", State: "entwurf"})
	if !ta.Has("bash") || !ta.Has("edit") {
		t.Errorf("in entwurf fehlt etwas: %v", ta.Names)
	}
	if _, ok := BashAllowed(ta.Bash, "go build ./..."); ok {
		t.Error("das Gewerk hat `go build` nicht weggenommen")
	}
	if _, ok := BashAllowed(ta.Bash, "go test ./..."); !ok {
		t.Error("`go test` steht in beiden Termen und ist trotzdem verboten")
	}

	// Die Spalte lässt nur `lesen`.
	ta = werkzeuge(t, c, Subject{Role: "lektor", State: "review"})
	if ta.Has("edit") || ta.Has("bash") {
		t.Errorf("die Spalte review hat nicht verengt: %v", ta.Names)
	}
	if !ta.Has("read") {
		t.Errorf("lesen fehlt in review: %v", ta.Names)
	}
	if !strings.Contains(ta.Eng["edit"], "review") {
		t.Errorf("die verengende Ebene wird nicht genannt: %q", ta.Eng["edit"])
	}
}

// TestUnzustaendigesGewerkVerengtNicht: `redaktion` gilt in entwurf und
// review, nicht in backlog. Eine Ebene, die nicht zuständig ist, darf nicht
// mitreden — sonst hinge das Recht an der Existenz eines Gewerks statt an
// seiner Zuständigkeit.
func TestUnzustaendigesGewerkVerengtNicht(t *testing.T) {
	c := laden(t, kaskadeWerkzeug)
	ta := werkzeuge(t, c, Subject{Role: "lektor", State: "backlog"})
	if _, ok := BashAllowed(ta.Bash, "go build ./..."); !ok {
		t.Error("ein in backlog unzuständiges Gewerk hat verengt")
	}
}

// TestAufgabeHoltNichtsZurueck ist Invariante 5 auf der Werkzeugachse: die
// unterste Ebene kann so viel nennen, wie sie will.
func TestAufgabeHoltNichtsZurueck(t *testing.T) {
	c := laden(t, kaskadeWerkzeug)
	ta := werkzeuge(t, c, Subject{Role: "lektor", State: "review",
		TaskTools: []string{"lesen", "schreiben", "bauen"}})
	if ta.Has("edit") || ta.Has("bash") {
		t.Errorf("die Aufgabe hat zurückgeholt, was review wegnahm: %v", ta.Names)
	}
	// Und sie verengt sehr wohl, wenn sie weniger nennt.
	ta = werkzeuge(t, c, Subject{Role: "lektor", State: "entwurf",
		TaskTools: []string{"lesen"}})
	if ta.Has("edit") {
		t.Errorf("die Aufgabe hat nicht verengt: %v", ta.Names)
	}
}

// TestUnbekanntesToolsetFaelltAuf: ein Tippfehler in `tools` verengte sonst
// still auf nichts — oder, schlimmer, würde übersehen.
func TestUnbekanntesToolsetFaelltAuf(t *testing.T) {
	_, err := Load(write(t, strings.Replace(kaskadeWerkzeug,
		`"tools": ["lesen"]`, `"tools": ["lessen"]`, 1)))
	if err == nil {
		t.Fatal("ein unbekanntes Toolset wurde angenommen")
	}
	if !strings.Contains(err.Error(), "lessen") {
		t.Errorf("die Meldung nennt den Tippfehler nicht: %v", err)
	}
}
