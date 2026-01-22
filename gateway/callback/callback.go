package callback

// Package callback provides gateway-level verification of tool callbacks
//
// Core Problem Being Solved:
// ───────────────────────────
//
// In original MCP (without authorization layer), tool responses are directly
// injected into LLM context without verification of:
//   1. Where the response came from (which tool?)
//   2. Who authorized this tool to respond now?
//   3. Is the response authentic (not forged by attacker)?
//   4. Is this response being replayed (old response reused)?
//
// This creates multiple attack vectors:
//
// Attack 1: Callback Confusion
//   - Tool A's response is injected into Tool B's session
//   - LLM receives tool output with wrong context
//   - Can leak sensitive information or change behavior
//
// Attack 2: Forged Callbacks
//   - Attacker intercepts network traffic
//   - Modifies tool response payload
//   - LLM processes attacker's data, not tool's real output
//
// Attack 3: Replay Attacks
//   - Attacker captures a tool response
//   - Replays it later (same callback_id, same payload)
//   - LLM processes stale information as if it's current
//
// Attack 4: CSRF (for OAuth callbacks)
//   - Attacker tricks authorization flow
//   - Injects malicious authorization code
//   - Wrong permissions granted
//
// MCP-AuthZ Solution:
// ───────────────────
//
// The callback module enforces verification at the protocol layer:
//
// 1. Callback Context Binding:
//    - Each tool invocation creates a CallbackContext
//    - Context includes callback_id, expected tool_id, session_id
//    - Context is one-time-use (prevents replay)
//
// 2. Cryptographic Signature Verification:
//    - Tool's callback must include Ed25519 signature
//    - Signature covers: payload + callback_id + timestamp
//    - Proves callback came from tool (not forged)
//
// 3. Timestamp Freshness Check:
//    - Callback timestamp must be recent (default: within 5 minutes)
//    - Prevents very old callbacks from being replayed
//
// 4. Context Matching:
//    - Callback's tool_id/session_id must match context
//    - Prevents callback confusion (Tool A response in Tool B session)
//
// 5. OAuth Protection:
//    - State parameter CSRF token must match
//    - Nonce must match (prevent replay)
//
// Result: LLM only receives callbacks that are:
//   ✓ From the right tool
//   ✓ For the right session
//   ✓ Cryptographically signed
//   ✓ Fresh (not replayed)
//   ✓ Not tampered with
//
// Any callback failing verification is rejected and audit-logged.
// LLM NEVER sees unverified callbacks.
//
// Paper Contribution:
// ──────────────────
// This module demonstrates how protocol-layer callback verification
// is essential for LLM safety in agentic systems using MCP.
// Without it, tool outputs can be arbitrarily manipulated at the
// protocol boundary, defeating all application-layer safety measures.
