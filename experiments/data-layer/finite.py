"""Exhaust all ordered pairs for a tiny BAG, including NULL and absence.
Count missed output keys separately from missing identity updates.
Uses no SQL. Run python3 finite.py (do not use -O).
"""

from itertools import product
from collections import Counter
from fractions import Fraction
import math

if not __debug__:
    raise RuntimeError("requires assertions")
absent = "missing"


def full(rows):
    xs = [v for v in rows if v not in (absent, None)]
    mean = Fraction(sum(xs), len(xs)) if xs else None
    members = {
        i: (-1 if v is None else int(v >= mean), v)
        for i, v in enumerate(rows)
        if v != absent
    }
    groups = {}
    for b in (-1, 0, 1):
        vals = [x for k, x in members.values() if k == b]
        vs = [x for x in vals if x is not None]
        if vals:
            groups[b] = (
                len(vals),
                sum(vs) if vs else None,
                min(vs, default=None),
                len(set(vs)),
            )
    return members, groups, math.ceil(mean) if xs else None


def keys(m, ids):
    return {m[i][0] for i in ids if i in m}


domain = (absent, None, -2, -1, 0, 1, 2)
cases = [(v, *full(v)) for v in product(domain, repeat=3)]
stats = Counter()
for (a, old, x, lo), (b, new, y, hi) in product(cases, repeat=2):
    stats["transitions"] += 1
    edits = {i for i in range(3) if a[i] != b[i]}
    moved = {i for i in old.keys() | new.keys() if old.get(i) != new.get(i)}
    changed = {k for k in x.keys() | y.keys() if x.get(k) != y.get(k)}
    after = keys(new, edits)
    both = keys(old, edits) | after
    ids = set(edits)
    if lo is not None and hi is not None:
        ids.update(
            i
            for i, v in enumerate(b)
            if v not in (absent, None) and min(lo, hi) <= v < max(lo, hi)
        )
    routed = keys(old, ids) | keys(new, ids)
    stats["after_only_missed_output"] += int(not changed <= after)
    stats["edited_before_and_after_missed_output"] += int(not changed <= both)
    stats["edited_only_missed_member"] += int(not moved <= edits)
    stats["routed_missed_output"] += int(not changed <= routed)
    stats["routed_missed_member"] += int(not moved <= ids)
    assert moved <= ids and changed <= routed
    rebuilt = {i: m for i, m in old.items() if i not in ids}
    rebuilt.update({i: new[i] for i in ids if i in new})
    assert rebuilt == new
for k, v in stats.items():
    print(f"{k}={v}")
