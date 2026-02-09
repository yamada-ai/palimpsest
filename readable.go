package palimpsest

// Readable provides the minimum read interface for impact analysis.
// Graph and OverlayGraph both implement this.
type Readable interface {
	Revision() int
	HasNode(id NodeID) bool
	NodeTypeOf(id NodeID) (NodeType, bool)
	OutgoingEdges(id NodeID) []Edge
	IncomingEdges(id NodeID) []Edge
}
