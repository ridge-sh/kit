// Package logx builds slog loggers from text settings.
package logx

import (
	"fmt"
	"io"
	"log/slog"
	"strings"
)

// New returns a logger writing to w. level is a slog level
// such as debug, info, warn or error, format is text or
// json. Empty values mean info and text. Unknown values are
// an error, so a typo in config fails at startup.
func New(w io.Writer, level, format string) (*slog.Logger, error) {
	var l slog.Level
	if level != "" {
		if err := l.UnmarshalText([]byte(level)); err != nil {
			return nil, fmt.Errorf("logx: invalid level %q", level)
		}
	}
	opts := &slog.HandlerOptions{Level: l}

	switch strings.ToLower(format) {
	case "", "text":
		return slog.New(slog.NewTextHandler(w, opts)), nil
	case "json":
		return slog.New(slog.NewJSONHandler(w, opts)), nil
	default:
		return nil, fmt.Errorf("logx: invalid format %q, expected text or json", format)
	}
}
