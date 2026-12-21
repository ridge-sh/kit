package httpx

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

// Check is a named readiness check. Fn returns an error
// when the dependency is not usable.
type Check struct {
	Name string
	Fn   func(ctx context.Context) error
}

// Health serves liveness and readiness endpoints.
type Health struct {
	checks  []Check
	timeout time.Duration
	logger  *slog.Logger
}

// NewHealth creates health endpoints for provided checks.
// The timeout applies to all checks together. A nil
// logger uses slog.Default.
func NewHealth(logger *slog.Logger, timeout time.Duration, checks ...Check) *Health {
	if logger == nil {
		logger = slog.Default()
	}
	return &Health{checks: checks, timeout: timeout, logger: logger}
}

// Register adds GET /healthz and GET /readyz to provided mux.
// /healthz is liveness and always returns 200 without
// running checks. /readyz is readiness, it runs all checks
// in parallel and returns 503 when any of them fails.
func (h *Health) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /healthz", h.live)
	mux.HandleFunc("GET /readyz", h.ready)
}

func (h *Health) live(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Health) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), h.timeout)
	defer cancel()

	var (
		mu      sync.Mutex
		wg      sync.WaitGroup
		results = make(map[string]string, len(h.checks))
		failed  bool
	)

	for _, c := range h.checks {
		wg.Add(1)
		go func(c Check) {
			defer wg.Done()
			err := c.Fn(ctx)

			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failed = true
				results[c.Name] = "fail"
				h.logger.Warn("health check failed", "check", c.Name, "err", err)
				return
			}
			results[c.Name] = "ok"
		}(c)
	}
	wg.Wait()

	status, code := "ok", http.StatusOK
	if failed {
		status, code = "fail", http.StatusServiceUnavailable
	}
	writeJSON(w, code, map[string]any{"status": status, "checks": results})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
