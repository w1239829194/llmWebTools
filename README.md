# LLM Web Tools

跨平台 AI 工具平台，支持 llama.cpp、第三方 LLM API、ComfyUI、MCP、Skills、JavaScript 插件系统、OpenClaw，编译为单一二进制可执行文件。

## 功能特性

- **Chat** — 统一 LLM 对话接口，支持 OpenAI / Anthropic / llama.cpp / DeepSeek 等，SSE 流式输出，IndexedDB 本地存储对话历史
- **ComfyUI** — 集成 ComfyUI，提交工作流、实时进度、图片画廊，进程一键管理
- **MCP** — MCP Client，连接 stdio/HTTP/SSE 传输的 MCP Server，管理 tools/resources/prompts
- **Skills** — YAML 声明式技能编排，串联 LLM / ComfyUI / MCP / HTTP / Shell
- **Plugins** — goja JavaScript 插件系统，事件订阅、自定义 API、cron 定时任务、前端扩展
- **OpenClaw** — 对接 OpenClaw Agent，发送任务并跟踪结果
- **进程管理** — 管理 llama.cpp / ComfyUI 等外部进程，自动重启、health check、日志捕获
- **系统托盘** — Windows 系统托盘图标 + 开机自启

## 技术栈

- **后端**: Go 1.24+ (Chi 路由 + embed.FS + goja + mcp-go)
- **前端**: Vue 3 + Vite + TypeScript + Tailwind CSS 4 + Pinia
- **构建**: [Taskfile](https://taskfile.dev)

## 快速开始

### 前置依赖

- Go 1.24+
- Node.js 20+
- [Task](https://taskfile.dev/installation/) (可选)

### 开发模式

```bash
# 1. 安装依赖
cd web && npm install && cd ..

# 2. 启动后端 (终端 1)
go run ./cmd/server

# 3. 启动前端 (终端 2)
cd web && npm run dev
```

- 后端 API: http://localhost:8080
- 前端 HMR: http://localhost:5173 (自动代理 /api 和 /ws)

### 构建

```bash
task build              # 当前平台
task build-windows      # Windows (隐藏控制台)
task build-linux        # Linux
task build-all          # 全部平台
```

### 运行

```bash
./llmWebTools                    # Linux
./llmWebTools.exe                # Windows (系统托盘)
./llmWebTools --port 9090        # 指定端口
./llmWebTools --base-dir /data   # 指定数据目录
```

首次启动自动从 `configs/config.default.yaml` 生成 `configs/config.yaml`。

打开浏览器访问后，首次需要设置管理员用户名和密码，之后每次访问需要登录。

## 配置

配置文件 `configs/config.yaml`，支持环境变量引用 `${OPENAI_API_KEY}`：

```yaml
server:
  host: "127.0.0.1"
  port: 8080

# auth 配置由首次启动设置自动生成，无需手动编辑
# auth:
#   username: "admin"
#   password_hash: "$2a$12$..."
#   jwt_secret: "..."

llm:
  providers:
    - id: "openai"
      type: "openai_compatible"
      endpoint: "https://api.openai.com"
      api_key: "${OPENAI_API_KEY}"
      default_model: "gpt-4o"

processes:
  llama_cpp:
    enabled: true
    executable: "/path/to/llama-server"
    args: ["-m", "model.gguf", "--port", "8081"]
    auto_start: true
    auto_restart: true
```

## 插件开发

在 `plugins/` 目录下创建文件夹，包含 `plugin.json` 和 `index.js`：

```json
{
  "name": "my-plugin",
  "version": "1.0.0",
  "description": "My plugin",
  "permissions": ["store", "http"],
  "entry": "index.js"
}
```

```javascript
plugin.on("app.startup", function() {
  log.info("Plugin started");
});

plugin.handle("GET", "/hello", function(req) {
  return { status: 200, body: { message: "Hello!" } };
});
```

API 端点: `/api/ext/my-plugin/hello`

## Skills 开发

在 `skills/` 目录下创建 YAML 文件：

```yaml
name: "summarize"
description: "总结文本"
inputs:
  - name: text
    type: string
steps:
  - id: summarize
    action: llm.chat
    params:
      messages:
        - role: user
          content: "总结: {{.inputs.text}}"
```

## 项目结构

```
llmWebTools/
├── cmd/server/         # 程序入口
├── internal/
│   ├── config/         # 配置管理
│   ├── server/         # HTTP 服务器 + Settings API
│   ├── llm/            # LLM Provider 统一接口
│   ├── process/        # 外部进程管理
│   ├── ws/             # WebSocket Hub
│   ├── comfyui/        # ComfyUI 集成
│   ├── mcp/            # MCP 客户端
│   ├── skills/         # Skills 引擎
│   ├── plugin/         # JS 插件系统
│   ├── openclaw/       # OpenClaw 集成
│   ├── tray/           # 系统托盘 (Windows)
│   └── autostart/      # 开机自启 (Windows)
├── web/                # Vue 3 前端
├── configs/            # 配置文件
├── plugins/            # 用户插件目录
├── skills/             # Skills 定义
└── Taskfile.yml        # 构建任务
```

## 安全

- 首次启动需设置管理员用户名和密码，之后所有访问均需登录
- 密码使用 bcrypt 哈希存储，JWT 令牌鉴权（有效期 7 天）
- 同时支持 API Key / Bearer Token 进行 API 调用（兼容外部集成）
- `0.0.0.0` 绑定时自动启用 IP Rate Limiting
- WebSocket 首帧消息认证 (5s 超时)
- 可选 TLS 支持
- 插件按权限注入 API，敏感配置自动屏蔽
- `shell.exec` 默认禁用，需显式开启

## License

MIT
