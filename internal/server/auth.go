package server

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"llmWebTools/internal/config"
)

// AuthMiddleware 认证中间件
// 始终要求认证 (JWT 登录 token 或 API Key)
// 仅当未设置用户 (首次启动前) 时放行所有请求
func AuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg := config.Get()
		if cfg == nil {
			JSONUnauthorized(w, "config not loaded")
			return
		}

		// 未设置用户 (等待首次 setup), 放行所有请求
		if cfg.Auth.Username == "" {
			next.ServeHTTP(w, r)
			return
		}

		// 从 Authorization header 提取 Bearer token
		auth := r.Header.Get("Authorization")
		if auth == "" {
			JSONUnauthorized(w, "missing authorization header")
			return
		}

		parts := strings.SplitN(auth, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
			JSONUnauthorized(w, "invalid authorization format, expected: Bearer <token>")
			return
		}

		token := strings.TrimSpace(parts[1])

		// 1. 尝试 JWT 验证 (用户登录 token)
		if cfg.Auth.JWTSecret != "" {
			if _, err := ValidateJWT(token, cfg.Auth.JWTSecret); err == nil {
				next.ServeHTTP(w, r)
				return
			}
		}

		// 2. 尝试原有的 auth_token / api_keys 验证 (API 访问兼容)
		if validateToken(token, cfg) {
			next.ServeHTTP(w, r)
			return
		}

		JSONUnauthorized(w, "invalid token")
	})
}

// validateToken 验证 token 是否匹配 auth_token 或任何 api_key
func validateToken(token string, cfg *config.Config) bool {
	// 检查管理员 auth_token
	if cfg.Server.AuthToken != "" {
		if subtle.ConstantTimeCompare([]byte(token), []byte(cfg.Server.AuthToken)) == 1 {
			return true
		}
	}

	// 检查用户创建的 API Keys
	for _, ak := range cfg.Server.APIKeys {
		if subtle.ConstantTimeCompare([]byte(token), []byte(ak.Key)) == 1 {
			return true
		}
	}

	return false
}
