// Package dotenv loads environment variables from .env files.
package dotenv

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// Load reads KEY=VALUE pairs from provided files and sets
// them as environment variables. Already set variables are
// kept and missing files are ignored. Without paths it
// loads .env.
func Load(paths ...string) error {
	if len(paths) < 1 {
		paths = []string{".env"}
	}

	for _, path := range paths {
		if err := loadFile(path); err != nil {
			return err
		}
	}

	return nil
}

func loadFile(path string) error {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()

	s := bufio.NewScanner(f)
	for n := 1; s.Scan(); n++ {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return fmt.Errorf("%s:%d: missing '='", path, n)
		}

		key = strings.TrimSpace(key)
		value = unquote(strings.TrimSpace(value))

		_, exists := os.LookupEnv(key)
		if exists {
			continue
		}

		if err := os.Setenv(key, value); err != nil {
			return fmt.Errorf("%s:%d: %w", path, n, err)
		}
	}

	return s.Err()
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[0] == s[len(s)-1] {
		return s[1 : len(s)-1]
	}
	return s
}
