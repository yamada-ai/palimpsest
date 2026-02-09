package palimpsest

// OverlayGraph presents a virtual view of base + delta without copying.
// Read operations filter by delta and incident removals.
type OverlayGraph struct {
	base  *Graph
	delta *OverlayDelta

	edgeIndexBuilt bool
	overlayOut     map[NodeID][]Edge
	overlayIn      map[NodeID][]Edge
	removedEdgeSet map[edgeKey]struct{}
}

// NewOverlayGraph creates a virtual graph = base + delta.
// Construction is O(1); edge indices are built lazily.
func NewOverlayGraph(base *Graph, delta *OverlayDelta) *OverlayGraph {
	return &OverlayGraph{base: base, delta: delta}
}

// Revision returns the base revision.
func (o *OverlayGraph) Revision() int {
	if o.base == nil {
		return -1
	}
	return o.base.Revision()
}

// HasNode checks if a node exists in the overlay view.
func (o *OverlayGraph) HasNode(id NodeID) bool {
	if o == nil || o.delta == nil {
		if o == nil || o.base == nil {
			return false
		}
		return o.base.HasNode(id)
	}
	if _, removed := o.delta.RemovedNodes[id]; removed {
		return false
	}
	if _, added := o.delta.AddedNodes[id]; added {
		return true
	}
	return o.base.HasNode(id)
}

// NodeTypeOf returns the node type in the overlay view.
func (o *OverlayGraph) NodeTypeOf(id NodeID) (NodeType, bool) {
	if o == nil || o.delta == nil {
		return o.base.NodeTypeOf(id)
	}
	if _, removed := o.delta.RemovedNodes[id]; removed {
		return "", false
	}
	if node, added := o.delta.AddedNodes[id]; added {
		return node.Type, true
	}
	return o.base.NodeTypeOf(id)
}

// OutgoingEdges returns outgoing edges in the overlay view.
func (o *OverlayGraph) OutgoingEdges(id NodeID) []Edge {
	if !o.HasNode(id) {
		return nil
	}
	o.buildEdgeIndex()

	result := make([]Edge, 0)
	for _, edge := range o.base.OutgoingEdges(id) {
		if o.isEdgeRemoved(edge) {
			continue
		}
		if !o.HasNode(edge.To) {
			continue
		}
		result = append(result, edge)
	}
	if edges := o.overlayOut[id]; len(edges) > 0 {
		for _, edge := range edges {
			if o.isEdgeRemoved(edge) {
				continue
			}
			if !o.HasNode(edge.To) {
				continue
			}
			result = append(result, edge)
		}
	}
	return result
}

// IncomingEdges returns incoming edges in the overlay view.
func (o *OverlayGraph) IncomingEdges(id NodeID) []Edge {
	if !o.HasNode(id) {
		return nil
	}
	o.buildEdgeIndex()

	result := make([]Edge, 0)
	for _, edge := range o.base.IncomingEdges(id) {
		if o.isEdgeRemoved(edge) {
			continue
		}
		if !o.HasNode(edge.From) {
			continue
		}
		result = append(result, edge)
	}
	if edges := o.overlayIn[id]; len(edges) > 0 {
		for _, edge := range edges {
			if o.isEdgeRemoved(edge) {
				continue
			}
			if !o.HasNode(edge.From) {
				continue
			}
			result = append(result, edge)
		}
	}
	return result
}

func (o *OverlayGraph) buildEdgeIndex() {
	if o == nil || o.delta == nil {
		return
	}
	if o.edgeIndexBuilt {
		return
	}
	o.overlayOut = make(map[NodeID][]Edge)
	o.overlayIn = make(map[NodeID][]Edge)
	o.removedEdgeSet = make(map[edgeKey]struct{})

	for key := range o.delta.RemovedEdges {
		o.removedEdgeSet[key] = struct{}{}
	}
	for _, edge := range o.delta.AddedEdges {
		o.overlayOut[edge.From] = append(o.overlayOut[edge.From], edge)
		o.overlayIn[edge.To] = append(o.overlayIn[edge.To], edge)
	}
	o.edgeIndexBuilt = true
}

func (o *OverlayGraph) isEdgeRemoved(edge Edge) bool {
	if o == nil || o.delta == nil {
		return false
	}
	if _, removed := o.delta.RemovedEdges[edgeKeyOf(edge)]; removed {
		return true
	}
	if o.removedEdgeSet != nil {
		if _, removed := o.removedEdgeSet[edgeKeyOf(edge)]; removed {
			return true
		}
	}
	if _, removed := o.delta.RemovedNodes[edge.From]; removed {
		return true
	}
	if _, removed := o.delta.RemovedNodes[edge.To]; removed {
		return true
	}
	if _, tomb := o.delta.EdgeTombstone[edge.From]; tomb {
		return true
	}
	if _, tomb := o.delta.EdgeTombstone[edge.To]; tomb {
		return true
	}
	return false
}
