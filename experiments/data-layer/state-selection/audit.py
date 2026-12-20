from common import *

c = db()
load(c)
scratch(c, "unlogged")
for kind in ["tx", "session"]:
    setup_temp(c, kind)
ss = db()
tx = db()
temporary(ss, "session")
temporary(tx, "tx")
clients = {"batch": c, "unlogged": c, "session": ss, "tx": tx}
rng = random.Random(38192)
w = output("audit", "n workload block strategy direction ms wal_bytes")
for n in [1000, 10000]:
    for kind in ["noop", "one", "sparse"]:
        truncate(c)
        c.execute(
            "truncate unlogged.candidate,unlogged.moment_step,unlogged.contribution,unlogged.step,unlogged.roll_step"
        )
        ss.execute(
            "truncate pg_temp.candidate,pg_temp.moment_step,pg_temp.contribution,pg_temp.step,pg_temp.roll_step"
        )
        tiny_init(tx, n)
        h = 1
        for block in range(-8, 60):
            order = list(clients)
            rng.shuffle(order)
            for k in order:
                for up in (1, 0):
                    x = n - 1 + up * (n if kind == "sparse" else 1)
                    body = (
                        command(n - 1, 0, (n - 1) // 10, x) if kind != "noop" else "[]"
                    )
                    e, ms, b = measure(
                        clients[k], stmt(k), (1, h, str(h), "ref", True, body)
                    )
                    assert e == h + 1
                    h = e
                    w.writerow([n, kind, block, k, up, ms, b])
                    if block in (-8, 0, 59):
                        c.execute("select ps.assert_head(1)")
        print(n, kind, "ok", flush=True)
