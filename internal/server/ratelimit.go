package server

import (
	"net"
	"net/http"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"llmWebTools/internal/config"
)

// ipLimiter 基于 IP 的令牌桶限流器
type ipLimiter struct {
	mu       sync.RWMutex
	limiters map[string]*rateLimiterEntry
	stopCh   chan struct{}
	stopOnce sync.Once
}

type rateLimiterEntry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

var limiterStore = &ipLimiter{
	limiters: make(map[string]*rateLimiterEntry),
	stopCh:   make(chan struct{}),
}

func init() {
	// 定期清理过期的限流器 (5 分钟未活跃), 可通过 stopCh 关闭
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				limiterStore.cleanup()
			case <-limiterStore.stopCh:
				return
			}
		}
	}()
}

// StopRateLimitCleaner 停止清理 goroutine (优雅关闭时调用, 幂等)
func StopRateLimitCleaner() {
	limiterStore.stopOnce.Do(func() {
		close(limiterStore.stopCh)
	})
}

func (il *ipLimiter) getLimiter(ip string, rps rate.Limit, burst int) *rate.Limiter {
	il.mu.Lock()
	defer il.mu.Unlock()

	entry, exists := il.limiters[ip]
	if !exists {
		l := rate.NewLimiter(rps, burst)
		il.limiters[ip] = &rateLimiterEntry{limiter: l, lastSeen: time.Now()}
		return l
	}
	entry.lastSeen = time.Now()
	return entry.limiter
}

func (il *ipLimiter) cleanup() {
	il.mu.Lock()
	defer il.mu.Unlock()
	threshold := time.Now().Add(-5 * time.Minute)
	for ip, entry := range il.limiters {
		if entry.lastSeen.Before(threshold) {
			delete(il.limiters, ip)
		}
	}
}

// RateLimitMiddleware 请求频率限制中间件
// 仅绑定外部地址时启用
func RateLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !config.IsExternalBind() {
			next.ServeHTTP(w, r)
			return
		}

		cfg := config.Get()
		ratePerMin := 60
		if cfg != nil && cfg.Server.RateLimit > 0 {
			ratePerMin = cfg.Server.RateLimit
		}

		ip := extractIP(r)
		rps := rate.Limit(float64(ratePerMin) / 60.0)
		burst := ratePerMin / 6 // 允许短期突发
		if burst < 5 {
			burst = 5
		}

		limiter := limiterStore.getLimiter(ip, rps, burst)
		if !limiter.Allow() {
			JSONTooManyRequests(w, "rate limit exceeded, try again later")
			return
		}

		next.ServeHTTP(w, r)
	})
}

func extractIP(r *http.Request) string {
	// 安全策略: 不信任客户端可伪造的 X-Forwarded-For / X-Real-IP 头
	// 仅使用 TCP 连接的 RemoteAddr (由 chi middleware.RealIP 在可信代理模式下填充)
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ip
}
