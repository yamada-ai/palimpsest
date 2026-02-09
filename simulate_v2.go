package palimpsest

import "context"

// SimulationResultV2 is a lightweight result for overlay-based simulation.
type SimulationResultV2 struct {
	Event          Event
	BeforeRevision int
	AfterRevision  int

	Delta *OverlayDelta

	BeforeImpact *ImpactResult
	AfterImpact  *ImpactResult
	PreValidate  *ValidationResult
}

// SimulateEventV2 performs impact/validation using an overlay (no clone).
// Validation is evaluated on the base graph.
func SimulateEventV2(ctx context.Context, g *Graph, e Event) *SimulationResultV2 {
	return SimulateEventV2WithValidators(ctx, g, e, nil)
}

// SimulateEventV2WithValidators performs impact/validation using an overlay with custom validators.
// Validation is evaluated on the base graph.
func SimulateEventV2WithValidators(ctx context.Context, g *Graph, e Event, validators []ReadableValidator) *SimulationResultV2 {
	result := &SimulationResultV2{
		Event:          e,
		BeforeRevision: g.Revision(),
		AfterRevision:  g.Revision(),
	}

	result.PreValidate = ValidateEventReadableWith(ctx, g, e, validators)
	if result.PreValidate.Cancelled || !result.PreValidate.Valid {
		return result
	}

	result.BeforeImpact = ImpactFromEvent(ctx, g, e)

	result.Delta = EventToOverlayDelta(e)
	overlay := NewOverlayGraph(g, result.Delta)
	result.AfterImpact = ImpactFromEventReadable(ctx, overlay, e)
	return result
}

// SimulateTxV2 performs impact for multiple events using a composed delta.
// Validation is evaluated step-by-step on the overlay graph (sequential semantics).
func SimulateTxV2(ctx context.Context, g *Graph, events []Event) *SimulationResultV2 {
	return SimulateTxV2WithValidators(ctx, g, events, nil)
}

// SimulateTxV2WithValidators performs impact for multiple events using a composed delta.
// Validation is evaluated step-by-step on the overlay graph (sequential semantics).
func SimulateTxV2WithValidators(ctx context.Context, g *Graph, events []Event, validators []ReadableValidator) *SimulationResultV2 {
	result := &SimulationResultV2{
		BeforeRevision: g.Revision(),
		AfterRevision:  g.Revision(),
	}

	delta := NewOverlayDelta()
	for _, e := range events {
		overlay := NewOverlayGraph(g, delta)
		res := ValidateEventReadableWith(ctx, overlay, e, validators)
		if res.Cancelled || !res.Valid {
			result.PreValidate = res
			return result
		}
		delta = delta.Compose(EventToOverlayDelta(e))
	}

	result.PreValidate = &ValidationResult{
		Valid:    true,
		Errors:   []ValidationError{},
		Revision: g.Revision(),
	}

	result.BeforeImpact = ImpactFromEvents(ctx, g, events)
	result.Delta = delta
	overlay := NewOverlayGraph(g, delta)
	result.AfterImpact = ImpactFromEventsReadable(ctx, overlay, events)
	return result
}
