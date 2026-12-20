from common import *


def make():
    f = func("apply_compact").replace(
        "_maps jsonb DEFAULT '[]'",
        "_maps jsonb DEFAULT '[]', _indexed boolean DEFAULT true",
    )
    f = f.replace(
        "DECLARE",
        """DECLARE
     nz bigint; dist bigint; cnt bigint; tot numeric; leaf record; oldcnt bigint; ddist bigint;
     nleft bigint; q bigint; ln bigint; ls numeric; ld bigint;""",
    )
    frag = (
        (ROOT / "compact.sql")
        .read_text()
        .replace("@FACT@", f[f.index(" DELETE FROM fact") : f.index(" -- Stage 2")])
    )
    return """CREATE TABLE ps.shape(t bigint primary key,indexed boolean not null);
    CREATE TABLE ps.node(t bigint,lv int,ix bigint,n bigint NOT NULL CHECK(n>=0),
       s numeric NOT NULL,d bigint NOT NULL CHECK(d between 0 and n),PRIMARY KEY(t,lv,ix));
    """ + f[: f.index(" -- Stage 1")] + frag + f[f.index(" UPDATE head SET") :]


sql = "select ps.apply_compact(%s,%s,%s,'all',%s,%s::jsonb,'[]',%s)"


def confirm(c, t, band):
    c.execute("select assert_head(%s)", (t,))
    assert not c.execute("select 1 from member where t=%s", (t,)).fetchone()
    if t == 1:
        assert c.execute(
            """with expected as (
          select j lv,x>>j ix,count(*) n,sum(x) s,count(distinct x) d from fact
          cross join generate_series(0,%s::int)j where t=1 and x is not null group by 1,2),
          actual as (select lv,ix,n,s,d from node where t=1)
          select not exists((table expected except all table actual) union all
                            (table actual except all table expected))""",
            (34 if band else 0,),
        ).fetchone()[0]


def reset(c):
    truncate(c)
    c.execute("truncate ps.node,ps.shape")


def random_cases(c):
    rng = random.Random(1024)
    for band in [True, False]:
        reset(c)
        for h in range(200):
            ff = []
            for rid in rng.sample(range(24), rng.randint(0, 6)):
                delete = rng.random() < 0.24
                x = rng.choice(
                    [None, 0, 1, 1, 8, 10, 13, 2**35 - 1, rng.randrange(2**35)]
                )
                ff.append(
                    {
                        "id": rid,
                        "p": None if delete else 0,
                        "ref": None if delete else 0,
                        "x": None if delete else x,
                        "del": delete,
                    }
                )
            for t in [1, 2]:
                assert (
                    c.execute(
                        sql, (t, h, str(h), band, json.dumps(ff), t == 1)
                    ).fetchone()[0]
                    == h + 1
                )
                confirm(c, t, band)
        print("random PASS", band, flush=True)


def run(c, n, case, dup, w, cost):
    reset(c)
    band = case != "hot"
    for t in [1, 2]:
        lsn = wal(c)
        start = time.perf_counter_ns()
        c.execute(
            """select apply_compact(%s,0,'start','all',%s,
          (select jsonb_agg(jsonb_build_object('id',i,'p',0,'ref',0,'x',i/%s::int,'del',false))
            from generate_series(0,%s::int-1)i),'[]',%s)""",
            (t, band, dup, n, t == 1),
        )
        build_ms = (time.perf_counter_ns() - start) / 1e6
        cost.writerow(
            [
                n,
                case,
                dup,
                t,
                round(build_ms, 3),
                wal(c) - lsn,
                *c.execute(
                    "select count(*),pg_total_relation_size('ps.node') from ps.node where t=%s",
                    (t,),
                ).fetchone(),
            ]
        )
    analyze(c)
    c.execute("analyze node")
    rng = random.Random(723)
    # hot deletes one copy of the current minimum; other cases move the mean.
    rid = 0 if not band else n - 1
    for block in range(-4, 12):
        order = [1, 2]
        rng.shuffle(order)
        for t in order:
            for up in (1, 0):
                h = 1 + (block + 4) * 2 + (1 - up)
                x = rid // dup + (n * n if case == "dense" else n) * up
                e, ms, b = measure(
                    c, sql, (t, h, str(h), band, command(rid, 0, 0, x), t == 1)
                )
                assert e == h + 1
                w.writerow(
                    [
                        n,
                        case,
                        dup,
                        block,
                        ("tree" if band else "freq") if t == 1 else "scan",
                        up,
                        ms,
                        b,
                    ]
                )
                if block in [-4, 11]:
                    c.execute("select assert_head(%s)", (t,))
    print(n, case, dup, "PASS", flush=True)


if __name__ == "__main__":
    c = db()
    load(c)
    c.execute(make())
    random_cases(c)
    w = output("compact", "n case dup block strategy direction ms wal_bytes")
    cost = output(
        "build", "n case dup t build_ms wal_bytes node_count shared_node_bytes"
    )
    for n in [1000, 10000, 100000]:
        for case, dup in [("hot", 1), ("hot", 10), ("sparse", 1), ("dense", 1)]:
            run(c, n, case, dup, w, cost)
