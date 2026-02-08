package expr

import (
	"sort"
	"strings"
	"sync"

	core "github.com/user/palimpsest"
)

// Record represents a compiled expression with its dependencies.
// Fields are treated as immutable snapshots.
type Record struct {
	ID          core.NodeID
	TargetField core.NodeID
	Source      string
	AST         *Node
	Summary     *DepSummary
	Diagnostics []Diagnostic
}

// Registry stores compiled expressions and tracks unresolved references.
// It is safe for concurrent use.
type Registry struct {
	mu         sync.RWMutex
	resolver   Resolver
	records    map[core.NodeID]*Record
	unresolved map[string]map[core.NodeID]struct{}
}

// NewRegistry creates a new expression registry.
func NewRegistry(resolver Resolver) *Registry {
	return &Registry{
		resolver:   resolver,
		records:    make(map[core.NodeID]*Record),
		unresolved: make(map[string]map[core.NodeID]struct{}),
	}
}

// Register parses and analyzes an expression and stores the compiled record.
// It replaces any existing record for the same ID.
func (r *Registry) Register(id, targetField core.NodeID, source string) *Record {
	r.mu.Lock()
	defer r.mu.Unlock()

	prev := r.records[id]
	if prev != nil && prev.Summary != nil {
		r.removeUnresolvedLocked(id, prev.Summary)
	}

	rec := r.compileLocked(id, targetField, source)
	r.records[id] = rec
	if rec.Summary != nil {
		r.addUnresolvedLocked(id, rec.Summary)
	}
	return rec
}

// SetResolver replaces the resolver used for compilation.
func (r *Registry) SetResolver(resolver Resolver) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.resolver = resolver
}

// Get returns the compiled record for an expression ID.
// The returned record should be treated as read-only.
func (r *Registry) Get(id core.NodeID) (*Record, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rec, ok := r.records[id]
	return rec, ok
}

// UnresolvedKeys returns all unresolved reference keys.
// Keys are in "namespace:path" format.
func (r *Registry) UnresolvedKeys() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	keys := make([]string, 0, len(r.unresolved))
	for key := range r.unresolved {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// RecompileByRef recompiles expressions that reference the given unresolved ref key.
// The key format is "namespace:path" (same as $namespace:path).
func (r *Registry) RecompileByRef(refKey string) []*Record {
	r.mu.Lock()
	defer r.mu.Unlock()

	ids := r.unresolved[refKey]
	if len(ids) == 0 {
		return nil
	}

	results := make([]*Record, 0, len(ids))
	for id := range ids {
		prev := r.records[id]
		if prev == nil {
			continue
		}
		r.removeUnresolvedLocked(id, prev.Summary)
		rec := r.compileLocked(prev.ID, prev.TargetField, prev.Source)
		r.records[id] = rec
		if rec.Summary != nil {
			r.addUnresolvedLocked(id, rec.Summary)
		}
		results = append(results, rec)
	}
	return results
}

func (r *Registry) compileLocked(id, targetField core.NodeID, source string) *Record {
	ast, parseDiags := Parse(source)
	var summary *DepSummary
	diags := append([]Diagnostic{}, parseDiags...)
	if ast != nil {
		summary = Analyze(ast, r.resolver, id, targetField)
		if len(summary.Diagnostics) > 0 {
			diags = append(diags, summary.Diagnostics...)
		}
	}
	return &Record{
		ID:          id,
		TargetField: targetField,
		Source:      source,
		AST:         ast,
		Summary:     summary,
		Diagnostics: diags,
	}
}

func (r *Registry) addUnresolvedLocked(id core.NodeID, summary *DepSummary) {
	for _, u := range summary.Unresolved {
		key := refKey(u.Namespace, u.Path)
		set := r.unresolved[key]
		if set == nil {
			set = make(map[core.NodeID]struct{})
			r.unresolved[key] = set
		}
		set[id] = struct{}{}
	}
}

func (r *Registry) removeUnresolvedLocked(id core.NodeID, summary *DepSummary) {
	for _, u := range summary.Unresolved {
		key := refKey(u.Namespace, u.Path)
		set := r.unresolved[key]
		if set == nil {
			continue
		}
		delete(set, id)
		if len(set) == 0 {
			delete(r.unresolved, key)
		}
	}
}

func refKey(namespace string, path []string) string {
	return namespace + ":" + strings.Join(path, ".")
}
