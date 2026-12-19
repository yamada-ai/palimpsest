package palimpsest_test

import (
	p "github.com/user/palimpsest"
	"github.com/user/palimpsest/packages/expr"
	"testing"
)

func TestHistoricalReplayAndEventIsolation(t *testing.T) {
	log := p.NewEventLog()
	obj := p.ObjectValue{"v": p.VString("A")}
	meta := map[string]string{"x": "A"}
	log.Append(p.Event{Type: p.EventNodeAdded, NodeID: "k", NodeType: p.NodeField, Attrs: p.Attrs{"a": obj}, TxMeta: meta})
	log.Append(p.Event{Type: p.EventAttrUpdated, NodeID: "k", Attrs: p.Attrs{"a": p.VString("B")}})
	meta["x"] = "C"
	obj["v"] = p.VString("C")
	got, _ := log.Get(0)
	got.TxMeta["x"] = "D"
	got.Attrs["a"].(p.ObjectValue)["v"] = p.VString("D")
	delete(log.Range(0, 1)[0].Attrs, "a")
	if p.Replay(log, 1).GetNode("k").Attrs["a"] != p.VString("B") {
		t.Fatal("bad latest")
	}
	a := p.Replay(log, 0).GetNode("k").Attrs["a"]
	again, _ := log.Get(0)
	if a.(p.ObjectValue)["v"] != p.VString("A") || again.TxMeta["x"] != "A" {
		t.Fatal("mutable history")
	}
}

type dataBoundaryResolver struct{}

func (dataBoundaryResolver) ResolveRef(ns string, path []string) (p.NodeID, bool) {
	if len(path) != 1 || path[0] == "missing" {
		return "", false
	}
	return p.NodeID(ns + ":" + path[0]), true
}
func (dataBoundaryResolver) ResolveEntityField(id p.NodeID, col string) (p.NodeID, bool) {
	return id + "." + p.NodeID(col), true
}
func TestNestedReferencesNotLost(t *testing.T) {
	for _, source := range []string{
		`FILTER($entity:T,$field:missing > 0)`,
		`LOOKUP($entity:T,$field:missing,"x")`,
		`FILTER($entity:T,LOOKUP($entity:missing,$field:k,"x") > 0)`,
	} {
		r := expr.NewRegistry(dataBoundaryResolver{})
		rec := r.Register("e", "y", source)
		if len(rec.Diagnostics) == 0 || len(r.UnresolvedKeys()) == 0 {
			t.Fatalf("lost %s", source)
		}
	}
}
