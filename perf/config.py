from dataclasses import dataclass, field
from typing import List


@dataclass
class PerfConfig:
    gateway_url: str = "http://127.0.0.1:18080/mcp"
    direct_url: str = "http://127.0.0.1:18090/mcp"
    health_url_gateway: str = "http://127.0.0.1:18080/health"
    health_url_server: str = "http://127.0.0.1:18090/health"

    tool_id: str = "perf-tool"
    session_id: str = "perf-session"
    action: str = "read"
    resource: str = "/perf/resource"
    sleep_ms: int = 20

    access_token: str = "perf-token"
    hmac_secret: str = "perf-hmac-secret"

    duration_s: int = 30
    min_requests: int = 2000
    warmup_ratio: float = 0.05
    runs: int = 3

    latency_concurrency: List[int] = field(default_factory=lambda: [1, 10])
    throughput_concurrency: List[int] = field(default_factory=lambda: [1, 5, 10, 20, 50])

    rules_scale: List[int] = field(default_factory=lambda: [10, 50, 100, 200, 500, 1000])
    scale_concurrency: int = 10

    request_timeout_s: int = 5


DEFAULT_CONFIG = PerfConfig()
