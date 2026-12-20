"""Exhaustive checks of the reporting and conditional DISTINCT identities, not timing tests."""

from itertools import product
from collections import defaultdict


def run():
    # ID is the stable index into the 3-row vector. Multiple rows may be equal.
    cases = [None] + list(product(range(3), range(2), range(2)))
    count = bad = 0
    for rows in product(cases, repeat=3):
        a = sorted(
            (x, i, g, y) for i, r in enumerate(rows) if r is not None for x, g, y in [r]
        )
        keys = defaultdict(list)
        for x, i, g, y in a:
            keys[g, y].append(x)
        for q in range(4):
            for above in (True, False):
                want = {(g, y) for x, i, g, y in a if (x >= q) == above}
                got = {
                    k
                    for k, xs in keys.items()
                    if (max(xs) >= q if above else min(xs) < q)
                }
                assert want == got
            for r in range(4):
                lo, hi = sorted((q, r))
                want = {g for x, i, g, y in a if lo <= x < hi}
                prev = {}
                got = []
                for x, i, g, y in a:
                    if lo <= x < hi and prev.get(g, -1) < lo:
                        got.append(g)
                    prev[g] = x
                assert set(got) == want and len(got) == len(want)
                bad += len({(g, y) for x, i, g, y in a if lo <= x < hi}) != len(
                    {(g, y, x) for x, i, g, y in a if lo <= x < hi}
                )
                count += 1
    print(
        "states",
        len(cases) ** 3,
        "axis-threshold pairs",
        count,
        "failures of naively summing per-x distinct",
        bad,
    )


if __name__ == "__main__":
    run()
