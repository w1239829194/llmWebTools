//go:build !windows

package autostart

// Enable 非 Windows 平台空实现
func Enable() error {
	return nil
}

// Disable 非 Windows 平台空实现
func Disable() error {
	return nil
}

// IsEnabled 非 Windows 平台始终返回 false
func IsEnabled() bool {
	return false
}
