# Competitive Landscape: 販売管理プラットフォーム（楽楽販売 / kintone）

## 1. 目的

本メモは、競合UIを模倣するためではなく、公開情報ベースで
「何をどの操作モデルで提供しているか」を分解し、Palimpsest が
勝つための設計判断に接続することを目的とする。

---

## 2. 一次情報（公開情報）

- 楽楽販売 公式サイト（導入社数、料金、利用業務）
  - https://www.rakurakuhanbai.jp/
  - https://www.rakurakuhanbai.jp/price/
- 楽楽販売 サポート/マニュアル（自動処理、メール送信、通知）
  - https://success-navi.rakurakuhanbai.jp/manual/detail/1597
  - https://success-navi.rakurakuhanbai.jp/faq/detail/2082
  - https://success-navi.rakurakuhanbai.jp/manual/detail/1514
  - https://success-navi.rakurakuhanbai.jp/faq/detail/2338
- kintone 公式（基本機能、プロセス管理、アップデート）
  - https://kintone.cybozu.co.jp/feature/basic.html
  - https://kintone.cybozu.co.jp/support/arukikata/pages/03-01.html
  - https://kintone.cybozu.co.jp/update/main/2025-06.html
  - https://kintone.cybozu.co.jp/update/all/250713.html
  - https://kintone.cybozu.co.jp/feature/kintone-ai-labo/assistprocessai/

---

## 3. 競合の提供価値（公開情報から確定できる範囲）

### 3.1 楽楽販売

- 販売管理の業務スコープを前面訴求（見積/受注/請求/発注/売上/原価）
- ノーコードのカスタマイズ性を主張
- 自動処理でデータ処理と通知を統合
  - メール送信パーツ、差し込み、添付、ログ確認
  - 条件通知（通知設定）と自動処理の使い分けを明示
- 料金は初期 + 月額のモデル（初期 150,000 円、月額 70,000 円〜）

### 3.2 kintone

- 汎用アプリ基盤 + プロセス管理 + 通知/可視化
- プロセス管理（ステータス/作業者/アクション）を中核機能として継続強化
- 近年はAI支援を追加（プロセス管理設定AI）

---

## 4. UI/操作モデルの抽出（真似ではなく抽象化）

競合の機能から逆算すると、販売管理SaaSの操作モデルは次の3層に分かれる。

1. `Record Layer`
- レコード入力/一覧/検索/更新
- ここはどの製品でも必須で差別化しづらい

2. `Process Layer`
- ステータス遷移、承認、担当者、通知
- 現場価値は高いが、設定の複雑化で運用負債が出やすい

3. `Automation Layer`
- 条件分岐、データ変換、派生レコード作成、メール送信
- 価値が高い一方で「壊れ方が見えない」問題が出る

Palimpsest が勝つべき戦場は `Automation Layer` と `Process Layer` の境界。
既存製品が「設定できる」を売るのに対して、
Palimpsest は「安全に変更できる」を売る。

---

## 5. Palimpsest の勝ち筋（0ベース設計）

### 5.1 競合との差分軸（機能数ではなく安全性）

- `Before-Change Explainability`
  - 変更前に壊れる箇所を Impact/Evidence で明示
- `Simulation First`
  - Apply 前に Simulate（Event/Tx）を標準操作にする
- `Deterministic Repair`
  - 破壊的変更時に修復提案（Repair Plan）を自動生成
- `Traceable Validation`
  - Reject/Warn の根拠をルールと証拠経路で出す

### 5.2 UIコンセプト（競合UIは模倣しない）

`Change Safety Console` を中心に据える。

- 左: 変更操作（項目変更、自動処理編集、ステータス編集）
- 右上: `PreValidate`（拒否/警告と理由）
- 右中: `Impact`（件数 + 影響ノードタイプ）
- 右下: `Evidence`（なぜ影響したかの経路）
- 下部: `Repair Suggestions`（適用可否と自動化レベル）

これにより「設定画面」ではなく「変更安全画面」を主役にできる。

---

## 6. 販売管理ユースケースでの比較シナリオ（デモ優先）

以下の3本は、競合比較と Palimpsest の優位が同時に出る。

1. `受注→請求` の項目変更
- 変更: 受注明細の金額項目型を変更
- 見せる価値: 影響範囲の事前提示、修復提案、適用可否

2. `明細分割` 自動処理の編集
- 変更: 分割キーの変更
- 見せる価値: どの帳票/通知/後続DBに波及するかを可視化

3. `集約請求` ルール変更
- 変更: 集約条件（顧客/締日）を改修
- 見せる価値: 既存請求フローへの影響を事前検証

---

## 7. 意思決定（このメモから固定する方針）

- 競合の「カスタマイズできる」を追いかけるだけの開発はしない
- Palimpsest の差別化軸を `変更安全性` に固定する
- UIは `Change Safety Console` を中心に設計する
- 販売管理デモは上記3シナリオを優先実装する

