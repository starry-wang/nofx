package api

import (
	"github.com/gin-gonic/gin"
	"sync"
	"time"
)

// Single-user deployment: cap reset attempts per server, independent of proxy headers.
func resetLimit() gin.HandlerFunc {
	var mu sync.Mutex
	var attempts []time.Time
	return func(c *gin.Context) {
		mu.Lock()
		defer mu.Unlock()
		now := time.Now()
		for len(attempts) > 0 && now.Sub(attempts[0]) >= time.Minute {
			attempts = attempts[1:]
		}
		if len(attempts) >= 6 {
			c.Header("Retry-After", "60")
			c.AbortWithStatusJSON(429, gin.H{"error": "重置请求过多，请一分钟后重试"})
			return
		}
		attempts = append(attempts, now)
	}
}
