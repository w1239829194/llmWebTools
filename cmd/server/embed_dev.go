//go:build !production

package main

import (
	"io/fs"
	"os"
)

func getFrontendFS() (fs.FS, error) {
	// 开发模式: 尝试从 web/dist 目录读取
	// 如果不存在, 前端由 Vite dev server 提供
	distPath := "web/dist"
	if _, err := os.Stat(distPath); err != nil {
		return nil, err
	}
	return os.DirFS(distPath), nil
}

func init() {
	// 开发模式: 从文件系统加载图标
	if data, err := os.ReadFile("assets/icon.ico"); err == nil {
		trayIcon = data
	}
}
