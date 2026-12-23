package ui

import (
	"strings"
	"testing"

	"github.com/meander-ai/gewerk/internal/adr"
)

func TestBuildADRGraphDedupliziertUndLayoutet(t *testing.T) {
	doc := &adr.Document{ID: "0002", Title: "Aktuelle ADR"}
	outgoing := []adr.Link{
		{ID: "0001", Title: "Erste ADR", Relation: "folgt aus", Exists: true},
		{ID: "0001", Relation: "erwähnt", Exists: true},
		{ID: "9999", Exists: false},
		{ID: "0002", Title: "Selbstverweis", Exists: true},
	}
	incoming := []adr.Link{{ID: "0003", Title: "Dritte ADR", Relation: "ersetzt durch", Exists: true}}
	graph := buildADRGraph(doc, outgoing, incoming)
	if !graph.HasLinks {
		t.Fatal("Graph meldet keine Verknüpfungen")
	}
	if len(graph.Nodes) != 4 || len(graph.Edges) != 3 {
		t.Fatalf("Knoten/Kanten = %d/%d, erwartet 4/3: %+v", len(graph.Nodes), len(graph.Edges), graph)
	}
	if !graph.Nodes[0].Central {
		t.Fatal("aktuelle ADR ist nicht das zentrale Graphelement")
	}
	var known, missing bool
	for _, node := range graph.Nodes {
		if node.ID == "0001" && node.Href == "/adr/0001" {
			known = true
		}
		if node.ID == "9999" && node.Missing && node.Href == "" {
			missing = true
		}
		if node.X < 0 || node.Y < 0 || node.X+graph.NodeWidth > graph.Width || node.Y+graph.NodeHeight > graph.Height {
			t.Errorf("Knoten liegt außerhalb des SVG: %+v", node)
		}
	}
	if !known || !missing {
		t.Errorf("bekannter/fehlender Knoten fehlt: bekannt=%v fehlend=%v", known, missing)
	}
	var combined bool
	for _, edge := range graph.Edges {
		if strings.Contains(edge.Label, ";") {
			combined = true
		}
	}
	if !combined {
		t.Error("mehrere Relationen desselben Ziels wurden nicht zusammengefasst")
	}
}

func TestBuildADRGraphOhneVerweise(t *testing.T) {
	graph := buildADRGraph(&adr.Document{ID: "0001", Title: "Allein"}, nil, nil)
	if graph.HasLinks || len(graph.Nodes) != 1 || len(graph.Edges) != 0 {
		t.Fatalf("Graph ohne Verweise = %+v", graph)
	}
}
