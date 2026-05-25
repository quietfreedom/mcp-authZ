from __future__ import annotations

import argparse
import asyncio
import csv
import json
import os
import subprocess
import sys
import time
import urllib.request
from pathlib import Path
from typing import Dict, List, Tuple

from .client import run_load
from .config import DEFAULT_CONFIG, PerfConfig
from .metrics import summarize, drop_warmup
from .plot import plot_throughput, plot_scalability

ROOT = Path(__file__).resolve().parent.parent
PERF_DIR = Path(__file__).resolve().parent
GO_DIR = PERF_DIR / "go"
MANIFEST_DIR = PERF_DIR / "manifests"


def wait_for_health(url: str, timeout_s: int = 60) -> None:
    deadline = time.time() + timeout_s
    while time.time() < deadline:
        try:
            with urllib.request.urlopen(url, timeout=2) as resp:
                if resp.status == 200:
                    return
        except Exception:
            time.sleep(0.2)
    raise RuntimeError(f"health check failed: {url}")


def start_process(args: List[str], cwd: Path, env: Dict[str, str]) -> subprocess.Popen:
    kwargs = {}
    if os.name == "nt":
        kwargs["creationflags"] = subprocess.CREATE_NEW_PROCESS_GROUP
    else:
        kwargs["start_new_session"] = True
    return subprocess.Popen(
        args,
        cwd=str(cwd),
        env=env,
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
        text=True,
        **kwargs,
    )


def stop_process(proc: subprocess.Popen) -> None:
    if proc.poll() is None:
        proc.terminate()
        try:
            proc.wait(timeout=5)
        except subprocess.TimeoutExpired:
            proc.kill()


def write_manifest(path: Path, rules: int, tool_id: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    if rules <= 1:
        caps = ["read"]
    else:
        caps = [f"cap_{i}" for i in range(rules - 1)]
        caps.append("read")
    manifest = {
        "tool_id": tool_id,
        "name": "perf-tool",
        "version": "1.0.0",
        "description": "performance test tool",
        "profile": "B",
        "capabilities": caps,
        "scopes": ["read"],
        "publisher": {
            "name": "perf",
            "email": "perf@example.com",
            "public_key": "perf-public-key",
        },
        "signature": "",
        "server_keys": ["perf-server-key"],
        "registry_url": "https://registry.mcp-authz.io",
        "published_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
    }
    path.write_text(json.dumps(manifest, indent=2), encoding="utf-8")


def aggregate_stats(records: List[dict], warmup_ratio: float) -> Dict[str, float]:
    usable = drop_warmup([r for r in records if r["status"] == "ok"], warmup_ratio)
    if not usable:
        return {}
    def vals(key: str) -> List[float]:
        return [float(r.get(key, 0.0)) for r in usable]

    e2e = summarize(vals("client_e2e_ms"))
    gw = summarize(vals("gateway_total_ms"))
    tool = summarize(vals("server_tool_ms"))
    manifest = summarize(vals("gateway_manifest_ms"))
    policy = summarize(vals("gateway_policy_ms"))
    cap = summarize(vals("gateway_capability_ms"))
    auth = summarize(vals("gateway_auth_ms"))
    sig = summarize(vals("gateway_sig_ms"))
    cb = summarize(vals("gateway_callback_ms"))

    return {
        "mean_ms": e2e["mean"],
        "p95_ms": e2e["p95"],
        "p99_ms": e2e["p99"],
        "std_ms": e2e["std"],
        "mean_gateway_ms": gw["mean"],
        "p95_gateway_ms": gw["p95"],
        "p99_gateway_ms": gw["p99"],
        "mean_server_tool_ms": tool["mean"],
        "p95_server_tool_ms": tool["p95"],
        "mean_manifest_ms": manifest["mean"],
        "mean_policy_ms": policy["mean"],
        "mean_capability_ms": cap["mean"],
        "p95_capability_ms": cap["p95"],
        "mean_auth_ms": auth["mean"],
        "mean_sig_ms": sig["mean"],
        "mean_callback_ms": cb["mean"],
    }


def compute_error_rate(records: List[dict]) -> float:
    if not records:
        return 0.0
    err = sum(1 for r in records if r["status"] != "ok")
    return err / len(records)


def write_csv(path: Path, rows: List[Dict], fieldnames: List[str]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("w", newline="", encoding="utf-8") as f:
        writer = csv.DictWriter(f, fieldnames=fieldnames)
        writer.writeheader()
        for row in rows:
            writer.writerow(row)


def latex_latency_table(path: Path, direct_stats: Dict[str, float], gw_stats: Dict[str, float]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    content = (
        "\\begin{tabular}{lccc}\n"
        "\\hline\n"
        "Config & Mean (ms) & P95 (ms) & P99 (ms) \\\\\n"
        "\\hline\n"
        f"No Gateway & {direct_stats['mean_ms']:.3f} & {direct_stats['p95_ms']:.3f} & {direct_stats['p99_ms']:.3f} \\\\\n"
        f"Gateway Enabled & {gw_stats['mean_ms']:.3f} & {gw_stats['p95_ms']:.3f} & {gw_stats['p99_ms']:.3f} \\\\\n"
        "\\hline\n"
        "\\end{tabular}\n"
    )
    path.write_text(content, encoding="utf-8")


def run_latency_experiment(cfg: PerfConfig, out_dir: Path) -> Tuple[Dict, Dict, List[dict]]:
    print("[perf] latency experiment started", flush=True)
    latency_rows: List[Dict] = []
    raw_rows: List[Dict] = []

    direct_all: List[dict] = []
    gateway_all: List[dict] = []

    for config_name in ["direct", "gateway"]:
        url = cfg.direct_url if config_name == "direct" else cfg.gateway_url
        for concurrency in cfg.latency_concurrency:
            for run_id in range(cfg.runs):
                records, elapsed = asyncio.run(
                    run_load(url, cfg, concurrency, cfg.duration_s, cfg.min_requests, config_name)
                )
                raw_rows.extend(records)
                stats = aggregate_stats(records, cfg.warmup_ratio)
                latency_rows.append(
                    {
                        "config": config_name,
                        "concurrency": concurrency,
                        "run_id": run_id,
                        "requests": len(records),
                        "duration_s": round(elapsed, 3),
                        **stats,
                    }
                )
                if config_name == "direct" and concurrency == cfg.latency_concurrency[0]:
                    direct_all.extend(records)
                if config_name == "gateway" and concurrency == cfg.latency_concurrency[0]:
                    gateway_all.extend(records)

    write_csv(
        out_dir / "data" / "latency.csv",
        latency_rows,
        fieldnames=list(latency_rows[0].keys()) if latency_rows else [],
    )
    write_csv(
        out_dir / "data" / "latency_raw.csv",
        raw_rows,
        fieldnames=list(raw_rows[0].keys()) if raw_rows else [],
    )

    direct_stats = aggregate_stats(direct_all, cfg.warmup_ratio)
    gateway_stats = aggregate_stats(gateway_all, cfg.warmup_ratio)
    latex_latency_table(out_dir / "latex" / "latency_overhead.tex", direct_stats, gateway_stats)
    print("[perf] latency experiment finished", flush=True)
    return direct_stats, gateway_stats, latency_rows


def run_throughput_experiment(cfg: PerfConfig, out_dir: Path) -> List[Dict]:
    print("[perf] throughput experiment started", flush=True)
    throughput_rows: List[Dict] = []
    for config_name in ["direct", "gateway"]:
        url = cfg.direct_url if config_name == "direct" else cfg.gateway_url
        for concurrency in cfg.throughput_concurrency:
            for run_id in range(cfg.runs):
                print(
                    f"[perf] throughput run: config={config_name}, concurrency={concurrency}, run={run_id+1}/{cfg.runs}",
                    flush=True,
                )
                records, elapsed = asyncio.run(
                    run_load(url, cfg, concurrency, cfg.duration_s, cfg.min_requests, config_name)
                )
                stats = aggregate_stats(records, cfg.warmup_ratio)
                ok_count = sum(1 for r in records if r["status"] == "ok")
                throughput = ok_count / max(elapsed, 0.001)
                print(
                    f"[perf] throughput done: config={config_name}, concurrency={concurrency}, ok={ok_count}, elapsed={elapsed:.2f}s, rps={throughput:.2f}",
                    flush=True,
                )
                throughput_rows.append(
                    {
                        "config": config_name,
                        "concurrency": concurrency,
                        "run_id": run_id,
                        "requests": len(records),
                        "throughput_rps": round(throughput, 3),
                        "error_rate": round(compute_error_rate(records), 6),
                        "mean_ms": round(stats.get("mean_ms", 0.0), 3),
                        "p95_ms": round(stats.get("p95_ms", 0.0), 3),
                        "p99_ms": round(stats.get("p99_ms", 0.0), 3),
                    }
                )

    write_csv(
        out_dir / "data" / "throughput.csv",
        throughput_rows,
        fieldnames=list(throughput_rows[0].keys()) if throughput_rows else [],
    )

    summarized = {}
    for row in throughput_rows:
        key = (row["config"], row["concurrency"])
        summarized.setdefault(key, []).append(row["throughput_rps"])
    plot_rows = [
        {
            "config": cfg,
            "concurrency": conc,
            "throughput_rps": sum(vals) / len(vals),
        }
        for (cfg, conc), vals in summarized.items()
    ]
    plot_throughput(plot_rows, str(out_dir / "figures" / "throughput.pdf"))
    print("[perf] throughput experiment finished", flush=True)
    return throughput_rows


def run_scalability_experiment(cfg: PerfConfig, out_dir: Path) -> List[Dict]:
    print("[perf] scalability experiment started", flush=True)
    rows: List[Dict] = []
    for rules in cfg.rules_scale:
        print(f"[perf] scalability: rules={rules}", flush=True)
        manifest_path = MANIFEST_DIR / f"manifest_{rules}.json"
        write_manifest(manifest_path, rules, cfg.tool_id)
        gw_proc = start_gateway(cfg, manifest_path)
        wait_for_health(cfg.health_url_gateway)

        for run_id in range(cfg.runs):
            print(
                f"[perf] scalability run: rules={rules}, run={run_id+1}/{cfg.runs}",
                flush=True,
            )
            records, elapsed = asyncio.run(
                run_load(cfg.gateway_url, cfg, cfg.scale_concurrency, cfg.duration_s, cfg.min_requests, "gateway")
            )
            stats = aggregate_stats(records, cfg.warmup_ratio)
            ok_count = sum(1 for r in records if r["status"] == "ok")
            throughput = ok_count / max(elapsed, 0.001)
            print(
                f"[perf] scalability done: rules={rules}, ok={ok_count}, elapsed={elapsed:.2f}s, rps={throughput:.2f}",
                flush=True,
            )
            rows.append(
                {
                    "rules": rules,
                    "run_id": run_id,
                    "concurrency": cfg.scale_concurrency,
                    "requests": len(records),
                    "throughput_rps": round(throughput, 3),
                    "mean_gateway_ms": round(stats.get("mean_gateway_ms", 0.0), 3),
                    "p95_gateway_ms": round(stats.get("p95_gateway_ms", 0.0), 3),
                    "mean_capability_ms": round(stats.get("mean_capability_ms", 0.0), 6),
                    "p95_capability_ms": round(stats.get("p95_capability_ms", 0.0), 6),
                }
            )

        stop_process(gw_proc)

    write_csv(
        out_dir / "data" / "scalability.csv",
        rows,
        fieldnames=list(rows[0].keys()) if rows else [],
    )

    summarized = {}
    for row in rows:
        summarized.setdefault(row["rules"], []).append(row)
    plot_rows = []
    for rules, items in summarized.items():
        plot_rows.append(
            {
                "rules": rules,
                "mean_gateway_ms": sum(i["mean_gateway_ms"] for i in items) / len(items),
                "mean_capability_ms": sum(i["mean_capability_ms"] for i in items) / len(items),
            }
        )
    plot_scalability(plot_rows, str(out_dir / "figures" / "scalability.pdf"))
    print("[perf] scalability experiment finished", flush=True)
    return rows


def start_server(cfg: PerfConfig) -> subprocess.Popen:
    env = os.environ.copy()
    env["PERF_SERVER_ADDR"] = cfg.direct_url.replace("http://127.0.0.1", "").replace("/mcp", "")
    return start_process(["go", "run", "./cmd/perf_server"], GO_DIR, env)


def start_gateway(cfg: PerfConfig, manifest_path: Path) -> subprocess.Popen:
    env = os.environ.copy()
    env["PERF_GATEWAY_ADDR"] = cfg.gateway_url.replace("http://127.0.0.1", "").replace("/mcp", "")
    env["PERF_BACKEND_URL"] = cfg.direct_url
    env["PERF_MANIFEST_PATH"] = str(manifest_path)
    env["PERF_TOOL_ID"] = cfg.tool_id
    env["PERF_TOKEN"] = cfg.access_token
    env["PERF_HMAC_SECRET"] = cfg.hmac_secret
    env["PERF_SERVER_KEY_ID"] = "perf-server-key"
    env["PERF_ENABLE_TIMING"] = "1"
    return start_process(["go", "run", "./cmd/perf_gateway"], GO_DIR, env)


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--out_dir", default="results", help="output directory")
    args = parser.parse_args()

    cfg = DEFAULT_CONFIG
    out_dir = ROOT / args.out_dir
    (out_dir / "data").mkdir(parents=True, exist_ok=True)
    (out_dir / "figures").mkdir(parents=True, exist_ok=True)
    (out_dir / "latex").mkdir(parents=True, exist_ok=True)

    write_manifest(MANIFEST_DIR / "manifest_base.json", 50, cfg.tool_id)

    print("[perf] starting perf server", flush=True)
    server_proc = start_server(cfg)
    try:
        print("[perf] waiting for perf server health", flush=True)
        wait_for_health(cfg.health_url_server, 60)
    except Exception as exc:
        stop_process(server_proc)
        raise exc

    print("[perf] starting perf gateway", flush=True)
    gw_proc = start_gateway(cfg, MANIFEST_DIR / "manifest_base.json")
    try:
        print("[perf] waiting for perf gateway health", flush=True)
        wait_for_health(cfg.health_url_gateway, 60)

        run_latency_experiment(cfg, out_dir)
        run_throughput_experiment(cfg, out_dir)
    finally:
        stop_process(gw_proc)

    print("[perf] running scalability experiment (gateway only)", flush=True)
    run_scalability_experiment(cfg, out_dir)

    stop_process(server_proc)
    print("[perf] all experiments finished", flush=True)
    return 0


if __name__ == "__main__":
    sys.exit(main())
