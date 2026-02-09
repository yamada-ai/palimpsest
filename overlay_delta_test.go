package palimpsest

import "testing"

func TestOverlayDeltaComposeAttrPatchOnAddedNode(t *testing.T) {
	d1 := NewOverlayDelta()
	d1.AddedNodes["a"] = OverlayNode{Type: NodeField, Attrs: Attrs{"price": VNumber(100)}}

	d2 := NewOverlayDelta()
	d2.UpdatedAttrs["a"] = AttrPatch{"price": VNumber(120)}

	merged := d1.Compose(d2)
	node, ok := merged.AddedNodes["a"]
	if !ok {
		t.Fatalf("expected added node to remain")
	}
	if node.Attrs["price"] != VNumber(120) {
		t.Fatalf("expected patched attr to be applied, got %v", node.Attrs["price"])
	}
	if _, ok := merged.UpdatedAttrs["a"]; ok {
		t.Fatalf("expected updated attrs for added node to be absorbed")
	}
}

func TestOverlayDeltaComposeEdgeAddRemove(t *testing.T) {
	d1 := NewOverlayDelta()
	edge := Edge{From: "a", To: "b", Label: LabelUses}
	d1.AddedEdges[edgeKeyOf(edge)] = edge

	d2 := NewOverlayDelta()
	d2.RemovedEdges[edgeKeyOf(edge)] = edge

	merged := d1.Compose(d2)
	if _, ok := merged.AddedEdges[edgeKeyOf(edge)]; ok {
		t.Fatalf("expected added edge to be removed by later delete")
	}
	if _, ok := merged.RemovedEdges[edgeKeyOf(edge)]; !ok {
		t.Fatalf("expected removed edge to remain in delta")
	}
}

func TestOverlayDeltaComposeReaddTombstone(t *testing.T) {
	d1 := NewOverlayDelta()
	d1.RemovedNodes["a"] = struct{}{}

	d2 := NewOverlayDelta()
	d2.AddedNodes["a"] = OverlayNode{Type: NodeField, Attrs: Attrs{}}

	merged := d1.Compose(d2)
	if _, ok := merged.EdgeTombstone["a"]; !ok {
		t.Fatalf("expected tombstone for re-added node")
	}
}

func TestOverlayDeltaComposeAttrPatchMerge(t *testing.T) {
	d1 := NewOverlayDelta()
	d1.UpdatedAttrs["a"] = AttrPatch{"x": VNumber(1)}

	d2 := NewOverlayDelta()
	d2.UpdatedAttrs["a"] = AttrPatch{"y": VNumber(2)}

	merged := d1.Compose(d2)
	patch, ok := merged.UpdatedAttrs["a"]
	if !ok {
		t.Fatalf("expected merged patch for a")
	}
	if patch["x"] != VNumber(1) || patch["y"] != VNumber(2) {
		t.Fatalf("expected merged patch to include both keys, got %+v", patch)
	}
}
