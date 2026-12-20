# Independent stress cases chosen after freezing the coefficients. Not part of
# the original 9 holdouts. Predict before executing each plan.
from row import *
from model import predict, np
from types import SimpleNamespace

coeff = {
    s: np.array(v) for s, v in json.loads((ROOT / "model.json").read_text()).items()
}


def run_case(c, w, dist, n, m, k, jump):
    truncate(c)
    xs = {
        "spike": "400",
        "gap": "case when mod(i,$m)<$m/2 then 0 else $m-1 end",
        "uniform": "mod(i,$m)",
    }[dist].replace("$m", str(m))
    c.execute(f"""select ps.apply_full(1,0,'start','ref',true,
      (select jsonb_agg(jsonb_build_object('id',i,'p',i/{m},'ref',mod(i,{m})/10,'x',{xs},'del',false))
      from generate_series(0,{n}-1)i))""")
    analyze(c)
    old = 400 if dist == "spike" else m - 1
    # Select a fixed systematic sample from the old state once, outside timing.
    # This illustrates pre-maintained samples, not zero-cost ad-hoc access.
    q = c.execute("select boundary(s,n) from moment where p=0").fetchone()[0]
    sample = c.execute(
        "select x from fact where p=0 and id<>%s and mod(id,10)=0", (m - 1,)
    ).fetchall()
    uh = k * (1 + (m - 1) * sum(q <= x[0] < q + jump for x in sample) / len(sample))
    d = SimpleNamespace(n=n, m=m, k=k, jump=jump)
    est = predict(d, coeff)
    adj = dict(est, tx=coeff["tx"] @ np.array([1, k, uh]))
    choice = min(est, key=est.get)
    fixed = min(adj, key=adj.get)
    actual_u = (
        k
        + c.execute(
            "select count(*) from fact where p<%s and mod(id,%s)<>%s and x>=%s and x<%s",
            (k, m, m - 1, q, q + jump),
        ).fetchone()[0]
    )
    print(dist, n, m, k, jump, choice, fixed, uh, actual_u, flush=True)
    h = 1
    rng = random.Random(10212)
    for block in range(-1, 5):
        variants = ["tx", "full", "part"]
        rng.shuffle(variants)
        for v in variants:
            for up in (1, 0):
                body = (
                    "["
                    + ",".join(
                        command((i + 1) * m - 1, i, (m - 1) // 10, old + up * jump * m)[
                            1:-1
                        ]
                        for i in range(k)
                    )
                    + "]"
                )
                e, ms, b = measure(c, stmt(v), (1, h, str(h), "ref", True, body))
                assert e == h + 1
                h = e
                w.writerow(
                    [
                        dist,
                        n,
                        m,
                        k,
                        jump,
                        block,
                        v,
                        up,
                        ms,
                        b,
                        choice,
                        fixed,
                        uh,
                        actual_u,
                    ]
                )
                if block == -1 and up:
                    check(c, "ref", True)
        if block in [-1, 2]:
            for tbl in ["member", "grp", "moment", "rollup", "fact"]:
                c.execute("vacuum analyze ps." + tbl)
    check(c, "ref", True)


if __name__ == "__main__":
    c = db()
    load(c)
    setup_temp(c, "tx")
    temporary(c, "tx")
    for v in ["part", "full"]:
        c.execute(build(v))
    c.execute("create index fact_partition on ps.fact(t,p,id)")
    w = output(
        "stress",
        "dist n m k jump block strategy direction ms wal_bytes predicted sampled estimate_u actual_u",
    )
    for case in [
        ("uniform", 16000, 200, 80, 100),
        ("spike", 12000, 2000, 3, 5),
        ("gap", 12000, 2000, 3, 800),
        ("uniform", 12000, 2000, 3, 800),
    ]:
        run_case(c, w, *case)
    print("PASS")
