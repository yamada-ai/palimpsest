"""Work counts are the primary metric. Local timings are illustrative, not an SLA."""

import time
import statistics
from pathlib import Path
from verify import db, send, fact

# Independent SELECT from current inputs; no write or evidence collection.
FULL = """
WITH w AS (
 SELECT p, CASE WHEN %s THEN ref END AS g,x,
        sum(x) OVER (PARTITION BY p) AS s,count(x) OVER (PARTITION BY p) AS n
 FROM ps.fact WHERE t=%s
), agg AS (
 SELECT p,g,CASE WHEN %s THEN (x::numeric*n>=s)::int ELSE 0 END AS b,
        count(*) AS n,count(x) AS nn,sum(x) AS total,min(x) AS mn,count(distinct x) AS nd
 FROM w GROUP BY 1,2,3
)
SELECT sum(n),sum(nn),sum(total),sum(mn),sum(nd),count(*) filter (where total>=10),
 sum(total) filter (where total>=10) FROM agg
"""


def run(c, t, case, n):
    band = case != "hot"
    mode = "ref" if band else "all"
    assert (
        send(c, t, 0, "initial", mode, band, [fact(i, 0, i // 10, i) for i in range(n)])
        == 1
    )
    c.execute(
        "analyze ps.fact; analyze ps.member; analyze ps.grp; analyze ps.step; analyze ps.candidate; analyze ps.contribution"
    )
    inc, full = [], []
    for i in range(12):
        more = n * n if case == "dense" else n
        new = n - 1 + (more if i % 2 == 0 else 0)
        begin = time.perf_counter_ns()
        e = send(c, t, i + 1, str(i), mode, band, [fact(n - 1, 0, (n - 1) // 10, new)])
        mid = time.perf_counter_ns()
        stats = c.execute(FULL, (band, t, band)).fetchone()
        end = time.perf_counter_ns()
        assert stats[0] == n and stats[2] == n * (n - 1) // 2 + new - (n - 1)
        c.execute("select assert_head(%s)", (t,))
        if i == 2:
            counts = c.execute(
                """WITH s AS (SELECT * FROM step WHERE t=%s AND e=%s)
            SELECT (SELECT count(*) FROM candidate WHERE t=%s AND e=%s),
                   count(*),sum(n),(SELECT count(*) FROM changed WHERE t=%s AND e=%s) FROM s""",
                (t, e, t, e, t, e),
            ).fetchone()
        if i >= 2:
            inc.append((mid - begin) / 1e6)
            full.append((end - mid) / 1e6)
    print(
        case,
        n,
        *counts,
        f"{statistics.median(inc):.3f}",
        f"{statistics.median(full):.3f}",
        sep=",",
        flush=True,
    )


if __name__ == "__main__":
    with db() as c:
        if not c.execute("select to_regnamespace('ps')").fetchone()[0]:
            for name in ("01_kernel.sql", "02_oracle.sql"):
                c.execute((Path(__file__).parent / name).read_text())
        print(
            "case,N,candidates,seed_keys,post_members_in_keys,changed_keys,apply_p50_ms,full_select_p50_ms"
        )
        for j, n in enumerate((1000, 10000)):
            for k, case in enumerate(("sparse", "hot", "dense")):
                run(c, 100 + 3 * j + k, case, n)
