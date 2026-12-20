"""Sensitivity to the rebuild implementation. All paths publish members and both aggregates."""

from row import build
from common import *
from ablate import optional
from compact import make


def scan_delta():
    f = build("full").replace("FUNCTION apply_full", "FUNCTION apply_merge")
    pre = f[: f.index(" DELETE FROM moment")]
    post = f[f.index(" UPDATE head SET") :]
    return pre + """
    IF cfg OR cardinality(mops)>0 THEN RAISE EXCEPTION 'fixed config only'; END IF;
    DELETE FROM moment WHERE t=_t;
    INSERT INTO moment SELECT t,p,count(x),sum(x) FROM fact WHERE t=_t AND x IS NOT NULL GROUP BY t,p;
    DELETE FROM member o USING unnest(fops) a WHERE o.t=_t AND a.del AND a.id=o.id;
    WITH r AS (
      SELECT f.t,f.id,f.p,
      CASE WHEN _mode='ref' THEN ARRAY[f.ref] WHEN _mode='map' AND d.label IS NOT NULL
        THEN ARRAY[d.label] ELSE ARRAY[]::int[] END g,
      CASE WHEN NOT _band THEN 0 WHEN f.x IS NULL THEN -1
        WHEN f.x::numeric*m.n>=m.s THEN 1 ELSE 0 END b,f.x
      FROM fact f LEFT JOIN mapping d USING(t,ref) LEFT JOIN moment m USING(t,p) WHERE f.t=_t)
    INSERT INTO member
      SELECT r.* FROM r LEFT JOIN member o USING(t,id)
      WHERE o.id IS NULL OR (r.p,r.g,r.b,r.x) IS DISTINCT FROM (o.p,o.g,o.b,o.x)
    ON CONFLICT(t,id) DO UPDATE SET p=excluded.p,g=excluded.g,b=excluded.b,x=excluded.x;
    WITH a AS MATERIALIZED (
      SELECT t,p,g,b,count(*) n,count(x) nn,coalesce(sum(x),0) s,min(x) mn,count(DISTINCT x) nd
      FROM member WHERE t=_t GROUP BY t,p,g,b),
    gone AS (DELETE FROM grp o WHERE o.t=_t AND NOT EXISTS
      (SELECT FROM a WHERE (a.t,a.p,a.g,a.b)=(o.t,o.p,o.g,o.b)))
    INSERT INTO grp SELECT a.* FROM a LEFT JOIN grp o USING(t,p,g,b)
      WHERE o.n IS NULL OR (a.n,a.nn,a.s,a.mn,a.nd) IS DISTINCT FROM (o.n,o.nn,o.s,o.mn,o.nd)
      ON CONFLICT(t,p,g,b) DO UPDATE SET n=excluded.n,nn=excluded.nn,s=excluded.s,mn=excluded.mn,nd=excluded.nd;
    DELETE FROM rollup WHERE t=_t;
    INSERT INTO rollup SELECT t,p,count(*),sum(s) FROM grp WHERE t=_t AND nn>0 AND s>=10 GROUP BY t,p;
    """ + post


def member_freq():
    f = make().replace("FUNCTION apply_compact", "FUNCTION apply_memberfreq")
    return f.replace(
        " DELETE FROM rollup WHERE",
        """
    IF _band THEN RAISE EXCEPTION 'unbanded only'; END IF;
    DELETE FROM member o USING unnest(fops) a WHERE o.t=_t AND a.del AND a.id=o.id;
    INSERT INTO member SELECT _t,id,0,'{}',0,x FROM unnest(fops) WHERE NOT del
     ON CONFLICT(t,id) DO UPDATE SET x=excluded.x;
    DELETE FROM rollup WHERE""",
    )


def run(c, w, n, case):
    truncate(c)
    c.execute("truncate ps.node,ps.shape")
    mode = "ref" if case == "sparse" else "all"
    band = case in ("sparse", "dense")
    variants = ["optional", "merge"]
    if not band:
        variants.append("memberfreq")
    if case == "dense":
        variants = ["merge", "optional"]
    route = {v: i + 1 for i, v in enumerate(variants)}
    for v, t in route.items():
        init = "memberfreq" if v == "memberfreq" else "full"
        c.execute(
            f"""select ps.apply_{init}(%s,0,'start',%s,%s,
          (select jsonb_agg(jsonb_build_object('id',i,'p',0,'ref',i/10,'x',i,'del',false))
            from generate_series(0,%s::int-1)i))""",
            (t, mode, band, n),
        )
    analyze(c)
    c.execute("analyze node")
    rid = 0 if case == "minimum" else n - 1
    rng = random.Random(78221)
    for block in range(-2, 5):
        rng.shuffle(variants)
        for v in variants:
            t = route[v]
            for up in [1, 0]:
                h = (block + 2) * 2 + 2 - up
                new = rid + up * (n * n if case == "dense" else n)
                e, ms, b = measure(
                    c,
                    stmt(v),
                    (t, h, str(h), mode, band, command(rid, 0, rid // 10, new)),
                )
                assert e == h + 1
                w.writerow([n, case, block, v, up, ms, b])
                if block in [-2, 4]:
                    c.execute("select assert_head(%s)", (t,))
                    assert c.execute(
                        """with expected as (select f.id,f.p,
                      case when %s='ref' then array[f.ref] else array[]::int[] end g,
                      case when not %s then 0 else (f.x::numeric*m.n>=m.s)::int end b,f.x
                      from fact f join moment m using(t,p) where f.t=%s),
                      actual as (select id,p,g,b,x from member where t=%s)
                      select not exists((table actual except all table expected)
                         union all (table expected except all table actual))""",
                        (mode, band, t, t),
                    ).fetchone()[0]
    print(n, case, "PASS", flush=True)


if __name__ == "__main__":
    c = db()
    load(c)
    for s in [build("full"), optional(), scan_delta(), member_freq()]:
        c.execute(s)
    w = output("compare", "n case block strategy direction ms wal_bytes")
    for n in [10000, 100000]:
        for case in ["hot", "minimum", "sparse", "dense"]:
            run(c, w, n, case)
