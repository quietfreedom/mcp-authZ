from __future__ import annotations

import asyncio
import base64
import hmac
import json
import time
from typing import Dict, List, Tuple

import aiohttp

from .config import PerfConfig


def _json_bytes(payload: Dict) -> bytes:
    return json.dumps(payload, separators=(",", ":"), sort_keys=True).encode("utf-8")


def _sign_request(body: bytes, secret: str) -> str:
    mac = hmac.new(secret.encode("utf-8"), body, digestmod="sha256")
    return base64.urlsafe_b64encode(mac.digest()).decode("utf-8")


def _build_request(cfg: PerfConfig) -> Tuple[Dict, bytes, Dict[str, str]]:
    payload = {
        "jsonrpc": "2.0",
        "id": 1,
        "method": "tools/execute",
        "params": {
            "tool_id": cfg.tool_id,
            "session_id": cfg.session_id,
            "action": cfg.action,
            "resource": cfg.resource,
            "sleep_ms": cfg.sleep_ms,
            "access_token": cfg.access_token,
        },
    }
    body = _json_bytes(payload)
    signature = _sign_request(body, cfg.hmac_secret)
    headers = {
        "Content-Type": "application/json",
        "X-Req-Signature": signature,
    }
    return payload, body, headers


async def _worker(
    session: aiohttp.ClientSession,
    url: str,
    cfg: PerfConfig,
    end_time: float,
    min_requests: int,
    records: List[dict],
    config_name: str,
    concurrency: int,
):
    count = 0
    while time.perf_counter() < end_time or count < min_requests:
        payload, body, headers = _build_request(cfg)
        start_ns = time.perf_counter_ns()
        status = "ok"
        gw = {}
        server_tool_ms = 0.0
        error_msg = ""
        try:
            async with session.post(url, data=body, headers=headers) as resp:
                resp_json = await resp.json()
                if "error" in resp_json and resp_json["error"] is not None:
                    status = "error"
                    error_msg = str(resp_json["error"])
                else:
                    result = resp_json.get("result", {})
                    gw = result.get("gw_timing", {}) or {}
                    server_tool_ms = float(result.get("server_tool_ms", 0.0))
        except Exception as exc:
            status = "error"
            error_msg = str(exc)
        end_ns = time.perf_counter_ns()
        e2e_ms = (end_ns - start_ns) / 1_000_000.0
        records.append(
            {
                "config": config_name,
                "concurrency": concurrency,
                "client_e2e_ms": e2e_ms,
                "gateway_total_ms": float(gw.get("total_ms", 0.0)),
                "gateway_manifest_ms": float(gw.get("manifest_ms", 0.0)),
                "gateway_policy_ms": float(gw.get("policy_ms", 0.0)),
                "gateway_capability_ms": float(gw.get("capability_ms", 0.0)),
                "gateway_auth_ms": float(gw.get("auth_ms", 0.0)),
                "gateway_sig_ms": float(gw.get("sig_ms", 0.0)),
                "gateway_callback_ms": float(gw.get("callback_ms", 0.0)),
                "gateway_forward_ms": float(gw.get("forward_ms", 0.0)),
                "server_tool_ms": server_tool_ms,
                "status": status,
                "error": error_msg,
            }
        )
        count += 1


async def run_load(
    url: str,
    cfg: PerfConfig,
    concurrency: int,
    duration_s: int,
    min_requests: int,
    config_name: str,
) -> tuple[List[dict], float]:
    records: List[dict] = []
    start_time = time.perf_counter()
    end_time = start_time + duration_s
    timeout = aiohttp.ClientTimeout(total=cfg.request_timeout_s)
    async with aiohttp.ClientSession(timeout=timeout) as session:
        tasks = [
            _worker(session, url, cfg, end_time, min_requests, records, config_name, concurrency)
            for _ in range(concurrency)
        ]
        await asyncio.gather(*tasks)
    elapsed = time.perf_counter() - start_time
    return records, elapsed
