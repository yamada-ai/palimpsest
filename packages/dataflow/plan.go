// Package dataflow validates an already bound execution graph. It does not
// infer SQL reads from arbitrary text or execute user-supplied functions.
package dataflow

import (
	"fmt"
	"slices"

	p "github.com/user/palimpsest"
)

type Role string

const (
	Rows      Role = "rows" // existence and multiplicity, including COUNT(*)
	Key       Role = "key"
	Measure   Role = "measure"
	Predicate Role = "predicate"
	Match     Role = "match"
	Order     Role = "order"
	Context   Role = "context"
)

// Port identifies an input relation occurrence (e.g. each side of a self-join).
// Slot identifies one syntactic use within a port. A field can occur repeatedly.
type Binding struct {
	From  p.NodeID
	Port  string
	Slot  int
	Role  Role
	Field p.NodeID // empty for Rows, stable field/parameter ID otherwise
}
type Op struct {
	ID     p.NodeID
	Inputs []Binding
}
type Plan struct {
	Order  []p.NodeID // operators only, every predecessor before its consumer
	Inputs map[p.NodeID][]Binding
}

// Compile is called only after name and type resolution. It preserves all
// occurrences and requires an explicit Rows subscription for every input port.
// Unknown dependencies and same-cut recursion fail closed.
func Compile(sources []p.NodeID, ops []Op) (*Plan, error) {
	result := &Plan{Inputs: make(map[p.NodeID][]Binding)}
	known := map[p.NodeID]bool{}
	for _, s := range sources {
		if s == "" || known[s] {
			return nil, fmt.Errorf("invalid or duplicate source %q", s)
		}
		known[s] = true
	}
	ids := make([]p.NodeID, 0, len(ops))
	for _, op := range ops {
		if op.ID == "" || known[op.ID] || len(op.Inputs) == 0 {
			return nil, fmt.Errorf("invalid or duplicate operator %q", op.ID)
		}
		known[op.ID] = true
		ids = append(ids, op.ID)
		result.Inputs[op.ID] = slices.Clone(op.Inputs)
	}
	slices.Sort(ids)
	type slotID struct {
		port string
		slot int
	}
	for _, id := range ids {
		src := map[string]p.NodeID{}
		row := map[string]bool{}
		used := map[slotID]bool{}
		for _, b := range result.Inputs[id] {
			k := slotID{b.Port, b.Slot}
			if !known[b.From] || b.Port == "" || b.Slot < 0 || used[k] ||
				(src[b.Port] != "" && src[b.Port] != b.From) {
				return nil, fmt.Errorf("%s: bad binding %+v", id, b)
			}
			used[k] = true
			src[b.Port] = b.From
			switch b.Role {
			case Rows:
				if b.Field != "" || row[b.Port] {
					return nil, fmt.Errorf("%s: bad rows subscription %s", id, b.Port)
				}
				row[b.Port] = true
			case Key, Measure, Predicate, Match, Order, Context:
				if b.Field == "" {
					return nil, fmt.Errorf("%s: missing field", id)
				}
			default:
				return nil, fmt.Errorf("%s: unknown role %s", id, b.Role)
			}
		}
		if len(row) != len(src) {
			return nil, fmt.Errorf("%s: missing rows subscription", id)
		}
	}
	color := map[p.NodeID]int{}
	var stack []p.NodeID
	var visit func(p.NodeID) error
	visit = func(v p.NodeID) error {
		bindings, isOp := result.Inputs[v]
		if !isOp || color[v] == 2 {
			return nil
		}
		if color[v] == 1 {
			loop := append(slices.Clone(stack[slices.Index(stack, v):]), v)
			return fmt.Errorf("same-cut cycle (consumer to provider): %v", loop)
		}
		stack = append(stack, v)
		color[v] = 1
		for _, b := range bindings {
			if err := visit(b.From); err != nil {
				return err
			}
		}
		stack = stack[:len(stack)-1]
		color[v] = 2
		result.Order = append(result.Order, v)
		return nil
	}
	for _, v := range ids {
		if err := visit(v); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// ExplainEdges is a lossy UI projection for predeclared source, field and
// Expression nodes. Union it with configuration edges. Never schedule from it.
func (q *Plan) ExplainEdges() []p.Event {
	var out []p.Event
	seen := map[[2]p.NodeID]bool{}
	for _, to := range q.Order {
		for _, b := range q.Inputs[to] {
			from := b.Field
			if b.Role == Rows {
				from = b.From
			}
			k := [2]p.NodeID{from, to}
			if !seen[k] {
				seen[k] = true
				out = append(out, p.Event{Type: p.EventEdgeAdded, FromNode: from, ToNode: to, Label: p.LabelUses})
			}
		}
	}
	return out
}
