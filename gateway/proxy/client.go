package proxy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/mcp-authz/gateway/audit"
	"github.com/mcp-authz/gateway/revoke"
)

// MCPServerClient handles communication with MCP Servers
//
// This client enforces authorization semantics at the protocol boundary.
// Key principle: The MCP Server cannot and should not trust the MCP Client.
//
// Why the MCP Server cannot trust the client:
// 1. The client may be compromised or malicious
// 2. The client cannot make authorization decisions (only the Gateway can)
// 3. The client may attempt to modify parameters or replay requests
//
// How this client enforces authorization:
// 1. Injects Gateway-issued tokens (client never sees private tokens)
// 2. Generates DPoP proofs (proves possession of authorized key)
// 3. Signs requests at Gateway level (proves Gateway authorization)
// 4. Checks revocation before forwarding (ensures token is still valid)
//
// The MCP Server can then verify:
// 1. Authorization header (token format and validity)
// 2. DPoP proof (token hasn't been stolen)
// 3. Request signature (Gateway authorized this exact call)
type MCPServerClient struct {
	httpClient *http.Client

	// Request signer for creating Gateway signatures
	signer *RequestSigner

	// DPoP proof generator
	dpopGen *DPoPProofGenerator

	// Token revocation checker
	revocationChecker revoke.API

	// Audit recorder
	auditRecorder audit.Recorder

	// Gateway identifier for audit logs
	gatewayID string
}

// NewMCPServerClient creates a new MCP Server client
func NewMCPServerClient(
	signer *RequestSigner,
	dpopGen *DPoPProofGenerator,
	revocationChecker revoke.API,
	auditRecorder audit.Recorder,
	gatewayID string,
) *MCPServerClient {
	return &MCPServerClient{
		httpClient:        &http.Client{Timeout: 30 * time.Second},
		signer:            signer,
		dpopGen:           dpopGen,
		revocationChecker: revocationChecker,
		auditRecorder:     auditRecorder,
		gatewayID:         gatewayID,
	}
}

// ForwardCall forwards an authorized MCP call to the MCP Server
//
// This is the CORE ENFORCEMENT POINT for authorization semantics.
//
// The flow is:
// 1. Validate that context has all required authorization information
// 2. Check if token has been revoked (real-time check)
// 3. Generate DPoP proof for this specific request
// 4. Create request-level signature (Gateway authorization seal)
// 5. Enhance the original request with auth headers and signature
// 6. Send to MCP Server
// 7. Handle response and log audit events
func (client *MCPServerClient) ForwardCall(ctx *AuthorizedCallContext) (map[string]interface{}, error) {
	// Step 1: Validate context
	if err := ctx.ValidateContext(); err != nil {
		client.auditAuthorizationDenied(ctx, "invalid context: "+err.Error())
		return nil, err
	}

	// Step 2: Real-time revocation check
	// This catches tokens that were revoked after the initial authorization
	if client.revocationChecker.CheckTokenRevoked(ctx.AccessToken.TokenID) {
		client.auditAuthorizationDenied(ctx, "token has been revoked")
		return nil, ErrTokenRevoked
	}

	// Step 3: Generate DPoP proof for this specific request
	dpopProof, err := client.dpopGen.GenerateProof(
		"POST",
		ctx.ServerEndpoint,
		ctx.AccessToken.TokenID,
	)
	if err != nil {
		client.auditAuthorizationDenied(ctx, "DPoP proof generation failed: "+err.Error())
		return nil, err
	}

	// Step 4: Create request-level signature (Gateway authorization)
	requestSig, err := client.signer.Sign(ctx)
	if err != nil {
		client.auditAuthorizationDenied(ctx, "request signature generation failed: "+err.Error())
		return nil, err
	}

	// Step 5: Enhance the original request with auth information
	enhancedRequest := client.enhanceRequest(ctx, dpopProof, requestSig)

	// Step 6: Send to MCP Server
	response, statusCode, err := client.sendRequest(ctx.ServerEndpoint, enhancedRequest)
	if err != nil {
		client.auditMCPServerError(ctx, statusCode, err.Error())
		return nil, err
	}

	// Step 7: Handle authorization errors from MCP Server
	if statusCode == 401 || statusCode == 403 {
		client.auditTokenUsedDenied(ctx, fmt.Sprintf("MCP Server returned %d", statusCode))
		return nil, ErrUnauthorized
	}

	// Audit successful token usage
	client.auditTokenUsed(ctx)

	return response, nil
}

// enhanceRequest adds authorization information to the MCP request
//
// The original MCP JSON-RPC structure is preserved, but enhanced with:
// 1. Authorization header (DPoP scheme)
// 2. DPoP-Proof header
// 3. mcp_authz.request_signature field (Gateway's authorization seal)
//
// This allows the MCP Server to:
// 1. Verify token (Authorization header)
// 2. Verify token possession (DPoP proof)
// 3. Verify request authorization (Gateway signature)
func (client *MCPServerClient) enhanceRequest(
	ctx *AuthorizedCallContext,
	dpopProof string,
	requestSig *RequestSignature,
) map[string]interface{} {
	// Clone the original request
	enhanced := make(map[string]interface{})
	for k, v := range ctx.OriginalRequest {
		enhanced[k] = v
	}

	// Add authentication context
	// Note: These are added to the JSON-RPC body, not HTTP headers
	// This is because MCP is JSON-RPC, not REST
	if authContext, ok := enhanced["auth"].(map[string]interface{}); ok {
		authContext["token"] = ctx.AccessToken.Value
		authContext["dpop_proof"] = dpopProof
	} else {
		enhanced["auth"] = map[string]interface{}{
			"token":       ctx.AccessToken.Value,
			"dpop_proof":  dpopProof,
		}
	}

	// Add Gateway authorization seal
	if mcp_authz, ok := enhanced["mcp_authz"].(map[string]interface{}); ok {
		mcp_authz["request_signature"] = requestSig
		mcp_authz["gateway_id"] = client.gatewayID
		mcp_authz["authorized_scopes"] = ctx.GrantedScopes
	} else {
		enhanced["mcp_authz"] = map[string]interface{}{
			"request_signature": requestSig,
			"gateway_id":        client.gatewayID,
			"authorized_scopes": ctx.GrantedScopes,
		}
	}

	return enhanced
}

// sendRequest sends the request to the MCP Server and returns the response
func (client *MCPServerClient) sendRequest(
	endpoint string,
	request map[string]interface{},
) (map[string]interface{}, int, error) {
	// Serialize request
	requestBody, err := json.Marshal(request)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Create HTTP POST request
	httpReq, err := http.NewRequest("POST", endpoint, bytes.NewReader(requestBody))
	if err != nil {
		return nil, 0, fmt.Errorf("failed to create HTTP request: %w", err)
	}

	// Set headers
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("User-Agent", "MCP-AuthZ-Gateway/1.0")

	// Send request
	httpResp, err := client.httpClient.Do(httpReq)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to send request: %w", err)
	}
	defer httpResp.Body.Close()

	// Read response
	respBody, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return nil, httpResp.StatusCode, fmt.Errorf("failed to read response: %w", err)
	}

	// Parse response
	var response map[string]interface{}
	err = json.Unmarshal(respBody, &response)
	if err != nil {
		return nil, httpResp.StatusCode, fmt.Errorf("failed to parse response: %w", err)
	}

	return response, httpResp.StatusCode, nil
}

// Audit logging methods

func (client *MCPServerClient) auditAuthorizationDenied(ctx *AuthorizedCallContext, reason string) {
	if client.auditRecorder == nil {
		return
	}

	event := audit.NewAuditEvent(
		audit.AUTHZ_DENIED,
		ctx.ToolID,
		fmt.Sprintf("proxy:%s", ctx.ServerEndpoint),
		fmt.Sprintf("Authorization denied before forwarding: %s", reason),
	)
	event.TokenID = ctx.AccessToken.TokenID
	event.Status = reason

	client.auditRecorder.Record(*event)
}

func (client *MCPServerClient) auditTokenUsedDenied(ctx *AuthorizedCallContext, reason string) {
	if client.auditRecorder == nil {
		return
	}

	event := audit.NewAuditEvent(
		audit.TOKEN_USED,
		ctx.ToolID,
		fmt.Sprintf("proxy:%s", ctx.ServerEndpoint),
		fmt.Sprintf("Token usage denied by MCP Server: %s", reason),
	)
	event.TokenID = ctx.AccessToken.TokenID
	event.Status = "denied"

	client.auditRecorder.Record(*event)
}

func (client *MCPServerClient) auditTokenUsed(ctx *AuthorizedCallContext) {
	if client.auditRecorder == nil {
		return
	}

	event := audit.NewAuditEvent(
		audit.TOKEN_USED,
		ctx.ToolID,
		fmt.Sprintf("proxy:%s", ctx.ServerEndpoint),
		fmt.Sprintf("Token successfully used to access MCP Server"),
	)
	event.TokenID = ctx.AccessToken.TokenID
	event.Status = "success"

	client.auditRecorder.Record(*event)
}

func (client *MCPServerClient) auditMCPServerError(ctx *AuthorizedCallContext, statusCode int, err string) {
	if client.auditRecorder == nil {
		return
	}

	event := audit.NewAuditEvent(
		audit.AUTHZ_DENIED,
		ctx.ToolID,
		fmt.Sprintf("proxy:%s", ctx.ServerEndpoint),
		fmt.Sprintf("MCP Server error (HTTP %d): %s", statusCode, err),
	)
	event.TokenID = ctx.AccessToken.TokenID
	event.Status = fmt.Sprintf("error_%d", statusCode)

	client.auditRecorder.Record(*event)
}
