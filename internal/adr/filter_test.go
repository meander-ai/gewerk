package adr

import (
	"strings"
	"testing"
)

func filterFixture() []*Document {
	return []*Document{
		{ID: "0001", Title: "Laufzeit Go", Status: "akzeptiert", Date: "2026-08-24", Source: "Go Laufzeit", Metadata: []Field{{Key: "Betrifft", Value: "Laufzeit und Berechtigungen"}}},
		{ID: "0002", Title: "Config", Status: "vorgeschlagen", Date: "2026-08-25", Source: "JSON Schema", Metadata: []Field{{Key: "Betrifft", Value: "Config"}}},
		{ID: "0003", Title: "Laufzeit ohne Datum", Status: "akzeptiert", Source: "Laufzeit"},
	}
}

func filterIDs(docs []*Document) []string {
	ids := make([]string, 0, len(docs))
	for _, doc := range docs {
		ids = append(ids, doc.ID)
	}
	return ids
}

func TestFilterVolltextStatusThemaUndDatum(t *testing.T) {
	docs := filterFixture()
	tests := []struct {
		name   string
		filter Filter
		want   []string
	}{
		{name: "leer", filter: Filter{}, want: []string{"0001", "0002", "0003"}},
		{name: "Volltext mit UND", filter: Filter{Query: "laufzeit go"}, want: []string{"0001"}},
		{name: "Status ignoriert Großschreibung", filter: Filter{Status: "AKZEPTIERT"}, want: []string{"0001", "0003"}},
		{name: "Thema nur aus Betrifft", filter: Filter{Topic: "berechtigungen"}, want: []string{"0001"}},
		{name: "Thema nicht aus Titel", filter: Filter{Topic: "ohne datum"}, want: []string{}},
		{name: "Datum inclusive", filter: Filter{From: "2026-08-24", To: "2026-08-24"}, want: []string{"0001"}},
		{name: "Datumsbereich", filter: Filter{From: "2026-08-25"}, want: []string{"0002"}},
		{name: "Whitespace", filter: Filter{Query: "  config  "}, want: []string{"0002"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := FilterDocuments(docs, tc.filter)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(filterIDs(got), ",") != strings.Join(tc.want, ",") {
				t.Fatalf("IDs = %v, erwartet %v", filterIDs(got), tc.want)
			}
		})
	}
}

func TestFilterLehntUngültigeDatumsangabenAb(t *testing.T) {
	for _, filter := range []Filter{{From: "24.08.2026"}, {To: "2026-13-01"}, {From: "2026-08-26", To: "2026-08-25"}} {
		if _, err := FilterDocuments(filterFixture(), filter); err == nil {
			t.Errorf("Filter %+v wurde nicht abgelehnt", filter)
		}
	}
}
