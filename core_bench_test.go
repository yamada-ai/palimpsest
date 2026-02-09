package palimpsest

import (
	"context"
	"fmt"
	"testing"
)

type benchSpec struct {
	name  string
	nodes int
	edges int
}

var benchSpecs = []benchSpec{
	{name: "N10k_M30k", nodes: 10000, edges: 30000},
	{name: "N50k_M150k", nodes: 50000, edges: 150000},
}

func buildBenchLog(nodes, edges int) *EventLog {
	log := NewEventLog()
	for i := 0; i < nodes; i++ {
		id := NodeID(fmt.Sprintf("n:%d", i))
		log.Append(Event{Type: EventNodeAdded, NodeID: id, NodeType: NodeField})
	}
	for i := 0; i < edges; i++ {
		from := i % nodes
		to := (i*7 + 1) % nodes
		if from == to {
			to = (to + 1) % nodes
		}
		log.Append(Event{Type: EventEdgeAdded, FromNode: NodeID(fmt.Sprintf("n:%d", from)), ToNode: NodeID(fmt.Sprintf("n:%d", to)), Label: LabelUses})
	}
	return log
}

func buildDenseLog(nodes int, ratio int) *EventLog {
	// Edge density: edges = nodes * ratio.
	// Max unique edges is nodes*(nodes-1); current ratios stay below this.
	edges := nodes * ratio
	log := NewEventLog()
	for i := 0; i < nodes; i++ {
		id := NodeID(fmt.Sprintf("n:%d", i))
		log.Append(Event{Type: EventNodeAdded, NodeID: id, NodeType: NodeField})
	}
	seen := make(map[edgeKey]struct{}, edges)
	added := 0
	for from := 0; from < nodes && added < edges; from++ {
		for offset := 1; offset < nodes && added < edges; offset++ {
			to := (from + offset) % nodes
			edge := Edge{From: NodeID(fmt.Sprintf("n:%d", from)), To: NodeID(fmt.Sprintf("n:%d", to)), Label: LabelUses}
			key := edgeKeyOf(edge)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			log.Append(Event{Type: EventEdgeAdded, FromNode: edge.From, ToNode: edge.To, Label: edge.Label})
			added++
		}
	}
	return log
}

func buildRelationMixLog(nodes int, relEvery int) *EventLog {
	log := NewEventLog()
	for i := 0; i < nodes; i++ {
		id := NodeID(fmt.Sprintf("n:%d", i))
		nodeType := NodeField
		if relEvery > 0 && i%relEvery == 0 {
			nodeType = NodeRelation
		}
		log.Append(Event{Type: EventNodeAdded, NodeID: id, NodeType: nodeType})
	}
	// Relation nodes act as intermediates between non-relation nodes.
	for i := 0; i < nodes-1; i++ {
		cur := NodeID(fmt.Sprintf("n:%d", i))
		next := NodeID(fmt.Sprintf("n:%d", i+1))
		label := LabelUses

		// If next is a relation node, link through it to the following node.
		if relEvery > 0 && (i+1)%relEvery == 0 && i+2 < nodes {
			log.Append(Event{Type: EventEdgeAdded, FromNode: cur, ToNode: next, Label: label})
			skip := NodeID(fmt.Sprintf("n:%d", i+2))
			log.Append(Event{Type: EventEdgeAdded, FromNode: next, ToNode: skip, Label: label})
			i++ // skip the relation node as we've already linked through it
			continue
		}

		log.Append(Event{Type: EventEdgeAdded, FromNode: cur, ToNode: next, Label: label})
	}
	return log
}

func buildAttrLog(nodes, edges, attrKeys int) *EventLog {
	log := NewEventLog()
	for i := 0; i < nodes; i++ {
		id := NodeID(fmt.Sprintf("n:%d", i))
		attrs := make(Attrs, attrKeys)
		for k := 0; k < attrKeys; k++ {
			attrs[fmt.Sprintf("k%d", k)] = VNumber(float64(k))
		}
		log.Append(Event{Type: EventNodeAdded, NodeID: id, NodeType: NodeField, Attrs: attrs})
	}
	for i := 0; i < edges; i++ {
		from := i % nodes
		to := (i*7 + 1) % nodes
		if from == to {
			to = (to + 1) % nodes
		}
		log.Append(Event{Type: EventEdgeAdded, FromNode: NodeID(fmt.Sprintf("n:%d", from)), ToNode: NodeID(fmt.Sprintf("n:%d", to)), Label: LabelUses})
	}
	return log
}

func buildChainLog(nodes int) *EventLog {
	// Deep path: n:0 -> n:1 -> ... -> n:(nodes-1)
	log := NewEventLog()
	for i := 0; i < nodes; i++ {
		id := NodeID(fmt.Sprintf("n:%d", i))
		log.Append(Event{Type: EventNodeAdded, NodeID: id, NodeType: NodeField})
	}
	for i := 0; i < nodes-1; i++ {
		log.Append(Event{
			Type:     EventEdgeAdded,
			FromNode: NodeID(fmt.Sprintf("n:%d", i)),
			ToNode:   NodeID(fmt.Sprintf("n:%d", i+1)),
			Label:    LabelUses,
		})
	}
	return log
}

func buildHubLog(nodes int) *EventLog {
	// Worst-case-ish: one hub node depends to all others.
	log := NewEventLog()
	for i := 0; i < nodes; i++ {
		id := NodeID(fmt.Sprintf("n:%d", i))
		log.Append(Event{Type: EventNodeAdded, NodeID: id, NodeType: NodeField})
	}
	// Hub: n:0 -> n:1..n:(nodes-1)
	for i := 1; i < nodes; i++ {
		log.Append(Event{
			Type:     EventEdgeAdded,
			FromNode: "n:0",
			ToNode:   NodeID(fmt.Sprintf("n:%d", i)),
			Label:    LabelUses,
		})
	}
	return log
}

func BenchmarkReplay(b *testing.B) {
	for _, spec := range benchSpecs {
		spec := spec
		b.Run(spec.name, func(b *testing.B) {
			log := buildBenchLog(spec.nodes, spec.edges)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = ReplayLatest(log)
			}
		})
	}
}

func BenchmarkReplayWithAttrs(b *testing.B) {
	attrKeys := []int{1, 5, 20}
	for _, spec := range benchSpecs {
		spec := spec
		b.Run(spec.name, func(b *testing.B) {
			for _, keys := range attrKeys {
				keys := keys
				b.Run(fmt.Sprintf("Attrs%d", keys), func(b *testing.B) {
					log := buildAttrLog(spec.nodes, spec.edges, keys)
					b.ReportAllocs()
					b.ResetTimer()
					for i := 0; i < b.N; i++ {
						_ = ReplayLatest(log)
					}
				})
			}
		})
	}
}

func BenchmarkImpact(b *testing.B) {
	ctx := context.Background()
	for _, spec := range benchSpecs {
		spec := spec
		b.Run(spec.name, func(b *testing.B) {
			log := buildBenchLog(spec.nodes, spec.edges)
			g := ReplayLatest(log)
			nodeIDs := make([]NodeID, 0, spec.nodes)
			for i := 0; i < spec.nodes; i++ {
				nodeIDs = append(nodeIDs, NodeID(fmt.Sprintf("n:%d", i)))
			}
			event := Event{Type: EventAttrUpdated, Attrs: Attrs{"touched": VBool(true)}}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				event.NodeID = nodeIDs[i%len(nodeIDs)]
				_ = ImpactFromEvent(ctx, g, event)
			}
		})
	}
}

func BenchmarkImpactEdgeDensity(b *testing.B) {
	ctx := context.Background()
	ratios := []int{1, 3, 10}
	for _, spec := range benchSpecs {
		spec := spec
		b.Run(spec.name, func(b *testing.B) {
			for _, ratio := range ratios {
				ratio := ratio
				b.Run(fmt.Sprintf("MperN%d", ratio), func(b *testing.B) {
					log := buildDenseLog(spec.nodes, ratio)
					g := ReplayLatest(log)
					event := Event{Type: EventAttrUpdated, NodeID: "n:0", Attrs: Attrs{"touched": VBool(true)}}
					b.ReportAllocs()
					b.ResetTimer()
					for i := 0; i < b.N; i++ {
						_ = ImpactFromEvent(ctx, g, event)
					}
				})
			}
		})
	}
}

func BenchmarkImpactWorstCase(b *testing.B) {
	ctx := context.Background()
	for _, spec := range benchSpecs {
		spec := spec
		b.Run(spec.name, func(b *testing.B) {
			b.Run("Hub", func(b *testing.B) {
				log := buildHubLog(spec.nodes)
				g := ReplayLatest(log)
				event := Event{Type: EventAttrUpdated, NodeID: "n:0", Attrs: Attrs{"touched": VBool(true)}}
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					_ = ImpactFromEvent(ctx, g, event)
				}
			})
			b.Run("Chain", func(b *testing.B) {
				log := buildChainLog(spec.nodes)
				g := ReplayLatest(log)
				event := Event{Type: EventAttrUpdated, NodeID: "n:0", Attrs: Attrs{"touched": VBool(true)}}
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					_ = ImpactFromEvent(ctx, g, event)
				}
			})
		})
	}
}

func BenchmarkSimulateEvent(b *testing.B) {
	ctx := context.Background()
	for _, spec := range benchSpecs {
		spec := spec
		b.Run(spec.name, func(b *testing.B) {
			log := buildBenchLog(spec.nodes, spec.edges)
			g := ReplayLatest(log)
			event := Event{Type: EventAttrUpdated, NodeID: NodeID("n:42"), Attrs: Attrs{"touched": VBool(true)}}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if res := SimulateEvent(ctx, g, event); res.Error != nil {
					b.Fatalf("simulate error: %v", res.Error)
				}
			}
		})
	}
}

func BenchmarkSimulateEventV2(b *testing.B) {
	ctx := context.Background()
	for _, spec := range benchSpecs {
		spec := spec
		b.Run(spec.name, func(b *testing.B) {
			log := buildBenchLog(spec.nodes, spec.edges)
			g := ReplayLatest(log)
			event := Event{Type: EventAttrUpdated, NodeID: NodeID("n:42"), Attrs: Attrs{"touched": VBool(true)}}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = SimulateEventV2(ctx, g, event)
			}
		})
	}
}

func BenchmarkSimulateTx(b *testing.B) {
	ctx := context.Background()
	txSizes := []int{1, 10, 100}
	for _, spec := range benchSpecs {
		spec := spec
		b.Run(spec.name, func(b *testing.B) {
			nodeIDs := make([]NodeID, 0, spec.nodes)
			for i := 0; i < spec.nodes; i++ {
				nodeIDs = append(nodeIDs, NodeID(fmt.Sprintf("n:%d", i)))
			}
			for _, size := range txSizes {
				size := size
				b.Run(fmt.Sprintf("Tx%d", size), func(b *testing.B) {
					log := buildBenchLog(spec.nodes, spec.edges)
					g := ReplayLatest(log)
					events := make([]Event, 0, size)
					for i := 0; i < size; i++ {
						events = append(events, Event{
							Type:   EventAttrUpdated,
							NodeID: nodeIDs[i%len(nodeIDs)],
							Attrs:  Attrs{"touched": VBool(true)},
						})
					}
					b.ReportAllocs()
					b.ResetTimer()
					for i := 0; i < b.N; i++ {
						start := i % len(nodeIDs)
						for j := range events {
							events[j].NodeID = nodeIDs[(start+j)%len(nodeIDs)]
						}
						if res := SimulateTx(ctx, g, events); res.Error != nil {
							b.Fatalf("simulate tx error: %v", res.Error)
						}
					}
				})
			}
		})
	}
}

func BenchmarkSimulateTxV2(b *testing.B) {
	ctx := context.Background()
	txSizes := []int{1, 10, 100}
	for _, spec := range benchSpecs {
		spec := spec
		b.Run(spec.name, func(b *testing.B) {
			nodeIDs := make([]NodeID, 0, spec.nodes)
			for i := 0; i < spec.nodes; i++ {
				nodeIDs = append(nodeIDs, NodeID(fmt.Sprintf("n:%d", i)))
			}
			for _, size := range txSizes {
				size := size
				b.Run(fmt.Sprintf("Tx%d", size), func(b *testing.B) {
					log := buildBenchLog(spec.nodes, spec.edges)
					g := ReplayLatest(log)
					events := make([]Event, 0, size)
					for i := 0; i < size; i++ {
						events = append(events, Event{
							Type:   EventAttrUpdated,
							NodeID: nodeIDs[i%len(nodeIDs)],
							Attrs:  Attrs{"touched": VBool(true)},
						})
					}
					b.ReportAllocs()
					b.ResetTimer()
					for i := 0; i < b.N; i++ {
						start := i % len(nodeIDs)
						for j := range events {
							events[j].NodeID = nodeIDs[(start+j)%len(nodeIDs)]
						}
						res := SimulateTxV2(ctx, g, events)
						if res.PreValidate == nil || !res.PreValidate.Valid {
							b.Fatalf("simulate tx v2 invalid")
						}
					}
				})
			}
		})
	}
}

func BenchmarkImpactRelationMix(b *testing.B) {
	ctx := context.Background()
	mixes := []struct {
		label string
		every int
	}{
		{label: "None", every: 0},
		{label: "Every10", every: 10}, // 10%
		{label: "Every5", every: 5},   // 20%
	}
	for _, spec := range benchSpecs {
		spec := spec
		b.Run(spec.name, func(b *testing.B) {
			for _, mix := range mixes {
				mix := mix
				b.Run(mix.label, func(b *testing.B) {
					log := buildRelationMixLog(spec.nodes, mix.every)
					g := ReplayLatest(log)
					filter := &ImpactFilter{NodeTypes: map[NodeType]bool{NodeRelation: true}}
					event := Event{Type: EventAttrUpdated, NodeID: "n:0", Attrs: Attrs{"touched": VBool(true)}}
					b.ReportAllocs()
					b.ResetTimer()
					for i := 0; i < b.N; i++ {
						_ = ImpactFromEventFiltered(ctx, g, event, filter)
					}
				})
			}
		})
	}
}

func BenchmarkValidateEvent(b *testing.B) {
	ctx := context.Background()
	for _, spec := range benchSpecs {
		spec := spec
		b.Run(spec.name, func(b *testing.B) {
			log := buildBenchLog(spec.nodes, spec.edges)
			g := ReplayLatest(log)
			event := Event{Type: EventAttrUpdated, NodeID: NodeID("n:42"), Attrs: Attrs{"touched": VBool(true)}}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = ValidateEvent(ctx, g, event)
			}
		})
	}
}

func BenchmarkValidateFull(b *testing.B) {
	ctx := context.Background()
	for _, spec := range benchSpecs {
		spec := spec
		b.Run(spec.name, func(b *testing.B) {
			log := buildBenchLog(spec.nodes, spec.edges)
			g := ReplayLatest(log)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = Validate(ctx, g)
			}
		})
	}
}

func BenchmarkBuildGraphFromSnapshot(b *testing.B) {
	spec := benchSpec{name: "N50k_M150k", nodes: 50000, edges: 150000}
	intervals := []int{1000, 5000, 10000}
	for _, interval := range intervals {
		interval := interval
		b.Run(fmt.Sprintf("SnapEvery%d", interval), func(b *testing.B) {
			log := buildBenchLog(spec.nodes, spec.edges)
			latest := log.Len() - 1
			if latest < 0 {
				return
			}
			// Pick the latest snapshot boundary (k*interval - 1).
			k := (latest + 1) / interval
			rev := k*interval - 1
			if rev < 0 {
				rev = latest
			}
			snap := SnapshotFromLog(log, rev)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = ReplayFromSnapshot(snap, log, latest)
			}
		})
	}
}
