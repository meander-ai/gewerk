// Package adr liest Architecture Decision Records aus docs/adr.
//
// ADRs sind Markdown-Dateien im Repository, kein zweiter Zustand des
// Projekts. Das Package kapselt das Dateiformat und kontrolliertes Schreiben;
// UI und CLI greifen über dieselben Registry-Kommandos darauf zu.
package adr

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// ErrNotFound bedeutet, dass eine angeforderte ADR-Kennung nicht in docs/adr
// steht. Der Aufrufer darf daraus einen eigenen, sprechenden Fehler machen.
var ErrNotFound = errors.New("ADR nicht gefunden")

// Document ist eine ADR-Datei samt den für die Ansicht nötigen Metadaten.
type Document struct {
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	Status     string  `json:"status"`
	Date       string  `json:"date"`
	Path       string  `json:"path"`
	Filename   string  `json:"filename"`
	Source     string  `json:"source"`
	Body       string  `json:"body"`
	Metadata   []Field `json:"metadata"`
	References []Link  `json:"references"`
	Incoming   []Link  `json:"incoming"`

	// Root ist die Wurzel, von der aus Path aufgelöst wird. Sie bleibt für
	// Clients unsichtbar; die Git-Historie braucht sie intern.
	Root string `json:"-"`
}

// IsReplaced sagt, ob diese ADR bereits einen ausdrücklichen Rückverweis auf
// eine Ersatz-ADR hat. Der Status allein reicht nicht: Ein solcher Verweis kann
// durch eine neue Ersatz-ADR repariert werden, statt eine Kette zu blockieren.
func (d *Document) IsReplaced() bool {
	for _, field := range d.Metadata {
		if strings.EqualFold(field.Key, "Ersetzt durch") {
			return true
		}
	}
	return false
}

// Field ist eine Metadatenzeile wie „Status“, „Datum“ oder „Folgt aus“.
type Field struct {
	Key        string `json:"key"`
	Value      string `json:"value"`
	References []Link `json:"references,omitempty"`
}

// Link ist ein Verweis auf eine andere ADR. Bei ausgehenden Verweisen ist ID
// das Ziel, bei eingehenden Verweisen die Quelle. Relation trägt die
// lesbare Bezeichnung aus der Metadatenzeile, etwa „folgt aus“.
type Link struct {
	ID       string `json:"id"`
	Title    string `json:"title,omitempty"`
	Relation string `json:"relation,omitempty"`
	Exists   bool   `json:"exists"`
}

// TimelineEntry ist ein Punkt der chronologischen Übersicht.
type TimelineEntry struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status,omitempty"`
	Date   string `json:"date"`
}

var (
	filenameID   = regexp.MustCompile(`(?i)^([0-9]+)(?:-.*)?\.md$`)
	titleADR     = regexp.MustCompile(`(?i)^#\s+ADR\s+([0-9]+)\s*(?:[—–-]\s*)?(.*)$`)
	number       = regexp.MustCompile(`^([0-9]+)`)
	numericLabel = regexp.MustCompile(`^[0-9]+$`)
	adrText      = regexp.MustCompile(`(?i)\bADR\s+([0-9]+)\b`)
	markdownLink = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
)

// Load liest alle Markdown-ADRs unter docs/adr. Fehlt das Verzeichnis, ist das
// eine leere Sammlung und kein Fehler: Auch ein neu initialisiertes Projekt
// kann die Ansicht öffnen, bevor die ersten Entscheidungen stehen.
func Load(start string) ([]*Document, error) {
	root, dir, err := findDir(start)
	if err != nil {
		return nil, err
	}
	docs := []*Document{}
	if dir == "" {
		return docs, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("ADR-Verzeichnis lesen: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".md") || idFromFilename(entry.Name()) == "" {
			// README und andere Markdown-Dateien sind keine ADR und dürfen die
			// Gesamtansicht nicht blockieren.
			continue
		}
		path := filepath.Join(dir, entry.Name())
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("ADR %s lesen: %w", entry.Name(), err)
		}
		doc, err := parse(root, dir, entry.Name(), raw)
		if err != nil {
			return nil, err
		}
		docs = append(docs, doc)
	}
	sort.Slice(docs, func(i, j int) bool { return docs[i].ID < docs[j].ID })
	for i := 1; i < len(docs); i++ {
		if docs[i-1].ID == docs[i].ID {
			return nil, fmt.Errorf("mehrere ADR-Dateien tragen die Kennung %s", docs[i].ID)
		}
	}
	linkDocuments(docs)
	return docs, nil
}

// Find findet eine ADR anhand ihrer Kennung, Dateinamen oder eines
// Dateipfads. Die Eingabe wird nie als Dateipfad geöffnet: nur bereits geladene
// Dokumente können zurückgegeben werden.
func Find(docs []*Document, ref string) (*Document, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, fmt.Errorf("%w: leere Kennung", ErrNotFound)
	}
	if parts := strings.Fields(ref); len(parts) == 2 && strings.EqualFold(parts[0], "ADR") {
		ref = parts[1]
	}
	base := filepath.Base(strings.ReplaceAll(ref, "\\", "/"))
	base = strings.TrimSuffix(base, ".md")
	id := canonicalID(base)
	for _, doc := range docs {
		if doc.ID == id || doc.Filename == base+".md" || doc.Filename == filepath.Base(ref) {
			return doc, nil
		}
	}
	return nil, fmt.Errorf("%w: %s", ErrNotFound, ref)
}

// Timeline sortiert die Entscheidungen nach ihrem Datum, bei gleichem Datum
// nach Kennung. ADRs ohne Datum stehen am Ende und werden nicht erfunden.
func Timeline(docs []*Document) []TimelineEntry {
	out := make([]TimelineEntry, 0, len(docs))
	for _, doc := range docs {
		out = append(out, TimelineEntry{ID: doc.ID, Title: doc.Title, Status: doc.Status, Date: doc.Date})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Date == "" && out[j].Date != "" {
			return false
		}
		if out[i].Date != "" && out[j].Date == "" {
			return true
		}
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func findDir(start string) (root, dir string, err error) {
	if start == "" {
		start = "."
	}
	current, err := filepath.Abs(start)
	if err != nil {
		return "", "", err
	}
	if st, statErr := os.Stat(current); statErr == nil && !st.IsDir() {
		current = filepath.Dir(current)
	}
	for {
		candidate := filepath.Join(current, "docs", "adr")
		st, statErr := os.Stat(candidate)
		if statErr == nil && st.IsDir() {
			return current, candidate, nil
		}
		if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
			return "", "", fmt.Errorf("ADR-Verzeichnis prüfen: %w", statErr)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", "", nil
		}
		current = parent
	}
}

func parse(root, dir, name string, raw []byte) (*Document, error) {
	source := string(raw)
	lines := strings.Split(source, "\n")
	id := idFromFilename(name)
	if id == "" {
		return nil, fmt.Errorf("ADR-Dateiname %q trägt keine Kennung", name)
	}
	doc := &Document{ID: id, Filename: name, Source: source, Root: root,
		Metadata: []Field{}, References: []Link{}, Incoming: []Link{}}
	if rel, err := filepath.Rel(root, filepath.Join(dir, name)); err == nil {
		doc.Path = filepath.ToSlash(rel)
	} else {
		doc.Path = filepath.ToSlash(filepath.Join("docs", "adr", name))
	}

	bodyStart := bodyStartIndex(lines)

	for i := 1; i < bodyStart; i++ {
		line := strings.TrimSpace(lines[i])
		if field, ok := metadataLine(line); ok {
			doc.Metadata = append(doc.Metadata, field)
			switch strings.ToLower(field.Key) {
			case "status":
				doc.Status = field.Value
			case "datum":
				doc.Date = field.Value
			}
		}
	}
	if len(lines) > 0 {
		doc.Title = titleFrom(lines[0], name)
	}
	if doc.Title == "" {
		doc.Title = strings.TrimSuffix(strings.TrimPrefix(name, id+"-"), ".md")
	}
	doc.Body = strings.TrimLeft(strings.Join(lines[bodyStart:], "\n"), "\n")

	// Die Metadaten werden separat gerendert. Der Rumpf allein liefert die
	// übrigen Verweise; beim Verknüpfen werden beide Gruppen vereinigt.
	doc.References = extractLinks(doc.Body, "erwähnt")
	return doc, nil
}

// bodyStartIndex findet den ersten Inhalt nach Titel und Metadaten. Eine
// überschrift ist nicht zwingend: Auch ein schlichter Absatz gehört zum Rumpf.
func bodyStartIndex(lines []string) int {
	for i := 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		if _, ok := metadataLine(line); ok {
			continue
		}
		return i
	}
	return len(lines)
}

func idFromFilename(name string) string {
	base := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	if match := filenameID.FindStringSubmatch(filepath.Base(name)); match != nil {
		return canonicalID(match[1])
	}
	if match := number.FindStringSubmatch(base); match != nil {
		return canonicalID(match[1])
	}
	return ""
}

func canonicalID(value string) string {
	value = strings.TrimSpace(value)
	if match := number.FindStringSubmatch(value); match != nil {
		if n, err := strconv.Atoi(match[1]); err == nil {
			return fmt.Sprintf("%04d", n)
		}
	}
	return strings.ToLower(value)
}

func titleFrom(line, filename string) string {
	if match := titleADR.FindStringSubmatch(strings.TrimSpace(line)); match != nil {
		return strings.TrimSpace(match[2])
	}
	title := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "#"))
	if match := adrText.FindStringSubmatch(title); match != nil {
		if location := adrText.FindStringIndex(title); location != nil {
			title = strings.TrimSpace(title[location[1]:])
			title = strings.TrimSpace(strings.TrimPrefix(title, "—"))
			title = strings.TrimSpace(strings.TrimPrefix(title, "-"))
		}
	}
	if title == "" {
		title = strings.TrimSuffix(strings.TrimPrefix(filename, idFromFilename(filename)+"-"), ".md")
	}
	return title
}

// metadataLine erkennt die vorhandenen ADR-Köpfe, auch die Variante ohne
// Doppelpunkt bei „Revidiert eine Auslegung aus …“.
func metadataLine(line string) (Field, bool) {
	if !strings.HasPrefix(line, "- ") {
		return Field{}, false
	}
	content := strings.TrimSpace(strings.TrimPrefix(line, "- "))
	known := map[string]bool{
		"status": true, "datum": true, "betrifft": true, "folgt aus": true,
		"revidiert": true, "ersetzt": true, "ersetzt durch": true, "verwirft": true, "veraltet": true,
	}
	if key, value, ok := strings.Cut(content, ":"); ok && known[strings.ToLower(strings.TrimSpace(key))] {
		key = strings.TrimSpace(key)
		return Field{Key: key, Value: strings.TrimSpace(value), References: extractLinks(value, strings.ToLower(key))}, true
	}
	lower := strings.ToLower(content)
	for _, prefix := range []string{"revidiert ", "ersetzt ", "verwirft ", "veraltet ", "folgt aus "} {
		if strings.HasPrefix(lower, prefix) {
			key := strings.TrimSpace(content[:len(prefix)-1])
			value := strings.TrimSpace(content[len(prefix):])
			return Field{Key: key, Value: value, References: extractLinks(value, strings.ToLower(key))}, true
		}
	}
	return Field{}, false
}

// extractLinks findet beide verbreiteten Schreibweisen: Markdown-Links und
// nacktes „ADR 0001“. Doppelte Treffer innerhalb desselben Markdown-Links
// werden entfernt.
func extractLinks(text, relation string) []Link {
	type found struct {
		link  Link
		start int
	}
	var foundLinks []found
	covered := make([][2]int, 0)
	for _, match := range markdownLink.FindAllStringSubmatchIndex(text, -1) {
		// SubmatchIndex: ganzer Treffer, Text, Ziel.
		label := text[match[2]:match[3]]
		target := text[match[4]:match[5]]
		id := idFromTarget(target)
		if id == "" {
			id = idFromLabel(label)
		}
		if id == "" {
			continue
		}
		foundLinks = append(foundLinks, found{link: Link{ID: id, Relation: relation}, start: match[0]})
		covered = append(covered, [2]int{match[0], match[1]})
	}
	for _, match := range adrText.FindAllStringSubmatchIndex(text, -1) {
		start, end := match[0], match[1]
		inside := false
		for _, span := range covered {
			if start >= span[0] && end <= span[1] {
				inside = true
				break
			}
		}
		if inside {
			continue
		}
		id := canonicalID(text[match[2]:match[3]])
		foundLinks = append(foundLinks, found{link: Link{ID: id, Relation: relation}, start: start})
	}
	sort.SliceStable(foundLinks, func(i, j int) bool { return foundLinks[i].start < foundLinks[j].start })
	out := make([]Link, 0, len(foundLinks))
	seen := map[string]bool{}
	for _, f := range foundLinks {
		key := f.link.ID + "\x00" + f.link.Relation
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, f.link)
	}
	return out
}

func idFromLabel(label string) string {
	match := adrText.FindStringSubmatch(label)
	if match == nil {
		if numericLabel.MatchString(strings.TrimSpace(label)) {
			return canonicalID(label)
		}
		return ""
	}
	return canonicalID(match[1])
}

func idFromTarget(target string) string {
	target = strings.TrimSpace(strings.SplitN(target, "#", 2)[0])
	if target == "" {
		return ""
	}
	base := filepath.Base(strings.ReplaceAll(target, "\\", "/"))
	if ext := filepath.Ext(base); ext != "" && !strings.EqualFold(ext, ".md") {
		return ""
	}
	if id := idFromFilename(base); id != "" {
		return id
	}
	if number.MatchString(base) {
		return canonicalID(base)
	}
	return ""
}

func linkDocuments(docs []*Document) {
	byID := make(map[string]*Document, len(docs))
	for _, doc := range docs {
		byID[doc.ID] = doc
		doc.Incoming = []Link{}
	}
	resolve := func(link Link) Link {
		if target, ok := byID[link.ID]; ok {
			link.Exists = true
			link.Title = target.Title
		}
		return link
	}
	for _, doc := range docs {
		for i := range doc.Metadata {
			for j := range doc.Metadata[i].References {
				doc.Metadata[i].References[j] = resolve(doc.Metadata[i].References[j])
			}
		}
		for i := range doc.References {
			doc.References[i] = resolve(doc.References[i])
		}
		// Metadaten-Verweise auch in der Gesamtliste führen, damit eingehende
		// Verweise nicht nur aus dem Fließtext entstehen.
		for _, field := range doc.Metadata {
			for _, link := range field.References {
				doc.References = append(doc.References, link)
			}
		}
		doc.References = uniqueLinks(doc.References)
	}
	seenIncoming := map[string]bool{}
	for _, doc := range docs {
		for _, link := range doc.References {
			if !link.Exists || link.ID == doc.ID {
				continue
			}
			key := doc.ID + "\x00" + link.ID
			if seenIncoming[key] {
				continue
			}
			seenIncoming[key] = true
			target := byID[link.ID]
			target.Incoming = append(target.Incoming, Link{
				ID: doc.ID, Title: doc.Title, Relation: link.Relation, Exists: true,
			})
		}
	}
	for _, doc := range docs {
		sort.Slice(doc.Incoming, func(i, j int) bool { return doc.Incoming[i].ID < doc.Incoming[j].ID })
	}
}

func uniqueLinks(links []Link) []Link {
	out := make([]Link, 0, len(links))
	seen := map[string]bool{}
	for _, link := range links {
		key := link.ID + "\x00" + link.Relation
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, link)
	}
	return out
}
