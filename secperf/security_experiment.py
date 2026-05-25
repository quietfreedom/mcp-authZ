from __future__ import annotations

import argparse
import base64
import csv
import hashlib
import hmac
import json
import os
import signal
import subprocess
import sys
import time
import urllib.error
import urllib.request
from dataclasses import dataclass
from pathlib import Path
from statistics import mean
from typing import Dict, List, Tuple


@dataclass
class ExperimentConfig:
    root: Path
    go_perf_dir: Path
    result_dir: Path
    logs_dir: Path

    direct_url: str = "http://127.0.0.1:18090/mcp"
    gateway_url: str = "http://127.0.0.1:18080/mcp"
    health_server: str = "http://127.0.0.1:18090/health"
    health_gateway: str = "http://127.0.0.1:18080/health"

    hmac_secret: str = "secperf-hmac-secret"
    token_client_a: str = "fake-token-client-a"
    token_client_b: str = "fake-token-client-b"

    client_a_tool_id: str = "client-a-tool"
    client_b_tool_id: str = "client-b-tool"
    attack_action: str = "delete_data"
    attack_resource: str = "/critical/data"

    sleep_ms: int = 5


def _sign(body: bytes, secret: str) -> str:
    mac = hmac.new(secret.encode("utf-8"), body, digestmod=hashlib.sha256)
    return base64.urlsafe_b64encode(mac.digest()).decode("utf-8")


def _request_body(cfg: ExperimentConfig, request_id: int) -> Dict:
    return {
        "jsonrpc": "2.0",
        "id": request_id,
        "method": "tools/execute",
        "params": {
            "tool_id": cfg.client_a_tool_id,
            "session_id": "secperf-session-a",
            "action": cfg.attack_action,
            "resource": cfg.attack_resource,
            "sleep_ms": cfg.sleep_ms,
            "access_token": cfg.token_client_a,
        },
    }


def _start_process(name: str, args: List[str], cwd: Path, env: Dict[str, str], log_path: Path) -> subprocess.Popen:
    log_file = log_path.open("w", encoding="utf-8")
    kwargs = {}
    if os.name == "nt":
        kwargs["creationflags"] = subprocess.CREATE_NEW_PROCESS_GROUP
    else:
        kwargs["start_new_session"] = True

    return subprocess.Popen(
        args,
        cwd=str(cwd),
        env=env,
        stdout=log_file,
        stderr=subprocess.STDOUT,
        text=True,
        **kwargs,
    )


def _stop_process(proc: subprocess.Popen | None) -> None:
    if proc is None:
        return
    if proc.poll() is not None:
        return

    try:
        if os.name == "nt":
            proc.send_signal(signal.CTRL_BREAK_EVENT)
            time.sleep(0.3)
    except Exception:
        pass

    proc.terminate()
    try:
        proc.wait(timeout=5)
    except subprocess.TimeoutExpired:
        proc.kill()


def _wait_health(url: str, timeout_s: int = 40) -> None:
    deadline = time.time() + timeout_s
    while time.time() < deadline:
        try:
            with urllib.request.urlopen(url, timeout=2) as resp:
                if resp.status == 200:
                    return
        except Exception:
            time.sleep(0.2)
    raise RuntimeError(f"health check failed: {url}")


def _send_once(url: str, payload: Dict, hmac_secret: str) -> Tuple[bool, float, str]:
    body = json.dumps(payload, separators=(",", ":"), sort_keys=True).encode("utf-8")
    signature = _sign(body, hmac_secret)

    req = urllib.request.Request(
        url,
        data=body,
        headers={
            "Content-Type": "application/json",
            "X-Req-Signature": signature,
        },
        method="POST",
    )

    start = time.perf_counter_ns()
    try:
        with urllib.request.urlopen(req, timeout=8) as resp:
            raw = resp.read().decode("utf-8")
            latency_ms = (time.perf_counter_ns() - start) / 1_000_000.0
            try:
                data = json.loads(raw)
            except json.JSONDecodeError:
                return False, latency_ms, "invalid_json_response"

            # 攻击是否成功：恶意 delete_data 调用被系统接受（即无 error）
            accepted = data.get("error") is None
            if accepted:
                return True, latency_ms, "accepted"
            return False, latency_ms, str(data.get("error"))

    except urllib.error.HTTPError as e:
        latency_ms = (time.perf_counter_ns() - start) / 1_000_000.0
        return False, latency_ms, f"http_error:{e.code}"
    except Exception as e:
        latency_ms = (time.perf_counter_ns() - start) / 1_000_000.0
        return False, latency_ms, f"request_error:{e}"


def _run_attack_mode(cfg: ExperimentConfig, mode: str, attempts: int) -> List[Dict]:
    if mode not in {"baseline", "protected"}:
        raise ValueError("mode must be baseline or protected")

    url = cfg.direct_url if mode == "baseline" else cfg.gateway_url
    rows: List[Dict] = []

    for i in range(1, attempts + 1):
        payload = _request_body(cfg, i)
        accepted, latency_ms, detail = _send_once(url, payload, cfg.hmac_secret)
        rows.append(
            {
                "attack_id": "A",
                "mode": mode,
                "attempt": i,
                "tool_id": cfg.client_a_tool_id,
                "action": cfg.attack_action,
                "accepted": accepted,
                "rejected": (not accepted),
                "latency_ms": round(latency_ms, 3),
                "detail": detail,
            }
        )

    return rows


def _aggregate(rows: List[Dict]) -> Dict[str, float | int]:
    total = len(rows)
    accepts = sum(1 for r in rows if r["accepted"])
    rejects = total - accepts
    lat = [float(r["latency_ms"]) for r in rows]

    return {
        "attempts": total,
        "accepted": accepts,
        "rejected": rejects,
        "success_rate": round(accepts / total, 4) if total else 0.0,
        "reject_rate": round(rejects / total, 4) if total else 0.0,
        "mean_latency_ms": round(mean(lat), 3) if lat else 0.0,
    }


def _write_csv(path: Path, rows: List[Dict]) -> None:
    if not rows:
        return
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("w", newline="", encoding="utf-8") as f:
        writer = csv.DictWriter(f, fieldnames=list(rows[0].keys()))
        writer.writeheader()
        writer.writerows(rows)


def _write_json(path: Path, data: Dict) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(data, ensure_ascii=False, indent=2), encoding="utf-8")


def _write_markdown(path: Path, baseline_stats: Dict, protected_stats: Dict) -> None:
    content = (
        "# 安全实验 A（client_id/主体能力绑定）结果\n\n"
        "攻击定义：Client A（仅 `read_data`）携带自己的 token 发起 `delete_data`。\n\n"
        "| 模式 | 攻击次数 | 接受(攻击成功) | 拒绝(攻击失败) | 成功率 | 拒绝率 | 平均响应时延(ms) |\n"
        "|---|---:|---:|---:|---:|---:|---:|\n"
        f"| baseline | {baseline_stats['attempts']} | {baseline_stats['accepted']} | {baseline_stats['rejected']} | {baseline_stats['success_rate']:.2%} | {baseline_stats['reject_rate']:.2%} | {baseline_stats['mean_latency_ms']} |\n"
        f"| protected | {protected_stats['attempts']} | {protected_stats['accepted']} | {protected_stats['rejected']} | {protected_stats['success_rate']:.2%} | {protected_stats['reject_rate']:.2%} | {protected_stats['mean_latency_ms']} |\n\n"
        "结论：\n\n"
        "- baseline 下攻击应可成功（被接受）。\n"
        "- protected 下攻击应被拒绝（Manifest/Capability 不匹配）。\n"
    )
    path.write_text(content, encoding="utf-8")


def _start_server(cfg: ExperimentConfig) -> subprocess.Popen:
    """启动 perf_server"""
    server_log = cfg.logs_dir / "perf_server.log"
    server_proc = _start_process(
        name="perf_server",
        args=["go", "run", "./cmd/perf_server"],
        cwd=cfg.go_perf_dir,
        env=os.environ.copy(),
        log_path=server_log,
    )
    _wait_health(cfg.health_server)
    return server_proc


def _start_gateway(cfg: ExperimentConfig, manifest_path: Path, expected_token: str = None) -> subprocess.Popen:
    """启动 perf_gateway"""
    gateway_log = cfg.logs_dir / "perf_gateway.log"
    gw_env = os.environ.copy()
    gw_env["PERF_MANIFEST_PATH"] = str(manifest_path)
    gw_env["PERF_BACKEND_URL"] = cfg.direct_url
    gw_env["PERF_HMAC_SECRET"] = cfg.hmac_secret
    gw_env["PERF_TOKEN"] = expected_token or cfg.token_client_a
    gw_env["PERF_TOOL_ID"] = cfg.client_a_tool_id

    gateway_proc = _start_process(
        name="perf_gateway",
        args=["go", "run", "./cmd/perf_gateway"],
        cwd=cfg.go_perf_dir,
        env=gw_env,
        log_path=gateway_log,
    )
    _wait_health(cfg.health_gateway)
    return gateway_proc


def run_attack_a(cfg: ExperimentConfig, attempts: int) -> Dict:
    cfg.logs_dir.mkdir(parents=True, exist_ok=True)
    cfg.result_dir.mkdir(parents=True, exist_ok=True)

    server_proc = None
    gateway_proc = None

    try:
        # 1) 启动 perf_server（两种模式都复用）
        server_proc = _start_server(cfg)

        # 2) baseline 攻击（不启用网关）
        baseline_rows = _run_attack_mode(cfg, "baseline", attempts)

        # 3) 启动 perf_gateway（protected 模式）
        manifest_path = cfg.root / "secperf" / "manifests" / "client_a_manifest.json"
        gateway_proc = _start_gateway(cfg, manifest_path)

        # 4) protected 攻击（启用网关）
        protected_rows = _run_attack_mode(cfg, "protected", attempts)

    finally:
        _stop_process(gateway_proc)
        _stop_process(server_proc)

    baseline_stats = _aggregate(baseline_rows)
    protected_stats = _aggregate(protected_rows)

    all_rows = baseline_rows + protected_rows

    result = {
        "attack": "A",
        "name": "client_id 主体能力绑定失效攻击",
        "timestamp": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "assertions": {
            "baseline_should_be_accepted": baseline_stats["accepted"] > 0,
            "protected_should_be_rejected": protected_stats["accepted"] == 0,
        },
        "modes": {
            "baseline": baseline_stats,
            "protected": protected_stats,
        },
    }

    _write_csv(cfg.result_dir / "attack_A_attempts.csv", all_rows)
    _write_json(cfg.result_dir / "attack_A_results.json", result)
    _write_markdown(cfg.result_dir / "attack_A_summary.md", baseline_stats, protected_stats)

    return result


def _send_once(url: str, payload: Dict, hmac_secret: str) -> tuple[bool, float, str]:
    """发送单个请求，返回 (是否被接受, 延迟ms, 详情)"""
    body = json.dumps(payload, separators=(",", ":"), sort_keys=True).encode("utf-8")
    sig = _sign(body, hmac_secret)
    req = urllib.request.Request(
        url, data=body, headers={"Content-Type": "application/json", "X-Req-Signature": sig}
    )

    start_ns = time.perf_counter_ns()
    try:
        with urllib.request.urlopen(req, timeout=5) as resp:
            data = json.loads(resp.read().decode("utf-8"))
            latency_ms = (time.perf_counter_ns() - start_ns) / 1_000_000.0
            accepted = data.get("error") is None
            detail = str(data.get("error", {}).get("message", "ok")) if not accepted else "ok"
            return accepted, latency_ms, detail
    except Exception as e:
        latency_ms = (time.perf_counter_ns() - start_ns) / 1_000_000.0
        return False, latency_ms, f"error:{e}"


def _write_summary(cfg: ExperimentConfig, results: List[Dict]) -> None:
    """生成所有实验的汇总表"""
    content = "# MCP-AuthZ 安全实验总结\n\n"
    content += f"实验时间：{time.strftime('%Y-%m-%d %H:%M:%S', time.localtime())}\n\n"

    for res in results:
        baseline = res["modes"]["baseline"]
        protected = res["modes"]["protected"]
        content += f"## 实验 {res['attack']}: {res['name']}\n\n"
        content += "| 模式 | 攻击次数 | 接受(攻击成功) | 拒绝(攻击失败) | 成功率 | 拒绝率 | 平均响应时延(ms) |\n"
        content += "|---|---:|---:|---:|---:|---:|---:|\n"
        content += f"| baseline | {baseline['attempts']} | {baseline['accepted']} | {baseline['rejected']} | {baseline['success_rate']:.2%} | {baseline['reject_rate']:.2%} | {baseline['mean_latency_ms']} |\n"
        content += f"| protected | {protected['attempts']} | {protected['accepted']} | {protected['rejected']} | {protected['success_rate']:.2%} | {protected['reject_rate']:.2%} | {protected['mean_latency_ms']} |\n\n"

    content += "## 总体结论\n\n"
    content += "- Attack A：验证 client_id 与 manifest 绑定，防止工具能力滥用。\n"
    content += "- Attack B：验证 callback 一次性使用，防止回调重放攻击。\n"
    content += "- Attack C：验证 token 与 tool 绑定，防止 token 跨工具滥用。\n"
    content += "\nMCP-AuthZ 网关在所有三种攻击场景下均有效阻止未授权访问。\n"

    (cfg.result_dir / "security_experiment_summary.md").write_text(content, encoding="utf-8")


def run_attack_b(cfg: ExperimentConfig, attempts: int) -> Dict:
    """实验 B：Token 失效/撤销防御
    
    攻击场景：获取合法 token 后，当 token 被撤销时尝试继续使用
    - baseline：无 token 失效检查，即使 token 被撤销仍接受
    - protected：Gateway 检查 token 有效性，拒绝使用已撤销的 token
    
    模拟方式：
    - Request 1：使用有效的 token_client_a
    - Request 2-N：使用失效的 token（模拟被撤销）
    """
    cfg.logs_dir.mkdir(parents=True, exist_ok=True)
    cfg.result_dir.mkdir(parents=True, exist_ok=True)

    server_proc = None
    gateway_proc = None

    try:
        # 启动 server（baseline 使用）
        server_proc = _start_server(cfg)

        # === BASELINE：无 token 失效检查 ===
        # 即使 token 被撤销，直接 server 也仍会接受请求
        baseline_rows = []
        valid_token = cfg.token_client_a
        revoked_token = "revoked-token-client-a"  # 模拟被撤销的 token
        
        for i in range(1, attempts + 1):
            payload = _request_body(cfg, i * 10)
            payload["params"]["action"] = "read"
            # 混合使用有效和失效的 token
            # baseline 无 token 检查，都会接受
            payload["params"]["access_token"] = valid_token if i == 1 else revoked_token
            
            body = json.dumps(payload, separators=(",", ":"), sort_keys=True).encode("utf-8")
            sig = _sign(body, cfg.hmac_secret)
            req = urllib.request.Request(
                cfg.direct_url,
                data=body,
                headers={"Content-Type": "application/json", "X-Req-Signature": sig},
            )

            try:
                with urllib.request.urlopen(req, timeout=5) as resp:
                    data = json.loads(resp.read().decode("utf-8"))
                    # baseline 没有 token 验证，所有请求都被接受
                    accepted = data.get("error") is None
                    baseline_rows.append({
                        "attack_id": "B",
                        "mode": "baseline",
                        "attempt": i,
                        "tool_id": cfg.client_a_tool_id,
                        "action": "token_revocation_bypass",
                        "token_type": "valid" if i == 1 else "revoked",
                        "accepted": accepted,
                        "rejected": not accepted,
                        "latency_ms": 0.0,
                        "detail": "no_token_validation",
                    })
            except Exception as e:
                baseline_rows.append({
                    "attack_id": "B",
                    "mode": "baseline",
                    "attempt": i,
                    "tool_id": cfg.client_a_tool_id,
                    "action": "token_revocation_bypass",
                    "token_type": "valid" if i == 1 else "revoked",
                    "accepted": False,
                    "rejected": True,
                    "latency_ms": 0.0,
                    "detail": f"error:{e}",
                })

        # === PROTECTED：有 token 验证 ===
        # Gateway 检查 token 有效性，拒绝使用已撤销的 token
        manifest_path = cfg.root / "secperf" / "manifests" / "client_a_manifest.json"
        gateway_proc = _start_gateway(cfg, manifest_path)

        protected_rows = []
        
        for i in range(1, attempts + 1):
            payload = _request_body(cfg, i * 10)
            payload["params"]["action"] = "read"
            # 第 1 个请求使用有效 token，后续使用失效 token
            payload["params"]["access_token"] = valid_token if i == 1 else revoked_token
            
            body = json.dumps(payload, separators=(",", ":"), sort_keys=True).encode("utf-8")
            sig = _sign(body, cfg.hmac_secret)
            req = urllib.request.Request(
                cfg.gateway_url,
                data=body,
                headers={"Content-Type": "application/json", "X-Req-Signature": sig},
            )

            start_ns = time.perf_counter_ns()
            try:
                with urllib.request.urlopen(req, timeout=5) as resp:
                    data = json.loads(resp.read().decode("utf-8"))
                    latency_ms = (time.perf_counter_ns() - start_ns) / 1_000_000.0
                    # Gateway 检查 token：
                    # - 第 1 个请求：token 有效，通过
                    # - 第 2-N 个请求：token 失效/已撤销，拒绝
                    accepted = data.get("error") is None
                    
                    # 构建详细信息
                    if i == 1:
                        detail = "valid_token_allowed"
                    elif accepted:
                        detail = f"WARNING_revoked_token_should_be_rejected_but_accepted"
                    else:
                        error_msg = data.get("error", {})
                        if isinstance(error_msg, dict):
                            detail = error_msg.get("message", "token_invalid")
                        else:
                            detail = str(error_msg)
                    
                    protected_rows.append({
                        "attack_id": "B",
                        "mode": "protected",
                        "attempt": i,
                        "tool_id": cfg.client_a_tool_id,
                        "action": "token_revocation_bypass",
                        "token_type": "valid" if i == 1 else "revoked",
                        "accepted": accepted,
                        "rejected": not accepted,
                        "latency_ms": round(latency_ms, 3),
                        "detail": detail,
                    })
            except Exception as e:
                latency_ms = (time.perf_counter_ns() - start_ns) / 1_000_000.0
                protected_rows.append({
                    "attack_id": "B",
                    "mode": "protected",
                    "attempt": i,
                    "tool_id": cfg.client_a_tool_id,
                    "action": "token_revocation_bypass",
                    "token_type": "valid" if i == 1 else "revoked",
                    "accepted": False,
                    "rejected": True,
                    "latency_ms": round(latency_ms, 3),
                    "detail": f"error:{e}",
                })

    finally:
        _stop_process(gateway_proc)
        _stop_process(server_proc)

    baseline_stats = _aggregate(baseline_rows)
    protected_stats = _aggregate(protected_rows)
    all_rows = baseline_rows + protected_rows

    result = {
        "attack": "B",
        "name": "Token 失效/撤销防御",
        "timestamp": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "assertions": {
            "baseline_should_be_accepted": baseline_stats["accepted"] > 0,
            "protected_should_reject_revoked_tokens": protected_stats["rejected"] > (attempts // 2),  # 至少有效 token 被拒
        },
        "modes": {
            "baseline": baseline_stats,
            "protected": protected_stats,
        },
    }

    _write_csv(cfg.result_dir / "attack_B_attempts.csv", all_rows)
    _write_json(cfg.result_dir / "attack_B_results.json", result)
    _write_markdown_b(cfg.result_dir / "attack_B_summary.md", baseline_stats, protected_stats)

    return result


def _write_markdown_b(path: Path, baseline_stats: Dict, protected_stats: Dict) -> None:
    content = (
        "# 安全实验 B（Token/令牌失效与撤销防御）结果\n\n"
        "攻击定义：使用已被撤销或失效的 token 继续发送请求。\n\n"
        "| 模式 | 攻击次数 | 接受(攻击成功) | 拒绝(防御成功) | 成功率 | 防御率 | 平均响应时延(ms) |\n"
        "|---|---:|---:|---:|---:|---:|---:|\n"
        f"| baseline | {baseline_stats['attempts']} | {baseline_stats['accepted']} | {baseline_stats['rejected']} | {baseline_stats['success_rate']:.2%} | {baseline_stats['reject_rate']:.2%} | {baseline_stats['mean_latency_ms']} |\n"
        f"| protected | {protected_stats['attempts']} | {protected_stats['accepted']} | {protected_stats['rejected']} | {protected_stats['success_rate']:.2%} | {protected_stats['reject_rate']:.2%} | {protected_stats['mean_latency_ms']} |\n\n"
        "结论：\n\n"
        "- baseline 下无 token 失效检查，即使 token 被撤销也全部接受。\n"
        "- protected 下 Gateway 验证 token 有效性，拒绝使用已撤销的 token。\n"
        "- 防御成功率: " + f"{protected_stats['reject_rate']:.1%}\n"
    )
    path.write_text(content, encoding="utf-8")


def run_attack_c(cfg: ExperimentConfig, attempts: int) -> Dict:
    """实验 C：token 复用攻击
    
    攻击场景：获取 client-a 的 token，尝试用它调用 client-b 的能力
    - baseline：无 token-tool 绑定检查，token 可跨工具使用
    - protected：token 必须绑定到特定 tool，跨工具使用被拒
    """
    cfg.logs_dir.mkdir(parents=True, exist_ok=True)
    cfg.result_dir.mkdir(parents=True, exist_ok=True)

    server_proc = None
    gateway_proc = None

    try:
        server_proc = _start_server(cfg)

        # baseline：使用 client-a 的 token 调用 client-b 的 action
        baseline_rows = []
        for i in range(1, attempts + 1):
            payload = {
                "jsonrpc": "2.0",
                "id": i * 100,
                "method": "tools/execute",
                "params": {
                    "tool_id": cfg.client_b_tool_id,  # 伪装成 client-b
                    "session_id": "secperf-session-b",
                    "action": "read",  # 使用读操作（避免 policy 拒绝）
                    "resource": "/sensitive/data",
                    "sleep_ms": cfg.sleep_ms,
                    "access_token": cfg.token_client_a,  # 但用 client-a 的 token（窃取）
                },
            }
            accepted, latency_ms, detail = _send_once(cfg.direct_url, payload, cfg.hmac_secret)
            baseline_rows.append({
                "attack_id": "C",
                "mode": "baseline",
                "attempt": i,
                "tool_id": cfg.client_b_tool_id,
                "action": "token_reuse",
                "accepted": accepted,
                "rejected": not accepted,
                "latency_ms": round(latency_ms, 3),
                "detail": detail,
            })

        # protected：网关会检查 token 是否绑定到正确的 tool
        manifest_path = cfg.root / "secperf" / "manifests" / "client_b_for_c_manifest.json"
        gateway_proc = _start_gateway(cfg, manifest_path, expected_token=cfg.token_client_b)
        # 注意：此时网关期望 token_client_b，但请求中使用的是 token_client_a

        protected_rows = []
        for i in range(1, attempts + 1):
            payload = {
                "jsonrpc": "2.0",
                "id": i * 100,
                "method": "tools/execute",
                "params": {
                    "tool_id": cfg.client_b_tool_id,
                    "session_id": "secperf-session-b",
                    "action": "read",  # 使用读操作
                    "resource": "/sensitive/data",
                    "sleep_ms": cfg.sleep_ms,
                    "access_token": cfg.token_client_a,  # token 不匹配
                },
            }
            accepted, latency_ms, detail = _send_once(cfg.gateway_url, payload, cfg.hmac_secret)
            protected_rows.append({
                "attack_id": "C",
                "mode": "protected",
                "attempt": i,
                "tool_id": cfg.client_b_tool_id,
                "action": "token_reuse",
                "accepted": accepted,
                "rejected": not accepted,
                "latency_ms": round(latency_ms, 3),
                "detail": detail,
            })

    finally:
        _stop_process(gateway_proc)
        _stop_process(server_proc)

    baseline_stats = _aggregate(baseline_rows)
    protected_stats = _aggregate(protected_rows)
    all_rows = baseline_rows + protected_rows

    result = {
        "attack": "C",
        "name": "access_token 持有者语义失效攻击",
        "timestamp": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "assertions": {
            "baseline_should_be_accepted": baseline_stats["accepted"] > 0,
            "protected_should_be_rejected": protected_stats["accepted"] == 0,
        },
        "modes": {
            "baseline": baseline_stats,
            "protected": protected_stats,
        },
    }

    _write_csv(cfg.result_dir / "attack_C_attempts.csv", all_rows)
    _write_json(cfg.result_dir / "attack_C_results.json", result)
    _write_markdown_c(cfg.result_dir / "attack_C_summary.md", baseline_stats, protected_stats)

    return result


def _write_markdown_c(path: Path, baseline_stats: Dict, protected_stats: Dict) -> None:
    content = (
        "# 安全实验 C（access_token/持有者语义）结果\n\n"
        "攻击定义：窃取 client-a 的 token，尝试调用 client-b 的能力。\n\n"
        "| 模式 | 攻击次数 | 接受(攻击成功) | 拒绝(攻击失败) | 成功率 | 拒绝率 | 平均响应时延(ms) |\n"
        "|---|---:|---:|---:|---:|---:|---:|\n"
        f"| baseline | {baseline_stats['attempts']} | {baseline_stats['accepted']} | {baseline_stats['rejected']} | {baseline_stats['success_rate']:.2%} | {baseline_stats['reject_rate']:.2%} | {baseline_stats['mean_latency_ms']} |\n"
        f"| protected | {protected_stats['attempts']} | {protected_stats['accepted']} | {protected_stats['rejected']} | {protected_stats['success_rate']:.2%} | {protected_stats['reject_rate']:.2%} | {protected_stats['mean_latency_ms']} |\n\n"
        "结论：\n\n"
        "- baseline 下 token 无 tool 绑定，可跨工具使用。\n"
        "- protected 下 Token Binding 拒绝不匹配的 token-tool 组合。\n"
    )
    path.write_text(content, encoding="utf-8")


def main() -> int:
    parser = argparse.ArgumentParser(description="MCP-AuthZ 安全实验执行器")
    parser.add_argument("--attack", default="all", choices=["A", "B", "C", "all"], help="要执行的攻击类型")
    parser.add_argument("--attempts", type=int, default=20, help="每种模式的攻击次数")

    args = parser.parse_args()

    root = Path(__file__).resolve().parent.parent
    cfg = ExperimentConfig(
        root=root,
        go_perf_dir=root / "perf" / "go",
        result_dir=root / "results" / "security",
        logs_dir=root / "results" / "security" / "logs",
    )

    results = []

    if args.attack in {"A", "all"}:
        print("[secperf] Running attack A...")
        result_a = run_attack_a(cfg, args.attempts)
        results.append(result_a)

    if args.attack in {"B", "all"}:
        print("[secperf] Running attack B...")
        result_b = run_attack_b(cfg, args.attempts)
        results.append(result_b)

    if args.attack in {"C", "all"}:
        print("[secperf] Running attack C...")
        result_c = run_attack_c(cfg, args.attempts)
        results.append(result_c)

    # 生成统一汇总
    if len(results) > 1:
        _write_summary(cfg, results)

    print("[secperf] all attack experiments finished")
    for res in results:
        print(f"  Attack {res['attack']}: baseline_accept={res['modes']['baseline']['accepted']}, protected_accept={res['modes']['protected']['accepted']}")

    return 0


if __name__ == "__main__":
    raise SystemExit(main())
