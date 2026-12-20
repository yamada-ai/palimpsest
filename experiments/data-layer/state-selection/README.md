# 集計状態の選択と PostgreSQL での再現手順

[設計案 02（RFC 0005）](../../../docs/rfcs/0005-aggregate-state-selection.md) の実験。親ディレクトリの SQL を共用する。測定時の版は PR #1 の 1dd38d4。

**実験中に ps スキーマの表を TRUNCATE する。** DB を使う各スクリプトには専用の空の PostgreSQL 16 データベースを用意し、所有者で実行する。Python 3.12 を使い、検証用の assert が無効になる -O は指定しない。

このディレクトリで以下を実行する。

```bash
python3 -m venv .venv
source .venv/bin/activate
python3 -m pip install -r requirements.txt
```

## SQL の動作を確認する

```bash
python3 export_sql.py
createdb ps02_demo
psql -X -v ON_ERROR_STOP=1 -d ps02_demo -f ../01_kernel.sql -f ../02_oracle.sql -f generated/compact.sql -f example.sql
```

0,4,8 の 8 を 11 に訂正する。4 の所属が変わり、下側の合計が 0 から 4 に変わる。member は0行。例は最後にロールバックする。compact.sql は生成用断片。実行用は generated/compact.sql。memberfreq は compact と同じ補助表を宣言する別実験。全ての生成物を同じDBに流さない。

## データベースを使わない検査

finite.py は小さな入力を全列挙する。physical.py は報告時の費用を使った計算例。

```bash
python3 finite.py
python3 physical.py
```

## 測定と集計表の生成

生の測定値はリポジトリに含めていない。下記の手順で raw/ に CSV を生成し、model.py で model.json と decisions.csv、report.py で集計 CSV を生成する。

raw/ の同名 CSV を上書きするのでコピー上で実行する。接続設定は libpq の通常の環境変数を使用。以下はローカル用。CPU 制限は外側からDBとクライアント双方に設定する。採取時は各ペアに2 CPUを割当てた。プロセス再起動や機材により値は変動する。

```bash
set -eu
python3 export_sql.py
for trial in checks audit ablate compact compare row
do
  createdb "ps02_${trial}"
  TEST_DSN="dbname=ps02_${trial}" python3 "${trial}.py"
done
python3 model.py
createdb ps02_prospective
TEST_DSN='dbname=ps02_prospective' python3 prospective.py
python3 report.py
```

- audit は作業表の違いを測定。ablate は同一配列の保存の有無を測定する。batch は原関数、on/off は同じ配列実装。
- compact は所属なしの頻度表・木・走査。build の t=1 は索引あり、2 は走査。shared_node_bytes はテーブル全体であり、t=2 に再加算しない。
- compare は所属あり。optional は配列で証跡なし、memberfreq は所属付き頻度表、merge は全計算後に差分反映。
- row は tx が群更新、part が区画、full が全体。anchor は比較表、fit は学習、test は保留条件。prospective は係数を固定してから偏りを検査。stress の actual_u は検証専用。
- 負の block はウォームアップ。direction=1 が往路、0 が復路。checks は証跡一致と回復を検査。単一テナント当たりの測定中の更新は直列。SQL は固定計画の実験用で、本番向け権限や任意式のコンパイルを含まない。
