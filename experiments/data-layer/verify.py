"""Standalone checks in a NEW disposable PostgreSQL database. No DROP DATABASE."""

import os
import sys
import random
import time
from pathlib import Path
from collections import defaultdict
from concurrent.futures import ThreadPoolExecutor
from fractions import Fraction

import psycopg
from psycopg.types.json import Jsonb

if not __debug__:
    raise RuntimeError("run without -O (checks use assert)")
HERE = Path(__file__).resolve().parent
DSN = os.getenv("TEST_DSN", "")


def db():
    conn = psycopg.connect(DSN, autocommit=True)
    conn.execute("set search_path=ps,pg_catalog")
    conn.execute("set statement_timeout='90s'")
    return conn


def fact(i, p=None, ref=None, x=None):
    return {"id": i, "p": p, "ref": ref, "x": x, "del": p is None}


def mapping(r, g=None):
    return {"ref": r, "label": g, "del": g is None}


def send(conn, t, e, req, mode, band, ff=(), dd=()):
    return conn.execute(
        "select ps.apply_batch(%s,%s,%s,%s,%s,%s,%s)",
        (t, e, req, mode, band, Jsonb(ff), Jsonb(dd)),
    ).fetchone()[0]


def rejected(state, fn):
    try:
        fn()
    except psycopg.Error as err:
        if err.sqlstate != state:
            raise
        return
    raise AssertionError(f"expected SQLSTATE {state}")


def read_result(cur):
    return {(p, tuple(g), b): (n, nn, s, mn, nd) for p, g, b, n, nn, s, mn, nd in cur}


class Model:
    """Second oracle. No SQL, boundaries, candidate rules or incremental arithmetic."""

    def __init__(self, c, t):
        self.c, self.t = c, t
        self.f, self.m, self.mem, self.out, self.history = {}, {}, {}, {}, {}
        self.e = self.cfg = self.data = 0
        self.plan = None

    def check(self, mode, band, ff=(), dd=()):
        t, c = self.t, self.c
        z = self.e + 1
        assert send(c, t, self.e, str(z), mode, band, ff, dd) == z
        self.e = z
        if self.plan != (mode, band):
            self.cfg = z
            self.plan = (mode, band)
        if ff or dd:
            self.data = z
        assert c.execute(
            "select c,d from batch where t=%s and e=%s", (t, z)
        ).fetchone() == (self.cfg, self.data)
        for a in ff:
            if a["del"]:
                self.f.pop(a["id"], None)
            else:
                self.f[a["id"]] = (a["p"], a["ref"], a["x"])
        for a in dd:
            if a["del"]:
                self.m.pop(a["ref"], None)
            else:
                self.m[a["ref"]] = a["label"]
        parts = defaultdict(list)
        for p, r, x in self.f.values():
            if x is not None:
                parts[p].append(x)
        mem, groups = {}, defaultdict(list)
        for i, (p, r, x) in self.f.items():
            v = {"all": None, "ref": r, "map": self.m.get(r)}[mode]
            key = () if v is None else (v,)
            b = 0
            if band:
                b = (
                    -1
                    if x is None
                    else int(x >= Fraction(sum(parts[p]), len(parts[p])))
                )
            mem[i] = (p, key, b, x)
            groups[p, key, b].append(x)
        out, roll = {}, {}
        for k, rows in groups.items():
            xs = [x for x in rows if x is not None]
            out[k] = (
                len(rows),
                len(xs),
                sum(xs) if xs else None,
                min(xs, default=None),
                len(set(xs)),
            )
            if xs and sum(xs) >= 10:
                n, s = roll.get(k[0], (0, 0))
                roll[k[0]] = n + 1, s + sum(xs)

        # Check hidden state, exact output changes, and coverage independently.
        def at(stmt):
            return c.execute(stmt + " where t=%s", (t,)).fetchall()

        def step(stmt):
            return c.execute(stmt + " where t=%s and e=%s", (t, z)).fetchall()

        assert {
            i: (p, r, x) for i, p, r, x in at("select id,p,ref,x from fact")
        } == self.f
        assert dict(at("select ref,label from mapping")) == self.m
        assert {p: (n, s) for p, n, s in at("select p,n,s from moment")} == {
            p: (len(xs), sum(xs)) for p, xs in parts.items()
        }
        assert {
            i: (p, tuple(g), b, x)
            for i, p, g, b, x in at("select id,p,g,b,x from member")
        } == mem
        assert read_result(at("select p,g,b,n,nn,total,mn,nd from result")) == out
        assert {p: (n, s) for p, n, s in at("select p,ng,total from rollup")} == roll
        ids = {i for i, in step("select id from candidate")}
        moved = {
            i for i in self.mem.keys() | mem.keys() if self.mem.get(i) != mem.get(i)
        }
        assert moved <= ids
        seeds = {(p, tuple(g), b) for p, g, b in step("select p,g,b from step")}
        assert seeds == {m[i][:3] for m in (mem, self.mem) for i in ids if i in m}
        changed = {(p, tuple(g), b) for p, g, b in step("select p,g,b from changed")}
        assert changed == {
            k for k in self.out.keys() | out.keys() if self.out.get(k) != out.get(k)
        }
        assert changed <= seeds
        c.execute("select assert_head(%s)", (t,))
        self.mem, self.out = mem, out
        self.history[z] = out
        return ids, seeds, changed

    def past(self, e):
        assert (
            read_result(self.c.execute("select * from full_at(%s,%s)", (self.t, e)))
            == self.history[e]
        )


def cases(c):
    m = Model(c, 1)
    m.check(
        "map",
        True,
        [fact(1, 1, 1, 0), fact(2, 1, 2, 4), fact(3, 1, 3, 8)],
        [mapping(1, 9), mapping(3, 9)],
    )
    assert m.check("map", True, [fact(3, 1, 3, 11)])[0] == {2, 3}
    assert m.check("map", True, [], [mapping(2, 9)])[0] == {2}
    m.check("all", False)
    m.check("ref", False)
    m.check("ref", False, [fact(3, -1, 1, None)])
    m.check(
        "map",
        True,
        [fact(1, 0, 6, 42), fact(2, 0, 6, -42)],
        [mapping(6, 3), mapping(2)],
    )
    m.check("map", True, [fact(1), fact(2), fact(3)])
    # Nulls, duplicates, surviving minimum, empty group, sum zero, extreme signed values.
    m.check("ref", False, [fact(1, 1, 1, None), fact(2, 1, 1, 5), fact(3, 1, 1, 5)])
    m.check("ref", False, [fact(2)])
    m.check("ref", False, [fact(3)])
    m.check("ref", False, [fact(1)])
    m.check(
        "all",
        True,
        [fact(1, 0, 3, -(2**63)), fact(2, 0, 4, 2**63 - 1), fact(3, 0, 6, 0)],
    )
    m.check("all", True, [fact(2, 0, 4, 2**63 - 3)])
    m.check("all", False, [fact(1, 0, 3, 1), fact(2, 0, 4, 2), fact(3, 0, 6, 3)])
    ids, seeds, chg = m.check("all", False, [fact(1, 0, 3, 2), fact(2, 0, 4, 1)])
    assert len(ids) == 2 and len(seeds) == 1 and not chg
    m.check("all", False, [fact(2)])
    m.check("map", False, [fact(1, 0, 8, 2)], [mapping(8, 99)])
    m.check("map", False, [], [mapping(8)])
    m.check("map", False)
    # Equal observable results can hide a future MIN change.
    m.check(
        "all",
        False,
        [fact(1, 1, 1, 1), fact(2, 1, 1, 4), fact(3, 1, 1, 5), fact(4, 1, 1, 8)],
    )
    assert not m.check("all", False, [fact(2, 1, 1, 3), fact(3, 1, 1, 6)])[2]
    m.check("all", False, [fact(1)])
    assert m.out[1, (), 0][3] == 3
    for z in m.history:
        m.past(z)
    rejected("22023", lambda: c.execute("select * from full_at(1,999999)"))
    print("directed, each cut and historical replay:", m.e)
    return m


def randomized(c, count):
    rng = random.Random(120219)
    model = [Model(c, 10), Model(c, 11)]
    for ix in range(count):
        m = rng.choice(model)
        mode, band = m.plan or ("map", True)
        if rng.random() < 0.12:
            mode = rng.choice(["all", "ref", "map"])
        if rng.random() < 0.12:
            band = not band
        ff = []
        for i in rng.sample(range(36), rng.randrange(6)):
            if rng.random() < 0.27:
                ff.append(fact(i))
            else:
                x = rng.choice(
                    [
                        None,
                        -5,
                        -1,
                        0,
                        0,
                        1,
                        3,
                        4,
                        5,
                        7,
                        10,
                        11,
                        12,
                        2**53 + 1,
                        -(2**53) - 3,
                        rng.randint(-100, 100),
                    ]
                )
                ff.append(fact(i, rng.randrange(-2, 3), rng.randrange(8), x))
        dd = [
            mapping(r, rng.choice([None, None, 0, 1, 2, 3, -1]))
            for r in rng.sample(range(8), rng.randrange(3))
        ]
        try:
            m.check(mode, band, ff, dd)
            if ix % 10 == 0:
                m.past(rng.randint(1, m.e))
        except Exception:
            print("FAILED", ix, m.t, m.e, mode, band, ff, dd)
            raise
    for m in model:
        c.execute("select assert_head(%s)", (m.t,))
    print(
        "random batches:", count, "seed 120219; cuts per tenant:", [m.e for m in model]
    )


def faults(c):
    a = [fact(1, 1, 2, 10), fact(2, 1, 3, None)]
    assert send(c, 3, 0, "A", "all", False, a) == 1
    assert send(c, 3, 1, "B", "ref", False) == 2
    assert send(c, 3, 0, "A", "all", False, a[::-1]) == 1
    rejected("22023", lambda: send(c, 3, 0, "A", "map", False, a))
    rejected("P0002", lambda: send(c, 3, 1, "C", "ref", False))
    rejected("22023", lambda: send(c, 3, 2, "C", "ref", False, a + a))
    rejected(
        "22023", lambda: send(c, 3, 2, "C", "ref", False, [{"id": 1, "del": True}])
    )
    # Interrupt after computing every projection, immediately before publication.
    c.execute(
        """create function pg_temp.cut_fail() returns trigger language plpgsql as $$
      begin raise exception 'injected failure'; end $$;
      create trigger ps_abort before update on ps.head for each row when (new.t=3)
      execute function pg_temp.cut_fail()"""
    )
    rejected("P0001", lambda: send(c, 3, 2, "C", "map", True, [fact(2, 1, 6, 20)]))
    c.execute("drop trigger ps_abort on ps.head")
    assert c.execute("select e from head where t=3").fetchone() == (2,)
    for table in (
        "batch",
        "step",
        "candidate",
        "moment_step",
        "roll_step",
        "contribution",
    ):
        assert c.execute(
            f"select count(*) from {table} where t=3 and e=3"
        ).fetchone() == (0,)
    c.execute("select assert_head(3)")
    assert send(c, 3, 2, "C", "map", True, [fact(2, 1, 6, 20)]) == 3
    c.execute("select assert_head(3)")
    # Oracle must actually catch corruption. Local transaction is rolled back.
    c.execute("begin")
    c.execute("update grp set s=s+1 where t=3 and nn>0")
    rejected("P0001", lambda: c.execute("select assert_head(3)"))
    c.execute("rollback")
    c.execute("select assert_head(3)")
    print(
        "retries, conflict, duplicate/malformed input, pre-publication abort, corruption detection: PASS"
    )


def recover(c):
    m = Model(c, 5)
    m.check(
        "map",
        True,
        [fact(1, 2, 1, None), fact(2, 1, 3, 4), fact(3, 1, 3, 50)],
        [mapping(3, 1)],
    )
    m.check(
        "map",
        True,
        [fact(1, 1, 2, -20), fact(4, 2, 3, None)],
        [mapping(2, 1), mapping(3)],
    )
    m.check("map", True, [fact(2), fact(3, 1, 3, 49)], [mapping(3, 8)])
    rejected("P0002", lambda: c.execute("select rebuild_current(5,2)"))
    with c.transaction():
        for table in ("fact", "mapping", "moment", "member", "grp", "rollup"):
            c.execute(f"delete from {table} where t=5")
        c.execute("select rebuild_current(5,3)")
    m.check("map", True)
    m.check("map", True, [fact(3, 1, 3, -31)], [mapping(2)])
    m.past(1)
    print("recovery from journal, hidden state check and next update: PASS")


def concurrent(c):
    assert send(c, 4, 0, "start", "ref", True, [fact(1, 0, 1, 0)]) == 1
    with db() as left, db() as right, db() as reader, ThreadPoolExecutor(1) as pool:
        reader.execute("begin isolation level repeatable read read only")
        query = "select h.e,r.total from head h join result r using(t) where h.t=4"
        assert reader.execute(query).fetchone() == (1, 0)
        with left.transaction():
            assert send(left, 4, 1, "first", "ref", True, [fact(1, 0, 1, 11)]) == 2
            future = pool.submit(
                send, right, 4, 1, "second", "map", False, [fact(1, 0, 1, 12)]
            )
            for _ in range(250):
                locks = c.execute(
                    "select pg_blocking_pids(%s)", (right.info.backend_pid,)
                ).fetchone()[0]
                if left.info.backend_pid in locks:
                    break
                time.sleep(0.01)
            else:
                raise AssertionError("second writer did not block")
            assert c.execute(query).fetchone() == (1, 0)
        rejected("P0002", lambda: future.result(5))
        assert c.execute(query).fetchone() == (2, 11)
        assert reader.execute(query).fetchone() == (1, 0)
        reader.execute("commit")
        assert reader.execute(query).fetchone() == (2, 11)
        c.execute("select assert_head(4)")
    print("two contending writers, old/new readers and snapshot pin: PASS")


def main():
    with db() as c:
        print(
            "PostgreSQL",
            c.info.server_version,
            "psycopg",
            psycopg.__version__,
            flush=True,
        )
        for name in ("01_kernel.sql", "02_oracle.sql", "03_rebuild.sql"):
            c.execute((HERE / name).read_text())
        cases(c)
        faults(c)
        concurrent(c)
        recover(c)
        randomized(c, int(sys.argv[1]) if len(sys.argv) > 1 else 600)
        print("ALL CHECKS PASSED", flush=True)


if __name__ == "__main__":
    main()
