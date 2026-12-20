from common import *
from compact import make, sql, confirm
from ablate import optional


# Additional checks not part of timing.
def trace(c):
    c.execute(optional())
    rng = random.Random(858)
    for h in range(100):
        ff = []
        for rid in rng.sample(range(50), rng.randrange(7)):
            deleted = rng.random() < 0.25
            ff.append(
                {
                    "id": rid,
                    "p": None if deleted else rng.randrange(3),
                    "ref": None if deleted else rng.randrange(4),
                    "x": None if deleted else rng.choice([None, 0, 0, 4, -12, 8, 100]),
                    "del": deleted,
                }
            )
        dd = []
        for ref in rng.sample(range(4), rng.randrange(3)):
            label = rng.choice([None, 0, 1])
            dd.append({"ref": ref, "label": label, "del": label is None})
        args = (
            h,
            str(h),
            rng.choice(["ref", "map", "all"]),
            rng.choice([True, False]),
            json.dumps(ff),
            json.dumps(dd),
        )
        c.execute("select apply_batch(1,%s,%s,%s,%s,%s,%s)", args)
        for t, persist in [(2, True), (3, False)]:
            c.execute(
                "select apply_optional(%s,%s,%s,%s,%s,%s,%s,%s)", (t, *args, persist)
            )
        for t in [1, 2, 3]:
            c.execute("select assert_head(%s)", (t,))
        for table in ["candidate", "contribution", "step", "roll_step", "moment_step"]:
            a, b, d = [
                sorted(
                    x[0]
                    for x in c.execute(
                        f"select (to_jsonb(m)-'t')::text from {table} m where t=%s and e=%s",
                        (t, h + 1),
                    )
                )
                for t in (1, 2, 3)
            ]
            assert a == b and not d, (table, h)
    print(
        "100 mixed cuts: identical five trace relations when enabled; no trace rows when disabled. PASS"
    )


def replay(c):
    truncate(c)
    c.execute(make())
    for band in [True, False]:
        c.execute("truncate ps.shape,ps.node")
        truncate(c)
        for h, ops in enumerate(
            [
                [(1, None), (2, 0), (3, 0), (4, 2**35 - 1)],
                [(2, 3), (3, 5)],
                [(1, 0), (4, "del")],
                [(1, "del"), (3, None)],
            ]
        ):
            ff = [
                {
                    "id": i,
                    "p": 0 if x != "del" else None,
                    "ref": 0 if x != "del" else None,
                    "x": x if x != "del" else None,
                    "del": x == "del",
                }
                for i, x in ops
            ]
            c.execute(sql, (1, h, str(h), band, json.dumps(ff), True))
        c.execute(
            """with src as (select distinct on(a.id) a.*,e from batch cross join lateral unnest(ff) a
                       where t=1 order by a.id,e desc)
                     select apply_compact(2,0,'shadow','all',%s,coalesce(jsonb_agg(to_jsonb(src)-'e') filter(where not del),'[]'),'[]',true) from src""",
            (band,),
        )
        for h2 in [0, 1]:
            if h2:
                for t in [1, 2]:
                    c.execute(
                        sql,
                        (
                            t,
                            4 if t == 1 else 1,
                            "next",
                            band,
                            command(2, 0, 0, 42),
                            True,
                        ),
                    )
            for table in ["node", "moment", "grp", "fact", "rollup"]:
                a, b = [
                    sorted(
                        x[0]
                        for x in c.execute(
                            f"select (to_jsonb(m)-'t')::text from {table} m where t=%s",
                            (t,),
                        )
                    )
                    for t in (1, 2)
                ]
                assert a == b, table
            confirm(c, 1, band)
            c.execute("select assert_head(2)")
    print(
        "journal to fresh projection, identical nodes, outputs and next update for both shapes. PASS"
    )


if __name__ == "__main__":
    c = db()
    load(c)
    trace(c)
    replay(c)
