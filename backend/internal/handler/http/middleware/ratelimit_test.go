package middleware_test

import (
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/HeadTDev/fitchallenge/internal/handler/http/middleware"
	"github.com/HeadTDev/fitchallenge/internal/testutil/apitest"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// httptest requests come from 192.0.2.1, so that is the rate-limited client.
const testClientKey = "rl:192.0.2.1"

func newLimitedEngine(t *testing.T, limit int, window time.Duration) (*gin.Engine, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	r := apitest.NewEngine()
	r.Use(middleware.RateLimitMiddleware(client, limit, window))
	r.GET("/ping", func(c *gin.Context) { c.Status(http.StatusOK) })
	return r, mr
}

func ping(t *testing.T, r http.Handler, headers map[string]string) int {
	t.Helper()
	return apitest.Do(t, r, apitest.Request{Method: http.MethodGet, Path: "/ping", Headers: headers}).Code
}

func TestRateLimit_BlocksAfterLimit(t *testing.T) {
	r, _ := newLimitedEngine(t, 3, time.Minute)

	for i := 0; i < 3; i++ {
		require.Equal(t, http.StatusOK, ping(t, r, nil), "request %d", i+1)
	}
	w := apitest.Do(t, r, apitest.Request{Method: http.MethodGet, Path: "/ping"})
	assert.Equal(t, http.StatusTooManyRequests, w.Code)
	assert.Equal(t, "RATE_LIMIT_EXCEEDED", apitest.Decode(t, w, nil).Error.Code)
}

// SEC-03: X-Verifier-ID used to be part of the key, so rotating it reset the limit.
func TestRateLimit_VerifierHeaderDoesNotBypass(t *testing.T) {
	r, _ := newLimitedEngine(t, 3, time.Minute)
	for i := 0; i < 3; i++ {
		require.Equal(t, http.StatusOK, ping(t, r, nil))
	}

	for i := 0; i < 5; i++ {
		code := ping(t, r, map[string]string{"X-Verifier-ID": "rotated-" + strconv.Itoa(i)})
		assert.Equal(t, http.StatusTooManyRequests, code, "rotation %d", i)
	}
}

// SEC-03: rejected requests used to be recorded, so retrying after a 429 kept a client locked out.
func TestRateLimit_RejectedRequestsAreNotRecorded(t *testing.T) {
	r, mr := newLimitedEngine(t, 3, time.Minute)

	for i := 0; i < 10; i++ {
		ping(t, r, nil)
	}

	members, err := mr.ZMembers(testClientKey)
	require.NoError(t, err)
	assert.Len(t, members, 3)
}

func TestRateLimit_WindowSlides(t *testing.T) {
	r, _ := newLimitedEngine(t, 2, 100*time.Millisecond)
	require.Equal(t, http.StatusOK, ping(t, r, nil))
	require.Equal(t, http.StatusOK, ping(t, r, nil))
	require.Equal(t, http.StatusTooManyRequests, ping(t, r, nil))

	time.Sleep(150 * time.Millisecond)

	assert.Equal(t, http.StatusOK, ping(t, r, nil))
}

func TestRateLimit_FailsOpenWhenRedisIsDown(t *testing.T) {
	r, mr := newLimitedEngine(t, 1, time.Minute)
	mr.Close()

	for i := 0; i < 3; i++ {
		assert.Equal(t, http.StatusOK, ping(t, r, nil))
	}
}
