//go:build !windows

package process

import (
	"os/exec"
	"syscall"
	"time"
)

// setProcAttr 设置 Unix 平台进程属性 (创建进程组)
func setProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}
}

// killProcess 终止进程 (Unix: 进程组 SIGTERM -> 超时后 SIGKILL)
func killProcess(cmd *exec.Cmd, timeout time.Duration) error {
	if cmd.Process == nil {
		return nil
	}

	pgid := cmd.Process.Pid

	// 先发 SIGTERM 给整个进程组
	if err := syscall.Kill(-pgid, syscall.SIGTERM); err != nil {
		// 进程组可能不存在, 尝试直接 kill
		return cmd.Process.Kill()
	}

	// 等待进程退出
	done := make(chan struct{})
	go func() {
		cmd.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-time.After(timeout):
		// 超时, 强制 SIGKILL
		syscall.Kill(-pgid, syscall.SIGKILL)
		return nil
	}
}
