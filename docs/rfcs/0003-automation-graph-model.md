# Automation Graph Model

## 1. 目的

販売管理における「自動処理」を、フローベース（n8n系の理解しやすさ）で表現しつつ、
Palimpsest の `Impact / Validation / Repair` と同一モデルで扱えるようにする。

本RFCは「UIで見せるモデル」と「Coreで検証するモデル」を一致させるための仕様である。

---

## 2. 非目的

- 汎用ワークフローエンジンの全面実装
- 外部SaaS連携コネクタの大量実装
- 複雑な実行スケジューラ（分散実行、リトライキュー、DAG最適化）

MVPでは、販売管理ユースケースに必要な最小セットに限定する。

---

## 3. モデル概要

## 3.1 構成

自動処理は次の3種ノードで構成する。

1. `Trigger`
- 手動実行、レコード作成時、更新時、定期実行

2. `Condition`
- 条件分岐、フィルタ、比較

3. `Action`
- 検索、登録、更新、分割、集約、メール送信

UI上はフローノードとして表示し、Core上は `automation:*` ノードとして保存する。

## 3.2 NodeID 命名

- `automation:rule:{rule_id}`
- `automation:step:{rule_id}:{step_id}`
- `automation:trigger:{rule_id}:{trigger_id}`

---

## 4. グラフへの写像

## 4.1 ノード

- ルール本体: `NodeType = AutomationRule`
- 各ステップ: `NodeType = AutomationStep`
- 条件式: `NodeType = Expr`（既存exprモデルを再利用）

## 4.2 エッジ規約

- `uses`: 入力依存
  - `field:* -> automation:step:*`
  - `search:* -> automation:step:*`
- `derives`: 出力生成
  - `automation:step:* -> field:*`
  - `automation:step:* -> view:*`
  - `automation:step:* -> automation:step:*`（実行順序/データ連鎖）
- `constrains`: 整合制約
  - 参照先必須、列存在必須、型一致必須
- `controls`: 実行権限/トリガ制御
  - `role:* -> automation:rule:*`

これにより、可視化フローと Impact 計算対象が一致する。

### 4.3 順序意味論（必須）

自動処理の順序は新ラベルを追加せず、`derives` で表現する。

例:
- `automation:step:rule1:step1 --derives--> automation:step:rule1:step2`

意味:
- step1 の出力が step2 の入力を形成する
- step1 が壊れれば step2 以降に影響が伝播する

条件分岐は over-approx とする。
- グラフ上は両分岐に `derives` を張る
- Runtime 実行時は条件評価で片枝のみ実行する

---

## 5. ステップ型（MVP）

### 5.0 実装優先順位（固定）

1. `SearchRecords`, `FilterRows`
2. `CreateRecord`, `UpdateRecord`
3. `SendMail`
4. `AggregateRecords`
5. `SplitDetailRows`, `MapFields`, `UpsertRecord`

MVP外:
- 帳票出力（PDF/Excel）
- 差し込み印刷
- 高度な配信制御（再送、配信保証）

## 5.1 Read系

- `SearchRecords`
- `FilterRows`

## 5.2 Write系

- `CreateRecord`
- `UpdateRecord`
- `UpsertRecord`

## 5.3 変換系

- `SplitDetailRows`
- `AggregateRecords`
- `MapFields`

## 5.4 通知系

- `SendMail`
  - 宛先（固定/項目参照）
  - 件名/本文テンプレート
  - 添付（任意）

---

## 6. 安全機能との接続

## 6.1 PreImpact

ルール変更時に、次を事前表示する。

- 影響対象DB/画面/帳票/通知
- 影響ノード件数（型別）
- Evidence Path（なぜ影響するか）

## 6.2 PreValidate

最低限の拒否条件:

- 存在しないテーブル/列参照
- 型不一致（数値列に文字列演算など）
- 分岐条件の未定義参照
- 参照整合違反（FK先不在）

## 6.3 RepairPlan

代表提案:

- 欠落参照の差し替え
- 条件式の更新
- 必須変換ステップの挿入
- 影響先通知テンプレの更新

---

## 7. UI方針（n8n的操作感 + Palimpsest差別化）

## 7.1 画面構成

- 左: ステップパレット（Trigger/Condition/Action）
- 中央: フローキャンバス（ノード接続）
- 右: 詳細パネル（既定は折りたたみ）
  - `Evidence`（経路）
  - 影響ノード詳細
  - ルール診断ログ

## 7.2 重要方針

- UIは「作れること」より「安全に変えられること」を主役にする
- 保存前に `SimulateTx` を必須導線にする
- 既定表示は判断に必要な最小情報のみ（Yes/No + 修正導線）
- 右詳細パネルは既定で閉じる。保存時チェックで問題が出た場合のみ展開候補にする
- `Evidence` は詳細表示に隠し、業務担当者の情報過多を避ける

## 7.3 保存時のUX（自動販売機モデル）

通常編集時はフローのみを表示し、`保存` で安全チェックを走らせる。

- 問題なし:
  - `この変更は安全です`
  - 影響件数サマリ
  - `適用する` / `キャンセル`
- 問題あり:
  - `この変更は N 件の問題を引き起こします`
  - 各問題に対する `自動修正する` / `手動で直す`
  - `全て修正して適用` / `キャンセル`

---

## 8. 実行意味論（MVP）

## 8.1 実行単位

- 1ルール = 1トランザクション単位で評価
- ステップ順は `automation:step -> automation:step` の `derives` トポロジ順で評価
- 条件分岐は選択経路のみ評価

## 8.2 失敗時

- デフォルトは fail-fast
- 部分成功を許可するかはルール属性で選択（MVPでは fail-fast 推奨）

## 8.3 冪等性

- `UpsertRecord` を標準提供して重複作成を抑制
- `SendMail` は重複送信防止キーを持てるようにする（将来）

---

## 9. 受け入れ基準

1. 自動処理1本をグラフで表現できる
2. ノード編集で `PreImpact / PreValidate` が即時に返る
3. 変更前に `RepairPlanTx` を1件以上提示できる
4. `SendMail` を含むフローでも影響経路が可視化される
5. ルール保存時に `SimulateTx` の結果が監査ログに残る

---

## 10. 次段（実装順）

1. モデル定義（NodeType/StepType/Attrs、順序は derives）
2. 変換器（UIフロー <-> イベント列）
3. 検証器（ReadableValidator拡張）
4. 保存時安全チェックモーダル（Yes/No + 修正導線）
5. RepairPlan のステップ挿入提案
