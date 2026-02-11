# ADR-0012: ZoneMap & Static Non-interference

**Status:** Proposed  
**Scope:** concurrency / multi-user safety / conflict detection  
**Goal:** BFS を回さずに「安全な同時変更」を判定する

---

## 0. Summary (one line)

Delta の Touch Set を Zone（弱連結成分）で近似し、Zone の不交差性で非干渉を O(|Touch|) で判定する。

---

## 1. Context / Motivation

複数ユーザーや AI が同時に Delta を提案する場合、
**干渉する変更**を早期に検出して合流可能性を判断したい。

BFS で完全な影響範囲を求めるのは正確だが、
競合判定のたびに BFS を回すのはコストが高い。

そこで **静的に安全側へ倒す判定**を導入する。

---

## 2. Definitions

### 2.1 Touch Set

Delta の Touch Set を次で定義する:

```
Touch(δ) =
  dom(A) ∪ R ∪ ER ∪ dom(U)
  ∪ {from(e) | e ∈ E+ ∪ E-}
  ∪ {to(e)   | e ∈ E+ ∪ E-}
```

Touch Set は「Δ が直接触れるノード集合」。

### 2.2 Zone

Zone は **弱連結成分**（undirected connectivity）による分割:

```
Zone: NodeID → ZoneID
```

同じ Zone に属するノード間には、向きを無視した経路が存在する。

---

## 3. Non-interference Condition

### 3.1 Sufficient Condition

```
Touch(δA) ∩ Touch(δB) = ∅  ⇒  δA と δB は非干渉
```

これは十分条件だが、必要条件ではない。
（同じノードでも独立属性を更新するなど）

### 3.2 Zone-based Relaxation

Touch Set が重なる代わりに Zone を比較する:

```
Zones(δ) = { Zone(v) | v ∈ Touch(δ) }
Zones(δA) ∩ Zones(δB) = ∅ ⇒ 非干渉
```

これにより、Touch Set を直接比較するよりも
**粗いが安全な判定**が O(|Touch|) で可能。

**注記:** Edge 追加/削除は endpoints が TouchSet に入るため、Zone 判定の安全性は維持される。

---

## 4. ZoneMap Maintenance

### 4.1 Union-Find

初期構築:
- 全ノードを単独集合で開始
- 各 edge (u,v) について Union(u,v)

計算量: O(N α(N))

### 4.2 Edge Add

```
Union(u, v)
```

計算量: O(α(N)) ≈ O(1)

### 4.3 Edge Remove

削除は Zone 分割を引き起こす可能性があるため、
Union-Find では直接対応できない。

**方針:**
- 削除時は dirty フラグを立てる
- 非干渉判定が必要なときに Rebuild

**dirty トリガー:**
- EdgeRemoved は必ず dirty
- NodeRemoved も dirty（incident edge の削除を伴うため）

```
if dirty:
  RebuildZones()
```

**運用方針（最小）:**
- Rebuild は **on-demand**（非干渉判定が必要なときのみ）
- Rebuild が重い場合は **バッチ/時間窓**で実施しても良い

---

## 5. Formal Properties

### 5.1 Safety

Zone-based 判定は **安全側**:

```
Zones(δA) ∩ Zones(δB) = ∅ ⇒ 非干渉
Zones が重なっても、実際には非干渉な場合がある（false positive）
```

**Sketch of proof (safety):**
Zone が disjoint なら、Touch(δA) と Touch(δB) の endpoints は異なる弱連結成分に属する。
TouchSet が disjoint である限り、同一ノード/同一端点への更新競合が発生しないため、順序に依存しない。
Zone 判定は TouchSet disjoint の十分条件を粗く近似するため、安全側の判定になる。
Edge 追加/削除は endpoints が TouchSet に含まれるため、この条件を破らない。

### 5.2 Compositionality

Zone 判定は Delta の合成に対して単調:

```
Zones(δ1 ∘ δ2) ⊇ Zones(δ1) ∪ Zones(δ2)
```

よって、合成後の Delta はより保守的に扱える。

---

## 6. Go Implementation Sketch

```go
// ZoneMap assigns each node to a zone (weakly connected component).
// Maintained by Union-Find. Dirty on edge removal.
type ZoneMap struct {
    parent []uint32
    rank   []uint8
    dirty  bool
}

func (z *ZoneMap) Find(id InternID) uint32 { ... }
func (z *ZoneMap) Union(a, b InternID) { ... }
func (z *ZoneMap) MarkDirty() { z.dirty = true }
func (z *ZoneMap) NeedsRebuild() bool { return z.dirty }
func (z *ZoneMap) Rebuild(g *ArenaGraph) { ... }

// Non-interference check
func AreNonInterfering(z *ZoneMap, a, b *DeltaCompact) bool { ... }
```

---

## 7. Risks

- Edge removalが頻繁だと Rebuild が増える
- Zone は粗いので false positive が出る

---

## 8. Alternatives

| 案 | 却下理由 |
|---|---|
| BFS every time | 高コスト | 
| Bloom Filter Reachability | 動的グラフで維持コストが高い | 

---

## 9. Success Criteria

- 非干渉判定が O(|Touch|) で完了
- 多数の Delta を同時に扱ってもパフォーマンス低下が小さい
