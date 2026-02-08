package server

import (
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.uber.org/zap"

	"llmWebTools/internal/config"
)

// APIRouteRegistrar API 路由注册函数
type APIRouteRegistrar func(r chi.Router)

// Server HTTP 服务器
type Server struct {
	router        *chi.Mux
	httpServer    *http.Server
	logger        *zap.Logger
	frontendFS    fs.FS // 嵌入的前端静态文件
	apiRegistrars []APIRouteRegistrar
}

// New 创建 HTTP 服务器
func New(logger *zap.Logger, frontendFS fs.FS) *Server {
	s := &Server{
		router:     chi.NewRouter(),
		logger:     logger,
		frontendFS: frontendFS,
	}
	s.setupMiddleware()
	return s
}

// Setup 完成路由设置 (在所有 RegisterAPIRoutes 调用之后执行)
func (s *Server) Setup() {
	s.setupRoutes()
}

func (s *Server) setupMiddleware() {
	// 基础中间件
	s.router.Use(middleware.RequestID)
	// 注意: 不使用 middleware.RealIP, 因为在无可信代理时 X-Forwarded-For 可被伪造
	// Rate Limiter 直接使用 TCP RemoteAddr
	s.router.Use(middleware.Recoverer)

	// 请求日志
	s.router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// 静态资源不记录日志
			if !strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasPrefix(r.URL.Path, "/ws") {
				next.ServeHTTP(w, r)
				return
			}
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			s.logger.Debug("request",
				zap.String("method", r.Method),
				zap.String("path", r.URL.Path),
				zap.Int("status", ww.Status()),
				zap.Duration("duration", time.Since(start)),
			)
		})
	})

	// 请求体大小限制 (10MB, 防止 DoS)
	s.router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body != nil && strings.HasPrefix(r.URL.Path, "/api/") {
				r.Body = http.MaxBytesReader(w, r.Body, 10*1024*1024)
			}
			next.ServeHTTP(w, r)
		})
	})

	// CORS
	s.router.Use(CORSMiddleware)

	// Rate Limiting (仅外部地址)
	s.router.Use(RateLimitMiddleware)
}

func (s *Server) setupRoutes() {
	r := s.router

	// 公开的认证路由 (不需要 AuthMiddleware)
	r.Route("/api/auth", func(r chi.Router) {
		RegisterAuthRoutes(r)
	})

	// API 路由 (需要认证)
	r.Route("/api", func(r chi.Router) {
		r.Use(AuthMiddleware)

		// 版本信息
		r.Get("/version", s.handleVersion)

		// 健康检查
		r.Get("/health", s.handleHealth)

		// 注册额外的 API 路由
		for _, registrar := range s.apiRegistrars {
			registrar(r)
		}
	})

	// 前端静态文件 + SPA fallback
	s.serveFrontend()
}

// serveFrontend 提供前端静态文件服务 + SPA fallback
func (s *Server) serveFrontend() {
	if s.frontendFS == nil {
		return
	}

	// 尝试提供静态文件, 如果不存在则返回 index.html (SPA fallback)
	fileServer := http.FileServer(http.FS(s.frontendFS))

	s.router.NotFound(func(w http.ResponseWriter, r *http.Request) {
		// API 和 WS 路径不 fallback
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/ws") {
			JSONNotFound(w, "endpoint not found")
			return
		}

		// 尝试打开文件
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}

		f, err := s.frontendFS.Open(path)
		if err != nil {
			// 文件不存在, SPA fallback -> index.html
			r.URL.Path = "/"
			fileServer.ServeHTTP(w, r)
			return
		}
		f.Close()

		// 文件存在, 正常提供
		fileServer.ServeHTTP(w, r)
	})
}

func (s *Server) handleVersion(w http.ResponseWriter, _ *http.Request) {
	JSONOk(w, map[string]string{
		"version": Version,
		"go":      runtime.Version(),
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	JSONOk(w, map[string]string{
		"status": "ok",
	})
}

// Start 启动 HTTP 服务器
func (s *Server) Start() error {
	cfg := config.Get()
	addr := config.ListenAddr()

	// 外部绑定时检查 auth_token
	if config.IsExternalBind() && cfg.Server.AuthToken == "" {
		s.logger.Warn("binding to external address without auth_token is insecure!",
			zap.String("host", cfg.Server.Host),
		)
		// 自动生成 token (仅显示前 8 位, 完整 token 写入 config.yaml)
		token := config.GenerateToken()
		s.logger.Warn("auto-generated auth_token, check config.yaml for full token",
			zap.String("token_prefix", token[:8]+"..."),
		)
		_ = config.Update(func(c *config.Config) {
			c.Server.AuthToken = token
		})
	}

	s.httpServer = &http.Server{
		Addr:         addr,
		Handler:      s.router,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 5 * time.Minute, // 流式响应需要较长超时
		IdleTimeout:  120 * time.Second,
	}

	s.logger.Info("HTTP server starting",
		zap.String("addr", addr),
		zap.String("base_dir", config.GetBaseDir()),
	)

	// TLS 支持
	if cfg.Server.TLS.CertFile != "" && cfg.Server.TLS.KeyFile != "" {
		return s.httpServer.ListenAndServeTLS(cfg.Server.TLS.CertFile, cfg.Server.TLS.KeyFile)
	}
	return s.httpServer.ListenAndServe()
}

// Shutdown 优雅关闭
func (s *Server) Shutdown(ctx context.Context) error {
	s.logger.Info("HTTP server shutting down...")
	return s.httpServer.Shutdown(ctx)
}

// Router 返回路由器 (供外部注册路由)
func (s *Server) Router() *chi.Mux {
	return s.router
}

// Version 版本号 (通过 ldflags 注入)
var Version = "dev"

// CORSMiddleware CORS 中间件
// localhost 绑定: 允许任意 origin (开发模式)
// 外部绑定: 精确比对 origin host 与请求 host
func CORSMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "" {
			next.ServeHTTP(w, r)
			return
		}

		if config.IsExternalBind() {
			// 外部绑定: 解析 origin URL, 精确比对 host
			parsed, err := url.Parse(origin)
			if err != nil || parsed.Host != r.Host {
				// origin 不合法或不匹配, 不设置 CORS 头
				w.Header().Set("Vary", "Origin")
				next.ServeHTTP(w, r)
				return
			}
		}

		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Accept, Authorization, Content-Type, X-Requested-With")
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Max-Age", "86400")
		w.Header().Set("Vary", "Origin")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// RegisterAPIRoutes 注册额外 API 路由 (在 Setup 之前调用)
func (s *Server) RegisterAPIRoutes(fn APIRouteRegistrar) {
	s.apiRegistrars = append(s.apiRegistrars, fn)
}

// RegisterRoute 注册顶层路由 (不带 /api 前缀, 不带认证, 如 /ws)
func (s *Server) RegisterRoute(pattern string, handler http.HandlerFunc) {
	s.router.Get(pattern, handler)
}

// ListenAddrForDisplay 返回用于显示的监听地址 URL
func ListenAddrForDisplay() string {
	cfg := config.Get()
	host := cfg.Server.Host
	if host == "0.0.0.0" || host == "" {
		host = "localhost"
	}
	scheme := "http"
	if cfg.Server.TLS.CertFile != "" {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s:%d", scheme, host, cfg.Server.Port)
}
