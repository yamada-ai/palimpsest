# ADR-0010: Algebraic Delta Graphs (Overlay-based Simulation)

**Status:** Proposed  
**Scope:** simulation / sandbox / impact / validation  
**Goal:** SimulateEvent を O(N) → O(K) にする

---

## 0. なぜこれが必要か

現在の Palimpsest は Impact(BFS) 自体は O(K) で速いが、
SimulateEvent が Graph.Clone() に依存しているため O(N+M) が支配する。

**N=50k/M=150k で 45ms** は許容できても、
**N=500k で 450ms** に伸びると UI 即時プレビューが破綻する。

Clone を排除し、**差分合成（Delta）で投機的計算を行う**。

---

## 1. 理論: Delta は Monoid を成す

### 1.1 Delta の型（整合な定義）

Delta は「変更集合」ではなく、**型の整合が取れた写像の束**として定義する。

```
Delta = {
  A: NodeID ↦ NodeSnapshot        // added_nodes
  R: Set<NodeID>                  // removed_nodes
  ER: Set<NodeID>                 // edge-removed tombstone
  E+: Set<Edge>                   // added_edges
  E-: Set<Edge>                   // removed_edges
  U: NodeID ↦ AttrPatch           // updated_attrs (既存ノード用)
}

NodeSnapshot = { Type: NodeType, Attrs: Attrs }
AttrPatch    = Map<AttrKey, Value | ⊥>   // ⊥ は「削除」を表す（LWWで優先）
```

**重要な契約**
- `A` と `R` は同一 NodeID を同時に持たない（合成時に後勝ちで解決）
- `U` は「既存ノードへの差分」専用で、**新規ノードの初期 Attrs は A に入れる**
- `E+` / `E-` は Edge の集合（(from,to,label) の完全一致）
- `ER` は「再追加ノードの旧エッジを復活させない」ための tombstone

---

### 1.2 合成（Monoid 演算）

合成は「先に δ1 を適用し、その後 δ2 を適用した状態」を表す。
型整合を保つため、**相殺ルール（後勝ち）**を明示する。

#### ノード

```
A = (A1 patched by U2) \ R2 ⊕ A2
R = (R1 \ dom(A2)) ∪ R2
ER = (ER1 \ dom(A2)) ∪ (R1 ∩ dom(A2)) ∪ ER2
```

- `patched by U2` は「新規追加ノードへの更新は A 側に吸収」
- `A1 \ R2` は「後段で削除されたノードを追加として残さない」
- `⊕` は map の後勝ち merge
- `R1 \ dom(A2)` は「後段で再追加されたノードは削除から外れる」
- `ER` は「再追加で R から外れたノードの **旧エッジが復活しない**」ための tombstone

#### エッジ

```
E+ = ((E1+ \ E2-) \ incident_Δ(R2 ∪ ER2)) ∪ E2+
E- = ((E1- \ E2+) \ incident_Δ(A2)) ∪ E2-
```

- 追加後に削除された edge は消える（`E1+ \ E2-`）
- 削除後に再追加された edge は復活する（`E1- \ E2+`）
- `incident_Δ(X)` は **Δ 内の edge 集合に対する incident**（定義は 1.3）
- `incident_Δ(R2 ∪ ER2)` により「削除ノード／tombstone ノードの旧エッジは残らない」
- `incident_Δ(A2)` により「再追加ノードの incident edges を削除として残さない」

**設計注記**\n
ノードを再追加しても、元の incident edge を自動復活させるわけではない。\n
復活が必要な場合は、明示的に E+ を追加する方針。

#### 属性更新

```
U = (U1 \ dom(A2) \ R2) ⊕ U2
```

- `dom(A2)` を除外する理由: 新規ノードの初期値は A に属する
- `R2` を除外する理由: 削除ノードへの更新は無意味
- ⊥（削除）は **通常の値と同様に後勝ち**で伝播する（LWW）

---

### 1.3 incident の厳密定義（Δ内に閉じる）

**Monoid の閉性**を保つため、incident は **Δ 内の有限集合に閉じる**。
Overlay の意味論には Base を含む incident を使うが、合成演算は Δ 上で閉じる。

```
incident_Δ(X) = { e ∈ (E+ ∪ E-) | from(e) ∈ X ∨ to(e) ∈ X }
incident_G(G, X) = { e ∈ E(G) | from(e) ∈ X ∨ to(e) ∈ X }
```

- 合成で使うのは `incident_Δ`（有限集合なので集合演算が閉じる）
- Overlay の意味論で使うのは `incident_G`（Base の実エッジ集合）

**設計注記**\n
`incident_Δ` は Δ 内の変更集合に閉じるため、\n
「R に含まれるノードの incident edge が Δ に現れない」場合、\n
合成結果には反映されない。\n
このギャップは Overlay の `incident_G` で吸収する設計である。

---

### 1.4 Overlay（意味論）

Delta の意味論は `Overlay` で定義する。

```
Overlay(G, δ) = G' where

V' = (V \ R) ∪ dom(A)

E' = (E \ incident_G(G, R ∪ ER) \ E-) ∪ E+

Attrs'(n) =
  if n ∈ dom(A): A[n].Attrs
  else if n ∈ dom(U): apply_patch(Attrs(n), U[n])
  else Attrs(n)
```

`apply_patch` は AttrPatch を適用する関数（⊥ は削除）。

**重要:** Overlay の構築は O(1) だが、読み取りは Δ を参照する。
よって Read-path の定数係数は設計上のリスクとなる（後述）。

---

### 1.5 Monoid 証明（厳密）

以下、$\Delta$ を Delta 全体の集合、$\circ$ を合成演算とする。

#### 1.5.1 恒等元の存在

空 Delta を
$$
\delta_\varnothing = (\varnothing, \varnothing, \varnothing, \varnothing, \varnothing, \varnothing)
$$
とする。

任意の $\delta$ について、合成定義により
- ノード: $A = (A \text{ patched by } \varnothing) \setminus \varnothing \oplus \varnothing = A$,  
  $R = (R \setminus \varnothing) \cup \varnothing = R$,  
  $ER = (ER \setminus \varnothing) \cup \varnothing = ER$
- エッジ: $E^+ = ((E^+ \setminus \varnothing) \setminus incident_Δ(\varnothing)) \cup \varnothing = E^+$,  
         $E^- = ((E^- \setminus \varnothing) \setminus incident_Δ(\varnothing)) \cup \varnothing = E^-$
- 属性: $U = (U \setminus \varnothing \setminus \varnothing) \oplus \varnothing = U$

よって $\delta \circ \delta_\varnothing = \delta$ かつ $\delta_\varnothing \circ \delta = \delta$。

#### 1.5.2 結合律

任意の $\delta_1, \delta_2, \delta_3 \in \Delta$ に対して
$$(\delta_1 \circ \delta_2) \circ \delta_3 = \delta_1 \circ (\delta_2 \circ \delta_3)$$
を示す。

**(i) ノード成分**

$A$ は map の後勝ち merge と差集合で定義されている。
`patched by` は AttrPatch の合成であり、これは関数合成と同型で結合的。
差集合は集合演算の結合性・分配性に従う。従って $A$ 成分は結合的。

$R$ は $R = (R_1 \setminus dom(A_2)) \cup R_2$ 型であり、  
差集合・和集合の結合律により結合的。  
  
$ER$ は $ER = (ER_1 \setminus dom(A_2)) \cup (R_1 \cap dom(A_2)) \cup ER_2$ 型であり、  
差集合・和集合・共通部分の結合律により結合的。

**(ii) エッジ成分**

`incident_Δ(X)` は Δ 内の有限集合に閉じるため、
合成順序に依存せず、集合演算で完結する。

$E^+$ は
$$E^+ = ((E^+_1 \setminus E^-_2) \setminus incident_Δ(R_2 \cup ER_2)) \cup E^+_2$$
であり、差集合と和集合のみで構成されるため結合的。

$E^-$ は
$$E^- = ((E^-_1 \setminus E^+_2) \setminus incident_Δ(A_2)) \cup E^-_2$$
であり、同様に結合的。

**(iii) 属性更新**

$U$ は
$$U = (U_1 \setminus dom(A_2) \setminus R_2) \oplus U_2$$
であり、集合差と後勝ち merge の合成。
後勝ち merge は各キーごとに
$$((U_1 \oplus U_2) \oplus U_3)(x) = (U_1 \oplus (U_2 \oplus U_3))(x)$$
が成立するため結合的。

以上より、全成分で結合律が成立し、
$(\Delta, \circ, \delta_\varnothing)$ は Monoid を成す。

---

## 2. Differential Impact（差分影響分析）

### 2.1 現在の問題

```
SimulateEvent(G, e):
    G' = G.Clone()         // O(N+M) ← ここが遅い
    Apply(G', e)           // O(1)
    impact = BFS(G', e)    // O(K)
    return impact
```

### 2.2 新しいアプローチ

```
SimulateEvent(G, e):
    δ = EventToDelta(e)    // O(1)
    overlay = Overlay(G, δ) // O(1)
    impact = BFS(overlay, e) // O(K)
    return impact
```

**Clone() が消える。**
Overlay の構築は O(1)（Base へのポインタ + Delta）。

### 2.3 計算量の比較

| | 現在 | Overlay 方式 |
|---|---|---|
| SimulateEvent | O(N+M) + O(K) | **O(K)** |
| SimulateTx(n) | O(N+M) + O(n×K) | **O(n×K)** |
| メモリ | Graph 全体のコピー | **Delta のみ（O(n)）** |

### 2.4 複数未来の同時比較

```
future_A = Overlay(G, δ_A)  // 「フィールドAを消したら？」
future_B = Overlay(G, δ_B)  // 「フィールドBの型を変えたら？」
future_AB = Overlay(G, δ_A ∘ δ_B)  // 「両方やったら？」

impact_A  = BFS(future_A, seeds_A)
impact_B  = BFS(future_B, seeds_B)
impact_AB = BFS(future_AB, seeds_A ∪ seeds_B)
```

Clone 方式では未来の数だけ Graph を複製する必要があり、現実的ではない。

---

## 3. Go 実装（案）

### 3.1 Delta 型

```go
// Delta represents a set of changes to apply to a base graph.
// Delta is composable: two Deltas can be merged into one.
// Zero value is the identity (no changes).
 type Delta struct {
    AddedNodes   map[NodeID]deltaNode
    RemovedNodes map[NodeID]struct{}
    AddedEdges   map[edgeKey]Edge
    RemovedEdges map[edgeKey]Edge
    UpdatedAttrs map[NodeID]AttrPatch
 }

 type deltaNode struct {
    Type  NodeType
    Attrs Attrs
 }

 func NewDelta() *Delta { ... }

 // Compose merges another delta on top of this one.
 func (d *Delta) Compose(other *Delta) *Delta { ... }

 // EventToDelta converts a single event to a Delta.
 func EventToDelta(e Event) *Delta { ... }

 // EventsToDelta converts a transaction to a single Delta.
 func EventsToDelta(events []Event) *Delta { ... }
```

### 3.2 OverlayGraph

```go
// OverlayGraph presents a virtual view of base + delta without copying.
// Construction is O(1). Reads are O(1) with a delta check.
 type OverlayGraph struct {
    base  *Graph
    delta *Delta

    edgeIndexBuilt bool
    overlayOut     map[NodeID][]Edge
    overlayIn      map[NodeID][]Edge
    removedEdgeSet map[edgeKey]struct{}
 }

 func NewOverlayGraph(base *Graph, delta *Delta) *OverlayGraph { ... }
 func (o *OverlayGraph) buildEdgeIndex() { ... }
 func (o *OverlayGraph) HasNode(id NodeID) bool { ... }
 func (o *OverlayGraph) NodeTypeOf(id NodeID) (NodeType, bool) { ... }
 func (o *OverlayGraph) IncomingEdges(id NodeID) []Edge { ... }
 func (o *OverlayGraph) OutgoingEdges(id NodeID) []Edge { ... }
```

### 3.3 Readable Interface + Impact

```go
 type Readable interface {
    HasNode(id NodeID) bool
    NodeTypeOf(id NodeID) (NodeType, bool)
    IncomingEdges(id NodeID) []Edge
    OutgoingEdges(id NodeID) []Edge
 }

 func ImpactFromEventOnReadable(ctx context.Context, g Readable, event Event) *ImpactResult { ... }
```

**注記:** ここでは Impact/Validation が必要とする最小セットのみを掲載している。  
`GetAttrs` は現時点では必須ではなく、必要になったタイミングで追加する方針。

### 3.4 SimulateEventV2

```go
// SimulateEventV2 uses OverlayGraph instead of Clone.
func SimulateEventV2(ctx context.Context, base *Graph, event Event) *SimulationResultV2 {
    delta := EventToOverlayDelta(event)
    overlay := NewOverlayGraph(base, delta)
    impact := ImpactFromEventReadable(ctx, overlay, event)
    return &SimulationResultV2{Delta: delta, AfterImpact: impact}
}
```

---

## 4. Algebraic Sandbox（拡張）

Overlay を使うと、draft/commit/preview の管理が Delta 合成だけで可能。

```
base + committed + draft => Overlay
```

これにより **複数未来の同時比較**がメモリ数 KB で可能になる。

---

## 5. 理論的整理（簡易）

Event Monoid → Delta Monoid → Graph Category への準同型写像。

- `EventToDelta` は Monoid Homomorphism
- `Overlay` は Graph 作用

構造保存性があるため、部分計算のキャッシュや合成が自然に可能。

---

## 6. 性能予測（理論）

| 操作 | 現在 | 提案 | 高速化 |
|------|------|------|--------|
| SimulateEvent (N=50k) | 45ms | ~0.5ms | ~90x |
| SimulateTx(100) | 118ms | ~5ms | ~24x |
| Sandbox 構築 | 45ms | ~0.01ms | ~4500x |

---

## 7. 移行戦略

1. Readable interface を追加（Graph が実装）
2. OverlayGraph を追加（Readable 実装）
3. Impact/BFS を Readable 対応
4. SimulateEventV2 / SimulateTxV2 を追加
5. 旧 SimulateEvent を deprecated に

---

## 8. Risks / Constraints

- Overlay の read-path が BFS のホットパスに入る
- Attrs の merge semantics（nil / VNull / delete）の仕様固定が必要
- removed nodes の edge 消し込みをどう扱うか

---

## 9. Alternatives Rejected

- Persistent DS (HAMT): 実装/GC コストが高い
- Binary diff: BFS を直接実行できない
- Full differential dataflow: 汎用すぎて運用コストが高い

---

## 10. Open Questions

- AttrPatch の具体形式は？（set/unset vs merge）
- Overlay の edge index は lazy or eager?
- Readable で label フィルタを持つべきか？
