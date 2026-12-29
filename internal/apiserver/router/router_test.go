package router

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/ForbiddenR/mo-system/internal/apiserver/response"
	"github.com/gin-gonic/gin"
)

type pingFunc func(context.Context) error

func (p pingFunc) Ping(ctx context.Context) error { return p(ctx) }

func TestRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var logs bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))
	calls := 0
	var dbErr error
	r := New(log, pingFunc(func(ctx context.Context) error {
		calls++
		if _, ok := ctx.Deadline(); !ok {
			t.Error("missing ping deadline")
		}
		return dbErr
	}), time.Second)
	r.GET("/panic", func(c *gin.Context) { panic("private-value") })
	ids := map[string]bool{}
	for _, tc := range []struct {
		method, path string
		status, code int
		state        string
	}{
		{"GET", "/healthz", 200, 0, "ok"},
		{"GET", "/readyz", 200, 0, "ready"},
		{"GET", "/readyz", 503, response.Unavailable, ""},
		{"GET", "/private-value", 404, response.NotFound, ""},
		{"POST", "/healthz", 405, response.MethodNotAllowed, ""},
		{"GET", "/panic", 500, response.InternalError, ""},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			logs.Reset()
			if tc.status == 503 {
				dbErr = errors.New("private-value")
			}
			before := calls
			w := httptest.NewRecorder()
			req := httptest.NewRequest(tc.method, tc.path+"?token=private-value", strings.NewReader("private-value"))
			req.Header.Set("Authorization", "Bearer private-value")
			req.Header.Set("X-Request-ID", "private-value")
			r.ServeHTTP(w, req)
			if w.Code != tc.status {
				t.Fatalf("status=%d want %d", w.Code, tc.status)
			}
			if (tc.path == "/readyz") != (calls == before+1) {
				t.Fatal("unexpected database check")
			}
			id := w.Header().Get("X-Request-ID")
			parsed, err := uuid.Parse(id)
			if err != nil || parsed[6]>>4 != 7 || parsed[8]>>6 != 2 {
				t.Fatalf("expected UUIDv7 request ID, got %q", id)
			}
			if ids[id] {
				t.Fatal("repeated request ID")
			}
			ids[id] = true
			var body response.Response[map[string]string]
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.RequestID != id || body.Code != tc.code || body.Message == "" || body.Data["status"] != tc.state {
				t.Fatalf("unexpected body %+v", body)
			}
			if tc.code != 0 && body.Data != nil {
				t.Fatal("expected null error data")
			}
			if strings.Contains(logs.String()+w.Body.String(), "private-value") {
				t.Fatal("private information exposed")
			}
			lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
			if tc.status == 500 && len(lines) != 2 {
				t.Fatal("missing panic or access log")
			}
			var access map[string]any
			if err := json.Unmarshal([]byte(lines[len(lines)-1]), &access); err != nil {
				t.Fatal(err)
			}
			if access["status"] != float64(tc.status) || access["request_id"] != id || access["method"] != tc.method || access["duration_us"] == nil || access["path"] == nil {
				t.Fatalf("bad access log %v", access)
			}
		})
	}
}

func TestReadinessTimeout(t *testing.T) {
	r := New(slog.New(slog.DiscardHandler), pingFunc(func(ctx context.Context) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
			t.Fatal("ping was not cancelled")
			return nil
		}
	}), time.Millisecond)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d", w.Code)
	}
}
