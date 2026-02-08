package expr

import (
	"testing"

	core "github.com/user/palimpsest"
)

type registryResolver struct {
	refs map[string]core.NodeID
}

func (r registryResolver) ResolveRef(namespace string, path []string) (core.NodeID, bool) {
	key := namespace + ":" + joinPath(path)
	id, ok := r.refs[key]
	return id, ok
}

func (r registryResolver) ResolveEntityField(entityID core.NodeID, column string) (core.NodeID, bool) {
	key := string(entityID) + "." + column
	id, ok := r.refs[key]
	return id, ok
}

func TestRegistryRecompileByRef(t *testing.T) {
	resolver := registryResolver{
		refs: map[string]core.NodeID{
			"field:known": "field:known",
		},
	}
	reg := NewRegistry(resolver)

	rec := reg.Register("expr:calc", "field:out", `SUM($field:known, $field:missing)`)
	if rec.Summary == nil || len(rec.Summary.Unresolved) != 1 {
		t.Fatalf("expected unresolved ref, got %+v", rec.Summary)
	}
	if !contains(reg.UnresolvedKeys(), "field:missing") {
		t.Fatalf("expected unresolved index to include field:missing")
	}

	// Resolve the missing ref and recompile.
	resolver.refs["field:missing"] = "field:missing"
	reg.SetResolver(resolver)
	results := reg.RecompileByRef("field:missing")
	if len(results) != 1 {
		t.Fatalf("expected 1 recompiled record, got %d", len(results))
	}

	newRec, _ := reg.Get("expr:calc")
	if newRec.Summary == nil || len(newRec.Summary.Unresolved) != 0 {
		t.Fatalf("expected unresolved refs to be cleared, got %+v", newRec.Summary.Unresolved)
	}
	if contains(reg.UnresolvedKeys(), "field:missing") {
		t.Fatalf("expected unresolved index to be cleared")
	}
}

func contains(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}
