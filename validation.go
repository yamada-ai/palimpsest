package palimpsest

import "context"

// ValidationError represents a constraint violation.
// MVPでは主に参照整合性（dangling）を扱う。
type ValidationError struct {
	Type    string
	NodeID  NodeID
	Message string
	// For edge-related errors
	FromNode NodeID
	ToNode   NodeID
	Label    EdgeLabel
}

// ValidationResult contains the result of validation.
// Validationは適用前のゲートとして使う想定。
type ValidationResult struct {
	Valid    bool
	Errors   []ValidationError
	Revision int
	// Whether the computation was cancelled
	Cancelled bool
}

// Validator provides extension hooks for custom validation rules.
// Validators must not mutate the graph.
type Validator interface {
	ValidateEvent(ctx context.Context, g *Graph, e Event) []ValidationError
}

// ReadableValidator provides extension hooks for custom validation rules on Readable graphs.
// Validators must not mutate the graph.
type ReadableValidator interface {
	ValidateEvent(ctx context.Context, g Readable, e Event) []ValidationError
}

// Validate checks invariants on the graph.
// 現在は参照整合性（dangling edge なし）のみを確認する。
func Validate(ctx context.Context, g *Graph) *ValidationResult {
	result := &ValidationResult{
		Valid:    true,
		Errors:   make([]ValidationError, 0),
		Revision: g.Revision(),
	}

	nodeIDs := g.AllNodeIDs()
	for _, id := range nodeIDs {
		// Check cancellation periodically
		select {
		case <-ctx.Done():
			result.Cancelled = true
			return result
		default:
		}

		node := g.GetNode(id)
		if node == nil {
			continue
		}

		// Check outgoing edges for dangling references
		for _, edge := range node.Outgoing {
			if !g.HasNode(edge.To) {
				result.Valid = false
				result.Errors = append(result.Errors, ValidationError{
					Type:     "dangling_edge",
					NodeID:   id,
					FromNode: edge.From,
					ToNode:   edge.To,
					Label:    edge.Label,
					Message:  "edge references non-existent target node",
				})
			}
		}

		// Check incoming edges for dangling references
		for _, edge := range node.Incoming {
			if !g.HasNode(edge.From) {
				result.Valid = false
				result.Errors = append(result.Errors, ValidationError{
					Type:     "dangling_edge",
					NodeID:   id,
					FromNode: edge.From,
					ToNode:   edge.To,
					Label:    edge.Label,
					Message:  "edge references non-existent source node",
				})
			}
		}
	}

	return result
}

// ValidateSeeds checks only the nodes in seeds and their edges.
// イベント局所の検証に使い、全走査を避ける。
func ValidateSeeds(ctx context.Context, g *Graph, seeds []NodeID) *ValidationResult {
	return ValidateSeedsReadable(ctx, g, seeds)
}

// ValidateSeedsReadable checks only the nodes in seeds and their edges on any Readable.
// イベント局所の検証に使い、全走査を避ける。
func ValidateSeedsReadable(ctx context.Context, g Readable, seeds []NodeID) *ValidationResult {
	result := &ValidationResult{
		Valid:    true,
		Errors:   make([]ValidationError, 0),
		Revision: g.Revision(),
	}

	checked := make(map[NodeID]bool)
	for _, id := range seeds {
		if checked[id] {
			continue
		}
		checked[id] = true

		// Check cancellation
		select {
		case <-ctx.Done():
			result.Cancelled = true
			return result
		default:
		}

		if !g.HasNode(id) {
			// Seed references a removed node - this is okay for NodeRemoved events
			continue
		}

		// Check outgoing edges
		for _, edge := range g.OutgoingEdges(id) {
			if !g.HasNode(edge.To) {
				result.Valid = false
				result.Errors = append(result.Errors, ValidationError{
					Type:     "dangling_edge",
					NodeID:   id,
					FromNode: edge.From,
					ToNode:   edge.To,
					Label:    edge.Label,
					Message:  "edge references non-existent target node",
				})
			}
		}

		// Check incoming edges
		for _, edge := range g.IncomingEdges(id) {
			if !g.HasNode(edge.From) {
				result.Valid = false
				result.Errors = append(result.Errors, ValidationError{
					Type:     "dangling_edge",
					NodeID:   id,
					FromNode: edge.From,
					ToNode:   edge.To,
					Label:    edge.Label,
					Message:  "edge references non-existent source node",
				})
			}
		}
	}

	return result
}

// ValidateEvent validates a single event before applying it.
// 1) イベント固有の前提チェック
// 2) 重要イベントのみ局所の不変条件（ValidateSeeds）も併用
func ValidateEvent(ctx context.Context, g *Graph, e Event) *ValidationResult {
	return ValidateEventWith(ctx, g, e, nil)
}

// ValidateEventReadable validates a single event on any Readable.
func ValidateEventReadable(ctx context.Context, g Readable, e Event) *ValidationResult {
	return validateCoreReadable(ctx, g, e)
}

// validateCore performs core pre-apply checks.
// 1) イベント固有の前提チェック
// 2) 重要イベントのみ局所の不変条件（ValidateSeeds）も併用
func validateCoreReadable(ctx context.Context, g Readable, e Event) *ValidationResult {
	result := &ValidationResult{
		Valid:    true,
		Errors:   make([]ValidationError, 0),
		Revision: g.Revision(),
	}

	// Check cancellation early
	select {
	case <-ctx.Done():
		result.Cancelled = true
		return result
	default:
	}

	switch e.Type {
	case EventNodeAdded:
		if g.HasNode(e.NodeID) {
			result.Valid = false
			result.Errors = append(result.Errors, ValidationError{
				Type:    "node_exists",
				NodeID:  e.NodeID,
				Message: "node already exists",
			})
		}
	case EventNodeRemoved:
		if !g.HasNode(e.NodeID) {
			result.Valid = false
			result.Errors = append(result.Errors, ValidationError{
				Type:    "missing_node",
				NodeID:  e.NodeID,
				Message: "node does not exist",
			})
			return result
		}
		if len(g.IncomingEdges(e.NodeID)) > 0 || len(g.OutgoingEdges(e.NodeID)) > 0 {
			result.Valid = false
			result.Errors = append(result.Errors, ValidationError{
				Type:    "node_in_use",
				NodeID:  e.NodeID,
				Message: "node has incoming or outgoing edges",
			})
		}
	case EventAttrUpdated:
		if !g.HasNode(e.NodeID) {
			result.Valid = false
			result.Errors = append(result.Errors, ValidationError{
				Type:    "missing_node",
				NodeID:  e.NodeID,
				Message: "node does not exist",
			})
		}
	case EventEdgeAdded:
		if !g.HasNode(e.FromNode) || !g.HasNode(e.ToNode) {
			result.Valid = false
			result.Errors = append(result.Errors, ValidationError{
				Type:     "missing_endpoint",
				FromNode: e.FromNode,
				ToNode:   e.ToNode,
				Label:    e.Label,
				Message:  "edge endpoints must exist",
			})
		} else {
			// Entity間の直接依存はRelationノード必須（uses/derivesのみ制限）
			if e.Label == LabelUses || e.Label == LabelDerives {
				fromType, okFrom := g.NodeTypeOf(e.FromNode)
				toType, okTo := g.NodeTypeOf(e.ToNode)
				if okFrom && okTo && fromType == NodeEntity && toType == NodeEntity {
					result.Valid = false
					result.Errors = append(result.Errors, ValidationError{
						Type:     "relation_required",
						FromNode: e.FromNode,
						ToNode:   e.ToNode,
						Label:    e.Label,
						Message:  "entity-to-entity edges require a relation node",
					})
				}
			}
		}
	case EventEdgeRemoved:
		if !g.HasNode(e.FromNode) || !g.HasNode(e.ToNode) {
			result.Valid = false
			result.Errors = append(result.Errors, ValidationError{
				Type:     "missing_endpoint",
				FromNode: e.FromNode,
				ToNode:   e.ToNode,
				Label:    e.Label,
				Message:  "edge endpoints must exist",
			})
			return result
		}
		// Ensure the edge exists before removing
		found := false
		for _, edge := range g.OutgoingEdges(e.FromNode) {
			if edge.To == e.ToNode && edge.Label == e.Label {
				found = true
				break
			}
		}
		if !found {
			result.Valid = false
			result.Errors = append(result.Errors, ValidationError{
				Type:     "missing_edge",
				FromNode: e.FromNode,
				ToNode:   e.ToNode,
				Label:    e.Label,
				Message:  "edge not found",
			})
		}
	case EventTransactionMarker:
		// No-op
	}

	// Merge local invariant checks for selected events
	switch e.Type {
	case EventEdgeAdded, EventEdgeRemoved, EventNodeRemoved:
		seedResult := ValidateSeedsReadable(ctx, g, e.ValidationSeeds())
		if seedResult.Cancelled {
			result.Cancelled = true
			return result
		}
		if !seedResult.Valid {
			result.Valid = false
			result.Errors = append(result.Errors, seedResult.Errors...)
		}
	}

	return result
}

// ValidateEventWith validates a single event with optional custom validators.
// 1) coreの前提チェック
// 2) custom validators（nil/空でもOK）
// Validators must not mutate the graph.
func ValidateEventWith(ctx context.Context, g *Graph, e Event, validators []Validator) *ValidationResult {
	result := validateCoreReadable(ctx, g, e)
	if result.Cancelled || !result.Valid {
		return result
	}

	if len(validators) == 0 {
		return result
	}

	for _, v := range validators {
		// Respect cancellation between validators.
		select {
		case <-ctx.Done():
			result.Cancelled = true
			return result
		default:
		}
		if v == nil {
			continue
		}
		errs := v.ValidateEvent(ctx, g, e)
		if len(errs) > 0 {
			result.Valid = false
			result.Errors = append(result.Errors, errs...)
		}
	}

	return result
}

// ValidateEventReadableWith validates a single event on any Readable with optional validators.
// Validators must not mutate the graph.
func ValidateEventReadableWith(ctx context.Context, g Readable, e Event, validators []ReadableValidator) *ValidationResult {
	result := validateCoreReadable(ctx, g, e)
	if result.Cancelled || !result.Valid {
		return result
	}

	if len(validators) == 0 {
		return result
	}

	for _, v := range validators {
		select {
		case <-ctx.Done():
			result.Cancelled = true
			return result
		default:
		}
		if v == nil {
			continue
		}
		errs := v.ValidateEvent(ctx, g, e)
		if len(errs) > 0 {
			result.Valid = false
			result.Errors = append(result.Errors, errs...)
		}
	}

	return result
}
