# ADR-0011: Arena Graph & Interning (CSR Physical Layer)

**Status:** Proposed  
**Scope:** graph storage / replay / impact hot path  
**Goal:** メモリ削減 + BFS のキャッシュ効率を最大化

---

## 0. Summary (one line)

NodeID を InternID に圧縮し、CSR（Compressed Sparse Row）で隣接リストを連続メモリに配置して、BFS のキャッシュミスを最小化する。

---

## 1. Context / Motivation

現状の Graph は `map[NodeID]*Node` を中心とした pointer-chase 構造で、BFS のホットパスに以下の問題がある。

- `map` 参照 → hash → bucket → pointer → Node → slice header → array → Edge → string
- 1 edge を読むのに複数のキャッシュラインに分散
- NodeID が string のため、Edge 1本あたり文字列参照が2つ
- GC が大量のポインタをスキャン

BFS の本質は「隣接ノードの列挙」なので、必要なのは次の2つだけ:

1. ノード ID から隣接リストの開始位置への O(1) 参照
2. 連続した配列から隣接ノードを列挙すること

CSR はこの条件を満たす。

---

## 2. Data Model

### 2.1 Interning

```
InternID: uint32

InternTable: NodeID(string) ↔ InternID(uint32)
```

**契約**
- 外部 API は NodeID（string）を保持
- 内部は InternID を使用
- 変換は境界層に集中

**安定性 / ライフサイクル**
- InternID の**安定性はスナップショット単位**で保証する（同一 snapshot lineage 内で不変）。
- Snapshot を再構築する場合は **InternTable を同時に再構築**し、ID の再割当は許容。
- 削除された NodeID は **InternTable から除去しない**（ID の再利用はしない）。
  これにより「削除→再追加」が別 ID になることを防ぐ。
- メモリ上限は「そのテナントで作られた一意 NodeID の総数」に比例する。
  これが許容できない場合は **InternTable の永続化＋明示的な compaction** を別途検討する。

### 2.2 CSR Layout

```
Outgoing CSR:
  Offsets: [0, 3, 5, 5, 8, ...]   // node i の隣接は Targets[Offsets[i]..Offsets[i+1])
  Targets: [4, 7, 12, 2, 9, ...]  // InternID
  Labels:  [0, 0, 1, 0, 2, ...]   // EdgeLabelID (uint8)

Incoming CSR:
  同様（逆引き用）
```

### 2.3 Node Metadata

```
NodeMeta = { Type: NodeType, AttrOffset: uint32 }
AttrsPool: packed key/value (後続ADRでValue Pool化)
```

**契約**
- ArenaGraph は immutable（構築後に変更しない）
- 変更は Delta + Overlay で処理する

---

## 3. Complexity & Memory

### 3.1 O(1) Neighbor Access

`Targets[Offsets[i]..Offsets[i+1])` は連続配列。
CPU が prefetch できるため cache-miss が激減する。

### 3.2 メモリ試算

N=50k, M=200k:

- InternTable: ~1.7MB
- Node Array: ~0.25MB
- Outgoing CSR: ~1.2MB
- Incoming CSR: ~1.2MB
- Attrs Pool: ~1.5MB

合計 ~6MB（現行 60MB+ から 10x 以上削減）

---

## 4. Formalization (CSR as adjacency function)

CSR は以下の関数を具現化するデータ構造:

```
Adj: InternID → [InternID]
Adj(i) = Targets[Offsets[i] .. Offsets[i+1])
```

この `Adj` は BFS の遷移関数と一致する:

```
BFS step: Q' = ⋃_{v ∈ Q} Adj(v)
```

CSR は `Adj` の実体を連続メモリで実現するため、
BFS が **配列線形走査**として実行できる。

### 4.2 Well-formedness

CSR が有効である条件を明記する:

```
Offsets[0] = 0
Offsets[i] ≤ Offsets[i+1]  for all i
Offsets[|V|] = len(Targets) = len(Labels)
```

この条件下で `Adj(i)` は全ノードに対して定義され、境界外参照が起きない。

---

## 5. Go Implementation Sketch

### 5.1 InternTable

- Go では DCL が安全でないため **RWMutex で read-mostly** にする
- Write は Replay/Build のみ

### 5.2 ArenaGraphBuilder

- EventLog を順に適用して InternID 空間に map を構築
- Build で CSR に圧縮
- Build は O(N+M)

### 5.3 ArenaGraph

- `Neighbors(id)` で slice を返す（zero-copy）
- `HasNode`, `NodeTypeOf` は `alive[]` の bool 参照

---

## 6. Compatibility / Integration Plan

1. Graph と ArenaGraph を併存
2. Readable を ArenaGraph に実装
3. Impact は Readable を通して動くため互換性維持
4. Replay は `ReplayLatestArena` で新規 API を追加
5. V2 Overlay は ArenaGraph を base として利用可能

---

## 7. Risks

- InternTable の責務が曖昧だと境界層が破綻する
- Attrs Pool の設計が遅れると string/any が残り GC がボトルネック
- CSR は immutable 前提なので、差分は必ず Overlay を経由する必要
- InternTable を再構築すると InternID が変わるため、**InternID を永続化する設計は採用しない**

---

## 8. Alternatives

| 案 | 却下理由 |
|---|---|
| map + slice のまま最適化 | キャッシュ効率が限界 | 
| HAMT/Persistent DS | GC/ポインタが多い | 
| Graph DB | レイテンシが 1000x 高い |

---

## 9. Success Criteria

- BFS の hot-loop alloc がゼロになる（再利用前提）
- 同規模でメモリ使用量が 1/10 に削減
- N=100k 以上でも BFS が 0.1ms〜0.5ms に収まる
