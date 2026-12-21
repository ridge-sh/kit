package logx_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/ridge-sh/kit/logx"
)

func TestNewFormat(t *testing.T) {
	tests := []struct {
		format string
		json   bool
	}{
		{"", false},
		{"text", false},
		{"TEXT", false},
		{"json", true},
		{"JSON", true},
	}
	for _, tt := range tests {
		t.Run(tt.format, func(t *testing.T) {
			var buf bytes.Buffer
			l, err := logx.New(&buf, "", tt.format)
			if err != nil {
				t.Fatal(err)
			}
			l.Info("hello", "user", "jane")

			var m map[string]any
			isJSON := json.Unmarshal(buf.Bytes(), &m) == nil
			if isJSON != tt.json {
				t.Fatalf("json=%v, want %v: %q", isJSON, tt.json, buf.String())
			}
			if !strings.Contains(buf.String(), "hello") || !strings.Contains(buf.String(), "jane") {
				t.Fatalf("missing message or attr: %q", buf.String())
			}
		})
	}
}

func TestNewLevel(t *testing.T) {
	tests := []struct {
		level string
		want  slog.Level
	}{
		{"", slog.LevelInfo},
		{"debug", slog.LevelDebug},
		{"INFO", slog.LevelInfo},
		{"warn", slog.LevelWarn},
		{"error", slog.LevelError},
		{"info+2", slog.LevelInfo + 2},
	}
	for _, tt := range tests {
		t.Run(tt.level, func(t *testing.T) {
			l, err := logx.New(&bytes.Buffer{}, tt.level, "")
			if err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			if !l.Enabled(ctx, tt.want) {
				t.Fatalf("level %v should be enabled", tt.want)
			}
			if l.Enabled(ctx, tt.want-1) {
				t.Fatalf("level %v should be disabled", tt.want-1)
			}
		})
	}
}

func TestNewInvalid(t *testing.T) {
	for name, args := range map[string][2]string{
		"level":  {"verbose", "text"},
		"format": {"info", "yaml"},
	} {
		t.Run(name, func(t *testing.T) {
			l, err := logx.New(&bytes.Buffer{}, args[0], args[1])
			if err == nil || l != nil {
				t.Fatalf("got %v, %v, want nil and error", l, err)
			}
		})
	}
}
