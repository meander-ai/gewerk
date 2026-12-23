package adr

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var (
	// ErrExists bedeutet, dass eine Kennung oder Dateiname schon vergeben ist.
	ErrExists = errors.New("ADR existiert bereits")
	// ErrAlreadyReplaced verhindert eine zweite, mehrdeutige Ersatzkette.
	ErrAlreadyReplaced = errors.New("ADR ist bereits ersetzt")
	// ErrInvalid bezeichnet eine ungültige Eingabe oder ein ungültiges Dateiformat.
	ErrInvalid = errors.New("ungültige ADR")
)

// CreateInput beschreibt eine neue ADR. Leere Werte für ID, Status und Datum
// werden aus der nächsten freien Kennung beziehungsweise der übergebenen Uhr
// abgeleitet.
type CreateInput struct {
	ID      string
	Title   string
	Status  string
	Date    string
	Body    string
	Follows []string
}

// EditInput unterscheidet fehlende Angaben von einem ausdrücklich leeren Text.
// Title, Status, Date und Body werden nur gesetzt, wenn der jeweilige Pointer
// nicht nil ist. Append legt einen datierten Nachtrag als eigenen Abschnitt an.
type EditInput struct {
	Title  *string
	Status *string
	Date   *string
	Body   *string
	Append string
}

// Create legt eine neue ADR-Datei an. Die Sperre verhindert zwei parallele
// Vergaberunden mit derselben Kennung.
func Create(start string, in CreateInput, now time.Time) (*Document, error) {
	if now.IsZero() {
		now = time.Now()
	}
	title, status, date, err := newFields(in, now)
	if err != nil {
		return nil, err
	}
	root, dir, docs, unlock, err := beginWrite(start, true)
	if err != nil {
		return nil, err
	}
	defer unlock()

	id, err := newID(in.ID, docs)
	if err != nil {
		return nil, err
	}
	follows, err := resolveFollows(docs, in.Follows, id)
	if err != nil {
		return nil, err
	}
	filename := fileName(id, title)
	path := filepath.Join(dir, filename)
	if err := ensureNewPath(path); err != nil {
		return nil, err
	}
	if err := writeAtomic(path, buildSource(id, title, status, date, in.Body, follows, nil)); err != nil {
		return nil, err
	}
	return reloadDocument(root, id)
}

// Edit ändert Titel, Metadaten oder Rumpf einer vorhandenen ADR. Der Dateiname
// und damit die Kennung bleiben unverändert. Append ergänzt einen Nachtrag,
// ohne den bisherigen Text zu ersetzen.
func Edit(start, ref string, in EditInput, now time.Time) (*Document, error) {
	if now.IsZero() {
		now = time.Now()
	}
	root, dir, docs, unlock, err := beginWrite(start, false)
	if err != nil {
		return nil, err
	}
	defer unlock()

	doc, err := Find(docs, ref)
	if err != nil {
		return nil, err
	}
	if in.Title == nil && in.Status == nil && in.Date == nil && in.Body == nil && strings.TrimSpace(in.Append) == "" {
		return nil, invalidf("keine Änderung angegeben")
	}
	var title, status, date *string
	if in.Title != nil {
		value, err := lineValue(*in.Title, "Titel", true)
		if err != nil {
			return nil, err
		}
		title = &value
	}
	if in.Status != nil {
		value, err := lineValue(*in.Status, "Status", true)
		if err != nil {
			return nil, err
		}
		status = &value
	}
	if in.Date != nil {
		value := strings.TrimSpace(*in.Date)
		if value != "" {
			if _, err := time.Parse("2006-01-02", value); err != nil {
				return nil, invalidf("Datum %q ist nicht im Format YYYY-MM-DD", value)
			}
		}
		date = &value
	}
	source := patchSource(doc, title, status, date, in.Body, in.Append, now)
	if err := writeAtomic(filepath.Join(dir, doc.Filename), source); err != nil {
		return nil, err
	}
	return reloadDocument(root, doc.ID)
}

// Replace legt eine neue ADR an und markiert die bisherige als ersetzt. Die
// neue Datei verweist mit „Ersetzt“ auf die alte; die alte verweist mit
// „Ersetzt durch“ zurück. Die alte Datei und ihre Git-Historie bleiben erhalten.
func Replace(start, ref string, in CreateInput, now time.Time) (replacement, previous *Document, err error) {
	if now.IsZero() {
		now = time.Now()
	}
	root, dir, docs, unlock, err := beginWrite(start, false)
	if err != nil {
		return nil, nil, err
	}
	defer unlock()

	old, err := Find(docs, ref)
	if err != nil {
		return nil, nil, err
	}
	if old.IsReplaced() {
		return nil, nil, fmt.Errorf("%w: %s", ErrAlreadyReplaced, old.ID)
	}
	newID, err := newID(in.ID, docs)
	if err != nil {
		return nil, nil, err
	}
	if newID == old.ID {
		return nil, nil, invalidf("Ersatz und bisherige ADR dürfen nicht dieselbe Kennung tragen")
	}
	title, status, date, err := newFields(in, now)
	if err != nil {
		return nil, nil, err
	}
	follows, err := resolveFollows(docs, in.Follows, newID)
	if err != nil {
		return nil, nil, err
	}
	filename := fileName(newID, title)
	newPath := filepath.Join(dir, filename)
	if err := ensureNewPath(newPath); err != nil {
		return nil, nil, err
	}
	newDoc := &Document{ID: newID, Filename: filename, Title: title}
	newSource := buildSource(newID, title, status, date, in.Body, follows, []*Document{old})
	oldStatus := "ersetzt"
	oldSource := patchSource(old, nil, &oldStatus, nil, nil, "", now)
	oldSource = setMetadataInSource(oldSource, "Ersetzt durch", adrMarkdownLink(newDoc))

	// Zuerst die neue Datei: Schlägt das Schreiben der alten Datei fehl, kann
	// die neue einfach entfernt werden, ohne die bisherige ADR zu verlieren.
	if err := writeAtomic(newPath, newSource); err != nil {
		return nil, nil, err
	}
	if err := writeAtomic(filepath.Join(dir, old.Filename), oldSource); err != nil {
		_ = os.Remove(newPath)
		return nil, nil, err
	}
	replacement, err = reloadDocument(root, newID)
	if err != nil {
		return nil, nil, err
	}
	previous, err = reloadDocument(root, old.ID)
	if err != nil {
		return nil, nil, err
	}
	return replacement, previous, nil
}

func beginWrite(start string, create bool) (string, string, []*Document, func(), error) {
	if start == "" {
		start = "."
	}
	absolute, err := filepath.Abs(start)
	if err != nil {
		return "", "", nil, nil, err
	}
	if st, statErr := os.Stat(absolute); statErr == nil && !st.IsDir() {
		absolute = filepath.Dir(absolute)
	}
	root, dir, err := findDir(absolute)
	if err != nil {
		return "", "", nil, nil, err
	}
	if dir == "" {
		if !create {
			return "", "", nil, nil, fmt.Errorf("%w: docs/adr fehlt", ErrNotFound)
		}
		root = absolute
		dir = filepath.Join(root, "docs", "adr")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", "", nil, nil, err
		}
	}
	// Die Sperre gehört nicht in den Arbeitsbaum. Der Hash sorgt dafür, dass
	// derselbe ADR-Verzeichnis immer dieselbe Sperre verwendet, ohne eine
	// Lock-Datei im Repository zu hinterlassen.
	sum := sha256.Sum256([]byte(dir))
	lockPath := filepath.Join(os.TempDir(), fmt.Sprintf("gewerk-adr-%x.lock", sum))
	lock, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return "", "", nil, nil, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		lock.Close()
		return "", "", nil, nil, err
	}
	unlock := func() {
		_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
		_ = lock.Close()
	}
	docs, err := Load(root)
	if err != nil {
		unlock()
		return "", "", nil, nil, err
	}
	return root, dir, docs, unlock, nil
}

func newID(value string, docs []*Document) (string, error) {
	value = strings.TrimSpace(value)
	if parts := strings.Fields(value); len(parts) == 2 && strings.EqualFold(parts[0], "ADR") {
		value = parts[1]
	}
	if value == "" {
		high := 0
		for _, doc := range docs {
			if n, err := strconv.Atoi(doc.ID); err == nil && n > high {
				high = n
			}
		}
		if high >= 9999 {
			return "", invalidf("keine freie vierstellige ADR-Kennung")
		}
		return fmt.Sprintf("%04d", high+1), nil
	}
	if !numericLabel.MatchString(value) {
		return "", invalidf("Kennung %q ist keine Zahl", value)
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > 9999 {
		return "", invalidf("Kennung %q liegt außerhalb 0001 bis 9999", value)
	}
	id := fmt.Sprintf("%04d", n)
	for _, doc := range docs {
		if doc.ID == id {
			return "", fmt.Errorf("%w: %s", ErrExists, id)
		}
	}
	return id, nil
}

func newFields(in CreateInput, now time.Time) (title, status, date string, err error) {
	title, err = lineValue(in.Title, "Titel", true)
	if err != nil {
		return "", "", "", err
	}
	status = strings.TrimSpace(in.Status)
	if status == "" {
		status = "vorgeschlagen"
	} else {
		status, err = lineValue(status, "Status", true)
		if err != nil {
			return "", "", "", err
		}
	}
	date = strings.TrimSpace(in.Date)
	if date == "" {
		date = now.Format("2006-01-02")
	} else if _, err := time.Parse("2006-01-02", date); err != nil {
		return "", "", "", invalidf("Datum %q ist nicht im Format YYYY-MM-DD", date)
	}
	return title, status, date, nil
}

func lineValue(value, label string, required bool) (string, error) {
	value = strings.TrimSpace(value)
	if required && value == "" {
		return "", invalidf("%s darf nicht leer sein", label)
	}
	if strings.ContainsAny(value, "\r\n") {
		return "", invalidf("%s muss in einer Zeile stehen", label)
	}
	return value, nil
}

func resolveFollows(docs []*Document, refs []string, newID string) ([]*Document, error) {
	out := []*Document{}
	seen := map[string]bool{}
	for _, ref := range refs {
		ref = strings.TrimSpace(ref)
		if ref == "" {
			continue
		}
		doc, err := Find(docs, ref)
		if err != nil {
			return nil, invalidf("Folgt aus %q: %v", ref, err)
		}
		if doc.ID == newID {
			return nil, invalidf("eine ADR kann nicht auf sich selbst folgen")
		}
		if !seen[doc.ID] {
			seen[doc.ID] = true
			out = append(out, doc)
		}
	}
	return out, nil
}

func buildSource(id, title, status, date, body string, follows, replaces []*Document) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# ADR %s — %s\n\n", id, title)
	fmt.Fprintf(&b, "- Status: %s\n", status)
	fmt.Fprintf(&b, "- Datum: %s\n", date)
	for _, doc := range follows {
		fmt.Fprintf(&b, "- Folgt aus: %s\n", adrMarkdownLink(doc))
	}
	for _, doc := range replaces {
		fmt.Fprintf(&b, "- Ersetzt: %s\n", adrMarkdownLink(doc))
	}
	b.WriteByte('\n')
	if strings.TrimSpace(body) == "" {
		body = "## Entscheidung\n\n"
	}
	b.WriteString(strings.TrimLeft(body, "\n"))
	if !strings.HasSuffix(b.String(), "\n") {
		b.WriteByte('\n')
	}
	return b.String()
}

func adrMarkdownLink(doc *Document) string {
	return fmt.Sprintf("[ADR %s](%s)", doc.ID, doc.Filename)
}

func patchSource(doc *Document, title, status, date, body *string, appendText string, now time.Time) string {
	lines := strings.Split(doc.Source, "\n")
	if title != nil && len(lines) > 0 {
		lines[0] = fmt.Sprintf("# ADR %s — %s", doc.ID, *title)
	}
	if status != nil {
		lines = setMetadata(lines, "Status", *status)
	}
	if date != nil {
		lines = setMetadata(lines, "Datum", *date)
	}
	currentBody := doc.Body
	if body != nil {
		lines = setBody(lines, *body)
		currentBody = *body
	}
	if strings.TrimSpace(appendText) != "" {
		currentBody = appendBody(currentBody, appendText, now.Format("2006-01-02"))
		lines = setBody(lines, currentBody)
	}
	return joinSource(lines)
}

func setMetadataInSource(source, key, value string) string {
	return joinSource(setMetadata(strings.Split(source, "\n"), key, value))
}

func setMetadata(lines []string, key, value string) []string {
	end := bodyStartIndex(lines)
	for i := 1; i < end; i++ {
		line := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		content := strings.TrimSpace(strings.TrimPrefix(line, "- "))
		candidate, _, ok := strings.Cut(content, ":")
		if ok && strings.EqualFold(strings.TrimSpace(candidate), key) {
			lines[i] = "- " + key + ": " + value
			return lines
		}
	}
	idx := metadataInsertIndex(lines, end)
	return insertLines(lines, idx, "- "+key+": "+value, "")
}

func metadataInsertIndex(lines []string, end int) int {
	idx := 1
	for idx < end {
		line := strings.TrimSpace(lines[idx])
		if line == "" {
			idx++
			continue
		}
		if _, ok := metadataLine(line); ok {
			idx++
			continue
		}
		break
	}
	return idx
}

func insertLines(lines []string, idx int, values ...string) []string {
	lines = append(lines, make([]string, len(values))...)
	copy(lines[idx+len(values):], lines[idx:len(lines)-len(values)])
	copy(lines[idx:], values)
	return lines
}

func setBody(lines []string, body string) []string {
	start := bodyStartIndex(lines)
	out := append([]string{}, lines[:start]...)
	body = strings.TrimLeft(body, "\n")
	if body != "" {
		out = append(out, strings.Split(body, "\n")...)
	}
	return out
}

func appendBody(body, addition, date string) string {
	addition = strings.Trim(addition, "\n")
	heading := "## Nachtrag"
	if date != "" {
		heading += " " + date
	}
	if strings.TrimSpace(body) == "" {
		return heading + "\n\n" + addition + "\n"
	}
	return strings.TrimRight(body, "\n") + "\n\n" + heading + "\n\n" + addition + "\n"
}

func joinSource(lines []string) string {
	out := strings.Join(lines, "\n")
	if !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	return out
}

func reloadDocument(root, id string) (*Document, error) {
	docs, err := Load(root)
	if err != nil {
		return nil, err
	}
	return Find(docs, id)
}

func ensureNewPath(path string) error {
	_, err := os.Stat(path)
	if err == nil {
		return fmt.Errorf("%w: %s", ErrExists, filepath.Base(path))
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func writeAtomic(path, content string) error {
	mode := os.FileMode(0o644)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".adr-write-*")
	if err != nil {
		return err
	}
	name := file.Name()
	defer os.Remove(name)
	if _, err := file.WriteString(content); err != nil {
		file.Close()
		return err
	}
	if err := file.Chmod(mode); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func fileName(id, title string) string {
	slug := slugify(title)
	if slug == "" {
		slug = "adr"
	}
	return id + "-" + slug + ".md"
}

func slugify(title string) string {
	var b strings.Builder
	dash := true
	for _, r := range strings.ToLower(title) {
		token := ""
		switch r {
		case 'ä':
			token = "ae"
		case 'ö':
			token = "oe"
		case 'ü':
			token = "ue"
		case 'ß':
			token = "ss"
		default:
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				token = string(r)
			} else {
				token = "-"
			}
		}
		for _, c := range token {
			if c == '-' {
				dash = true
				continue
			}
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteByte(byte(c))
			dash = false
			if b.Len() >= 80 {
				return strings.Trim(b.String(), "-")
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}
