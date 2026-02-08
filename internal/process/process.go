package process

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"go.uber.org/zap"
)

// ProcessConfig 进程配置
type ProcessConfig struct {
	Enabled             bool
	Executable          string
	Args                []string
	WorkDir             string
	Env                 map[string]string
	AutoStart           bool
	AutoRestart         bool
	HealthCheckURL      string
	HealthCheckInterval int // seconds
	StopTimeout         int // seconds
}

// StatusNotifyFunc 状态通知回调
type StatusNotifyFunc func(name string, status string, errMsg string)

// ManagedProcess 受管进程
type ManagedProcess struct {
	name      string
	config    ProcessConfig
	cmd       *exec.Cmd
	status    string // stopped, starting, running, stopping, error
	startedAt *time.Time
	lastError string
	logBuffer *RingBuffer
	logger    *zap.Logger
	notify    StatusNotifyFunc
	mu        sync.Mutex
	stopCh    chan struct{}

	restartCount int
}

// NewManagedProcess 创建受管进程
func NewManagedProcess(name string, cfg ProcessConfig, logger *zap.Logger, notify StatusNotifyFunc) *ManagedProcess {
	return &ManagedProcess{
		name:      name,
		config:    cfg,
		status:    "stopped",
		logBuffer: NewRingBuffer(1000),
		logger:    logger.With(zap.String("process", name)),
		notify:    notify,
	}
}

// Start 启动进程
func (p *ManagedProcess) Start() error {
	p.mu.Lock()

	if p.status == "running" || p.status == "starting" {
		p.mu.Unlock()
		return fmt.Errorf("process '%s' is already %s", p.name, p.status)
	}

	if p.config.Executable == "" {
		p.mu.Unlock()
		return fmt.Errorf("process '%s' has no executable configured", p.name)
	}

	p.setStatus("starting")
	p.restartCount = 0
	p.mu.Unlock()

	return p.doStart()
}

func (p *ManagedProcess) doStart() error {
	p.mu.Lock()

	workDir := p.config.WorkDir
	if workDir == "" {
		workDir = filepath.Dir(p.config.Executable)
	}

	p.cmd = exec.Command(p.config.Executable, p.config.Args...)
	p.cmd.Dir = workDir

	// 设置环境变量: 先继承父进程全部环境变量, 再追加自定义变量
	p.cmd.Env = os.Environ()
	for k, v := range p.config.Env {
		p.cmd.Env = append(p.cmd.Env, fmt.Sprintf("%s=%s", k, v))
	}

	// 平台特定进程组设置
	setProcAttr(p.cmd)

	// 捕获 stdout/stderr
	stdout, _ := p.cmd.StdoutPipe()
	stderr, _ := p.cmd.StderrPipe()

	if err := p.cmd.Start(); err != nil {
		p.setStatus("error")
		p.lastError = err.Error()
		p.mu.Unlock()
		return fmt.Errorf("start process '%s': %w", p.name, err)
	}

	now := time.Now()
	p.startedAt = &now
	p.stopCh = make(chan struct{})
	stopCh := p.stopCh

	p.logger.Info("process started", zap.Int("pid", p.cmd.Process.Pid))
	p.mu.Unlock()

	// 捕获输出
	go p.captureOutput(stdout)
	go p.captureOutput(stderr)

	// 健康检查
	go p.healthCheck(stopCh)

	// 等待进程退出
	go p.waitForExit(stopCh)

	return nil
}

// Stop 停止进程
func (p *ManagedProcess) Stop() error {
	p.mu.Lock()
	if p.status != "running" && p.status != "starting" {
		p.mu.Unlock()
		return nil // 已经停止了
	}

	p.setStatus("stopping")

	if p.stopCh != nil {
		close(p.stopCh)
		p.stopCh = nil
	}

	cmd := p.cmd
	timeout := p.config.StopTimeout
	if timeout == 0 {
		timeout = 10
	}
	p.mu.Unlock()

	if cmd != nil && cmd.Process != nil {
		// 平台特定进程终止
		if err := killProcess(cmd, time.Duration(timeout)*time.Second); err != nil {
			p.logger.Warn("force killed process", zap.Error(err))
		}
	}

	p.mu.Lock()
	p.setStatus("stopped")
	p.cmd = nil
	p.mu.Unlock()

	p.logger.Info("process stopped")
	return nil
}

// Restart 重启进程
func (p *ManagedProcess) Restart() error {
	if err := p.Stop(); err != nil {
		return err
	}
	time.Sleep(500 * time.Millisecond)
	return p.Start()
}

// Status 获取进程状态
func (p *ManagedProcess) Status() ProcessStatus {
	p.mu.Lock()
	defer p.mu.Unlock()

	ps := ProcessStatus{
		Name:    p.name,
		Status:  p.status,
		Error:   p.lastError,
		Enabled: p.config.Enabled,
	}

	if p.cmd != nil && p.cmd.Process != nil {
		ps.PID = p.cmd.Process.Pid
	}
	if p.startedAt != nil && (p.status == "running" || p.status == "starting") {
		ps.StartedAt = p.startedAt
		ps.Uptime = time.Since(*p.startedAt).Round(time.Second).String()
	}

	return ps
}

// IsRunning 是否正在运行
func (p *ManagedProcess) IsRunning() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status == "running" || p.status == "starting"
}

// GetLogs 获取最近日志
func (p *ManagedProcess) GetLogs(lines int) []string {
	return p.logBuffer.Lines(lines)
}

func (p *ManagedProcess) setStatus(status string) {
	p.status = status
	if p.notify != nil {
		go p.notify(p.name, status, p.lastError)
	}
}

func (p *ManagedProcess) captureOutput(r io.ReadCloser) {
	buf := make([]byte, 4096)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			line := string(buf[:n])
			p.logBuffer.Write(line)
		}
		if err != nil {
			return
		}
	}
}

func (p *ManagedProcess) healthCheck(stopCh chan struct{}) {
	if p.config.HealthCheckURL == "" {
		// 没有配置健康检查, 直接标记为 running
		p.mu.Lock()
		if p.status == "starting" {
			p.setStatus("running")
		}
		p.mu.Unlock()
		return
	}

	interval := time.Duration(p.config.HealthCheckInterval) * time.Second
	if interval == 0 {
		interval = 3 * time.Second
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	timeout := 60 * time.Second // 最长等待 60 秒
	deadline := time.After(timeout)

	client := &http.Client{Timeout: 5 * time.Second}

	for {
		select {
		case <-stopCh:
			return
		case <-deadline:
			p.mu.Lock()
			if p.status == "starting" {
				p.lastError = "health check timeout"
				p.setStatus("error")
			}
			p.mu.Unlock()
			return
		case <-ticker.C:
			resp, err := client.Get(p.config.HealthCheckURL)
			if err == nil {
				resp.Body.Close()
				if resp.StatusCode < 500 {
					p.mu.Lock()
					if p.status == "starting" {
						p.setStatus("running")
						p.logger.Info("process healthy")
					}
					p.mu.Unlock()
					return
				}
			}
		}
	}
}

func (p *ManagedProcess) waitForExit(stopCh chan struct{}) {
	p.mu.Lock()
	cmd := p.cmd
	p.mu.Unlock()

	if cmd == nil {
		return
	}

	err := cmd.Wait()

	p.mu.Lock()
	wasRunning := p.status == "running" || p.status == "starting"
	if p.status == "stopping" {
		// 主动停止, 不需要重启
		p.mu.Unlock()
		return
	}

	if err != nil {
		p.lastError = err.Error()
		p.logger.Warn("process exited with error", zap.Error(err))
	} else {
		p.logger.Info("process exited normally")
	}

	p.setStatus("stopped")
	p.cmd = nil

	shouldRestart := wasRunning && p.config.AutoRestart && p.restartCount < 3
	p.mu.Unlock()

	// 自动重启 (指数退避)
	if shouldRestart {
		p.mu.Lock()
		p.restartCount++
		count := p.restartCount
		p.mu.Unlock()

		delay := time.Duration(1<<uint(count)) * time.Second // 2s, 4s, 8s
		p.logger.Info("auto-restarting process",
			zap.Int("attempt", count),
			zap.Duration("delay", delay),
		)

		select {
		case <-stopCh:
			return
		case <-time.After(delay):
			p.mu.Lock()
			p.setStatus("starting")
			p.mu.Unlock()
			p.doStart()
		}
	}
}

// RingBuffer 环形缓冲区
type RingBuffer struct {
	mu    sync.Mutex
	lines []string
	pos   int
	full  bool
	cap   int
}

// NewRingBuffer 创建环形缓冲区
func NewRingBuffer(capacity int) *RingBuffer {
	return &RingBuffer{
		lines: make([]string, capacity),
		cap:   capacity,
	}
}

// Write 写入一行
func (rb *RingBuffer) Write(line string) {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	rb.lines[rb.pos] = line
	rb.pos = (rb.pos + 1) % rb.cap
	if rb.pos == 0 {
		rb.full = true
	}
}

// Lines 获取最近 n 行
func (rb *RingBuffer) Lines(n int) []string {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	total := rb.pos
	if rb.full {
		total = rb.cap
	}

	if n <= 0 || n > total {
		n = total
	}

	result := make([]string, 0, n)

	if rb.full {
		start := (rb.pos - n + rb.cap) % rb.cap
		for i := 0; i < n; i++ {
			idx := (start + i) % rb.cap
			result = append(result, rb.lines[idx])
		}
	} else {
		start := rb.pos - n
		if start < 0 {
			start = 0
		}
		for i := start; i < rb.pos; i++ {
			result = append(result, rb.lines[i])
		}
	}

	return result
}
