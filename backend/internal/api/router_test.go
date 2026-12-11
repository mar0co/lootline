package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type healthResponse struct {
	Status string            `json:"status"`
	Checks map[string]string `json:"checks"`
}

func fakeService(t *testing.T, status int, delay time.Duration) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(delay)
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newTestServer(dbErr error, content, deals *httptest.Server) *Server {
	return &Server{
		log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		pingDB:  func(context.Context) error { return dbErr },
		content: NewUpstream("content", content.URL, 100*time.Millisecond),
		deals:   NewUpstream("deals", deals.URL, 100*time.Millisecond),
	}
}

func getHealth(t *testing.T, s *Server) (int, healthResponse) {
	t.Helper()
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	var body healthResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("bad json %q: %v", rec.Body.String(), err)
	}
	return rec.Code, body
}

func TestHealthAllUp(t *testing.T) {
	s := newTestServer(nil, fakeService(t, 200, 0), fakeService(t, 200, 0))
	code, body := getHealth(t, s)
	if code != 200 || body.Status != "ok" {
		t.Fatalf("got %d %+v", code, body)
	}
}

func TestHealthDegradedWhenAServiceIsDownOrSlow(t *testing.T) {
	// deals answers 500, content is slower than the 100ms upstream timeout.
	s := newTestServer(nil, fakeService(t, 200, 300*time.Millisecond), fakeService(t, 500, 0))
	start := time.Now()
	code, body := getHealth(t, s)

	if code != 200 || body.Status != "degraded" {
		t.Fatalf("got %d %+v, want 200 degraded", code, body)
	}
	if body.Checks["content"] != "down" || body.Checks["deals"] != "down" {
		t.Fatalf("checks = %+v", body.Checks)
	}
	if elapsed := time.Since(start); elapsed > 250*time.Millisecond {
		t.Fatalf("health took %v: a slow service must not hold up the response", elapsed)
	}
}

func TestHealthDownWithoutDatabase(t *testing.T) {
	s := newTestServer(errors.New("no db"), fakeService(t, 200, 0), fakeService(t, 200, 0))
	code, body := getHealth(t, s)
	if code != 503 || body.Status != "down" {
		t.Fatalf("got %d %+v, want 503 down", code, body)
	}
}

func TestUnknownAPIPathIsJSON404(t *testing.T) {
	s := newTestServer(nil, fakeService(t, 200, 0), fakeService(t, 200, 0))
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/nope", nil))
	if rec.Code != 404 || rec.Header().Get("Content-Type") == "" {
		t.Fatalf("got %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
}
