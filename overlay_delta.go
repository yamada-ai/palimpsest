package palimpsest

// OverlayDelta represents a composable change set for overlay simulation.
// This is separate from rollback Delta used in Apply/Rollback.
type OverlayDelta struct {
	AddedNodes    map[NodeID]OverlayNode
	RemovedNodes  map[NodeID]struct{}
	EdgeTombstone map[NodeID]struct{}
	AddedEdges    map[edgeKey]Edge
	RemovedEdges  map[edgeKey]Edge
	UpdatedAttrs  map[NodeID]AttrPatch
}

// OverlayNode captures the minimal data for added nodes in an overlay.
type OverlayNode struct {
	Type  NodeType
	Attrs Attrs
}

// AttrPatch represents attribute changes.
// nil value means delete.
type AttrPatch map[string]Value

// NewOverlayDelta creates an empty delta (identity).
func NewOverlayDelta() *OverlayDelta {
	return &OverlayDelta{
		AddedNodes:    make(map[NodeID]OverlayNode),
		RemovedNodes:  make(map[NodeID]struct{}),
		EdgeTombstone: make(map[NodeID]struct{}),
		AddedEdges:    make(map[edgeKey]Edge),
		RemovedEdges:  make(map[edgeKey]Edge),
		UpdatedAttrs:  make(map[NodeID]AttrPatch),
	}
}

// EventToOverlayDelta converts a single event into an overlay delta.
func EventToOverlayDelta(e Event) *OverlayDelta {
	d := NewOverlayDelta()
	switch e.Type {
	case EventNodeAdded:
		d.AddedNodes[e.NodeID] = OverlayNode{Type: e.NodeType, Attrs: cloneAttrs(e.Attrs)}
	case EventNodeRemoved:
		d.RemovedNodes[e.NodeID] = struct{}{}
	case EventEdgeAdded:
		edge := Edge{From: e.FromNode, To: e.ToNode, Label: e.Label}
		d.AddedEdges[edgeKeyOf(edge)] = edge
	case EventEdgeRemoved:
		edge := Edge{From: e.FromNode, To: e.ToNode, Label: e.Label}
		d.RemovedEdges[edgeKeyOf(edge)] = edge
	case EventAttrUpdated:
		patch := make(AttrPatch, len(e.Attrs))
		for k, v := range e.Attrs {
			patch[k] = v
		}
		d.UpdatedAttrs[e.NodeID] = patch
	case EventTransactionMarker:
		// No-op
	}
	return d
}

// EventsToOverlayDelta converts multiple events into a composed overlay delta.
func EventsToOverlayDelta(events []Event) *OverlayDelta {
	out := NewOverlayDelta()
	for _, e := range events {
		out = out.Compose(EventToOverlayDelta(e))
	}
	return out
}

// Compose merges another delta on top of this one (d then other).
func (d *OverlayDelta) Compose(other *OverlayDelta) *OverlayDelta {
	if d == nil {
		return other
	}
	if other == nil {
		return d
	}
	out := NewOverlayDelta()

	// Start with A1, applying U2 patches to added nodes.
	for id, node := range d.AddedNodes {
		out.AddedNodes[id] = OverlayNode{
			Type:  node.Type,
			Attrs: cloneAttrs(node.Attrs),
		}
	}

	// Apply U2 patches to added nodes (absorb updates).
	for id, patch := range other.UpdatedAttrs {
		if node, ok := out.AddedNodes[id]; ok {
			node.Attrs = applyAttrPatch(node.Attrs, patch)
			out.AddedNodes[id] = node
		}
	}

	// Remove nodes deleted by other.
	for id := range other.RemovedNodes {
		delete(out.AddedNodes, id)
	}

	// Merge A2 (other added nodes) with overwrite.
	for id, node := range other.AddedNodes {
		out.AddedNodes[id] = OverlayNode{
			Type:  node.Type,
			Attrs: cloneAttrs(node.Attrs),
		}
	}

	// Removed nodes: (R1 \ dom(A2)) ∪ R2
	for id := range d.RemovedNodes {
		out.RemovedNodes[id] = struct{}{}
	}
	for id := range other.AddedNodes {
		delete(out.RemovedNodes, id)
	}
	for id := range other.RemovedNodes {
		out.RemovedNodes[id] = struct{}{}
	}

	// Edge tombstones: (ER1 \ dom(A2)) ∪ (R1 ∩ dom(A2)) ∪ ER2
	for id := range d.EdgeTombstone {
		if _, added := other.AddedNodes[id]; !added {
			out.EdgeTombstone[id] = struct{}{}
		}
	}
	for id := range d.RemovedNodes {
		if _, added := other.AddedNodes[id]; added {
			out.EdgeTombstone[id] = struct{}{}
		}
	}
	for id := range other.EdgeTombstone {
		out.EdgeTombstone[id] = struct{}{}
	}

	incidentR2 := incidentDelta(other, unionNodeSets(other.RemovedNodes, other.EdgeTombstone))
	incidentA2 := incidentDelta(other, nodeSetFromMap(other.AddedNodes))

	// E+ = ((E1+ \ E2-) \ incident_Δ(R2)) ∪ E2+
	for key, edge := range d.AddedEdges {
		if _, removed := other.RemovedEdges[key]; removed {
			continue
		}
		if _, incident := incidentR2[key]; incident {
			continue
		}
		out.AddedEdges[key] = edge
	}
	for key, edge := range other.AddedEdges {
		out.AddedEdges[key] = edge
	}

	// E- = ((E1- \ E2+) \ incident_Δ(A2)) ∪ E2-
	for key, edge := range d.RemovedEdges {
		if _, added := other.AddedEdges[key]; added {
			continue
		}
		if _, incident := incidentA2[key]; incident {
			continue
		}
		out.RemovedEdges[key] = edge
	}
	for key, edge := range other.RemovedEdges {
		out.RemovedEdges[key] = edge
	}

	// U = (U1 \ dom(A2) \ R2) ⊕ U2
	for id, patch := range d.UpdatedAttrs {
		if _, added := other.AddedNodes[id]; added {
			continue
		}
		if _, removed := other.RemovedNodes[id]; removed {
			continue
		}
		out.UpdatedAttrs[id] = cloneAttrPatch(patch)
	}
	for id, patch := range other.UpdatedAttrs {
		// Skip nodes that are added in the composed delta.
		if _, added := out.AddedNodes[id]; added {
			continue
		}
		out.UpdatedAttrs[id] = mergeAttrPatch(out.UpdatedAttrs[id], patch)
	}
	for id := range out.RemovedNodes {
		delete(out.UpdatedAttrs, id)
	}

	return out
}

type edgeKey struct {
	From  NodeID
	To    NodeID
	Label EdgeLabel
}

func edgeKeyOf(edge Edge) edgeKey {
	return edgeKey{From: edge.From, To: edge.To, Label: edge.Label}
}

func incidentDelta(d *OverlayDelta, nodes map[NodeID]struct{}) map[edgeKey]Edge {
	result := make(map[edgeKey]Edge)
	if d == nil || len(nodes) == 0 {
		return result
	}
	for key, edge := range d.AddedEdges {
		if _, ok := nodes[edge.From]; ok {
			result[key] = edge
			continue
		}
		if _, ok := nodes[edge.To]; ok {
			result[key] = edge
		}
	}
	for key, edge := range d.RemovedEdges {
		if _, ok := nodes[edge.From]; ok {
			result[key] = edge
			continue
		}
		if _, ok := nodes[edge.To]; ok {
			result[key] = edge
		}
	}
	return result
}

func nodeSetFromMap(nodes map[NodeID]OverlayNode) map[NodeID]struct{} {
	set := make(map[NodeID]struct{}, len(nodes))
	for id := range nodes {
		set[id] = struct{}{}
	}
	return set
}

func unionNodeSets(a, b map[NodeID]struct{}) map[NodeID]struct{} {
	if len(a) == 0 && len(b) == 0 {
		return map[NodeID]struct{}{}
	}
	out := make(map[NodeID]struct{}, len(a)+len(b))
	for id := range a {
		out[id] = struct{}{}
	}
	for id := range b {
		out[id] = struct{}{}
	}
	return out
}

func cloneAttrPatch(p AttrPatch) AttrPatch {
	if p == nil {
		return nil
	}
	out := make(AttrPatch, len(p))
	for k, v := range p {
		out[k] = v
	}
	return out
}

func mergeAttrPatch(base AttrPatch, next AttrPatch) AttrPatch {
	out := cloneAttrPatch(base)
	if out == nil {
		out = make(AttrPatch)
	}
	for k, v := range next {
		out[k] = v
	}
	return out
}

func applyAttrPatch(attrs Attrs, patch AttrPatch) Attrs {
	out := cloneAttrs(attrs)
	if out == nil {
		out = make(Attrs)
	}
	for k, v := range patch {
		if v == nil {
			delete(out, k)
		} else {
			out[k] = v
		}
	}
	return out
}
