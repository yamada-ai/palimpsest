from common import *
import re


def optional():
    s = func("apply_optional")
    tables = ["moment_step", "candidate", "contribution", "step", "roll_step"]
    decl = "\n".join(f" v_{t} ps.{t}[];" for t in tables)
    s = s.replace("DECLARE", "DECLARE\n" + decl + "\n v_changed ps.step[];")
    s = s.replace(
        "_maps jsonb DEFAULT '[]'",
        "_maps jsonb DEFAULT '[]', _persist boolean DEFAULT false",
    )
    for t in tables:

        def repl(m):
            tail = ""
            if t == "step":
                tail = """SELECT ARRAY(SELECT a FROM unnest(v_step) a WHERE
 (a.old_n,a.old_nn,a.old_s,a.old_mn,a.old_nd) IS DISTINCT FROM (a.n,a.nn,a.s,a.mn,a.nd)) INTO v_changed;"""
            return f"""SELECT coalesce(array_agg(row(q.*)::ps.{t}),'{{}}'::ps.{t}[]) INTO v_{t} FROM ({m[1]}) q;
 {tail}"""

        if t == "contribution":
            s = s.replace(
                "WHERE c.t=_t AND c.e=z;\n INSERT INTO contribution",
                "WHERE c.t=_t AND c.e=z\n UNION ALL",
            )
        s = re.sub("INSERT INTO " + t + r"\s+([^;]+);", repl, s)
    for t in tables + ["changed"]:
        s = re.sub(
            r"\b(FROM|USING|JOIN) " + t + r"\b", lambda m: m[1] + f" unnest(v_{t})", s
        )
    save = "\n".join(
        f" INSERT INTO ps.{t} SELECT * FROM unnest(v_{t});" for t in tables
    )
    s = s.replace(
        " UPDATE head SET",
        " IF _persist THEN\n" + save + "\n END IF;\n UPDATE head SET",
    )
    return s


def run(c):
    load(c)
    c.execute(optional())
    from row import build, init, check

    c.execute(build("full"))
    w = output("optional", "n workload block strategy direction ms wal_bytes")
    rng = random.Random(792)
    for n in [1000, 10000, 100000]:
        for case in ["noop", "one", "sparse"] + (
            ["cross100", "cross1000"] if n == 10000 else []
        ):
            truncate(c)
            init(c, n, n, "ref", True)
            h = 1
            for block in range(-10, 60 if case != "cross1000" else 12):
                strategies = ["batch", "off", "on"]
                rng.shuffle(strategies)
                for v in strategies:
                    for up in (1, 0):
                        dx = dict(
                            one=1,
                            noop=0,
                            sparse=n,
                            cross100=100 * n,
                            cross1000=1000 * n,
                        )[case]
                        body = (
                            command(n - 1, 0, (n - 1) // 10, n - 1 + up * dx)
                            if case != "noop"
                            else "[]"
                        )
                        args = (1, h, str(h), "ref", True, body)
                        if v == "batch":
                            sql = stmt("batch")
                        else:
                            sql = "select ps.apply_optional(%s,%s,%s,%s,%s,%s::jsonb,'[]',%s)"
                            args += (v == "on",)
                        e, ms, b = measure(c, sql, args)
                        assert e == h + 1
                        h = e
                        w.writerow([n, case, block, v, up, ms, b])
                        if block == -10 and up:
                            check(c, "ref", True)
                            for tbl in [
                                "moment_step",
                                "candidate",
                                "contribution",
                                "step",
                                "roll_step",
                            ]:
                                rows = c.execute(
                                    f"select count(*) from ps.{tbl} where e=%s", (h,)
                                ).fetchone()[0]
                                if v == "off":
                                    assert rows == 0
            check(c, "ref", True)
            print(n, case, "PASS", flush=True)


if __name__ == "__main__":
    run(db())
