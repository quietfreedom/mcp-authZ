package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/mcp-authz/gateway/callback"
	"github.com/mcp-authz/gateway/manifest"
	"github.com/mcp-authz/gateway/policy"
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

type timing struct {
	TotalMs      float64 `json:"total_ms"`
	ManifestMs   float64 `json:"manifest_ms"`
	PolicyMs     float64 `json:"policy_ms"`
	CapabilityMs float64 `json:"capability_ms"`
	AuthMs       float64 `json:"auth_ms"`
	SigMs        float64 `json:"sig_ms"`
	CallbackMs   float64 `json:"callback_ms"`
	ForwardMs    float64 `json:"forward_ms"`
}

type serverKeyProvider struct {
	keys map[string]ed25519.PublicKey
}

func (s *serverKeyProvider) GetPublicKey(toolID, keyID string) (ed25519.PublicKey, error) {
	key, ok := s.keys[keyID]
	if !ok {
		return nil, errors.New("server key not found")
	}
	return key, nil
}

const (
	defaultAddr = ":18080"
	seedString  = "perf-ed25519-seed-32-bytes-fixed!!"
)

func main() {
	addr := getenv("PERF_GATEWAY_ADDR", defaultAddr)
	backendURL := getenv("PERF_BACKEND_URL", "http://127.0.0.1:18090/mcp")
	manifestPath := getenv("PERF_MANIFEST_PATH", "")
	toolID := getenv("PERF_TOOL_ID", "perf-tool")
	serverKeyID := getenv("PERF_SERVER_KEY_ID", "perf-server-key")
	accessToken := getenv("PERF_TOKEN", "perf-token")
	hmacSecret := getenv("PERF_HMAC_SECRET", "perf-hmac-secret")
	enableTiming := getenv("PERF_ENABLE_TIMING", "1") == "1"

	verifier := manifest.NewManifestVerifier(nil)
	if manifestPath == "" {
		log.Fatal("PERF_MANIFEST_PATH is required")
	}
	mf, err := verifier.LoadManifest(manifestPath)
	if err != nil {
		log.Fatalf("failed to load manifest: %v", err)
	}
	if err := verifier.VerifyManifest(mf); err != nil {
		log.Fatalf("failed to verify manifest: %v", err)
	}

	policyEngine := policy.NewPolicyEngineWithOptions(false, false)

	seed := []byte(seedString)
	if len(seed) < ed25519.SeedSize {
		seed = append(seed, make([]byte, ed25519.SeedSize-len(seed))...)
	}
	pubKey := ed25519.NewKeyFromSeed(seed[:ed25519.SeedSize]).Public().(ed25519.PublicKey)
	keyProvider := &serverKeyProvider{keys: map[string]ed25519.PublicKey{serverKeyID: pubKey}}

	contextStore := callback.NewMemoryContextStore()
	replayDetector := callback.NewMemoryReplayDetector()
	auditRecorder := callback.NewMemoryAuditRecorder()
	cbManager := callback.NewCallbackManager(contextStore, keyProvider, replayDetector, auditRecorder)

	client := &http.Client{Timeout: 5 * time.Second}

	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, "invalid method", nil)
			return
		}

		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeError(w, "read body failed", nil)
			return
		}
		_ = r.Body.Close()

		startTotal := time.Now()
		t := timing{}

		if enableTiming {
			startSig := time.Now()
			if err := verifySignature(body, r.Header.Get("X-Req-Signature"), hmacSecret); err != nil {
				t.SigMs = sinceMs(startSig)
				writeError(w, "invalid request signature", &t)
				return
			}
			t.SigMs = sinceMs(startSig)
		}

		var req rpcRequest
		if err := json.Unmarshal(body, &req); err != nil {
			writeError(w, "invalid json", &t)
			return
		}

		params := req.Params
		requestToolID := getString(params, "tool_id", toolID)
		action := getString(params, "action", extractAction(req.Method))
		resource := getString(params, "resource", "*")

		startManifest := time.Now()
		profile, err := verifier.GetManifestProfile(requestToolID)
		if err != nil {
			t.ManifestMs = sinceMs(startManifest)
			writeError(w, "manifest not found", &t)
			return
		}
		caps, _ := verifier.GetManifestCapabilities(requestToolID)
		t.ManifestMs = sinceMs(startManifest)

		startCap := time.Now()
		if !capabilityAllowed(action, caps) {
			t.CapabilityMs = sinceMs(startCap)
			log.Printf("[Gateway] ✗ ATTACK BLOCKED (Capability) - ToolID: %s, Action: %s, Capabilities: %v, Reason: action not in manifest capabilities\n",
				requestToolID, action, caps)
			writeError(w, "capability denied", &t)
			return
		}
		t.CapabilityMs = sinceMs(startCap)

		startPolicy := time.Now()
		decision := policyEngine.Evaluate(policy.AuthorizationRequest{
			ToolID:   requestToolID,
			Profile:  profile,
			Action:   action,
			Resource: resource,
		})
		t.PolicyMs = sinceMs(startPolicy)
		if !decision.Allowed {
			log.Printf("[Gateway] ✗ ATTACK BLOCKED (Policy) - ToolID: %s, Profile: %s, Action: %s, Reason: %s\n",
				requestToolID, profile, action, decision.Reason)
			writeError(w, "policy denied", &t)
			return
		}

		startAuth := time.Now()
		if getString(params, "access_token", "") != accessToken {
			t.AuthMs = sinceMs(startAuth)
			log.Printf("[Gateway] ✗ ATTACK BLOCKED (Token) - ToolID: %s, Reason: token-tool binding mismatch (expected token for %s)\n",
				requestToolID, toolID)
			writeError(w, "invalid access token", &t)
			return
		}
		t.AuthMs = sinceMs(startAuth)

		callbackStart := time.Now()
		ctx, err := cbManager.CreateCallbackContext(requestToolID, getString(params, "session_id", "perf-session"), serverKeyID)
		if err != nil {
			t.CallbackMs = sinceMs(callbackStart)
			writeError(w, "callback context failed", &t)
			return
		}

		params["callback_id"] = ctx.CallbackID
		params["server_key_id"] = serverKeyID

		forwardBody, _ := json.Marshal(req)
		startForward := time.Now()
		backendResp, err := client.Post(backendURL, "application/json", bytes.NewReader(forwardBody))
		if err != nil {
			t.ForwardMs = sinceMs(startForward)
			writeError(w, "backend request failed", &t)
			return
		}
		backendBody, _ := io.ReadAll(backendResp.Body)
		_ = backendResp.Body.Close()
		t.ForwardMs = sinceMs(startForward)

		var backendRPC rpcResponse
		if err := json.Unmarshal(backendBody, &backendRPC); err != nil {
			writeError(w, "backend invalid response", &t)
			return
		}
		if backendRPC.Error != nil {
			writeError(w, "backend error", &t)
			return
		}

		result, _ := backendRPC.Result.(map[string]interface{})
		if result == nil {
			writeError(w, "backend result missing", &t)
			return
		}

		verification, err := buildCallbackVerification(result)
		if err != nil {
			t.CallbackMs = sinceMs(callbackStart)
			writeError(w, "callback parse failed", &t)
			return
		}
		if _, err := cbManager.VerifyToolCallback(verification); err != nil {
			t.CallbackMs = sinceMs(callbackStart)
			log.Printf("[Gateway] ✗ ATTACK BLOCKED (Callback) - CallbackID: %s, ToolID: %s, Reason: %v\n",
				verification.CallbackID, verification.ToolID, err)
			writeError(w, "callback verification failed", &t)
			return
		}
		t.CallbackMs = sinceMs(callbackStart)

		t.TotalMs = sinceMs(startTotal)
		result["gw_timing"] = t

		log.Printf("[Gateway] ✓ REQUEST ALLOWED (All Checks Passed) - ToolID: %s, Profile: %s, Action: %s, Total: %.2fms\n",
			requestToolID, profile, action, t.TotalMs)

		resp := rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: result}
		writeJSON(w, resp)
	})
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	server := &http.Server{Addr: addr, Handler: mux}
	log.Printf("[PerfGateway] listening on %s", addr)
	log.Fatal(server.ListenAndServe())
}

func buildCallbackVerification(result map[string]interface{}) (*callback.CallbackVerification, error) {
	payload, _ := result["payload"].(map[string]interface{})
	callbackID := getString(result, "callback_id", "")
	toolID := getString(result, "tool_id", "")
	sessionID := getString(result, "session_id", "")
	timestampUnix := getInt64(result, "timestamp_unix", time.Now().UTC().Unix())
	signatureB64 := getString(result, "server_signature", "")

	sig, err := base64.URLEncoding.DecodeString(signatureB64)
	if err != nil {
		return nil, err
	}

	return &callback.CallbackVerification{
		CallbackID:     callbackID,
		ToolID:         toolID,
		SessionID:      sessionID,
		Timestamp:      time.Unix(timestampUnix, 0).UTC(),
		Payload:        payload,
		ServerSignature: sig,
	}, nil
}

func verifySignature(body []byte, sigB64, secret string) error {
	if secret == "" {
		return nil
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := mac.Sum(nil)
	actual, err := base64.URLEncoding.DecodeString(sigB64)
	if err != nil {
		return err
	}
	if !hmac.Equal(expected, actual) {
		return errors.New("signature mismatch")
	}
	return nil
}

func capabilityAllowed(action string, caps []string) bool {
	for _, c := range caps {
		if c == action {
			return true
		}
	}
	return false
}

func extractAction(method string) string {
	if method == "" {
		return ""
	}
	if idx := strings.LastIndex(method, "/"); idx >= 0 {
		return method[idx+1:]
	}
	if idx := strings.LastIndex(method, "_"); idx >= 0 {
		return method[idx+1:]
	}
	return method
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

func getInt64(params map[string]interface{}, key string, fallback int64) int64 {
	if v, ok := params[key]; ok {
		switch t := v.(type) {
		case float64:
			return int64(t)
		case int64:
			return t
		case int:
			return int64(t)
		case string:
			if n, err := strconv.ParseInt(t, 10, 64); err == nil {
				return n
			}
		}
	}
	return fallback
}

func sinceMs(start time.Time) float64 {
	return float64(time.Since(start).Microseconds()) / 1000.0
}

func writeError(w http.ResponseWriter, msg string, t *timing) {
	result := map[string]interface{}{"message": msg}
	if t != nil {
		result["gw_timing"] = t
	}
	resp := rpcResponse{JSONRPC: "2.0", ID: nil, Error: result}
	writeJSON(w, resp)
}

func writeJSON(w http.ResponseWriter, resp rpcResponse) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}
