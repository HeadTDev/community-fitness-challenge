package http_test

import (
	"net/http"
	"testing"

	handler "github.com/HeadTDev/fitchallenge/internal/handler/http"
	"github.com/HeadTDev/fitchallenge/internal/handler/http/middleware"
	"github.com/HeadTDev/fitchallenge/internal/testutil/apitest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHealthz(t *testing.T) {
	r := apitest.NewEngine()
	r.Use(middleware.RequestIDMiddleware())
	r.GET("/healthz", handler.NewHealthHandler(nil, nil).Healthz)

	w := apitest.Do(t, r, apitest.Request{Method: http.MethodGet, Path: "/healthz"})

	require.Equal(t, http.StatusOK, w.Code)
	var data struct {
		Status string `json:"status"`
	}
	env := apitest.Decode(t, w, &data)
	assert.True(t, env.Success)
	assert.Equal(t, "ok", data.Status)
	assert.NotEmpty(t, env.Meta.RequestID)
	assert.Equal(t, env.Meta.RequestID, w.Header().Get("X-Request-ID"))
}
