//go:build production

package main

import (
	"embed"
	"io/fs"
	"os"
)

//go:embed all:web_dist
var embeddedFrontend embed.FS

func getFrontendFS() (fs.FS, error) {
	return fs.Sub(embeddedFrontend, "web_dist")
}

func init() {
	// 生产模式: 尝试从嵌入资源或文件系统加载图标
	if data, err := os.ReadFile("assets/icon.ico"); err == nil {
		trayIcon = data
	}
}

// 确保 os 包被导入
var _ = os.Getenv
