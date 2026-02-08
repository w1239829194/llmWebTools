package ws

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"net/url"
	"time"

	"github.com/gorilla/websocket"
	"go.uber.org/zap"

	"llmWebTools/internal/config"
	"llmWebTools/internal/server"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		if !config.IsExternalBind() {
			return true
		}
		origin := r.Header.Get("Origin")
		if origin == "" {
			return true // 非浏览器连接放行
		}
		parsed, err := url.Parse(origin)
		if err != nil {
			return false
		}
		return parsed.Host == r.Host
	},
}

const authTimeout = 5 * time.Second

// HandleWebSocket WebSocket 连接处理
func HandleWebSocket(hub *Hub, logger *zap.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			logger.Error("ws upgrade failed", zap.Error(err))
			return
		}

		client := NewClient(hub, conn)

		cfg := config.Get()

		// 已设置用户时, 始终需要认证
		if cfg != nil && cfg.Auth.Username != "" {
			if !authenticateClient(conn, cfg, logger) {
				conn.Close()
				return
			}
		}

		hub.Register(client)

		go client.WritePump()
		go client.ReadPump()
	}
}

// authenticateClient 首帧消息认证 (5 秒超时)
// 支持 JWT token 和传统 auth_token / API Key
func authenticateClient(conn *websocket.Conn, cfg *config.Config, logger *zap.Logger) bool {
	conn.SetReadDeadline(time.Now().Add(authTimeout))

	_, msgBytes, err := conn.ReadMessage()
	if err != nil {
		logger.Debug("ws auth read error", zap.Error(err))
		return false
	}

	var msg Message
	if err := json.Unmarshal(msgBytes, &msg); err != nil {
		logger.Debug("ws auth parse error", zap.Error(err))
		return false
	}

	if msg.Type != "auth" || msg.Token == "" {
		logger.Debug("ws auth invalid message type")
		sendAuthError(conn, "expected auth message")
		return false
	}

	// 1. 尝试 JWT 验证
	if cfg.Auth.JWTSecret != "" {
		if _, err := server.ValidateJWT(msg.Token, cfg.Auth.JWTSecret); err == nil {
			conn.SetReadDeadline(time.Time{})
			resp, _ := json.Marshal(Message{Type: "auth_ok"})
			conn.WriteMessage(websocket.TextMessage, resp)
			return true
		}
	}

	// 2. 尝试 auth_token 验证
	if cfg.Server.AuthToken != "" {
		if subtle.ConstantTimeCompare([]byte(msg.Token), []byte(cfg.Server.AuthToken)) == 1 {
			conn.SetReadDeadline(time.Time{})
			resp, _ := json.Marshal(Message{Type: "auth_ok"})
			conn.WriteMessage(websocket.TextMessage, resp)
			return true
		}
	}

	// 3. 尝试 API Key 验证
	for _, ak := range cfg.Server.APIKeys {
		if subtle.ConstantTimeCompare([]byte(msg.Token), []byte(ak.Key)) == 1 {
			conn.SetReadDeadline(time.Time{})
			resp, _ := json.Marshal(Message{Type: "auth_ok"})
			conn.WriteMessage(websocket.TextMessage, resp)
			return true
		}
	}

	logger.Debug("ws auth failed: invalid token")
	sendAuthError(conn, "invalid token")
	return false
}

func sendAuthError(conn *websocket.Conn, msg string) {
	data, _ := json.Marshal(msg)
	resp, _ := json.Marshal(Message{Type: "auth_error", Data: data})
	conn.WriteMessage(websocket.TextMessage, resp)
}
