package palimpsest

import "testing"

func TestOverlayGraphFiltersRemovedNodesAndEdges(t *testing.T) {
	g := NewGraph()
	g.addNode("a", NodeField, nil)
	g.addNode("b", NodeField, nil)
	g.addNode("c", NodeField, nil)
	g.addEdge("a", "b", LabelUses)

	d := NewOverlayDelta()
	d.RemovedNodes["b"] = struct{}{}
	d.RemovedEdges[edgeKey{From: "a", To: "b", Label: LabelUses}] = Edge{From: "a", To: "b", Label: LabelUses}
	d.AddedEdges[edgeKey{From: "a", To: "c", Label: LabelUses}] = Edge{From: "a", To: "c", Label: LabelUses}

	overlay := NewOverlayGraph(g, d)

	out := overlay.OutgoingEdges("a")
	if len(out) != 1 || out[0].To != "c" {
		t.Fatalf("expected only edge to c, got %+v", out)
	}
	if overlay.HasNode("b") {
		t.Fatalf("expected b to be removed in overlay")
	}
}
