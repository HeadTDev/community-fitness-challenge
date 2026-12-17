package app_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/HeadTDev/fitchallenge/internal/app"
	"github.com/HeadTDev/fitchallenge/internal/testutil/apitest"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// globalLimit mirrors middleware.GlobalRateLimit.
const globalLimit = 60

func newEngine(t *testing.T, trustedProxies []string) *gin.Engine {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	apitest.NewEngine() // sets gin test mode
	r, err := app.NewEngine(trustedProxies, client)
	require.NoError(t, err)
	r.GET("/ping", func(c *gin.Context) { c.Status(http.StatusOK) })
	return r
}

func get(t *testing.T, r http.Handler, remoteAddr string, headers map[string]string) int {
	t.Helper()
	return apitest.Do(t, r, apitest.Request{
		Method: http.MethodGet, Path: "/ping", RemoteAddr: remoteAddr, Headers: headers,
	}).Code
}

// SEC-03: with no trusted proxy, X-Forwarded-For must not mint a fresh rate-limit bucket.
func TestEngine_SpoofedForwardedForDoesNotBypassLimit(t *testing.T) {
	r := newEngine(t, nil)
	const client = "203.0.113.7:5000"
	for i := 0; i < globalLimit; i++ {
		require.Equal(t, http.StatusOK, get(t, r, client, nil), "request %d", i+1)
	}

	for i := 0; i < 10; i++ {
		spoofed := map[string]string{
			"X-Forwarded-For": fmt.Sprintf("1.2.3.%d", i),
			"X-Real-IP":       fmt.Sprintf("5.6.7.%d", i),
		}
		assert.Equal(t, http.StatusTooManyRequests, get(t, r, client, spoofed), "spoof %d", i)
	}
}

// Behind the trusted proxy the limit applies per real client, and a client-supplied
// X-Forwarded-For prefix (nginx appends the real address) cannot change the identity.
func TestEngine_TrustedProxyIdentifiesRealClient(t *testing.T) {
	const proxy = "172.28.10.10:40000"
	r := newEngine(t, []string{"172.28.10.10"})
	viaProxy := func(xff string) int {
		return get(t, r, proxy, map[string]string{"X-Forwarded-For": xff})
	}

	for i := 0; i < globalLimit; i++ {
		require.Equal(t, http.StatusOK, viaProxy("198.51.100.1"), "request %d", i+1)
	}
	assert.Equal(t, http.StatusTooManyRequests, viaProxy("198.51.100.1"))
	assert.Equal(t, http.StatusTooManyRequests, viaProxy("9.9.9.9, 198.51.100.1"), "spoofed prefix")
	assert.Equal(t, http.StatusOK, viaProxy("198.51.100.2"), "other client behind the proxy")
}

func TestNewEngine_RejectsInvalidTrustedProxy(t *testing.T) {
	_, err := app.NewEngine([]string{"not-an-ip"}, redis.NewClient(&redis.Options{}))
	assert.Error(t, err)
}

// panickingStore's nil embedded interface makes every Redis script call panic.
type panickingStore struct{ redis.Scripter }

// Recovery must wrap the whole chain, rate limiter included.
func TestEngine_RecoversPanicsInMiddleware(t *testing.T) {
	apitest.NewEngine() // sets gin test mode
	r, err := app.NewEngine(nil, panickingStore{})
	require.NoError(t, err)
	r.GET("/ping", func(c *gin.Context) { c.Status(http.StatusOK) })

	assert.Equal(t, http.StatusInternalServerError, get(t, r, "", nil))
}
