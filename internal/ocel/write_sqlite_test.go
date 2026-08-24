//go:build sqlite

package ocel

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func export(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ocel.sqlite")
	if _, err := Write(Project(sample()), path, FormatSQLite); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// TestSchemaEntsprichtDerSpezifikation: Abweichungen wären keine Freiheit,
// sondern hießen, dass kein fremdes Werkzeug den Export liest.
func TestSchemaEntsprichtDerSpezifikation(t *testing.T) {
	db := export(t)
	rows, err := db.Query("SELECT name FROM sqlite_master WHERE type='table'")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	have := map[string]bool{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		have[n] = true
	}
	for _, want := range []string{
		"event", "object", "event_map_type", "object_map_type",
		"event_object", "object_object",
		"event_task_moved", "object_task",
	} {
		if !have[want] {
			t.Errorf("Tabelle %q fehlt", want)
		}
	}
}

// TestSpalteZuEinemZeitpunkt ist die Frage aus §4.4, gestellt wie ein fremdes
// Werkzeug sie stellen würde.
func TestSpalteZuEinemZeitpunkt(t *testing.T) {
	db := export(t)
	at := func(ts string) string {
		var s string
		err := db.QueryRow(`SELECT state FROM object_task
			WHERE ocel_id='task-104' AND state IS NOT NULL AND ocel_time <= ?
			ORDER BY ocel_time DESC LIMIT 1`, ts).Scan(&s)
		if err != nil {
			t.Fatalf("%s: %v", ts, err)
		}
		return s
	}
	for ts, want := range map[string]string{
		"2026-08-01 10:30:00.000": "backlog",
		"2026-08-01 11:30:00.000": "ready",
		"2026-08-01 13:00:00.000": "doing",
	} {
		if got := at(ts); got != want {
			t.Errorf("um %s: %q, erwartet %q", ts, got, want)
		}
	}
}

// TestAnfangswerteTragenDieEpoche, wie die Spezifikation es vorschreibt: die
// Zeile mit dem kleinsten möglichen Zeitstempel und leerem
// ocel_changed_field trägt die Anfangswerte.
func TestAnfangswerteTragenDieEpoche(t *testing.T) {
	db := export(t)
	var state, title string
	var changed sql.NullString
	err := db.QueryRow(`SELECT state, title, ocel_changed_field FROM object_task
		WHERE ocel_id='task-104' AND ocel_time='1970-01-01 00:00:00.000'`).Scan(&state, &title, &changed)
	if err != nil {
		t.Fatal(err)
	}
	if state != "backlog" || title != "OAuth" {
		t.Fatalf("Anfangswerte = %q / %q", state, title)
	}
	if changed.Valid {
		t.Fatalf("ocel_changed_field der Anfangszeile = %q, erwartet leer", changed.String)
	}
}

// TestAenderungszeilenNennenDasFeld: jede spätere Zeile ändert genau ein
// Attribut und sagt welches.
func TestAenderungszeilenNennenDasFeld(t *testing.T) {
	db := export(t)
	rows, err := db.Query(`SELECT ocel_changed_field FROM object_task
		WHERE ocel_id='task-104' AND ocel_time != '1970-01-01 00:00:00.000'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var f sql.NullString
		if err := rows.Scan(&f); err != nil {
			t.Fatal(err)
		}
		if !f.Valid || f.String != "state" {
			t.Fatalf("ocel_changed_field = %v, erwartet \"state\"", f)
		}
		n++
	}
	if n != 2 {
		t.Fatalf("%d Änderungszeilen, erwartet 2", n)
	}
}

// TestBeziehungenSindAbfragbar: ein Werkzeug muss über die Qualifier
// verknüpfen können, sonst ist der Export nur eine Liste.
func TestBeziehungenSindAbfragbar(t *testing.T) {
	db := export(t)
	var tokens int
	err := db.QueryRow(`SELECT sum(e.input) FROM event_llm_request e
		JOIN event_object r ON r.ocel_event_id = e.ocel_id
		WHERE r.ocel_qualifier = 'acting_as' AND r.ocel_object_id = 'role-dev'`).Scan(&tokens)
	if err != nil {
		t.Fatal(err)
	}
	if tokens != 1000 {
		t.Fatalf("Token über die Rolle = %d", tokens)
	}
}

func TestTypabbildungIstEingetragen(t *testing.T) {
	db := export(t)
	var mapped string
	if err := db.QueryRow(`SELECT ocel_type_map FROM event_map_type WHERE ocel_type='task_moved'`).Scan(&mapped); err != nil {
		t.Fatal(err)
	}
	if mapped != "task_moved" {
		t.Fatalf("Abbildung = %q", mapped)
	}
}

// TestTabellennamenBleibenEindeutig: die Spezifikation verlangt für mapET und
// mapOT eine *injektive* Abbildung. Zwei Typen, die sich nur in Zeichen
// unterscheiden, die kein Bezeichner tragen darf, dürfen nicht dieselbe
// Tabelle bekommen.
func TestTabellennamenBleibenEindeutig(t *testing.T) {
	got := mapNames([]Type{{Name: "a b"}, {Name: "a-b"}, {Name: "a_b"}})
	seen := map[string]bool{}
	for typ, name := range got {
		if seen[name] {
			t.Fatalf("Typ %q teilt sich den Tabellennamen %q", typ, name)
		}
		seen[name] = true
	}
	if len(seen) != 3 {
		t.Fatalf("%d verschiedene Namen für drei Typen", len(seen))
	}
}

// TestObjektbeziehungenLandenInDerTabelle: object_object leer zu lassen wäre
// spezifikationskonform, aber es gibt hier echte O2O-Daten.
func TestObjektbeziehungenLandenInDerTabelle(t *testing.T) {
	db := export(t)
	var src, tgt, qual string
	if err := db.QueryRow(
		`SELECT ocel_source_id, ocel_target_id, ocel_qualifier FROM object_object`).
		Scan(&src, &tgt, &qual); err != nil {
		t.Fatal(err)
	}
	if src != "run-r1" || tgt != "task-104" || qual != "works_on" {
		t.Fatalf("Beziehung = %s -> %s (%s)", src, tgt, qual)
	}
}
