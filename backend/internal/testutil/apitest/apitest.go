// Package apitest holds helpers for httptest-based handler and middleware tests.
package apitest

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/HeadTDev/fitchallenge/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// NewEngine returns a bare gin engine in test mode.
func NewEngine() *gin.Engine {
	gin.SetMode(gin.TestMode)
	return gin.New()
}

// Request describes a test HTTP request.
type Request struct {
	Method     string
	Path       string
	Body       any // JSON-encoded when non-nil
	Headers    map[string]string
	RemoteAddr string // defaults to httptest's 192.0.2.1:1234
}

// Do serves req on h and returns the recorded response.
func Do(t testing.TB, h http.Handler, req Request) *httptest.ResponseRecorder {
	t.Helper()

	var body io.Reader
	if req.Body != nil {
		raw, err := json.Marshal(req.Body)
		if err != nil {
			t.Fatalf("marshal request body: %v", err)
		}
		body = bytes.NewReader(raw)
	}

	r := httptest.NewRequest(req.Method, req.Path, body)
	if req.Body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	for k, v := range req.Headers {
		r.Header.Set(k, v)
	}
	if req.RemoteAddr != "" {
		r.RemoteAddr = req.RemoteAddr
	}

	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// Envelope mirrors response.JSONResponse, keeping Data raw for per-test decoding.
type Envelope struct {
	Success bool               `json:"success"`
	Data    json.RawMessage    `json:"data"`
	Error   *response.APIError `json:"error"`
	Meta    response.Meta      `json:"meta"`
}

// Decode parses the standard response envelope and, when dst is non-nil, its data into dst.
func Decode(t testing.TB, w *httptest.ResponseRecorder, dst any) Envelope {
	t.Helper()

	var env Envelope
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode response envelope: %v (body: %s)", err, w.Body.String())
	}
	if dst != nil {
		if err := json.Unmarshal(env.Data, dst); err != nil {
			t.Fatalf("decode response data: %v (data: %s)", err, env.Data)
		}
	}
	return env
}
