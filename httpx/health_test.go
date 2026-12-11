package httpx_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ridge-sh/kit/httpx"
)

type healthResponse struct {
	Status string            `json:"status"`
	Checks map[string]string `json:"checks"`
}

func okCheck(name string) httpx.Check {
	return httpx.Check{Name: name, Fn: func(context.Context) error { return nil }}
}

func failCheck(name string) httpx.Check {
	return httpx.Check{Name: name, Fn: func(context.Context) error { return errors.New("down") }}
}

func serveHealth(t *testing.T, h *httpx.Health, method, path string) (*httptest.ResponseRecorder, healthResponse) {
	t.Helper()
	mux := http.NewServeMux()
	h.Register(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(method, path, nil))

	var body healthResponse
	if rec.Code == http.StatusOK || rec.Code == http.StatusServiceUnavailable {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode body %q: %v", rec.Body.String(), err)
		}
	}
	return rec, body
}

func TestHealthLive(t *testing.T) {
	h := httpx.NewHealth(nil, time.Second, failCheck("db"))

	rec, body := serveHealth(t, h, http.MethodGet, "/livez")

	if rec.Code != http.StatusOK || body.Status != "ok" {
		t.Fatalf("unexpected response %d %q", rec.Code, rec.Body.String())
	}
	if body.Checks != nil {
		t.Fatalf("livez must not run checks, got %v", body.Checks)
	}
}

func TestHealthReadyNoChecks(t *testing.T) {
	rec, body := serveHealth(t, httpx.NewHealth(nil, time.Second), http.MethodGet, "/healthz")

	if rec.Code != http.StatusOK || body.Status != "ok" || len(body.Checks) != 0 {
		t.Fatalf("unexpected response %d %q", rec.Code, rec.Body.String())
	}
}

func TestHealthReadyOK(t *testing.T) {
	h := httpx.NewHealth(nil, time.Second, okCheck("db"), okCheck("cache"))

	rec, body := serveHealth(t, h, http.MethodGet, "/healthz")

	if rec.Code != http.StatusOK || body.Status != "ok" {
		t.Fatalf("unexpected response %d %q", rec.Code, rec.Body.String())
	}
	if body.Checks["db"] != "ok" || body.Checks["cache"] != "ok" {
		t.Fatalf("unexpected checks %v", body.Checks)
	}
}

func TestHealthReadyFail(t *testing.T) {
	var buf bytes.Buffer
	h := httpx.NewHealth(newJSONLogger(&buf), time.Second, okCheck("cache"), failCheck("db"))

	rec, body := serveHealth(t, h, http.MethodGet, "/healthz")

	if rec.Code != http.StatusServiceUnavailable || body.Status != "fail" {
		t.Fatalf("unexpected response %d %q", rec.Code, rec.Body.String())
	}
	if body.Checks["db"] != "fail" || body.Checks["cache"] != "ok" {
		t.Fatalf("unexpected checks %v", body.Checks)
	}
	m := decodeLog(t, &buf)
	if m["level"] != "WARN" || m["check"] != "db" || m["err"] != "down" {
		t.Fatalf("unexpected log: %v", m)
	}
}

func TestHealthReadyTimeout(t *testing.T) {
	slow := httpx.Check{Name: "slow", Fn: func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}}
	h := httpx.NewHealth(slog.New(slog.DiscardHandler), 50*time.Millisecond, slow)

	start := time.Now()
	rec, body := serveHealth(t, h, http.MethodGet, "/healthz")

	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("timeout not applied, took %v", elapsed)
	}
	if rec.Code != http.StatusServiceUnavailable || body.Checks["slow"] != "fail" {
		t.Fatalf("unexpected response %d %q", rec.Code, rec.Body.String())
	}
}

func TestHealthReadyRunsChecksInParallel(t *testing.T) {
	started := make(chan struct{}, 2)
	wait := func(ctx context.Context) error {
		started <- struct{}{}
		for len(started) < 2 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Millisecond):
			}
		}
		return nil
	}
	h := httpx.NewHealth(nil, time.Second,
		httpx.Check{Name: "a", Fn: wait},
		httpx.Check{Name: "b", Fn: wait},
	)

	rec, _ := serveHealth(t, h, http.MethodGet, "/healthz")

	if rec.Code != http.StatusOK {
		t.Fatalf("checks did not run in parallel: %d %q", rec.Code, rec.Body.String())
	}
}

func TestHealthHeaders(t *testing.T) {
	for _, path := range []string{"/livez", "/healthz"} {
		rec, _ := serveHealth(t, httpx.NewHealth(nil, time.Second), http.MethodGet, path)

		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Errorf("%s: got content type %q", path, ct)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Errorf("%s: got cache control %q", path, cc)
		}
	}
}

func TestHealthOnlyGet(t *testing.T) {
	for _, path := range []string{"/livez", "/healthz"} {
		rec, _ := serveHealth(t, httpx.NewHealth(nil, time.Second), http.MethodPost, path)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: expected 405, got %d", path, rec.Code)
		}
	}
}

func TestHealthNilLogger(t *testing.T) {
	h := httpx.NewHealth(nil, time.Second, failCheck("db"))

	rec, _ := serveHealth(t, h, http.MethodGet, "/healthz")

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", rec.Code)
	}
}
