//go:build !windows

package tray

// Run 非 Windows 平台空实现
func Run(icon []byte, quitFn func()) {
	// 非 Windows 平台不启用系统托盘
	// 程序以前台模式运行
}

// Quit 非 Windows 平台空实现
func Quit() {
	// no-op
}
