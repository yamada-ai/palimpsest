# ADR-0009: Custom Validation Hooks

**Status:** Accepted  
**Scope:** core/validation (ValidateEventWith), API 層でのルール注入  

---

## Context

Palimpsest は core で最小限の整合性（dangling / 存在チェック）を保証する一方、  
実運用のドメインルール（FK制約、業務ルール、禁止操作など）はテナントや製品に依存する。

core がそれらを内包すると、拡張性が落ち、運用ごとの分岐が増える。

---

## Decision

- core は **汎用の前提チェックのみ**を実装する（dangling / existence）
- **ドメイン固有の検証は API 層で注入**する  
  - `ValidateEventWith(ctx, g, e, []Validator)` を使用
- core には **ルールの実装を追加しない**

追加で以下を固定する:

- **実行順序**: core の前提チェック → custom validators → （任意）全体監査 Validate
- **副作用禁止**: validators は Graph を mutate しない
- **フェーズ**: validators は PreApply / PostApply を宣言して実行される
- **結果型**: Reject / Warn / RepairPlan を返せる形にする（Valid bool だけにしない）

---

## Rationale

- テナント／製品ごとにルールが異なるため core で固定できない
- core を薄く保つことで変更影響を最小化
- API 層でルールを組み合わせ、順序や厳格性を制御できる
- フェーズと副作用制限を定めることで、検証の責務が分離される

---

## Consequences

- core は **フックの提供**に専念する
- ルールは API 側でユニットテストする
- core のテストは **フックが呼ばれること**に留める
- validators の入力と順序が仕様化されるため、API 側での一貫性が担保される

---

## Example (API layer)

```go
validators := []palimpsest.Validator{
    fkValidator,
    forbidDeleteValidator,
}

result := palimpsest.ValidateEventWith(ctx, g, event, validators)
if !result.Valid {
    // reject
}
```

---

## Validator Contract (minimal)

```
type Phase int
const (
    PreApply Phase = iota
    PostApply
)

type ValidationOutcome int
const (
    Reject ValidationOutcome = iota
    Warn
    Accept
)

type ValidationContext struct {
    Phase      Phase
    Event      Event
    Graph      *Graph     // before or after (by Phase)
    PreImpact  *ImpactResult
}

type ValidationResult struct {
    Outcome     ValidationOutcome
    Diagnostics []Diagnostic
    RepairPlan  *RepairPlan // optional
}
```

---

## Core rule inclusion (exception)

core に追加できるルールは以下を満たす場合のみ:

- 全テナントで普遍的
- グラフ健全性（soundness）に直結
- 外部実装では再現性や安全性が落ちる
