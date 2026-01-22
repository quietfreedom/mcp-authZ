package proxy

import (
	"fmt"
)

var (
	ErrMissingToolID          = fmt.Errorf("missing ToolID in authorized context")
	ErrMissingServerEndpoint  = fmt.Errorf("missing ServerEndpoint in authorized context")
	ErrMissingAccessToken     = fmt.Errorf("missing AccessToken in authorized context")
	ErrMissingDPoPKey         = fmt.Errorf("missing DPoP key material in authorized context")
	ErrMissingOriginalRequest = fmt.Errorf("missing OriginalRequest in authorized context")

	ErrDPoPProofGeneration = fmt.Errorf("failed to generate DPoP proof")
	ErrDPoPProofInvalid    = fmt.Errorf("DPoP proof is invalid")

	ErrSignatureGeneration = fmt.Errorf("failed to generate request signature")
	ErrSignatureInvalid    = fmt.Errorf("request signature is invalid")

	ErrMCPServerCall = fmt.Errorf("MCP Server call failed")
	ErrUnauthorized  = fmt.Errorf("unauthorized: token may be revoked or insufficient scope")
	ErrForbidden     = fmt.Errorf("forbidden: request denied by MCP Server")

	ErrTokenRevoked = fmt.Errorf("token has been revoked")
)
