//go:build windows

package process

import (
	"fmt"
	"os/exec"
	"syscall"
	"time"
)

// setProcAttr 设置 Windows 平台进程属性
func setProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP,
	}
}

// killProcess 终止进程 (Windows: taskkill /T /F)
func killProcess(cmd *exec.Cmd, timeout time.Duration) error {
	if cmd.Process == nil {
		return nil
	}

	pid := cmd.Process.Pid

	// 使用 taskkill 终止整个进程树
	killCmd := exec.Command("taskkill", "/T", "/F", "/PID", fmt.Sprintf("%d", pid))
	if err := killCmd.Run(); err != nil {
		// 如果 taskkill 失败, 直接 kill
		return cmd.Process.Kill()
	}

	return nil
}
