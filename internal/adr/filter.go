package adr

import (
	"fmt"
	"strings"
	"time"
)

// Filter beschreibt die Suchkriterien der ADR-Übersicht. Leere Felder
// schränken das Ergebnis nicht ein.
type Filter struct {
	Query  string
	Status string
	Topic  string
	From   string
	To     string
}

// Empty sagt, ob keine Filterbedingung gesetzt ist.
func (f Filter) Empty() bool {
	return strings.TrimSpace(f.Query) == "" && strings.TrimSpace(f.Status) == "" &&
		strings.TrimSpace(f.Topic) == "" && strings.TrimSpace(f.From) == "" && strings.TrimSpace(f.To) == ""
}

// FilterDocuments filtert ADRs ohne die zugrunde liegenden Dokumente zu
// verändern. Datumsgrenzen sind inklusiv; ADRs ohne Datum oder mit ungültigem
// Datum fallen bei einer Datumsrestriktion heraus.
func FilterDocuments(docs []*Document, filter Filter) ([]*Document, error) {
	filter.Query = strings.TrimSpace(filter.Query)
	filter.Status = strings.TrimSpace(filter.Status)
	filter.Topic = strings.TrimSpace(filter.Topic)
	filter.From = strings.TrimSpace(filter.From)
	filter.To = strings.TrimSpace(filter.To)
	from, err := filterDate(filter.From, "Datum von")
	if err != nil {
		return nil, err
	}
	to, err := filterDate(filter.To, "Datum bis")
	if err != nil {
		return nil, err
	}
	if from != "" && to != "" && from > to {
		return nil, fmt.Errorf("Datum von %s liegt nach Datum bis %s", from, to)
	}
	out := make([]*Document, 0, len(docs))
	for _, doc := range docs {
		if !filter.Empty() {
			if filter.Status != "" && !strings.EqualFold(strings.TrimSpace(doc.Status), strings.TrimSpace(filter.Status)) {
				continue
			}
			if filter.Topic != "" && !matchesTerms(documentTopic(doc), filter.Topic) {
				continue
			}
			if filter.Query != "" && !matchesTerms(documentText(doc), filter.Query) {
				continue
			}
			if (from != "" || to != "") && !dateInRange(doc.Date, from, to) {
				continue
			}
		}
		out = append(out, doc)
	}
	return out, nil
}

func filterDate(value, label string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if _, err := time.Parse("2006-01-02", value); err != nil {
		return "", fmt.Errorf("%s %q ist nicht im Format YYYY-MM-DD", label, value)
	}
	return value, nil
}

func dateInRange(date, from, to string) bool {
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return false
	}
	return (from == "" || date >= from) && (to == "" || date <= to)
}

func matchesTerms(text, query string) bool {
	text = strings.ToLower(text)
	for _, term := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(text, term) {
			return false
		}
	}
	return true
}

func documentText(doc *Document) string {
	parts := []string{doc.ID, doc.Title, doc.Status, doc.Date, doc.Path, doc.Filename, doc.Source, doc.Body}
	for _, field := range doc.Metadata {
		parts = append(parts, field.Key, field.Value)
	}
	return strings.Join(parts, "\n")
}

func documentTopic(doc *Document) string {
	var parts []string
	for _, field := range doc.Metadata {
		key := strings.ToLower(field.Key)
		if key == "betrifft" || key == "thema" || key == "themen" {
			parts = append(parts, field.Value)
		}
	}
	return strings.Join(parts, "\n")
}
