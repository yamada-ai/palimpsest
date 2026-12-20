//go:build probe

// Observational tests against yamada-ai/palimpsest@12e2d9d.
// PASS means the behavior was reproduced. Invert assertions for a fix.
package palimpsest_test

import (
	"context"
	p "github.com/user/palimpsest"
	"github.com/user/palimpsest/packages/expr"
	"testing"
)

func TestObservedReplayHistory(t *testing.T) {
	log := p.NewEventLog()
	log.Append(p.Event{Type: p.EventNodeAdded, NodeID: "k", NodeType: p.NodeField, Attrs: p.Attrs{"kind": p.VString("A")}})
	log.Append(p.Event{Type: p.EventAttrUpdated, NodeID: "k", Attrs: p.Attrs{"kind": p.VString("B")}})
	read := func() p.Value { return p.Replay(log, 0).GetNode("k").Attrs["kind"] }
	first := read()
	p.Replay(log, 1)
	second := read()
	t.Logf("Replay(0) before and after Replay(1): %v -> %v", first, second)
	if first != p.VString("A") || second != p.VString("B") {
		t.Fatal("alias no longer reproduced")
	}
}

type resolver struct{}

func (resolver) ResolveRef(ns string, path []string) (p.NodeID, bool) {
	if len(path) != 1 || path[0] == "missing" {
		return "", false
	}
	return p.NodeID(ns + ":" + path[0]), true
}
func (resolver) ResolveEntityField(id p.NodeID, col string) (p.NodeID, bool) {
	return "field:" + id + "." + p.NodeID(col), true
}
func TestObservedFilterUnresolved(t *testing.T) {
	r := expr.NewRegistry(resolver{})
	rec := r.Register("expr:x", "field:y", `FILTER($entity:T, $field:missing > 0)`)
	t.Logf("diagnostics=%v unresolved=%v dependencies=%v", rec.Diagnostics, r.UnresolvedKeys(), rec.Summary.ExactDeps)
	if len(rec.Diagnostics) != 0 || len(r.UnresolvedKeys()) != 0 || len(rec.Summary.ExactDeps) != 1 {
		t.Fatal("missing-ref behavior changed")
	}
}
func TestObservedDynamicLookup(t *testing.T) {
	r := expr.NewRegistry(resolver{})
	rec := r.Register("expr:x", "field:y", `LOOKUP($entity:T,$field:k,$param:col)`)
	if len(rec.Diagnostics) > 0 || len(rec.Summary.SchemaDeps) != 1 {
		t.Fatal(rec.Diagnostics)
	}
	log := p.NewEventLog()
	for x, kind := range map[p.NodeID]p.NodeType{
		"entity:T": p.NodeEntity, "field:k": p.NodeField, "param:col": p.NodeParam,
		"expr:x": p.NodeExpression, "field:y": p.NodeField, "field:T.v": p.NodeField,
	} {
		log.Append(p.Event{Type: p.EventNodeAdded, NodeID: x, NodeType: kind})
	}
	log.Append(p.Event{Type: p.EventEdgeAdded, FromNode: "entity:T", ToNode: "field:T.v", Label: p.LabelDerives})
	for _, ev := range expr.BuildDepEvents(rec.Summary) {
		log.Append(ev)
	}
	g := p.ReplayLatest(log)
	hit := func(seed p.NodeID) bool {
		return p.ComputeImpact(context.Background(), g, []p.NodeID{seed}).Impacted["expr:x"]
	}
	t.Logf("entity seed reaches expression: %v, field seed: %v", hit("entity:T"), hit("field:T.v"))
	if !hit("entity:T") || hit("field:T.v") {
		t.Fatal("reach changed")
	}
}
func TestObservedCycle(t *testing.T) {
	log := p.NewEventLog()
	log.Append(p.Event{Type: p.EventNodeAdded, NodeID: "A", NodeType: p.NodeExpression})
	g := p.ReplayLatest(log)
	ev := p.Event{Type: p.EventEdgeAdded, FromNode: "A", ToNode: "A", Label: p.LabelUses}
	sim := p.SimulateTx(context.Background(), g, []p.Event{ev})
	if !sim.Applied || !sim.PostValidate.Valid || len(sim.PostImpact.Impacted) != 1 {
		t.Fatal("cycle behavior changed")
	}
	t.Log("uses self-loop accepted; impact terminates")
}
