#!/usr/bin/env python3
"""
Attack B 问题演示和诊断脚本
用于验证：为什么当前实验 B 无法触发 Callback 防御
"""

import json
import urllib.request
import urllib.error
import base64
import hashlib
import hmac
from typing import Dict, Tuple

def _sign(body: bytes, secret: str) -> str:
    mac = hmac.new(secret.encode("utf-8"), body, digestmod=hashlib.sha256)
    return base64.urlsafe_b64encode(mac.digest()).decode("utf-8")

def send_request(url: str, payload: Dict, secret: str, session_id: str = None) -> Tuple[bool, str, Dict]:
    """发送一个请求并返回是否成功"""
    if session_id:
        payload["params"]["session_id"] = session_id
    
    body = json.dumps(payload, separators=(",", ":"), sort_keys=True).encode("utf-8")
    sig = _sign(body, secret)
    
    req = urllib.request.Request(
        url,
        data=body,
        headers={
            "Content-Type": "application/json",
            "X-Req-Signature": sig,
        },
    )
    
    try:
        with urllib.request.urlopen(req, timeout=5) as resp:
            data = json.loads(resp.read().decode("utf-8"))
            accepted = data.get("error") is None
            session_from_resp = data.get("params", {}).get("session_id", "unknown")
            return accepted, "ok", data
    except urllib.error.HTTPError as e:
        error_data = e.read().decode("utf-8")
        try:
            data = json.loads(error_data)
        except:
            data = {"error": {"message": error_data}}
        return False, f"http_error:{e.code}", data
    except Exception as e:
        return False, str(e), {}

def diagnose_attack_b():
    """诊断 Attack B 问题"""
    
    print("=" * 70)
    print("Attack B 诊断脚本")
    print("=" * 70)
    
    cfg = {
        "direct_url": "http://127.0.0.1:18090/mcp",
        "gateway_url": "http://127.0.0.1:18080/mcp",
        "secret": "secperf-hmac-secret",
    }
    
    # ========== 场景 1：当前实现（问题所在）==========
    print("\n【场景 1】当前实现：每个请求用不同的 session")
    print("-" * 70)
    
    baseline_payload = {
        "jsonrpc": "2.0",
        "id": 1,
        "method": "tools/execute",
        "params": {
            "tool_id": "client-a-tool",
            "action": "read",
            "access_token": "fake-token-client-a",
        },
    }
    
    sessions_used = []
    for i in range(1, 4):
        session_id = f"session-{i}"  # ← 每次不同的 session_id（当前实现）
        sessions_used.append(session_id)
        
        accepted, status, response = send_request(
            cfg["direct_url"], 
            baseline_payload.copy(), 
            cfg["secret"],
            session_id
        )
        
        print(f"请求 {i}：session={session_id}")
        print(f"  → 结果：{status}，接受={accepted}")
    
    print("\n问题分析：")
    print(f"  ❌ 使用了 {len(set(sessions_used))} 个不同的 session_id")
    print(f"  ❌ 每个 session_id 只出现 1 次，无法触发'session 重复使用'防御")
    print(f"  ❌ Gateway 为每个 session 生成新的 callback_id（无重复）")
    
    # ========== 场景 2：修复方案（预期结果）==========
    print("\n\n【场景 2】修复后：多个请求用同一 session")
    print("-" * 70)
    
    fixed_session = "replay-attack-session-fixed"
    
    print(f"使用固定 session_id：{fixed_session}")
    print()
    
    for i in range(1, 4):
        # ← 所有请求使用相同 session_id
        accepted, status, response = send_request(
            cfg["direct_url"], 
            baseline_payload.copy(), 
            cfg["secret"],
            fixed_session
        )
        
        print(f"请求 {i}：session={fixed_session}")
        print(f"  → 结果：{status}，接受={accepted}")
        if response.get("params"):
            print(f"  → Gateway 生成的 callback_id：{response['params'].get('callback_id', 'N/A')}")
    
    print("\n期望改进：")
    print(f"  ✓ 所有请求使用同一 session_id：{fixed_session}")
    print(f"  ✓ Baseline（无防护）：6/6 请求成功")
    print(f"  ✓ Protected（有防护）：")
    print(f"    - 请求 1：成功（创建新 callback）")
    print(f"    - 请求 2-6：被拒（callback 已在使用）")
    
    # ========== 防御机制说明 ==========
    print("\n\n【防御机制】Gateway Callback 重放检查")
    print("-" * 70)
    
    print("""
    Gateway 的 Callback 验证流程（validator.go）：
    
    1️⃣  检查 callback_id 是否存在
    2️⃣  验证 callback_id 是否已被使用过 ← ← ← 这里拦截重放！
    3️⃣  验证 session_id 是否匹配
    4️⃣  验证 MCP Server 签名
    5️⃣  检查 nonce 是否重复使用 ← ← ← 第二重防御
    
    当前问题：
    ❌ 每个请求有不同的 callback_id（无重复），所以 2️⃣ 检查无法触发
    
    修复方案：
    ✅ 多个请求共享同一 session_id，Gateway 复用同一 callback_id
    ✅ 第 2️⃣ 次及以后的请求触发"callback_id 已使用"拦截
    """)
    
    print("\n" + "=" * 70)
    print("诊断完成")
    print("=" * 70)

if __name__ == "__main__":
    diagnose_attack_b()
