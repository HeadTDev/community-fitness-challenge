package middleware

import (
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/HeadTDev/fitchallenge/internal/domain"
	"github.com/HeadTDev/fitchallenge/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// slidingWindow trims the window and, only when the client is under the limit, records the
// request — atomically, so concurrent requests can't overshoot and rejected requests don't
// extend a client's lockout. Times are Unix microseconds (exact in Lua's float64 numbers).
var slidingWindow = redis.NewScript(`
local key = KEYS[1]
local now = tonumber(ARGV[1])
local window = tonumber(ARGV[2])
local limit = tonumber(ARGV[3])

redis.call('ZREMRANGEBYSCORE', key, '-inf', now - window)
if redis.call('ZCARD', key) >= limit then
	return 0
end
redis.call('ZADD', key, now, ARGV[4])
redis.call('PEXPIRE', key, math.ceil(window / 1000))
return 1
`)

// RateLimitMiddleware is a Redis sliding-window limiter keyed by client IP. The client IP comes
// from gin's ClientIP, which honours forwarding headers only from the engine's trusted proxies.
func RateLimitMiddleware(store redis.Scripter, limit int, window time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		key := fmt.Sprintf(domain.RedisKeyRateLimit, c.ClientIP())

		allowed, err := slidingWindow.Run(ctx, store, []string{key},
			time.Now().UnixMicro(), window.Microseconds(), limit, uuid.NewString()).Int()
		if err != nil {
			// Fail open: a Redis outage must not take the API down.
			slog.WarnContext(ctx, "rate limiter unavailable, allowing request", "error", err)
			c.Next()
			return
		}

		if allowed == 0 {
			response.Error(c, http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "Too many requests. Please try again later.")
			return
		}

		c.Next()
	}
}

// GlobalRateLimit applies the standard per-IP limit of 60 requests per minute.
func GlobalRateLimit(store redis.Scripter) gin.HandlerFunc {
	return RateLimitMiddleware(store, 60, time.Minute)
}
