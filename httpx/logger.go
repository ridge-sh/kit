package httpx

import (
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
)

// SkipFunc reports whether a request should not be logged.
type SkipFunc func(r *http.Request) bool

// SkipPaths skips requests whose path exactly matches one
// of provided paths, e.g. health endpoints.
func SkipPaths(paths ...string) SkipFunc {
	return func(r *http.Request) bool {
		return slices.Contains(paths, r.URL.Path)
	}
}

// OnlyPrefix skips every request whose path does not start
// with provided prefix, e.g. OnlyPrefix("/api/").
func OnlyPrefix(prefix string) SkipFunc {
	return func(r *http.Request) bool {
		return !strings.HasPrefix(r.URL.Path, prefix)
	}
}

// Logger adds a logger middleware to provided http
// Handler. A nil logger uses slog.Default. A request is not
// logged when any of the skip funcs returns true.
func Logger(l *slog.Logger, skip ...SkipFunc) func(http.Handler) http.Handler {
	if l == nil {
		l = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for _, s := range skip {
				if s(r) {
					next.ServeHTTP(w, r)
					return
				}
			}

			start := time.Now()
			next.ServeHTTP(w, r)
			l.LogAttrs(r.Context(), slog.LevelInfo, "http request",
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Duration("duration", time.Since(start)),
			)
		})
	}
}
