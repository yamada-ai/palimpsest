# 販売管理シナリオ: 商品マスタ変更を安全に運用する

## 0. 本文書の目的

楽楽販売系の運用で一般的な「商品マスタ」画面を題材に、
Palimpsest が `変更安全性 + 変更スループット` をどう提供するかを
具体シナリオとして定義する。

---

## 1. 対象画面と操作モデル（抽象化）

商品マスタには、少なくとも次の操作タイプが存在する。

1. `一覧`
- 商品の検索、並び替え、フィルタ、保存検索

2. `登録（単票）`
- 新規商品の登録、個別編集

3. `登録（一括）`
- CSV/Excel などによるインポート

4. `参照表示`
- 参照先（勘定科目、カテゴリ）を名称表示

本シナリオでは、これらを UI 実装の細部ではなく
「変更影響が発生する操作」として扱う。

---

## 2. 想定データモデル（最小）

### 2.1 Entity: 商品

- `商品ID`: string（カスタムフォーマット、例: `S-{seq:08}`）
- `区分`: enum（例: 販売品/作業/仕入販売）
- `カテゴリID`: reference -> `カテゴリ`
- `品目名`: string
- `数量単位`: enum（例: 台/式/個）
- `単価`: number（通貨）
- `勘定科目コード`: reference -> `勘定科目.コード`

### 2.2 Entity: 勘定科目

- `コード`: PK
- `名称`: string

### 2.3 Entity: カテゴリ

- `カテゴリID`: PK
- `名称`: string

---

## 3. グラフ表現（Palimpsest）

### 3.1 ノード

- `entity:product`
- `field:product.product_id`
- `field:product.division`
- `field:product.category_id`
- `field:product.unit`
- `field:product.unit_price`
- `field:product.account_code`
- `entity:account`
- `field:account.code`
- `field:account.name`
- `view:product.list`
- `form:product.create`
- `import:product.bulk_create`
- `search:product.saved_query.default`

### 3.2 エッジ（例）

- `field:product.account_code --constrains--> field:account.code`
- `field:product.category_id --constrains--> entity:category`
- `field:product.unit_price --uses--> view:product.list`
- `field:product.division --uses--> search:product.saved_query.default`
- `entity:product --derives--> form:product.create`
- `entity:product --derives--> import:product.bulk_create`

---

## 4. 変更シナリオ（デモ本体）

## 4.1 シナリオA: 勘定科目参照仕様の変更

### 変更

- `field:product.account_code` の参照先ルール変更
  - 例: 許容コード体系を刷新

### 従来の問題

- 一覧/検索/帳票/請求連携が後から壊れる
- 壊れた理由が追いにくい

### Palimpsest の動き

1. `PreImpact` で影響ノードを提示
2. `PreValidate` で dangling / 制約違反を検知
3. `RepairPlan` で修復候補（参照先更新、エッジ差し替え）を提示
4. 承認後に `Apply`

### ユーザーに見せる価値

- 「どこが壊れるか」を変更前に把握できる
- 「なぜ壊れるか」を Evidence Path で説明できる

---

## 4.2 シナリオB: 区分（ENUM）追加

### 変更

- `field:product.division` に新しい選択肢を追加

### 従来の問題

- 保存検索や通知条件に漏れが出る
- 自動処理の分岐が未更新で不整合が発生

### Palimpsest の動き

1. 影響対象の `search:*`, `automation:*` を抽出
2. 未更新分岐を `Warn` として提示
3. 修復イベント列（条件式更新）を提案

### ユーザーに見せる価値

- ENUM追加が「どの条件式に効くか」を即把握できる

---

## 4.3 シナリオC: 商品IDフォーマット変更

### 変更

- `field:product.product_id` の採番フォーマットを変更
  - 例: `S-00000001` -> `P-2025-000001`

### 従来の問題

- 既存のインポートテンプレート、検索条件、外部連携キーが破綻

### Palimpsest の動き

1. ID依存ノード（`import:*`, `search:*`, `api:*`）を影響抽出
2. 互換ルール不足を `Reject` または `Warn` 判定
3. 移行のための修復イベントを提案
   - 変換関数追加
   - 旧キー互換期間の定義

### ユーザーに見せる価値

- 破壊的変更でも、段階移行計画を同時に作れる

---

## 4.4 シナリオD: 自動処理連鎖の接合部破壊

### 設定

- `受注 -> (自動処理A: 請求データ作成) -> 請求 -> (自動処理B: 入金消込) -> 入金`

### 変更

- 請求データの中間フィールド名を変更
  - 例: `billing_key` -> `invoice_key`

### 従来の問題

- A の出力と B の入力の接合が壊れる
- 受注側は正常に見えるため、障害の発見が遅れる

### Palimpsest の動き

1. `PreImpact` で `automation:step:A` から `automation:step:B` 以降への伝播を表示
2. `PreValidate` で参照不整合を拒否/警告
3. `RepairPlan` で中間マッピング修正を提案

### ユーザーに見せる価値

- 連鎖処理の「中間ノード破壊」を保存前に検知できる
- どの区間だけが壊れるかを Evidence で説明できる

---

## 5. 受け入れ基準（このシナリオのDone）

1. 一覧/登録/一括登録/保存検索の4操作タイプがグラフ上で表現される
2. シナリオA/B/C/Dで `PreImpact` と `PreValidate` が返る
3. 失敗時に `Evidence` が出る
4. 1つ以上の `RepairPlanTx` が提案される
5. Simulate結果を適用せずに比較できる

---

## 6. 価値命題（販売管理向け）

「商品マスタを変更できる」ではなく、
「商品マスタを週次で安全に進化させられる」を提供する。

これにより、運用現場の意思決定が次の順で回る。

1. 変更案を作る
2. 影響を確認する
3. 修復案を確認する
4. 保存を確定する
