package oauth

import (
	"fmt"
	"log"
	"sync"
	"time"
)

// TokenStore 内存 Token 存储
//
// 存储已颁发的 access tokens 和 refresh tokens
// 生产环境应使用数据库（Redis/PostgreSQL）
type TokenStore struct {
	// 按 TokenID 存储 access tokens
	accessTokens map[string]*AccessToken

	// 按 TokenID 存储 refresh tokens
	refreshTokens map[string]*RefreshToken

	// 按 ToolID 存储该 tool 的 tokens（方便查询）
	tokensByTool map[string][]*AccessToken

	// 同步锁
	mu sync.RWMutex
}

// NewTokenStore 创建新的 token 存储
func NewTokenStore() *TokenStore {
	store := &TokenStore{
		accessTokens:  make(map[string]*AccessToken),
		refreshTokens: make(map[string]*RefreshToken),
		tokensByTool:  make(map[string][]*AccessToken),
	}

	// 启动后台清理线程（定期清理过期的 token）
	go store.cleanupExpiredTokens()

	return store
}

// StoreAccessToken 存储 access token
func (s *TokenStore) StoreAccessToken(token *AccessToken) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if token.TokenID == "" {
		return fmt.Errorf("token ID cannot be empty")
	}

	s.accessTokens[token.TokenID] = token

	// 同时按 tool 进行索引
	s.tokensByTool[token.ToolID] = append(s.tokensByTool[token.ToolID], token)

	log.Printf("[TokenStore] Stored access token - TokenID: %s, ToolID: %s, Expires: %v\n",
		token.TokenID[:16]+"...", token.ToolID, token.ExpiresAt)

	return nil
}

// GetAccessToken 获取 access token
func (s *TokenStore) GetAccessToken(tokenID string) (*AccessToken, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	token, exists := s.accessTokens[tokenID]
	if !exists {
		return nil, fmt.Errorf("access token not found: %s", tokenID)
	}

	if token.IsExpired() {
		return nil, fmt.Errorf("access token expired: %s", tokenID)
	}

	return token, nil
}

// GetAccessTokenByValue 按 token 字符串查询（用于校验时查找）
func (s *TokenStore) GetAccessTokenByValue(tokenValue string) (*AccessToken, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, token := range s.accessTokens {
		if token.Value == tokenValue && !token.IsExpired() {
			return token, nil
		}
	}

	return nil, fmt.Errorf("access token not found or expired")
}

// GetToolTokens 获取某个工具的所有 tokens
func (s *TokenStore) GetToolTokens(toolID string) ([]*AccessToken, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	tokens := s.tokensByTool[toolID]
	var validTokens []*AccessToken

	for _, token := range tokens {
		if !token.IsExpired() {
			validTokens = append(validTokens, token)
		}
	}

	if len(validTokens) == 0 {
		return nil, fmt.Errorf("no valid tokens found for tool: %s", toolID)
	}

	return validTokens, nil
}

// StoreRefreshToken 存储 refresh token
func (s *TokenStore) StoreRefreshToken(token *RefreshToken) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if token.TokenID == "" {
		return fmt.Errorf("refresh token ID cannot be empty")
	}

	s.refreshTokens[token.TokenID] = token

	return nil
}

// GetRefreshToken 获取 refresh token
func (s *TokenStore) GetRefreshToken(tokenID string) (*RefreshToken, error) {
	s.mu.RLock()
	defer s.mu.Unlock()

	token, exists := s.refreshTokens[tokenID]
	if !exists {
		return nil, fmt.Errorf("refresh token not found: %s", tokenID)
	}

	if time.Now().After(token.ExpiresAt) {
		return nil, fmt.Errorf("refresh token expired: %s", tokenID)
	}

	return token, nil
}

// RevokeAccessToken 撤销 access token
func (s *TokenStore) RevokeAccessToken(tokenID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	token, exists := s.accessTokens[tokenID]
	if !exists {
		return fmt.Errorf("token not found: %s", tokenID)
	}

	delete(s.accessTokens, tokenID)

	// 从按 tool 的索引中也删除
	if tokens, ok := s.tokensByTool[token.ToolID]; ok {
		for i, t := range tokens {
			if t.TokenID == tokenID {
				s.tokensByTool[token.ToolID] = append(tokens[:i], tokens[i+1:]...)
				break
			}
		}
	}

	log.Printf("[TokenStore] Revoked access token - TokenID: %s\n", tokenID[:16]+"...")

	return nil
}

// cleanupExpiredTokens 后台定期清理过期的 tokens
func (s *TokenStore) cleanupExpiredTokens() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		s.mu.Lock()

		// 清理过期的 access tokens
		for tokenID, token := range s.accessTokens {
			if token.IsExpired() {
				delete(s.accessTokens, tokenID)
				log.Printf("[TokenStore] Cleaned up expired token - TokenID: %s\n", tokenID[:16]+"...")
			}
		}

		// 清理过期的 refresh tokens
		for tokenID, token := range s.refreshTokens {
			if time.Now().After(token.ExpiresAt) {
				delete(s.refreshTokens, tokenID)
			}
		}

		s.mu.Unlock()
	}
}
