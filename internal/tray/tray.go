//go:build windows

package tray

import (
	"fmt"

	"github.com/energye/systray"
	"github.com/pkg/browser"

	"llmWebTools/internal/autostart"
	"llmWebTools/internal/config"
)

var (
	onQuit   func()
	iconData []byte
)

// Run 启动系统托盘 (阻塞, 在单独的 goroutine 中调用)
func Run(icon []byte, quitFn func()) {
	iconData = icon
	onQuit = quitFn
	systray.Run(onReady, onExit)
}

// Quit 退出系统托盘
func Quit() {
	systray.Quit()
}

func onReady() {
	if iconData != nil {
		systray.SetIcon(iconData)
	}

	addr := config.ListenAddr()
	systray.SetTitle("LLM Web Tools")
	systray.SetTooltip(fmt.Sprintf("LLM Web Tools - Running on %s", addr))

	// 菜单项
	mOpen := systray.AddMenuItem("打开 Web 界面", "在浏览器中打开")
	systray.AddSeparator()
	mAutoStart := systray.AddMenuItemCheckbox("开机自启", "设置开机自动启动", autostart.IsEnabled())
	systray.AddSeparator()
	mQuit := systray.AddMenuItem("退出", "退出程序")

	// 左键单击: 显示菜单
	systray.SetOnClick(func(menu systray.IMenu) {
		menu.ShowMenu()
	})

	// 左键双击: 打开浏览器
	systray.SetOnDClick(func(menu systray.IMenu) {
		openBrowser()
	})

	// 右键单击: 显示菜单
	systray.SetOnRClick(func(menu systray.IMenu) {
		menu.ShowMenu()
	})

	// 菜单项 Click 回调
	mOpen.Click(func() {
		openBrowser()
	})

	mAutoStart.Click(func() {
		if mAutoStart.Checked() {
			mAutoStart.Uncheck()
			_ = autostart.Disable()
		} else {
			mAutoStart.Check()
			_ = autostart.Enable()
		}
	})

	mQuit.Click(func() {
		if onQuit != nil {
			onQuit()
		}
		systray.Quit()
	})
}

func onExit() {
	// 清理工作
}

func openBrowser() {
	cfg := config.Get()
	host := cfg.Server.Host
	if host == "0.0.0.0" || host == "" {
		host = "localhost"
	}
	url := fmt.Sprintf("http://%s:%d", host, cfg.Server.Port)
	_ = browser.OpenURL(url)
}
