# ADR-0013: Zero-Allocation BFS (Compact Impact)

**Status:** Proposed  
**Scope:** impact computation / performance  
**Goal:** BFS のホットループ内 allocation を 0 にする（再利用前提）

---

## 0. Summary (one line)

InternID 空間で BFS を行い、ホットループ内の追加 allocation をなくす。ImpactResult への変換は API 境界で一度だけ行う。

---

## 1. Context / Motivation

現在の BFS は `map[NodeID]bool` や `[]NodeID` を多用し、
NodeID が string のため allocation が避けられない。

ArenaGraph + InternID が導入されると、
BFS は **整数配列 + bitset** で完結できる。

---

## 2. Compact Impact Model

### 2.1 Compact Result

```
ImpactResultCompact = {
  Seeds:   []InternID
  Visited: []InternID
  Parent:  []InternID  // parent[i] = predecessor, InvalidInternID if root
}
```

### 2.2 Conversion

Compact Result を API 層で文字列に変換:

```
ToImpactResult(intern Table) -> ImpactResult
```

ここでのみ string allocation を行う。

**用語注記:** 「ゼロアロケーション」は *ホットループ内* の追加 allocation がゼロ、
もしくは visited/parent/queue の**再利用前提**で per-call の allocation を抑えることを指す。

### 2.3 Buffer Reuse Policy

「zero-alloc」を厳密に満たすには、visited/parent/queue/result を使い回す必要がある。
そのための前提を以下に固定する。

- **per-call zero** は要求しない（初回は確保してよい）
- 以後は **再利用** して hot-loop では新規確保しない
- 呼び出し側で `BFSWorkspace` を持ち、サイズが足りない場合のみ再確保する

```
type BFSWorkspace struct {
  visited []uint64
  parent  []InternID
  queue   []InternID
  result  []InternID
}
```

**契約:** `BFSArena` 呼び出し前に `ws.ensureCapacity(N)` を満たすこと（`N = len(g.alive)`）。
容量不足のまま `ws.slice[:N]` を行うことは許容しない。

---

## 3. BFS with Bitset

Visited を bitset で管理:

```
visited := ws.visited[:(N+63)/64]
```

1 bit per node, N=50k で 6.25KB。

### 3.1 Queue / Parent Reuse

Queue は slice + head index で O(1) pop を保証する。
parent は `InvalidInternID` で初期化するが、再利用時は **書き込み済み index のみをリセット**する。

```
head := 0
for head < len(queue) {
  current := queue[head]
  head++
  ...
}
```

### 3.2 State Transition (Formal)

BFS の状態を (Q, V, P) とする。

- Q: queue（FIFO）
- V: visited bitset
- P: parent 配列

遷移は以下:

```
pop v from Q
for each u in Adj(v):
  if u ∉ V:
    V ← V ∪ {u}
    P[u] ← v
    push u to Q
```

**計算量:**
- BFS: O(K)
- bitset 操作: O(1)

---

## 4. Formal Equivalence

Compact BFS は通常 BFS と同値である。

### 4.1 Lemma (Reachability)

InternID 空間での BFS が到達可能集合を正しく列挙する。

```
Reach_G(S) = Reach_{ArenaGraph}(Intern(S))
```

### 4.2 Lemma (Evidence Path)

Parent 配列により最短経路を再構成できる。

```
Path(s → v) = reconstruct(parent, s, v)
```

この再構成は string 変換後でも保持される。

**Sketch of proof (shortest path):**
BFS は距離 d の層ごとに探索するため、初めて訪問された時点の parent は最短路の直前ノード。
parent を辿る再構成は最短経路長を保存する。

---

## 5. Go Implementation Sketch

```go
func BFSArena(ctx context.Context, g *ArenaGraph, seeds []InternID, ws *BFSWorkspace) *ImpactResultCompact {
    visited := ws.visited[:(len(g.alive)+63)/64]
    parent := ws.parent[:len(g.alive)]
    queue := ws.queue[:0]
    result := ws.result[:0]
    head := 0

    // seed init
    for _, s := range seeds { ... }

    for head < len(queue) {
        if ctx.Err() != nil { break }
        current := queue[head]; head++
        targets, _ := g.outgoing.Neighbors(current)
        for _, next := range targets { ... }
    }

    return &ImpactResultCompact{Seeds: seeds, Visited: result, Parent: parent}
}
```

---

## 6. Risks

- Parent 配列が N に比例するため、N が大きいとメモリ増加
- Compact → ImpactResult 変換のコストが境界に集中

---

## 7. Alternatives

| 案 | 却下理由 |
|---|---|
| map[NodeID]bool のまま | GC負荷が大きい |
| CGo / SIMD | 実装コストが高い |

---

## 8. Success Criteria

- BFS の hot-loop で allocation がゼロ（再利用前提）
- 既存 BFS と同一の ImpactResult を生成
