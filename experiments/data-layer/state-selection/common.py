import os, sys, time, csv, random, json, platform, statistics as st
from pathlib import Path
import psycopg

if not __debug__:
    raise RuntimeError("assertions required; do not use -O")
ROOT = Path(__file__).resolve().parent


def db():
    c = psycopg.connect(
        os.environ.get("TEST_DSN", ""), autocommit=True, prepare_threshold=1
    )
    c.execute(
        "set jit=off; set max_parallel_workers_per_gather=0; set work_mem='64MB'; set search_path=ps,public;set statement_timeout='180s'"
    )
    return c


def load(c):
    for path in ("01_kernel.sql", "02_oracle.sql"):
        c.execute((ROOT.parent / path).read_text())
    print(
        c.execute(
            "select version(),current_setting('synchronous_commit'),current_setting('fsync'),current_setting('full_page_writes'),current_setting('shared_buffers'),current_setting('wal_compression')"
        ).fetchone(),
        flush=True,
    )


def output(name, cols):
    (ROOT / "raw").mkdir(exist_ok=True)
    f = (ROOT / "raw" / (name + ".csv")).open("w", buffering=1)
    w = csv.writer(f)
    w.writerow(cols.split())
    return w


def wal(c):
    return int(
        c.execute(
            "select pg_wal_lsn_diff(pg_current_wal_insert_lsn(),'0/0')"
        ).fetchone()[0]
    )


def measure(c, stmt, params):
    before = wal(c)
    t = time.perf_counter_ns()
    e = c.execute(stmt, params).fetchone()[0]
    dt = (time.perf_counter_ns() - t) / 1e6
    return e, round(dt, 6), wal(c) - before


def command(i, p, r, x):
    return json.dumps([dict(id=i, p=p, ref=r, x=x, **{"del": False})])


def func(name, conf=""):
    s = (ROOT.parent / "01_kernel.sql").read_text()
    s = s[s.index("CREATE FUNCTION apply_batch") : s.index("REVOKE ALL")]
    return s.replace("FUNCTION apply_batch", "FUNCTION " + name).replace(
        "pg_catalog,ps AS", "pg_catalog," + conf + "ps AS"
    )


def scratch(c, kind="session"):
    # Keep the same constraints/indexes for the six intermediate relations.
    space = {"unlogged": "unlogged", "session": "session_work", "tx": "tx_work"}[kind]
    c.execute(f"create schema {space}")
    for t in ("moment_step", "candidate", "contribution", "step", "roll_step"):
        c.execute(f"create unlogged table {space}.{t} (like ps.{t} including all)")
    c.execute(
        f"create view {space}.changed as select * from {space}.step where row(old_n,old_nn,old_s,old_mn,old_nd) is distinct from row(n,nn,s,mn,nd)"
    )
    c.execute(func("apply_" + kind, space + ","))


def temporary(c, kind):
    for t in ("moment_step", "candidate", "contribution", "step", "roll_step"):
        c.execute(
            f"create temporary table {t} (like ps.{t} including all) on commit "
            + ("delete rows" if kind == "tx" else "preserve rows")
        )
    c.execute(
        "create temporary view changed as select * from pg_temp.step where row(old_n,old_nn,old_s,old_mn,old_nd) is distinct from row(n,nn,s,mn,nd)"
    )


def stmt(kind):
    return "select ps.apply_" + kind + "(%s,%s,%s,%s,%s,%s::jsonb)"


def setup_temp(c, kind):
    c.execute(func("apply_" + kind, "pg_temp,"))


def analyze(c):
    c.execute(
        "analyze ps.fact;analyze ps.member;analyze ps.grp;analyze ps.moment;analyze ps.batch;analyze ps.rollup"
    )


def truncate(c):
    c.execute(
        "truncate ps.fact,ps.member,ps.grp,ps.moment,ps.batch,ps.head,ps.rollup,ps.candidate,ps.contribution,ps.step,ps.moment_step,ps.roll_step"
    )


def tiny_init(c, n):
    # Avoid a large initial trace on logged workspace.
    c.execute(
        """select ps.apply_tx(1,0,'start','ref',true,
       (select jsonb_agg(jsonb_build_object('id',i,'p',0,'ref',i/10,'x',i,'del',false))
        from generate_series(0,%s::int-1)i))""",
        (n,),
    )
    analyze(c)
