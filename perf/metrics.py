from __future__ import annotations

import math
from statistics import mean, pstdev
from typing import List, Dict


def _percentile(sorted_vals: List[float], p: float) -> float:
    if not sorted_vals:
        return 0.0
    if p <= 0:
        return sorted_vals[0]
    if p >= 100:
        return sorted_vals[-1]
    k = (len(sorted_vals) - 1) * (p / 100.0)
    f = math.floor(k)
    c = math.ceil(k)
    if f == c:
        return sorted_vals[int(k)]
    d0 = sorted_vals[int(f)] * (c - k)
    d1 = sorted_vals[int(c)] * (k - f)
    return d0 + d1


def summarize(values: List[float]) -> Dict[str, float]:
    if not values:
        return {"mean": 0.0, "p95": 0.0, "p99": 0.0, "std": 0.0}
    vals = sorted(values)
    return {
        "mean": mean(vals),
        "p95": _percentile(vals, 95.0),
        "p99": _percentile(vals, 99.0),
        "std": pstdev(vals) if len(vals) > 1 else 0.0,
    }


def drop_warmup(records: List[dict], warmup_ratio: float) -> List[dict]:
    if not records:
        return []
    drop = int(len(records) * warmup_ratio)
    if drop <= 0:
        return records
    return records[drop:]
