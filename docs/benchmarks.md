# ベンチマーク

## 実行方法

```sh
GOCACHE=/tmp/go-build-cache go test -bench . -run '^$' -benchtime 5s ./...
```

### 注意

- `GOCACHE` is set to avoid permission issues in the default cache.
- ベンチはCPU/OSに依存します。絶対値より傾向を重視してください。

---

## 実行環境

- OS: macOS (darwin)
- CPU: Apple M1
- Go: `go1.25.1`

---

## 最新結果（一覧）

```
# Core
BenchmarkReplay/N10k_M30k-8               867   7.38ms/op   13.83MB/op   80,083 allocs/op
BenchmarkReplay/N50k_M150k-8              138  54.14ms/op   68.30MB/op  400,277 allocs/op
BenchmarkImpact/N10k_M30k-8           122,817  44.1µs/op     40.5KB/op      205 allocs/op
BenchmarkImpact/N50k_M150k-8            17,694 323.0µs/op    284.3KB/op      894 allocs/op
BenchmarkImpactWorstCase/N10k/Hub-8       1,798  3.71ms/op    5.51MB/op      343 allocs/op
BenchmarkImpactWorstCase/N10k/Chain-8     1,197  4.18ms/op    5.00MB/op   20,322 allocs/op
BenchmarkImpactWorstCase/N50k/Hub-8         324 19.43ms/op   24.22MB/op    1,126 allocs/op
BenchmarkImpactWorstCase/N50k/Chain-8       212 26.10ms/op   20.68MB/op  101,098 allocs/op
BenchmarkSimulateEvent/N10k_M30k-8        1,194  4.99ms/op    4.58MB/op   40,496 allocs/op
BenchmarkSimulateEvent/N50k_M150k-8         100 57.96ms/op   23.09MB/op  202,144 allocs/op
BenchmarkSimulateEventV2/N10k_M30k-8      50,794 119µs/op     131.7KB/op     801 allocs/op
BenchmarkSimulateEventV2/N50k_M150k-8      8,316 828µs/op     859.8KB/op   3,649 allocs/op
BenchmarkSimulateTx/N10k/Tx1-8               936  6.08ms/op    4.57MB/op   40,424 allocs/op
BenchmarkSimulateTx/N10k/Tx10-8            1,071  6.58ms/op    5.31MB/op   42,061 allocs/op
BenchmarkSimulateTx/N10k/Tx100-8             555 12.63ms/op   10.99MB/op   52,849 allocs/op
BenchmarkSimulateTx/N50k/Tx1-8               145 41.70ms/op   22.97MB/op  201,802 allocs/op
BenchmarkSimulateTx/N50k/Tx10-8              126 46.53ms/op   27.99MB/op  209,676 allocs/op
BenchmarkSimulateTx/N50k/Tx100-8              67 96.26ms/op   59.37MB/op  261,165 allocs/op
BenchmarkSimulateTxV2/N10k/Tx1-8           61,080 138µs/op     111.6KB/op     695 allocs/op
BenchmarkSimulateTxV2/N10k/Tx10-8           5,548 1.08ms/op     1.12MB/op   4,736 allocs/op
BenchmarkSimulateTxV2/N10k/Tx100-8            607 13.76ms/op   10.58MB/op  42,215 allocs/op
BenchmarkSimulateTxV2/N50k/Tx1-8            7,142 773µs/op     711.3KB/op   3,073 allocs/op
BenchmarkSimulateTxV2/N50k/Tx10-8             757  8.20ms/op    6.97MB/op  22,029 allocs/op
BenchmarkSimulateTxV2/N50k/Tx100-8            100 70.82ms/op   49.72MB/op 160,875 allocs/op
BenchmarkValidateEvent/N10k_M30k-8   105,838,724  55.7ns/op      48B/op       1 allocs/op
BenchmarkValidateEvent/N50k_M150k-8   95,466,784  56.1ns/op      48B/op       1 allocs/op
BenchmarkValidateFull/N10k_M30k-8        1,039  4.88ms/op    4.48MB/op   40,002 allocs/op
BenchmarkValidateFull/N50k_M150k-8          141 43.30ms/op   22.40MB/op  200,002 allocs/op

# Attrs size (ReplayWithAttrs)
BenchmarkReplayWithAttrs/N10k_M30k/Attrs1-8       784  6.68ms/op  13.35MB/op   70,083 allocs/op
BenchmarkReplayWithAttrs/N10k_M30k/Attrs5-8       978  8.01ms/op  13.35MB/op   70,083 allocs/op
BenchmarkReplayWithAttrs/N10k_M30k/Attrs20-8      703  7.33ms/op  13.35MB/op   70,083 allocs/op
BenchmarkReplayWithAttrs/N50k_M150k/Attrs1-8      100 54.61ms/op  65.90MB/op  350,277 allocs/op
BenchmarkReplayWithAttrs/N50k_M150k/Attrs5-8      100 63.13ms/op  65.90MB/op  350,277 allocs/op
BenchmarkReplayWithAttrs/N50k_M150k/Attrs20-8      90 60.53ms/op  65.90MB/op  350,277 allocs/op

# Snapshot + Tail Replay
BenchmarkBuildGraphFromSnapshot/SnapEvery1000-8    254 26.74ms/op  23.35MB/op  200,131 allocs/op
BenchmarkBuildGraphFromSnapshot/SnapEvery5000-8    250 22.01ms/op  23.35MB/op  200,131 allocs/op
BenchmarkBuildGraphFromSnapshot/SnapEvery10000-8   250 25.22ms/op  23.35MB/op  200,131 allocs/op

# Edge density (M/N)
BenchmarkImpactEdgeDensity/N10k_M30k/MperN1-8     1,668  3.27ms/op   5.51MB/op     344 allocs/op
BenchmarkImpactEdgeDensity/N10k_M30k/MperN3-8     1,456  4.80ms/op   6.48MB/op     346 allocs/op
BenchmarkImpactEdgeDensity/N10k_M30k/MperN10-8    1,202  5.22ms/op   9.86MB/op     353 allocs/op
BenchmarkImpactEdgeDensity/N50k_M150k/MperN1-8      315 23.66ms/op  24.22MB/op    1,127 allocs/op
BenchmarkImpactEdgeDensity/N50k_M150k/MperN3-8      248 25.68ms/op  29.02MB/op    1,129 allocs/op
BenchmarkImpactEdgeDensity/N50k_M150k/MperN10-8     211 28.52ms/op  45.83MB/op    1,136 allocs/op

# Relation mix (ImpactFromEventFiltered)
BenchmarkImpactRelationMix/N10k_M30k/None-8       1,623  3.70ms/op  4.13MB/op   20,242 allocs/op
BenchmarkImpactRelationMix/N10k_M30k/Every10-8    1,489  3.93ms/op  4.24MB/op   20,263 allocs/op
BenchmarkImpactRelationMix/N10k_M30k/Every5-8     1,563  4.15ms/op  4.35MB/op   20,272 allocs/op
BenchmarkImpactRelationMix/N50k_M150k/None-8        279 23.73ms/op 17.18MB/op  100,824 allocs/op
BenchmarkImpactRelationMix/N50k_M150k/Every10-8     270 22.94ms/op 17.62MB/op  100,871 allocs/op
BenchmarkImpactRelationMix/N50k_M150k/Every5-8      271 27.40ms/op 18.06MB/op  100,904 allocs/op
```

---

## 目的と読み方（短く）

- **なぜ測るか**: O(K) が効いているか／最悪ケースで破綻しないかを確認するため。
- **Impact**: 影響範囲に比例して増えるのが正常（O(K)）。
- **Worst-case (Hub/Chain)**: K≈N の上限。ここが許容範囲なら安心。
- **SimulateTx**: Tx長にほぼ線形ならOK。
- **ValidateEvent**: 定数時間で動けば仕様通り。
- **Replay / ValidateFull**: O(N+M) なのでスケール感の確認用。
- **Edge density**: M/N が増えても緩やかに増えるなら良い（爆発しないことを確認）。
- **Relation mix**: Relation ノードの混在で大崩れしないことを確認。
