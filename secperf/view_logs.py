# 安全实验日志对比查看器
# 使用方法：python view_logs.py

from pathlib import Path
import sys

# 设置 stdout 编码为 utf-8
if sys.stdout.encoding != 'utf-8':
    import io
    sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8')

def print_section(title: str, content: str) -> None:
    print(f"\n{'='*80}")
    print(f" {title}")
    print('='*80)
    print(content)

def extract_key_lines(log_path: Path) -> str:
    """提取关键日志行"""
    if not log_path.exists():
        return f"[日志文件不存在: {log_path}]"
    
    content = log_path.read_text(encoding='utf-8', errors='ignore')
    lines = content.splitlines()
    
    key_lines = []
    for line in lines:
        if any(kw in line for kw in ['ACCEPTED', 'BLOCKED', 'listening']):
            key_lines.append(line)
    
    if not key_lines:
        return "[无关键日志]"
    
    return '\n'.join(key_lines)

def main():
    logs_dir = Path(__file__).parent.parent / "results" / "security" / "logs"
    
    experiments = [
        ("A", "能力绑定攻击（Capability Binding）"),
        ("B", "回调重放攻击（Callback Replay）"),
        ("C", "Token跨工具滥用攻击（Token Reuse）"),
    ]
    
    for exp_id, exp_name in experiments:
        print(f"\n\n{'#'*80}")
        print(f"# 实验 {exp_id}: {exp_name}")
        print(f"{'#'*80}")
        
        baseline_log = logs_dir / f"attack_{exp_id}_baseline.log"
        protected_log = logs_dir / f"attack_{exp_id}_protected.log"
        
        baseline_content = extract_key_lines(baseline_log)
        protected_content = extract_key_lines(protected_log)
        
        print_section(f"Baseline（无网关）- 攻击成功 ✓", baseline_content)
        print_section(f"Protected（有网关）- 防御成功 ✗", protected_content)
        
        # 统计
        baseline_accepts = baseline_content.count('ACCEPTED')
        protected_blocks = protected_content.count('BLOCKED')
        
        print(f"\n[统计] Baseline 接受: {baseline_accepts}次 | Protected 拦截: {protected_blocks}次")

if __name__ == "__main__":
    main()
