from __future__ import annotations

from typing import List, Dict

import matplotlib

matplotlib.use("Agg")
import matplotlib.pyplot as plt


def _configure_chinese_font() -> None:
    plt.rcParams["font.sans-serif"] = [
        "Microsoft YaHei",
        "SimHei",
        "Noto Sans CJK SC",
        "Arial Unicode MS",
        "DejaVu Sans",
    ]
    plt.rcParams["axes.unicode_minus"] = False


_configure_chinese_font()


def plot_throughput(rows: List[Dict], out_path: str) -> None:
    series = {}
    for row in rows:
        key = row["config"]
        series.setdefault(key, []).append((row["concurrency"], row["throughput_rps"]))
    plt.figure(figsize=(6, 4))
    styles = {
        "direct": {"linestyle": "-", "marker": "o"},
        "gateway": {"linestyle": "--", "marker": "s"},
    }
    label_map = {
        "direct": "直连",
        "gateway": "网关",
    }
    for cfg, points in series.items():
        points = sorted(points, key=lambda x: x[0])
        xs = [p[0] for p in points]
        ys = [p[1] for p in points]
        style = styles.get(cfg, {"linestyle": "-", "marker": "o"})
        plt.plot(xs, ys, label=label_map.get(cfg, cfg), color="black", **style)
    plt.xlabel("并发数")
    plt.ylabel("吞吐量（请求/秒）")
    plt.grid(True, linestyle=":", linewidth=0.5)
    plt.legend()
    plt.tight_layout()
    plt.savefig(out_path)
    plt.close()


def plot_scalability(rows: List[Dict], out_path: str) -> None:
    rows = sorted(rows, key=lambda r: r["rules"])
    xs = [r["rules"] for r in rows]
    ys1 = [r["mean_gateway_ms"] for r in rows]
    ys2 = [r["mean_capability_ms"] for r in rows]

    plt.figure(figsize=(6, 4))
    plt.plot(xs, ys1, label="gateway_total_ms", color="black", linestyle="-", marker="o")
    plt.plot(xs, ys2, label="capability_check_ms", color="black", linestyle="--", marker="s")
    plt.xlabel("规则数量")
    plt.ylabel("平均延迟（毫秒）")
    plt.grid(True, linestyle=":", linewidth=0.5)
    plt.legend()
    plt.tight_layout()
    plt.savefig(out_path)
    plt.close()
