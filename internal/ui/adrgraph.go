package ui

import (
	"sort"
	"strings"

	"github.com/meander-ai/gewerk/internal/adr"
)

const (
	adrGraphWidth   = 760
	adrGraphNodeW   = 180
	adrGraphNodeH   = 48
	adrGraphLeftX   = 20
	adrGraphCenterX = 290
	adrGraphRightX  = 560
	adrGraphTop     = 54
	adrGraphRowStep = 68
)

// adrGraph ist das fertige Layout für das inline eingebettete SVG. Die
// Koordinaten werden serverseitig berechnet, damit die Seite ohne JavaScript-
// Bibliothek und ohne externe Ressource auskommt.
type adrGraph struct {
	Width      int
	Height     int
	NodeWidth  int
	NodeHeight int
	Nodes      []adrGraphNode
	Edges      []adrGraphEdge
	HasLinks   bool
}

type adrGraphNode struct {
	ID      string
	Label   string
	Title   string
	Href    string
	X       int
	Y       int
	Central bool
	Missing bool
}

type adrGraphEdge struct {
	X1, Y1         int
	X2, Y2         int
	LabelX, LabelY int
	Label          string
	Class          string
}

func buildADRGraph(doc *adr.Document, outgoing, incoming []adr.Link) adrGraph {
	incoming = cleanGraphLinks(incoming, doc.ID)
	outgoing = cleanGraphLinks(outgoing, doc.ID)
	rows := len(incoming)
	if len(outgoing) > rows {
		rows = len(outgoing)
	}
	if rows == 0 {
		rows = 1
	}
	centerY := adrGraphTop + (rows-1)*adrGraphRowStep/2
	graph := adrGraph{
		Width: adrGraphWidth, NodeWidth: adrGraphNodeW, NodeHeight: adrGraphNodeH,
		Height: adrGraphTop + (rows-1)*adrGraphRowStep + adrGraphNodeH + 30,
		Nodes: []adrGraphNode{{
			ID: doc.ID, Label: "ADR " + doc.ID, Title: graphText(doc.Title, 27),
			X: adrGraphCenterX, Y: centerY, Central: true,
		}},
		HasLinks: len(incoming) > 0 || len(outgoing) > 0,
	}
	for i, link := range incoming {
		y := adrGraphTop + i*adrGraphRowStep
		node := makeGraphNode(link, adrGraphLeftX, y)
		graph.Nodes = append(graph.Nodes, node)
		graph.Edges = append(graph.Edges, makeGraphEdge(
			adrGraphLeftX+adrGraphNodeW, y+adrGraphNodeH/2,
			adrGraphCenterX, centerY+adrGraphNodeH/2,
			link.Relation, "incoming",
		))
	}
	for i, link := range outgoing {
		y := adrGraphTop + i*adrGraphRowStep
		node := makeGraphNode(link, adrGraphRightX, y)
		graph.Nodes = append(graph.Nodes, node)
		graph.Edges = append(graph.Edges, makeGraphEdge(
			adrGraphCenterX+adrGraphNodeW, centerY+adrGraphNodeH/2,
			adrGraphRightX, y+adrGraphNodeH/2,
			link.Relation, "outgoing",
		))
	}
	return graph
}

func cleanGraphLinks(links []adr.Link, self string) []adr.Link {
	byID := make(map[string]adr.Link, len(links))
	for _, link := range links {
		if link.ID == "" || link.ID == self {
			continue
		}
		existing, ok := byID[link.ID]
		if !ok {
			byID[link.ID] = link
			continue
		}
		if link.Title != "" && existing.Title == "" {
			existing.Title = link.Title
		}
		existing.Exists = existing.Exists || link.Exists
		if link.Relation != "" && !strings.Contains(existing.Relation, link.Relation) {
			existing.Relation = strings.TrimSpace(existing.Relation + "; " + link.Relation)
		}
		byID[link.ID] = existing
	}
	out := make([]adr.Link, 0, len(byID))
	for _, link := range byID {
		out = append(out, link)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func makeGraphNode(link adr.Link, x, y int) adrGraphNode {
	title := link.Title
	if title == "" {
		title = "ADR nicht vorhanden"
	}
	href := ""
	if link.Exists {
		href = "/adr/" + link.ID
	} else {
		title = "ADR nicht vorhanden"
	}
	return adrGraphNode{
		ID: link.ID, Label: "ADR " + link.ID, Title: graphText(title, 27),
		Href: href, X: x, Y: y, Missing: !link.Exists,
	}
}

func makeGraphEdge(x1, y1, x2, y2 int, relation, class string) adrGraphEdge {
	if relation == "" {
		relation = "verweist"
	}
	return adrGraphEdge{
		X1: x1, Y1: y1, X2: x2, Y2: y2,
		LabelX: (x1 + x2) / 2, LabelY: (y1+y2)/2 - 7,
		Label: graphText(relation, 18), Class: class,
	}
}

func graphText(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit-1]) + "…"
}
