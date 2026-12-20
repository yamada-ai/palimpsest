"""Plan eligibility before cost selection. This models only the measured fixed-plan families."""

from dataclasses import dataclass
import math


@dataclass(frozen=True)
class Demand:
    # grouped is true for subdivisions beyond a single p and its bands.
    grouped: bool = False
    bands: bool = False
    same_axis: bool = True
    bounded35: bool = True
    eager_member: bool = False
    eager_trace: bool = False
    fixed_layout: bool = True
    one_partition: bool = True
    needs_on_demand_rid: bool = False
    # All options assume journal + direct rid lookup and a two-stage aggregate.


def legal(d):
    if not d.same_axis:
        return {"generic_full_spec_only"}
    r = {"original"}
    if d.eager_trace:
        return r
    r.update(["full", "optional_off"])
    if not d.fixed_layout:
        return r
    r.add("merge")
    if not d.one_partition:
        return r
    if d.grouped:
        return r
    if d.bounded35 and not d.bands:
        r.add("memberfreq")
    if d.eager_member:
        return r
    if d.bounded35:
        r.update(["scan", "tree" if d.bands else "freq"])
    return r


@dataclass(frozen=True)
class Profile:
    build: float
    write: float
    wal: float
    extra_bytes: float
    read: float


def choose(d, profiles, updates, reads=0, wal_price=0, memory_limit=math.inf):
    allowed = legal(d)
    # Include conversion cost in build. Prices in ms/byte must come from the deployment.
    scores = {
        name: p.build + updates * (p.write + wal_price * p.wal) + reads * p.read
        for name, p in profiles.items()
        if name in allowed and p.extra_bytes <= memory_limit
    }
    if not scores:
        raise ValueError("no measured legal plan; require full specification")
    return min(scores, key=scores.get), scores


if __name__ == "__main__":
    assert "tree" not in legal(Demand(bands=True, eager_member=True))
    assert "tree" not in legal(Demand(bands=True, grouped=True))
    assert "tree" not in legal(Demand(bands=True, same_axis=False))
    assert "tree" in legal(Demand(bands=True, needs_on_demand_rid=True))
    assert "memberfreq" in legal(Demand(eager_member=True))
    assert legal(Demand(eager_trace=True)) == {"original"}
    scan = Profile(1712.392, 85.424375, 1880, 0, 0)
    tree = Profile(2730.556, 2.2082235, 14000, 25673728, 0)
    for n in (1, 12, 13, 100):
        print(n, choose(Demand(bands=True), {"scan": scan, "tree": tree}, n))
