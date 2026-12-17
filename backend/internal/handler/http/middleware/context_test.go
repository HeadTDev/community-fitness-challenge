package middleware_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/HeadTDev/fitchallenge/internal/handler/http/middleware"
	"github.com/HeadTDev/fitchallenge/internal/testutil/apitest"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

// SEC-10: only canonical UUIDs may flow from the client into logs and responses.
func TestRequestIDMiddleware(t *testing.T) {
	const valid = "3f2b8c1e-9d4a-4f6b-8e2a-1c5d7e9f0a3b"

	tests := []struct {
		name     string
		header   string
		wantEcho bool
	}{
		{name: "canonical UUID is propagated", header: valid, wantEcho: true},
		{name: "missing header", header: ""},
		{name: "arbitrary text", header: "hello"},
		{name: "oversized value", header: strings.Repeat("a", 4096)},
		{name: "log injection attempt", header: valid + "\nlevel=ERROR msg=forged"},
		{name: "urn form", header: "urn:uuid:" + valid},
		{name: "braced form", header: "{" + valid + "}"},
		{name: "bare hex form", header: strings.ReplaceAll(valid, "-", "")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := apitest.NewEngine()
			r.Use(middleware.RequestIDMiddleware())
			var seen string
			r.GET("/ping", func(c *gin.Context) {
				seen = c.GetString(middleware.RequestIDKey)
				c.Status(http.StatusOK)
			})

			headers := map[string]string{}
			if tt.header != "" {
				headers[middleware.RequestIDKey] = tt.header
			}
			w := apitest.Do(t, r, apitest.Request{Method: http.MethodGet, Path: "/ping", Headers: headers})

			got := w.Header().Get(middleware.RequestIDKey)
			assert.Equal(t, got, seen, "context and response header must match")
			if tt.wantEcho {
				assert.Equal(t, tt.header, got)
				return
			}
			assert.NotEqual(t, tt.header, got)
			_, err := uuid.Parse(got)
			assert.NoError(t, err)
			assert.Len(t, got, 36)
		})
	}
}
