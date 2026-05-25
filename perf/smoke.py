from __future__ import annotations

import base64
import hashlib
import hmac
import json
import urllib.request

from .config import DEFAULT_CONFIG


def main() -> int:
    cfg = DEFAULT_CONFIG
    body = json.dumps(
        {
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
        },
        separators=(",", ":"),
        sort_keys=True,
    ).encode("utf-8")
    sig = base64.urlsafe_b64encode(hmac.new(cfg.hmac_secret.encode("utf-8"), body, hashlib.sha256).digest()).decode("utf-8")
    req = urllib.request.Request(
        cfg.gateway_url,
        data=body,
        headers={"Content-Type": "application/json", "X-Req-Signature": sig},
    )
    resp = urllib.request.urlopen(req, timeout=5)
    print(resp.read().decode("utf-8"))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
