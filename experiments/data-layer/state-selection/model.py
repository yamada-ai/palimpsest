"""Predictable inputs only: known cardinalities and the fixture value CDF.
The evaluator never passes runtime row counts or holdout times to the selector.
"""

from pathlib import Path
import numpy as np
import pandas as pd
from scipy.optimize import nnls
import json

ROOT = Path(__file__).resolve().parent


def features(d):
    # Uniform partition 0..m-1, exactly one edited maximum per affected p.
    # The maximum itself is already an edit, hence do not double count it.
    U = d.k * (1 + np.minimum(d.jump, d.m // 2 - 1))
    return dict(
        tx=np.array([1, d.k, U], float),
        part=np.array([1, d.k, d.k * d.m], float),
        full=np.array([1, d.n], float),
    )


def predict(d, coeff):
    return {s: float(coeff[s] @ a) for s, a in features(d).items()}


def run():
    x = pd.read_csv(ROOT / "raw/row.csv").query('block>=0 and split!="anchor"')
    df = (
        x.groupby(["split", "n", "m", "k", "jump", "strategy"])
        .ms.median()
        .unstack()
        .reset_index()
    )
    fit = df[df.split == "fit"]
    coeff = {}
    for s in ["tx", "part", "full"]:
        a = np.stack([features(d)[s] for d in fit.itertuples()])
        y = fit[s].to_numpy()
        # Relative squared errors prevent slow cases dominating the fit.
        coeff[s] = nnls(a / y[:, None], np.ones(len(y)))[0]
    print(coeff)
    (ROOT / "model.json").write_text(
        json.dumps({s: v.tolist() for s, v in coeff.items()}, indent=2)
    )
    rows = []
    for d in df.itertuples():
        pred = predict(d, coeff)
        choice = min(pred, key=pred.get)
        true = {s: getattr(d, s) for s in pred}
        opt = min(true, key=true.get)
        rows.append(
            dict(
                split=d.split,
                n=d.n,
                m=d.m,
                k=d.k,
                jump=d.jump,
                **{"pred_" + s: v for s, v in pred.items()},
                **true,
                pick=choice,
                best=opt,
                actual=true[choice],
                oracle=true[opt],
                ratio=true[choice] / true[opt]
            )
        )
    r = pd.DataFrame(rows)
    r.to_csv(ROOT / "decisions.csv", index=False)
    z = r.query("split=='test'")
    print(z.round(2).to_string(index=False))
    print(
        z[["tx", "part", "full", "actual", "oracle"]].sum(),
        (z.pick == z.best).sum(),
        z.ratio.max(),
    )


if __name__ == "__main__":
    run()
