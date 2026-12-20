# Palimpsest 実データ設計の検証キット

対象は [yamada-ai/palimpsest@12e2d9d](https://github.com/yamada-ai/palimpsest/tree/12e2d9d13d082ec1700a9b2c33aee459356815cf)。[設計書](../../docs/rfcs/0004-data-layer.md) が設計書。ここでは実行手順に絞る。

- `01_kernel.sql` は1つの固定計画の原本、公開版、索引、差分更新、説明テーブルを作成する。
- `02_oracle.sql` は原本からの全評価と双方向照合を追加する。`03_rebuild.sql` は現在の派生状態を丸ごと再構築する。
- `verify.py` はこれらをインストールし、別実装、並行性、再送、破損、復旧、過去版照合を検査する。`finite.py` は独立した小モデル検査、`scale.py` は論理件数と参考時間の測定。
- `core.patch` は現行 Go の履歴と参照解析の修正案。ルートの `packages/dataflow` は新しい実行 DAG 検査器。SQL 実行系と自動接続するコードは含まない。
- `observations.txt, patched-tests.txt, checks.txt, finite.txt, scale.csv` は検証時の記録。試作は実データの操作を模した合成データを用いる。

## 最短で実行する

検証時は PostgreSQL 16.2、Python 3.12、psycopg 3.3.10、Go 1.25.5。PostgreSQL 拡張は不要。**専用の空 DB を用意し、作成した所有者で実行する。** スキーマ ps を新規作成し、意図的な異常注入も行う。本番接続先では実行しない。下記は接続可能なローカル PostgreSQL を使うシェル例。

```bash
createdb palimpsest_ivm_lab
export TEST_DSN='dbname=palimpsest_ivm_lab'
python3 -m venv .venv
.venv/bin/python -m pip install 'psycopg[binary]==3.3.10'
.venv/bin/python finite.py
.venv/bin/python verify.py 1000
psql -X -v ON_ERROR_STOP=1 "$TEST_DSN" -f demo.sql
```

`ALL CHECKS PASSED` を確認する。`demo.sql` は専用テナント 77 を使い最後にロールバックする。`verify.py` は初回作成を含むので再度実行する場合も空 DB を使う。接続文字列を指定しなければ psycopg の標準接続設定が使われる。Python の `-O` は検査を無効にするため使用しない。

測定は新しい DB を使うと同梱の測定条件に近い。`scale.py` は ps が未作成なら 01 と 02 を読み込む。テナント 100〜105 を使用する。時間は環境依存で、全件 SELECT は実体化を含まない。件数の意味と条件は設計書第7節を参照。

```bash
createdb palimpsest_ivm_scale
TEST_DSN='dbname=palimpsest_ivm_scale' .venv/bin/python scale.py
```

## SQL のみで確認する場合

自動テストとは別の空 DB で実行する。

```bash
createdb palimpsest_ivm_sql
psql -X -v ON_ERROR_STOP=1 -d palimpsest_ivm_sql \
  -f 01_kernel.sql -f 02_oracle.sql -f 03_rebuild.sql -f demo.sql
```

`ps.apply_batch(t,expected_epoch,request_id,mode,banded,facts_json,maps_json)` は新たな確定番号を返す。コミットするまで他の接続からは見えない。`expected_epoch` は初回 0。設定は毎回完全な値を渡す。事実と対応表の操作は最終値を ID ごとに一件、全フィールドを明記する。`del=true` の事実は id 以外の値列を NULL、対応表は label を NULL にする。一度に一つのテナントを更新する。

```sql
SELECT ps.apply_batch(90,0,'req-1','map',true,
 '[{"id":1,"p":0,"ref":7,"x":11,"del":false}]','[]');
SELECT ps.apply_batch(90,1,'req-2','map',true,
 '[]','[{"ref":7,"label":2,"del":false}]');
SELECT ps.assert_head(90);
SELECT * FROM ps.full_at(90,1);
SELECT * FROM ps.result WHERE t=90;
SELECT * FROM ps.candidate WHERE t=90 AND e=2;
SELECT * FROM ps.contribution WHERE t=90 AND e=2;
SELECT * FROM ps.changed WHERE t=90 AND e=2;
SELECT * FROM ps.rollup WHERE t=90;
```

`full_at` は第一段、`assert_head` は両段を検査する。`rebuild_current` は既存の現在表を対象テナントだけ削除し、同一トランザクション内で原本から復元する管理用関数。権限、外部認証、証跡保存期間、ロール移行、任意プランの実行は製品化の範囲として残る。

## Go の再現と修正案

`probes` は元の挙動を確認する観測テスト。PASS は問題が再現した意味を含む。`probe` ビルドタグを指定した場合のみ実行される。パッチ適用後の期待値と違うため、別の作業コピーで実行する。以下は展開したキット直下からの例。既存の作業ツリーには手を加えない。

```bash
LAB="$PWD"
SRC="$(mktemp -d)"
git clone https://github.com/yamada-ai/palimpsest.git "$SRC/base"
git -C "$SRC/base" checkout --detach 12e2d9d13d082ec1700a9b2c33aee459356815cf
git -C "$SRC/base" worktree add --detach "$SRC/fixed" HEAD
(cd "$SRC/base" && go test -count=1 ./...)
cp "$LAB/probes/palimpsest_observed_test.go" "$SRC/base/"
(cd "$SRC/base" && go test -tags=probe -count=1 -run TestObserved -v .)
git -C "$SRC/fixed" apply --check "$LAB/core.patch"
git -C "$SRC/fixed" apply "$LAB/core.patch"
cp -R "$LAB/../../packages/dataflow" "$SRC/fixed/packages/"
(cd "$SRC/fixed" && go test -count=1 ./... && go test -race -count=1 ./...)
```

Race 検査には対応 OS と C コンパイラが必要。参照元の go.mod に合わせて import は `github.com/user/palimpsest`。このキットは upstream への push、ブランチ作成、マイグレーションを自動実行しない。
