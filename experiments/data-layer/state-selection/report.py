from pathlib import Path
import pandas as pd
import numpy as np

ROOT = Path(__file__).resolve().parent


def raw(name):
    return pd.read_csv(ROOT / "raw" / (name + ".csv")).query("block>=0")


def summary():
    for name, fields in [
        ("audit", "n workload"),
        ("compact", "n case dup"),
        ("row", "n m k case jump split"),
        ("compare", "n case"),
        ("stress", "dist n m k jump predicted sampled estimate_u actual_u"),
    ]:
        x = raw(name)
        r = x.groupby(fields.split() + ["strategy"]).agg(
            count=("ms", "size"),
            ms=("ms", "median"),
            p95=("ms", lambda a: a.quantile(0.95)),
            wal=("wal_bytes", "median"),
        )
        r.to_csv(ROOT / (name + "_summary.csv"))
        if name in ("row", "compact", "compare"):
            print(
                name, r.reset_index().query("n==100000").round(3).to_string(index=False)
            )
    # Resample entire blocks: each block contains a forward edit and its inverse for each variant.
    rng = np.random.default_rng(7286)
    rows = []
    for (n, work), g in raw("optional").groupby(["n", "workload"]):
        a = g.pivot(index=["block", "direction"], columns="strategy", values="ms")
        b = g.pivot(
            index=["block", "direction"], columns="strategy", values="wal_bytes"
        )
        f = a["on"].values.reshape(-1, 2)
        gap = f - a.off.values.reshape(-1, 2)
        effect = np.median(gap) / np.median(f)
        idx = rng.integers(0, len(gap), (5000, len(gap)))
        lo, hi = np.quantile(
            np.median(gap[idx], axis=(1, 2)) / np.median(f[idx], axis=(1, 2)),
            [0.025, 0.975],
        )
        rows.append(
            dict(
                n=n,
                workload=work,
                blocks=len(gap),
                orig=a.batch.median(),
                on=a["on"].median(),
                off=a.off.median(),
                diff_ms=np.median(gap),
                fraction=effect,
                lo=lo,
                hi=hi,
                wal_on=b["on"].median(),
                wal_off=b.off.median(),
            )
        )
    d = pd.DataFrame(rows)
    d.to_csv(ROOT / "audit_effect.csv", index=False)
    print(d.round(4).to_string(index=False))


if __name__ == "__main__":
    summary()
