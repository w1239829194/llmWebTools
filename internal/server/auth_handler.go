package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"golang.org/x/crypto/bcrypt"

	"llmWebTools/internal/config"
)

const bcryptCost = 12

// RegisterAuthRoutes 注册公开的认证路由 (不经过 AuthMiddleware)
func RegisterAuthRoutes(r chi.Router) {
	r.Get("/status", handleAuthStatus)
	r.Post("/setup", handleAuthSetup)
	r.Post("/login", handleAuthLogin)
}

// RegisterAuthProfileRoutes 注册需要认证的账户管理路由 (在 AuthMiddleware 保护下)
func RegisterAuthProfileRoutes(r chi.Router) {
	r.Put("/auth/profile", handleUpdateProfile)
}

// handleAuthStatus GET /api/auth/status — 返回认证状态
func handleAuthStatus(w http.ResponseWriter, _ *http.Request) {
	cfg := config.Get()
	if cfg == nil {
		JSONInternalError(w, "config not loaded")
		return
	}

	JSONOk(w, map[string]interface{}{
		"setup_required": cfg.Auth.Username == "",
	})
}

// handleAuthSetup POST /api/auth/setup — 首次设置用户名密码
func handleAuthSetup(w http.ResponseWriter, r *http.Request) {
	cfg := config.Get()
	if cfg == nil {
		JSONInternalError(w, "config not loaded")
		return
	}

	// 仅当未设置用户时可用
	if cfg.Auth.Username != "" {
		JSONForbidden(w, "admin account already exists")
		return
	}

	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		JSONBadRequest(w, "invalid request body")
		return
	}

	username := strings.TrimSpace(body.Username)
	password := strings.TrimSpace(body.Password)

	if username == "" {
		JSONBadRequest(w, "username is required")
		return
	}
	if len(password) < 6 {
		JSONBadRequest(w, "password must be at least 6 characters")
		return
	}

	// bcrypt 哈希密码
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		JSONInternalError(w, "failed to hash password")
		return
	}

	// 生成 JWT secret
	jwtSecret := GenerateJWTSecret()

	// 保存到配置
	err = config.Update(func(c *config.Config) {
		c.Auth.Username = username
		c.Auth.PasswordHash = string(hash)
		c.Auth.JWTSecret = jwtSecret
	})
	if err != nil {
		JSONInternalError(w, "failed to save config: "+err.Error())
		return
	}

	// 生成 JWT token
	token, err := GenerateJWT(username, jwtSecret)
	if err != nil {
		JSONInternalError(w, "failed to generate token")
		return
	}

	JSONOk(w, map[string]string{
		"token":    token,
		"username": username,
	})
}

// handleAuthLogin POST /api/auth/login — 用户名密码登录
func handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	cfg := config.Get()
	if cfg == nil {
		JSONInternalError(w, "config not loaded")
		return
	}

	// 未设置用户时不可用
	if cfg.Auth.Username == "" {
		JSONBadRequest(w, "setup required")
		return
	}

	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		JSONBadRequest(w, "invalid request body")
		return
	}

	username := strings.TrimSpace(body.Username)
	password := strings.TrimSpace(body.Password)

	// 验证用户名 (常量时间不适用于字符串长度不同的情况, 但此处用户名非机密)
	if username != cfg.Auth.Username {
		JSONUnauthorized(w, "invalid username or password")
		return
	}

	// 验证密码
	if err := bcrypt.CompareHashAndPassword([]byte(cfg.Auth.PasswordHash), []byte(password)); err != nil {
		JSONUnauthorized(w, "invalid username or password")
		return
	}

	// 生成 JWT token
	token, err := GenerateJWT(username, cfg.Auth.JWTSecret)
	if err != nil {
		JSONInternalError(w, "failed to generate token")
		return
	}

	JSONOk(w, map[string]string{
		"token":    token,
		"username": username,
	})
}

// handleUpdateProfile PUT /api/auth/profile — 修改用户名和/或密码 (需要认证)
func handleUpdateProfile(w http.ResponseWriter, r *http.Request) {
	cfg := config.Get()
	if cfg == nil {
		JSONInternalError(w, "config not loaded")
		return
	}

	if cfg.Auth.Username == "" {
		JSONBadRequest(w, "setup required")
		return
	}

	var body struct {
		CurrentPassword string `json:"current_password"`
		NewUsername      string `json:"new_username"`
		NewPassword     string `json:"new_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		JSONBadRequest(w, "invalid request body")
		return
	}

	// 必须验证当前密码
	if body.CurrentPassword == "" {
		JSONBadRequest(w, "current password is required")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(cfg.Auth.PasswordHash), []byte(body.CurrentPassword)); err != nil {
		JSONUnauthorized(w, "current password is incorrect")
		return
	}

	newUsername := strings.TrimSpace(body.NewUsername)
	newPassword := strings.TrimSpace(body.NewPassword)

	// 至少要修改一项
	if newUsername == "" && newPassword == "" {
		JSONBadRequest(w, "new username or new password is required")
		return
	}

	if newPassword != "" && len(newPassword) < 6 {
		JSONBadRequest(w, "new password must be at least 6 characters")
		return
	}

	err := config.Update(func(c *config.Config) {
		if newUsername != "" {
			c.Auth.Username = newUsername
		}
		if newPassword != "" {
			hash, hashErr := bcrypt.GenerateFromPassword([]byte(newPassword), bcryptCost)
			if hashErr == nil {
				c.Auth.PasswordHash = string(hash)
			}
		}
	})
	if err != nil {
		JSONInternalError(w, "failed to save: "+err.Error())
		return
	}

	// 用最终的用户名生成新 token
	updatedCfg := config.Get()
	finalUsername := updatedCfg.Auth.Username
	token, err := GenerateJWT(finalUsername, updatedCfg.Auth.JWTSecret)
	if err != nil {
		JSONInternalError(w, "failed to generate token")
		return
	}

	JSONOk(w, map[string]string{
		"token":    token,
		"username": finalUsername,
		"message":  "profile updated",
	})
}
