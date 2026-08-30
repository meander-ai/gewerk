package task

import "strings"

// Section ist ein Abschnitt der Prosa.
//
// §4.8: die Task-Datei wächst abschnittsweise über die Lebenszeit der Aufgabe.
// Ein Abschnitt beginnt mit `## `; mehr Format gibt es nicht, und mehr braucht
// es nicht — die Datei soll auch ohne dieses Programm lesbar bleiben.
type Section struct {
	Name string `json:"name"`
	Body string `json:"body"`
}

// Sections zerlegt einen Rumpf in seine Abschnitte.
func Sections(body string) []Section {
	var out []Section
	var cur *Section
	var buf []string
	flush := func() {
		if cur != nil {
			cur.Body = strings.Join(buf, "\n")
			out = append(out, *cur)
		}
		buf = nil
	}
	for _, line := range strings.Split(body, "\n") {
		if name, ok := strings.CutPrefix(line, "## "); ok {
			flush()
			s := Section{Name: strings.TrimSpace(name)}
			cur = &s
			continue
		}
		if cur != nil {
			buf = append(buf, line)
		}
	}
	flush()
	return out
}

// SetSection ersetzt den Rumpf eines Abschnitts oder legt ihn an.
//
// Ersetzt werden nur die Zeilen dieses Abschnitts. Die Datei neu zu setzen
// wäre einfacher, änderte aber jedes Mal auch das, wonach niemand gefragt hat
// — dieselbe Überlegung wie beim Schreiben der Config (ADR 0015). Eine
// Task-Datei ist eine Datei im Repo, die Menschen im Editor öffnen.
func (t *Task) SetSection(name, body string) {
	name = strings.TrimSpace(name)
	body = strings.Trim(body, "\n")

	lines := strings.Split(t.Body, "\n")
	start, end := -1, len(lines)
	for i, l := range lines {
		n, ok := strings.CutPrefix(l, "## ")
		if !ok {
			continue
		}
		if start >= 0 {
			end = i
			break
		}
		if strings.EqualFold(strings.TrimSpace(n), name) {
			start = i
		}
	}

	if start < 0 {
		// Neu, also ans Ende — §4.8 lässt die Datei wachsen, und wo ein
		// Abschnitt zum ersten Mal auftaucht, ist keine Aussage über ihn.
		tail := "## " + name + "\n"
		if body != "" {
			tail += "\n" + body + "\n"
		} else {
			tail += "\n"
		}
		// Eine Leerzeile vor der Überschrift: so stehen die Abschnitte
		// untereinander, die schon da sind, und so liest Markdown sie auch.
		if t.Body != "" {
			t.Body = strings.TrimRight(t.Body, "\n") + "\n\n"
		}
		t.Body += tail
		return
	}

	repl := []string{""}
	if body != "" {
		repl = append(repl, strings.Split(body, "\n")...)
		repl = append(repl, "")
	}
	out := make([]string, 0, len(lines)+len(repl))
	out = append(out, lines[:start+1]...)
	out = append(out, repl...)
	out = append(out, lines[end:]...)
	t.Body = strings.Join(out, "\n")
}

// Section liest einen Abschnitt. Der zweite Rückgabewert unterscheidet einen
// leeren Abschnitt von einem, den es nicht gibt — §4.8 lässt beides zu, und
// der Prompt weist sie verschieden aus.
func (t *Task) Section(name string) (string, bool) {
	for _, s := range Sections(t.Body) {
		if strings.EqualFold(s.Name, name) {
			return strings.Trim(s.Body, "\n"), true
		}
	}
	return "", false
}
