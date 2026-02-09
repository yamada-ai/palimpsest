package palimpsest

import (
	"context"
	"testing"
)

type readableValidatorFunc func(context.Context, Readable, Event) []ValidationError

func (f readableValidatorFunc) ValidateEvent(ctx context.Context, g Readable, e Event) []ValidationError {
	return f(ctx, g, e)
}

func TestSimulateTxV2RejectsInvalidSequence(t *testing.T) {
	g := NewGraph()
	g.addNode("a", NodeField, nil)

	events := []Event{
		{Type: EventNodeRemoved, NodeID: "a"},
		{Type: EventAttrUpdated, NodeID: "a", Attrs: Attrs{"x": VNumber(1)}},
	}

	res := SimulateTxV2(context.Background(), g, events)
	if res.PreValidate == nil || res.PreValidate.Valid {
		t.Fatalf("expected invalid tx sequence to be rejected")
	}
}

func TestSimulateTxV2AllowsDependentAdds(t *testing.T) {
	g := NewGraph()
	g.addNode("a", NodeField, nil)

	events := []Event{
		{Type: EventNodeAdded, NodeID: "b", NodeType: NodeField},
		{Type: EventEdgeAdded, FromNode: "a", ToNode: "b", Label: LabelUses},
	}

	res := SimulateTxV2(context.Background(), g, events)
	if res.PreValidate == nil || !res.PreValidate.Valid {
		t.Fatalf("expected valid tx sequence to pass")
	}
	if res.AfterImpact == nil {
		t.Fatalf("expected after impact to be computed")
	}
}

func TestSimulateTxV2CallsValidators(t *testing.T) {
	g := NewGraph()
	g.addNode("a", NodeField, nil)

	called := 0
	validator := readableValidatorFunc(func(ctx context.Context, r Readable, e Event) []ValidationError {
		called++
		return nil
	})

	events := []Event{{Type: EventAttrUpdated, NodeID: "a", Attrs: Attrs{"x": VNumber(1)}}}
	res := SimulateTxV2WithValidators(context.Background(), g, events, []ReadableValidator{validator})
	if res.PreValidate == nil || !res.PreValidate.Valid {
		t.Fatalf("expected validation to pass")
	}
	if called == 0 {
		t.Fatalf("expected validator to be called")
	}
}

func TestSimulateTxV2RejectsByValidator(t *testing.T) {
	g := NewGraph()
	g.addNode("a", NodeField, nil)

	validator := readableValidatorFunc(func(ctx context.Context, r Readable, e Event) []ValidationError {
		return []ValidationError{{Type: "custom_rule", NodeID: e.NodeID, Message: "blocked"}}
	})

	events := []Event{{Type: EventAttrUpdated, NodeID: "a", Attrs: Attrs{"x": VNumber(1)}}}
	res := SimulateTxV2WithValidators(context.Background(), g, events, []ReadableValidator{validator})
	if res.PreValidate == nil || res.PreValidate.Valid {
		t.Fatalf("expected validation to fail")
	}
	if len(res.PreValidate.Errors) == 0 || res.PreValidate.Errors[0].Type != "custom_rule" {
		t.Fatalf("expected custom validation error")
	}
}

func TestSimulateTxV2EdgeAddRemoveSequence(t *testing.T) {
	g := NewGraph()
	g.addNode("a", NodeField, nil)
	g.addNode("b", NodeField, nil)

	events := []Event{
		{Type: EventEdgeAdded, FromNode: "a", ToNode: "b", Label: LabelUses},
		{Type: EventEdgeRemoved, FromNode: "a", ToNode: "b", Label: LabelUses},
	}

	res := SimulateTxV2(context.Background(), g, events)
	if res.PreValidate == nil || !res.PreValidate.Valid {
		t.Fatalf("expected add/remove sequence to be valid")
	}
	if res.AfterImpact == nil {
		t.Fatalf("expected after impact to be computed")
	}
}
