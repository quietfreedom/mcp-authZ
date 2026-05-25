package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/mcp-authz/gateway/callback"
)

type rpcRequest struct {
	JSONRPC string                 `json:"jsonrpc"`
	ID      interface{}            `json:"id"`
	Method  string                 `json:"method"`
	Params  map[string]interface{} `json:"params"`
}

type rpcResponse struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      interface{} `json:"id"`
	Result  interface{} `json:"result,omitempty"`
	Error   interface{} `json:"error,omitempty"`
}

const (
	defaultAddr = ":18090"
	seedString  = "perf-ed25519-seed-32-bytes-fixed!!"
)

func main() {
	addr := getenv("PERF_SERVER_ADDR", defaultAddr)

	seed := []byte(seedString)
	if len(seed) < ed25519.SeedSize {
		seed = append(seed, make([]byte, ed25519.SeedSize-len(seed))...)
	}
	privKey := ed25519.NewKeyFromSeed(seed[:ed25519.SeedSize])

	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, "invalid method")
			return
		}
		decoder := json.NewDecoder(r.Body)
		var req rpcRequest
		if err := decoder.Decode(&req); err != nil {
			writeError(w, "invalid json")
			return
		}

		params := req.Params
		toolID := getString(params, "tool_id", "perf-tool")
		sessionID := getString(params, "session_id", "perf-session")
		callbackID := getString(params, "callback_id", "")
		action := getString(params, "action", "unknown")
		resource := getString(params, "resource", "*")
		sleepMs := getInt(params, "sleep_ms", 20)

		// 记录接受的请求（baseline 模式 - 无防护）
		log.Printf("[Server] ✓ ACCEPTED REQUEST (NO GATEWAY) - ToolID: %s, Action: %s, Resource: %s, Session: %s\n",
			toolID, action, resource, sessionID)

		start := time.Now()
		time.Sleep(time.Duration(sleepMs) * time.Millisecond)
		toolMs := float64(time.Since(start).Microseconds()) / 1000.0

		payload := map[string]interface{}{
			"result":   "ok",
			"sleep_ms": sleepMs,
		}
		timestamp := time.Now().UTC()
		verification := &callback.CallbackVerification{
			CallbackID: callbackID,
			ToolID:     toolID,
			SessionID:  sessionID,
			Timestamp:  timestamp,
			Payload:    payload,
		}
		canonical := verification.BuildCanonicalRequest()
		signature := ed25519.Sign(privKey, []byte(canonical))
		sigB64 := base64.URLEncoding.EncodeToString(signature)

		resp := rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]interface{}{
				"status":            "ok",
				"tool_id":           toolID,
				"session_id":        sessionID,
				"callback_id":       callbackID,
				"timestamp_unix":    timestamp.Unix(),
				"payload":           payload,
				"server_signature":  sigB64,
				"server_tool_ms":    toolMs,
			},
		}

		writeJSON(w, resp)
	})
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	server := &http.Server{
		Addr:    addr,
		Handler: mux,
	}
	log.Printf("[PerfServer] listening on %s", addr)
	log.Fatal(server.ListenAndServe())
}

func getenv(key, fallback string) string {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}
	return val
}

func getString(params map[string]interface{}, key, fallback string) string {
	if v, ok := params[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return fallback
}

func getInt(params map[string]interface{}, key string, fallback int) int {
	if v, ok := params[key]; ok {
		switch t := v.(type) {
		case float64:
			return int(t)
		case int:
			return t
		case string:
			if n, err := strconv.Atoi(t); err == nil {
				return n
			}
		}
	}
	return fallback
}

func writeError(w http.ResponseWriter, msg string) {
	resp := rpcResponse{JSONRPC: "2.0", ID: nil, Error: map[string]interface{}{"message": msg}}
	writeJSON(w, resp)
}

func writeJSON(w http.ResponseWriter, resp rpcResponse) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}
