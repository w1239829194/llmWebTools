package main

import (
	"context"
	"flag"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"

	"llmWebTools/internal/comfyui"
	"llmWebTools/internal/config"
	"llmWebTools/internal/llm"
	intmcp "llmWebTools/internal/mcp"
	"llmWebTools/internal/openclaw"
	"llmWebTools/internal/plugin"
	"llmWebTools/internal/process"
	"llmWebTools/internal/server"
	"llmWebTools/internal/skills"
	"llmWebTools/internal/tray"
	"llmWebTools/internal/ws"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	// 命令行参数
	baseDirFlag := flag.String("base-dir", "", "基准目录 (含 configs/ 和 data/)")
	portFlag := flag.Int("port", 0, "监听端口 (覆盖配置文件)")
	flag.Parse()

	// 设置版本号
	server.Version = version

	// 1. 初始化配置
	cfg, err := config.Init(*baseDirFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize config: %v\n", err)
		os.Exit(1)
	}

	// 命令行参数覆盖 (通过 Update 保证并发安全)
	if *portFlag > 0 {
		_ = config.Update(func(c *config.Config) {
			c.Server.Port = *portFlag
		})
		cfg = config.Get() // 重新获取更新后的配置
	}

	// 2. 初始化日志
	logger, err := config.NewLogger(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logger: %v\n", err)
		os.Exit(1)
	}
	defer logger.Sync()

	logger.Info("LLM Web Tools starting",
		zap.String("version", version),
		zap.String("base_dir", config.GetBaseDir()),
		zap.String("config", config.GetConfigPath()),
	)

	// 3. 加载前端资源
	var frontendFS fs.FS
	frontendFS, err = getFrontendFS()
	if err != nil {
		logger.Warn("frontend assets not found, running in API-only mode", zap.Error(err))
	}

	// 4. 创建 HTTP 服务器
	srv := server.New(logger, frontendFS)

	// 5. 初始化 WebSocket Hub
	wsHub := ws.NewHub(logger)

	// 6. 初始化进程管理器
	procMgr := process.NewManager(logger)
	procMgr.LoadFromConfig(cfg)

	// 7. 初始化 LLM Router
	llmRouter := llm.NewRouter()
	if err := llmRouter.LoadFromConfig(cfg); err != nil {
		logger.Warn("failed to load LLM providers", zap.Error(err))
	}

	// 8. 初始化 ComfyUI
	comfyClient := comfyui.NewClient(logger, wsHub)
	workflowStore := comfyui.NewWorkflowStore()

	// 9. 设置进程状态回调
	procMgr.SetStatusCallback(func(name string, status process.ProcessStatus) {
		wsHub.Broadcast("process_status", map[string]interface{}{
			"name":   name,
			"status": status.Status,
			"error":  status.Error,
			"pid":    status.PID,
		})
		if name == "comfyui" {
			if status.Status == "running" {
				comfyClient.ConnectWS()
			} else if status.Status == "stopped" || status.Status == "error" {
				comfyClient.DisconnectWS()
			}
		}
	})

	// 10. 初始化 MCP 管理器
	mcpMgr := intmcp.NewManager(logger)
	mcpMgr.LoadFromConfig(cfg)

	// 11. 初始化 Skills 引擎
	skillsLoader := skills.NewLoader(cfg.Skills.Dir, logger)
	if err := skillsLoader.Load(); err != nil {
		logger.Warn("failed to load skills", zap.Error(err))
	}
	skillsExecutor := &skills.DefaultExecutor{
		LLMRouter:   llmRouter,
		ComfyClient: comfyClient,
		MCPManager:  mcpMgr,
	}
	skillsEngine := skills.NewEngine(skillsLoader, skillsExecutor, logger)

	// 12. 初始化插件系统
	pluginDir := filepath.Join(config.GetBaseDir(), "plugins")
	pluginMgr := plugin.NewManager(pluginDir, &plugin.Services{
		LLMChat: func(provider string, messages []map[string]string) (string, error) {
			return skillsExecutor.LLMChat(context.Background(), provider, messages)
		},
		DataDir: cfg.DataDir,
	}, logger)

	// 13. 初始化 OpenClaw
	openclawClient := openclaw.NewHTTPClient()

	// 14. 注册 API 路由
	llmHandler := llm.NewHandler(llmRouter, logger)
	procHandler := process.NewHandler(procMgr, logger)
	comfyHandler := comfyui.NewHandler(comfyClient, workflowStore, logger)
	mcpHandler := intmcp.NewHandler(mcpMgr, logger)
	skillsHandler := skills.NewHandler(skillsEngine, skillsLoader, logger)
	pluginHandler := plugin.NewHandler(pluginMgr, logger)
	openclawHandler := openclaw.NewHandler(openclawClient, logger)

	srv.RegisterAPIRoutes(func(r chi.Router) {
		llmHandler.RegisterRoutes(r)
		procHandler.RegisterRoutes(r)
		comfyHandler.RegisterRoutes(r)
		mcpHandler.RegisterRoutes(r)
		skillsHandler.RegisterRoutes(r)
		pluginHandler.RegisterRoutes(r)
		openclawHandler.RegisterRoutes(r)
		server.RegisterSettingsRoutes(r)
		server.RegisterFileRoutes(r)
		server.RegisterAuthProfileRoutes(r) // 修改用户名/密码 (需要认证)
	})

	// 15. 注册 WebSocket 端点
	srv.RegisterRoute("/ws", ws.HandleWebSocket(wsHub, logger))

	// 16. 完成路由设置
	srv.Setup()

	// 17. 启动插件系统 + 自动启动进程
	pluginMgr.Start()
	procMgr.AutoStartAll()

	// 18. 启动 HTTP 服务器
	errCh := make(chan error, 1)
	go func() {
		if err := srv.Start(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	// 19. 系统托盘 (Windows)
	quitCh := make(chan struct{}, 1)
	if runtime.GOOS == "windows" {
		go tray.Run(trayIcon, func() {
			select {
			case quitCh <- struct{}{}:
			default:
			}
		})
	}

	displayAddr := server.ListenAddrForDisplay()
	logger.Info("Server ready", zap.String("url", displayAddr))

	// 20. 等待退出信号
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		logger.Info("Received signal, shutting down...", zap.String("signal", sig.String()))
	case err := <-errCh:
		logger.Error("Server error", zap.Error(err))
	case <-quitCh:
		logger.Info("Quit from system tray")
	}

	// 21. 优雅关闭 (按依赖顺序)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		logger.Error("Server shutdown error", zap.Error(err))
	}
	pluginMgr.Stop()
	mcpMgr.CloseAll()
	procMgr.StopAll()
	server.StopRateLimitCleaner()
	tray.Quit()

	logger.Info("Server stopped")
}
