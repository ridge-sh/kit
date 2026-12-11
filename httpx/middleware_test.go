package httpx_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ridge-sh/kit/httpx"
)

func newJSONLogger(buf *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

func decodeLog(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		t.Fatalf("decode log %q: %v", buf.String(), err)
	}
	return m
}

func TestLogger(t *testing.T) {
	var buf bytes.Buffer
	h := httpx.Logger(newJSONLogger(&buf))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("hello"))
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/users", nil))

	if rec.Body.String() != "hello" {
		t.Fatalf("unexpected body %q", rec.Body.String())
	}
	m := decodeLog(t, &buf)
	if m["level"] != "INFO" || m["method"] != "POST" || m["path"] != "/api/users" {
		t.Fatalf("unexpected log: %v", m)
	}
	if _, ok := m["duration"]; !ok {
		t.Fatalf("missing duration: %v", m)
	}
}

func TestRecover(t *testing.T) {
	var buf bytes.Buffer
	h := httpx.Recover(newJSONLogger(&buf))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	m := decodeLog(t, &buf)
	if m["panic"] != "boom" || m["level"] != "ERROR" || m["path"] != "/x" {
		t.Fatalf("unexpected log: %v", m)
	}
	if s, _ := m["stack"].(string); !strings.Contains(s, "goroutine") {
		t.Fatalf("expected stack trace, got %q", s)
	}
}

func TestRecoverNoPanic(t *testing.T) {
	var buf bytes.Buffer
	h := httpx.Recover(newJSONLogger(&buf))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte("ok"))
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusCreated || rec.Body.String() != "ok" {
		t.Fatalf("unexpected response %d %q", rec.Code, rec.Body.String())
	}
	if buf.Len() != 0 {
		t.Fatalf("expected no log, got %q", buf.String())
	}
}

func TestRecoverRepanicsAbortHandler(t *testing.T) {
	h := httpx.Recover(slog.New(slog.DiscardHandler))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic(http.ErrAbortHandler)
	}))
	defer func() {
		if v := recover(); v != http.ErrAbortHandler {
			t.Fatalf("expected ErrAbortHandler re-panic, got %v", v)
		}
	}()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
}

func TestChain(t *testing.T) {
	var buf bytes.Buffer
	var h http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { panic("boom") })
	h = httpx.Recover(slog.New(slog.DiscardHandler))(h)
	h = httpx.Logger(newJSONLogger(&buf))(h)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	m := decodeLog(t, &buf)
	if m["path"] != "/x" {
		t.Fatalf("unexpected log: %v", m)
	}
}
