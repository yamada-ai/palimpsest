"""Materialize the SQL specializations, also used for standalone smoke checks."""

from common import ROOT
from compact import make
from ablate import optional
from compare import member_freq, scan_delta
from row import build

out = ROOT / "generated"
out.mkdir(exist_ok=True)
for name, sql in [
    ("compact", make()),
    ("memberfreq", member_freq()),
    ("optional", optional()),
    ("full", build("full")),
    ("part", build("part")),
    ("merge", scan_delta()),
]:
    (out / (name + ".sql")).write_text("SET search_path=ps,pg_catalog;\n" + sql + "\n")
