package dotenv_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ridge-sh/kit/dotenv"
)

func writeEnv(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write env file: %v", err)
	}
	return path
}

func unset(t *testing.T, keys ...string) {
	t.Helper()
	for _, k := range keys {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
}

func assertEnv(t *testing.T, key, want string) {
	t.Helper()
	got, ok := os.LookupEnv(key)
	if !ok {
		t.Fatalf("%s is not set", key)
	}
	if got != want {
		t.Fatalf("%s: got %q, want %q", key, got, want)
	}
}

func TestLoad(t *testing.T) {
	unset(t, "DOTENV_A", "DOTENV_B")
	path := writeEnv(t, "DOTENV_A=1\n\n# comment\n  DOTENV_B = two  \n")

	if err := dotenv.Load(path); err != nil {
		t.Fatalf("load: %v", err)
	}
	assertEnv(t, "DOTENV_A", "1")
	assertEnv(t, "DOTENV_B", "two")
}

func TestLoadKeepsExisting(t *testing.T) {
	t.Setenv("DOTENV_A", "from-env")
	path := writeEnv(t, "DOTENV_A=from-file\n")

	if err := dotenv.Load(path); err != nil {
		t.Fatalf("load: %v", err)
	}
	assertEnv(t, "DOTENV_A", "from-env")
}

func TestLoadKeepsExistingEmpty(t *testing.T) {
	t.Setenv("DOTENV_A", "")
	path := writeEnv(t, "DOTENV_A=from-file\n")

	if err := dotenv.Load(path); err != nil {
		t.Fatalf("load: %v", err)
	}
	assertEnv(t, "DOTENV_A", "")
}

func TestLoadMissingFile(t *testing.T) {
	if err := dotenv.Load(filepath.Join(t.TempDir(), "missing.env")); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestLoadDefaultPath(t *testing.T) {
	unset(t, "DOTENV_A")
	path := writeEnv(t, "DOTENV_A=default\n")
	t.Chdir(filepath.Dir(path))

	if err := dotenv.Load(); err != nil {
		t.Fatalf("load: %v", err)
	}
	assertEnv(t, "DOTENV_A", "default")
}

func TestLoadMultipleFilesFirstWins(t *testing.T) {
	unset(t, "DOTENV_A", "DOTENV_B")
	first := writeEnv(t, "DOTENV_A=first\n")
	second := writeEnv(t, "DOTENV_A=second\nDOTENV_B=second\n")

	if err := dotenv.Load(first, second); err != nil {
		t.Fatalf("load: %v", err)
	}
	assertEnv(t, "DOTENV_A", "first")
	assertEnv(t, "DOTENV_B", "second")
}

func TestLoadValues(t *testing.T) {
	tests := []struct {
		line string
		want string
	}{
		{`DOTENV_A="a b"`, "a b"},
		{`DOTENV_A='a b'`, "a b"},
		{`DOTENV_A=""`, ""},
		{`DOTENV_A=`, ""},
		{`DOTENV_A="a`, `"a`},
		{`DOTENV_A="a'`, `"a'`},
		{`DOTENV_A=a=b`, "a=b"},
		{`DOTENV_A=postgres://u:p@h/db?x=1`, "postgres://u:p@h/db?x=1"},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			unset(t, "DOTENV_A")
			if err := dotenv.Load(writeEnv(t, tt.line+"\n")); err != nil {
				t.Fatalf("load: %v", err)
			}
			assertEnv(t, "DOTENV_A", tt.want)
		})
	}
}

func TestLoadMissingEquals(t *testing.T) {
	path := writeEnv(t, "DOTENV_A=1\nINVALID\n")

	err := dotenv.Load(path)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), path+":2:") {
		t.Fatalf("expected line number in error, got %q", err)
	}
}

func TestLoadEmptyKey(t *testing.T) {
	if err := dotenv.Load(writeEnv(t, "=value\n")); err == nil {
		t.Fatal("expected error")
	}
}
