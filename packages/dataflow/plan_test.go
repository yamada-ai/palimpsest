package dataflow

import (
	"slices"
	"testing"

	p "github.com/user/palimpsest"
)

func rows(id p.NodeID, port string) Binding { return Binding{From: id, Port: port, Role: Rows} }
func TestRolesAndProjection(t *testing.T) {
	src := []p.NodeID{"T"}
	a := Op{"z", []Binding{rows("T", "left"), rows("T", "right"),
		{"T", "left", 1, Key, "x"}, {"T", "left", 2, Measure, "x"}, {"T", "right", 1, Match, "x"}}}
	next := Op{"a", []Binding{rows("z", "data")}}
	q, err := Compile(src, []Op{next, a})
	if err != nil {
		t.Fatal(err)
	}
	a.Inputs[0].Port = "mutated"
	if !slices.Equal(q.Order, []p.NodeID{"z", "a"}) || q.Inputs["z"][0].Port != "left" || len(q.Inputs["z"]) != 5 || len(q.ExplainEdges()) != 3 {
		t.Fatalf("%+v", q)
	}
}
func TestReject(t *testing.T) {
	for _, ops := range [][]Op{
		{{"a", []Binding{rows("a", "p")}}},
		{{"a", []Binding{rows("b", "p")}}, {"b", []Binding{rows("a", "q")}}},
		{{"a", []Binding{rows("unknown", "p")}}},
		{{"a", []Binding{{"T", "p", 1, Measure, "x"}}}},
		{{"a", []Binding{rows("T", "p"), {"T", "p", 0, Key, "x"}}}},
	} {
		if _, err := Compile([]p.NodeID{"T"}, ops); err == nil {
			t.Fatalf("accepted %+v", ops)
		}
	}
}
