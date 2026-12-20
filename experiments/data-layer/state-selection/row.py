from common import *


def build(name):
    # Share the original command validation, head lock, journal and fact changes.
    f = func("apply_" + name)
    start = f[: f.index(" -- Stage 1")].replace(
        "prev batch%", "scope int[]; prev batch%"
    )
    body = f[f.index(" DELETE FROM fact") : f.index(" -- Stage 2")]
    end = f[f.index(" UPDATE head SET") :]
    if name == "part":
        start += """
 IF cfg OR cardinality(mops)>0 THEN RAISE EXCEPTION 'partition router needs fixed configuration and mapping'; END IF;
 SELECT array_agg(DISTINCT p) INTO scope FROM (
   SELECT o.p FROM unnest(fops) a JOIN fact o ON o.t=_t AND o.id=a.id
   UNION ALL SELECT p FROM unnest(fops) WHERE NOT del
 ) u;
"""
    pred = " AND p=ANY(scope)" if name == "part" else ""
    body += "".join(
        " DELETE FROM " + tbl + " WHERE t=_t" + pred + ";\n"
        for tbl in ["moment", "member", "grp", "rollup"]
    )
    body += """
 INSERT INTO moment SELECT t,p,count(x),sum(x) FROM fact WHERE t=_t @ AND x IS NOT NULL GROUP BY t,p;
 INSERT INTO member SELECT f.t,f.id,f.p,
   CASE WHEN _mode='ref' THEN ARRAY[f.ref] WHEN _mode='map' AND d.label IS NOT NULL
      THEN ARRAY[d.label] ELSE ARRAY[]::int[] END,
   CASE WHEN NOT _band THEN 0 WHEN f.x IS NULL THEN -1
     WHEN f.x::numeric*m.n>=m.s THEN 1 ELSE 0 END,f.x
 FROM fact f LEFT JOIN mapping d USING(t,ref) LEFT JOIN moment m USING(t,p) WHERE f.t=_t @;
 INSERT INTO grp SELECT t,p,g,b,count(*),count(x),coalesce(sum(x),0),min(x),count(DISTINCT x)
 FROM member WHERE t=_t @ GROUP BY t,p,g,b;
 INSERT INTO rollup SELECT t,p,count(*),sum(s) FROM grp WHERE t=_t @ AND nn>0 AND s>=10 GROUP BY t,p;
""".replace("@", pred)
    return start + body + end


def init(c, n, m, mode, band):
    c.execute(
        """select ps.apply_full(1,0,'start',%s,%s,
       (select jsonb_agg(jsonb_build_object('id',i,'p',i/%s::int,'ref',mod(i,%s::int)/10,'x',mod(i,%s::int),'del',false))
        from generate_series(0,%s::int-1)i))""",
        (mode, band, m, m, m, n),
    )
    analyze(c)


def check(c, mode, band):
    c.execute("select ps.assert_head(1)")
    assert c.execute(
        """with w as(select p,id,ref,x,count(x) over(partition by p) n,sum(x) over(partition by p) s from fact where t=1),
    truth as(select id,p,case when %s='ref' then array[ref] else array[]::int[] end as g,case when %s then (x::numeric*n>=s)::int else 0 end as b,x from w),
    actual as(select id,p,g,b,x from member where t=1),
    m as (select p,count(x),sum(x) from fact where t=1 group by p),a as (select p,n,s from moment where t=1)
    select not exists((table truth except all table actual) union all (table actual except all table truth))
    and not exists((table m except all table a) union all (table a except all table m))""",
        (mode, band),
    ).fetchone()[0]


def run(c, w, n, m, k, case, jump, reps, split):
    mode = "ref" if case == "ref" else "all"
    band = case != "hot"
    truncate(c)
    init(c, n, m, mode, band)
    h = 1
    rng = random.Random(824 + n + m + jump + k)
    variants = ["tx", "part", "full"] if m < n else ["tx", "full"]
    for block in range(-1, reps):
        rng.shuffle(variants)
        for v in variants:
            for up in (1, 0):
                body = (
                    "["
                    + ",".join(
                        command(
                            (i + 1) * m - 1, i, (m - 1) // 10, m - 1 + up * jump * m
                        )[1:-1]
                        for i in range(k)
                    )
                    + "]"
                )
                e, ms, b = measure(c, stmt(v), (1, h, str(h), mode, band, body))
                assert e == h + 1
                h = e
                w.writerow([n, m, k, case, jump, split, block, v, up, ms, b])
                if block == -1 and up:
                    check(c, mode, band)
        if block == -1 or block == reps // 2:
            for tbl in ["member", "grp", "moment", "rollup", "fact"]:
                c.execute("vacuum analyze ps." + tbl)
    check(c, mode, band)
    print(n, m, k, case, jump, "PASS", flush=True)


if __name__ == "__main__":
    c = db()
    load(c)
    setup_temp(c, "tx")
    temporary(c, "tx")
    for v in ["part", "full"]:
        c.execute(build(v))
    c.execute("create index fact_partition on ps.fact(t,p,id)")
    w = output("row", "n m k case jump split block strategy direction ms wal_bytes")
    for n in [1000, 10000, 100000]:
        for case, jump in [("ref", 1), ("hot", 1), ("all", n), ("ref", n)]:
            run(c, w, n, n, 1, case, jump, 4 if n >= 100000 else 7, "anchor")
    for n, m, k, jump, split in [
        (10000, 1000, 1, 1, "fit"),
        (10000, 1000, 1, 500, "fit"),
        (10000, 1000, 10, 500, "fit"),
        (10000, 1000, 5, 80, "fit"),
        (10000, 1000, 10, 10, "fit"),
        (10000, 5000, 1, 1500, "fit"),
        (20000, 5000, 2, 2, "fit"),
        (20000, 5000, 4, 2400, "fit"),
        (20000, 10000, 1, 1000, "fit"),
        (20000, 1000, 15, 250, "fit"),
        (20000, 1000, 3, 400, "fit"),
        (20000, 1000, 10, 10, "fit"),
        (15000, 1500, 1, 4, "test"),
        (15000, 1500, 1, 740, "test"),
        (15000, 1500, 5, 100, "test"),
        (15000, 3000, 5, 1500, "test"),
        (15000, 3000, 4, 500, "test"),
        (15000, 5000, 2, 80, "test"),
        (30000, 3000, 2, 1400, "test"),
        (30000, 3000, 10, 1000, "test"),
        (30000, 1000, 24, 1, "test"),
    ]:
        run(c, w, n, m, k, "ref", jump, 4, split)
