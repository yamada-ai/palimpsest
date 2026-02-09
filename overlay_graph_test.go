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

func TestOverlayGraphTombstoneRemovesBaseEdges(t *testing.T) {
	g := NewGraph()
	g.addNode("a", NodeField, nil)
	g.addNode("b", NodeField, nil)
	g.addEdge("a", "b", LabelUses)

	d1 := NewOverlayDelta()
	d1.RemovedNodes["a"] = struct{}{}

	d2 := NewOverlayDelta()
	d2.AddedNodes["a"] = OverlayNode{Type: NodeField, Attrs: Attrs{}}

	delta := d1.Compose(d2)
	overlay := NewOverlayGraph(g, delta)

	if !overlay.HasNode("a") {
		t.Fatalf("expected a to exist after re-add")
	}
	if edges := overlay.OutgoingEdges("a"); len(edges) != 0 {
		t.Fatalf("expected base edges to remain removed, got %+v", edges)
	}
}
