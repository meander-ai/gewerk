//go:build sqlite

// SQLite-Ausgabe. Nur in Binaries, die mit `-tags sqlite` gebaut sind.
//
// Der Treiber (modernc.org/sqlite, reines Go) verdoppelt die Größe des
// Binaries. Wer den Export in einem Werkzeug braucht, das SQL spricht, baut
// ihn ein; alle anderen tragen die Last nicht.

package ocel

import (
	"database/sql"
	"fmt"
	"regexp"
	"sort"
	"strings"

	_ "modernc.org/sqlite"
)

const sqliteAvailable = true

// Das relationale Schema aus Abschnitt 6 der Spezifikation.
const ddl = `
CREATE TABLE IF NOT EXISTS "event_map_type" (
  "ocel_type"     TEXT PRIMARY KEY,
  "ocel_type_map" TEXT
);
CREATE TABLE IF NOT EXISTS "object_map_type" (
  "ocel_type"     TEXT PRIMARY KEY,
  "ocel_type_map" TEXT
);
CREATE TABLE IF NOT EXISTS "event" (
  "ocel_id"   TEXT PRIMARY KEY,
  "ocel_type" TEXT,
  FOREIGN KEY ("ocel_type") REFERENCES "event_map_type" ("ocel_type")
);
CREATE TABLE IF NOT EXISTS "object" (
  "ocel_id"   TEXT PRIMARY KEY,
  "ocel_type" TEXT,
  FOREIGN KEY ("ocel_type") REFERENCES "object_map_type" ("ocel_type")
);
CREATE TABLE IF NOT EXISTS "event_object" (
  "ocel_event_id"  TEXT,
  "ocel_object_id" TEXT,
  "ocel_qualifier" TEXT,
  PRIMARY KEY ("ocel_event_id", "ocel_object_id", "ocel_qualifier"),
  FOREIGN KEY ("ocel_event_id")  REFERENCES "event"  ("ocel_id"),
  FOREIGN KEY ("ocel_object_id") REFERENCES "object" ("ocel_id")
);
CREATE TABLE IF NOT EXISTS "object_object" (
  "ocel_source_id" TEXT,
  "ocel_target_id" TEXT,
  "ocel_qualifier" TEXT,
  PRIMARY KEY ("ocel_source_id", "ocel_target_id", "ocel_qualifier"),
  FOREIGN KEY ("ocel_source_id") REFERENCES "object" ("ocel_id"),
  FOREIGN KEY ("ocel_target_id") REFERENCES "object" ("ocel_id")
);
`

// sqlTime bringt einen ISO-Zeitstempel in die Schreibweise, die die
// SQLite-Beispiele der Spezifikation zeigen (Leerzeichen statt T, kein Z).
func sqlTime(s string) string {
	return strings.TrimSuffix(strings.Replace(s, "T", " ", 1), "Z")
}

func sqlType(kind string) string {
	switch kind {
	case TypeInteger:
		return "INTEGER"
	case TypeFloat:
		return "REAL"
	case TypeBoolean:
		return "BOOLEAN"
	}
	return "TEXT"
}

var unsafeChars = regexp.MustCompile(`[^A-Za-z0-9_]+`)

// mapNames bildet Typnamen auf Bezeichner ab, die als Tabellennamen taugen.
//
// Die Spezifikation verlangt dafür eine *injektive* Abbildung — zwei
// verschiedene Typen dürfen nicht dieselbe Tabelle bekommen. Kollisionen nach
// dem Säubern werden deshalb durchnummeriert.
func mapNames(types []Type) map[string]string {
	names := make([]string, 0, len(types))
	for _, t := range types {
		names = append(names, t.Name)
	}
	sort.Strings(names)

	out := make(map[string]string, len(names))
	used := map[string]bool{}
	for _, t := range names {
		base := strings.Trim(unsafeChars.ReplaceAllString(t, "_"), "_")
		if base == "" {
			base = "t"
		}
		if base[0] >= '0' && base[0] <= '9' {
			base = "t" + base
		}
		name := base
		for i := 2; used[name]; i++ {
			name = fmt.Sprintf("%s_%d", base, i)
		}
		used[name] = true
		out[t] = name
	}
	return out
}

func quote(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

func writeSQLite(log *Log, path string) error {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return fmt.Errorf("export anlegen: %w", err)
	}
	defer db.Close()

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(ddl); err != nil {
		return fmt.Errorf("schema anlegen: %w", err)
	}

	eventMap := mapNames(log.EventTypes)
	objectMap := mapNames(log.ObjectTypes)

	for _, m := range []struct {
		table string
		types []Type
		names map[string]string
	}{
		{"event_map_type", log.EventTypes, eventMap},
		{"object_map_type", log.ObjectTypes, objectMap},
	} {
		for _, t := range m.types {
			if _, err := tx.Exec(
				fmt.Sprintf(`INSERT INTO %s ("ocel_type","ocel_type_map") VALUES (?,?)`, quote(m.table)),
				t.Name, m.names[t.Name]); err != nil {
				return fmt.Errorf("%s: %w", m.table, err)
			}
		}
	}

	// Je Typ eine eigene Tabelle. Die Spezifikation nennt den Grund: sonst
	// entstünde eine "gigantic sparse table" mit einer Spalte je Attribut
	// aller Typen und leeren Werten überall.
	if err := createTypeTables(tx, "event_", log.EventTypes, eventMap, false); err != nil {
		return err
	}
	if err := createTypeTables(tx, "object_", log.ObjectTypes, objectMap, true); err != nil {
		return err
	}

	byType := map[string]Type{}
	for _, t := range log.EventTypes {
		byType["e:"+t.Name] = t
	}
	for _, t := range log.ObjectTypes {
		byType["o:"+t.Name] = t
	}

	for _, e := range log.Events {
		if _, err := tx.Exec(`INSERT INTO "event" ("ocel_id","ocel_type") VALUES (?,?)`, e.ID, e.Type); err != nil {
			return fmt.Errorf("ereignis %s: %w", e.ID, err)
		}
		vals := map[string]any{}
		for _, a := range e.Attributes {
			vals[a.Name] = a.Value
		}
		if err := insertRow(tx, "event_"+eventMap[e.Type], byType["e:"+e.Type],
			[]string{"ocel_id", "ocel_time"}, []any{e.ID, sqlTime(e.Time)}, vals, false); err != nil {
			return err
		}
		for _, r := range e.Relationships {
			if _, err := tx.Exec(
				`INSERT INTO "event_object" ("ocel_event_id","ocel_object_id","ocel_qualifier") VALUES (?,?,?)`,
				e.ID, r.ObjectID, r.Qualifier); err != nil {
				return fmt.Errorf("beziehung %s->%s: %w", e.ID, r.ObjectID, err)
			}
		}
	}

	for _, o := range log.Objects {
		if _, err := tx.Exec(`INSERT INTO "object" ("ocel_id","ocel_type") VALUES (?,?)`, o.ID, o.Type); err != nil {
			return fmt.Errorf("objekt %s: %w", o.ID, err)
		}
		table := "object_" + objectMap[o.Type]
		typ := byType["o:"+o.Type]

		// Anfangswerte: eine Zeile mit dem Epochenstempel und leerem
		// ocel_changed_field. Spätere Änderungen: je Zeile ein Feld, benannt
		// in ocel_changed_field.
		initial := map[string]any{}
		var changes []ObjAttr
		for _, a := range o.Attributes {
			if a.Time == Epoch {
				initial[a.Name] = a.Value
				continue
			}
			changes = append(changes, a)
		}
		if err := insertRow(tx, table, typ,
			[]string{"ocel_id", "ocel_time", "ocel_changed_field"},
			[]any{o.ID, sqlTime(Epoch), nil}, initial, true); err != nil {
			return err
		}
		for _, c := range changes {
			if err := insertRow(tx, table, typ,
				[]string{"ocel_id", "ocel_time", "ocel_changed_field"},
				[]any{o.ID, sqlTime(c.Time), c.Name},
				map[string]any{c.Name: c.Value}, true); err != nil {
				return err
			}
		}
		for _, r := range o.Relationships {
			if _, err := tx.Exec(
				`INSERT INTO "object_object" ("ocel_source_id","ocel_target_id","ocel_qualifier") VALUES (?,?,?)`,
				o.ID, r.ObjectID, r.Qualifier); err != nil {
				return fmt.Errorf("objektbeziehung %s->%s: %w", o.ID, r.ObjectID, err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("export abschließen: %w", err)
	}
	return nil
}

func createTypeTables(tx *sql.Tx, prefix string, types []Type, names map[string]string, isObject bool) error {
	for _, t := range types {
		var b strings.Builder
		fmt.Fprintf(&b, "CREATE TABLE IF NOT EXISTS %s (\n  %s TEXT,\n  %s TEXT",
			quote(prefix+names[t.Name]), quote("ocel_id"), quote("ocel_time"))
		if isObject {
			b.WriteString(",\n  " + quote("ocel_changed_field") + " TEXT")
		}
		for _, a := range t.Attributes {
			if reserved(a.Name, isObject) {
				continue
			}
			fmt.Fprintf(&b, ",\n  %s %s", quote(a.Name), sqlType(a.Type))
		}
		// Bei Ereignissen ist ocel_id eindeutig; bei Objekten nicht, weil
		// jede Attributänderung eine weitere Zeile ergibt.
		if isObject {
			fmt.Fprintf(&b, ",\n  FOREIGN KEY (%s) REFERENCES %s (%s)", quote("ocel_id"), quote("object"), quote("ocel_id"))
		} else {
			fmt.Fprintf(&b, ",\n  PRIMARY KEY (%s)", quote("ocel_id"))
			fmt.Fprintf(&b, ",\n  FOREIGN KEY (%s) REFERENCES %s (%s)", quote("ocel_id"), quote("event"), quote("ocel_id"))
		}
		b.WriteString("\n)")
		if _, err := tx.Exec(b.String()); err != nil {
			return fmt.Errorf("tabelle %s: %w", prefix+names[t.Name], err)
		}
	}
	return nil
}

// reserved schützt die festen Spalten davor, von einem gleichnamigen Attribut
// überschrieben zu werden.
func reserved(col string, isObject bool) bool {
	if col == "ocel_id" || col == "ocel_time" {
		return true
	}
	return isObject && col == "ocel_changed_field"
}

func insertRow(tx *sql.Tx, table string, typ Type, fixedCols []string, fixedVals []any, attrs map[string]any, isObject bool) error {
	cols := append([]string(nil), fixedCols...)
	vals := append([]any(nil), fixedVals...)
	for _, a := range typ.Attributes {
		if reserved(a.Name, isObject) {
			continue
		}
		v, ok := attrs[a.Name]
		if !ok || v == nil {
			continue
		}
		cols = append(cols, a.Name)
		vals = append(vals, v)
	}
	names := make([]string, len(cols))
	holes := make([]string, len(cols))
	for i, c := range cols {
		names[i] = quote(c)
		holes[i] = "?"
	}
	if _, err := tx.Exec(fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		quote(table), strings.Join(names, ","), strings.Join(holes, ",")), vals...); err != nil {
		return fmt.Errorf("%s: %w", table, err)
	}
	return nil
}
