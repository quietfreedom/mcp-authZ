from __future__ import annotations

import argparse
from pathlib import Path

from .config import DEFAULT_CONFIG
from .run_all import (
    MANIFEST_DIR,
    ROOT,
    run_scalability_experiment,
    start_server,
    stop_process,
    wait_for_health,
    write_manifest,
)


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--out_dir", default="results", help="output directory")
    args = parser.parse_args()

    cfg = DEFAULT_CONFIG
    out_dir = ROOT / args.out_dir
    (out_dir / "data").mkdir(parents=True, exist_ok=True)
    (out_dir / "figures").mkdir(parents=True, exist_ok=True)

    write_manifest(MANIFEST_DIR / "manifest_base.json", 50, cfg.tool_id)

    print("[perf] scalability-only: starting perf server", flush=True)
    server_proc = start_server(cfg)
    try:
        print("[perf] scalability-only: waiting for perf server health", flush=True)
        wait_for_health(cfg.health_url_server, 60)
    except Exception as exc:
        stop_process(server_proc)
        raise exc

    try:
        run_scalability_experiment(cfg, out_dir)
    finally:
        stop_process(server_proc)

    print("[perf] scalability-only: finished", flush=True)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
