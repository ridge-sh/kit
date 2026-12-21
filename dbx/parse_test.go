package dbx_test

import (
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ridge-sh/kit/dbx"
)

func TestParseURL(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want dbx.Config
	}{
		{
			name: "full",
			url:  "postgres://app:secret@db.internal:6543/app?sslmode=require&connect_timeout=10",
			want: dbx.Config{Host: "db.internal", Port: 6543, User: "app", Password: "secret", Database: "app", SSLMode: "require", ConnectTimeout: 10 * time.Second},
		},
		{
			name: "postgresql scheme",
			url:  "postgresql://localhost/app",
			want: dbx.Config{Host: "localhost", Database: "app"},
		},
		{
			name: "minimal",
			url:  "postgres://",
			want: dbx.Config{},
		},
		{
			name: "user without password",
			url:  "postgres://app@localhost/app",
			want: dbx.Config{Host: "localhost", User: "app", Database: "app"},
		},
		{
			name: "escaped credentials",
			url:  "postgres://app%20user:p%40ss%3Aw%2Frd%3F%23%25@localhost/app",
			want: dbx.Config{Host: "localhost", User: "app user", Password: "p@ss:w/rd?#%", Database: "app"},
		},
		{
			name: "ssl root cert",
			url:  "postgres://db/app?sslmode=verify-full&sslrootcert=%2Fetc%2Fssl%2Fca.pem",
			want: dbx.Config{Host: "db", Database: "app", SSLMode: "verify-full", SSLRootCert: "/etc/ssl/ca.pem"},
		},
		{
			name: "ipv6 host",
			url:  "postgres://[::1]:5433/app",
			want: dbx.Config{Host: "::1", Port: 5433, Database: "app"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := dbx.ParseURL(tt.url)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseURLRoundTrip(t *testing.T) {
	cfg := dbx.Config{
		Host:           "::1",
		Port:           6543,
		User:           "app user",
		Password:       "p@ss:w/rd?#%",
		Database:       "app",
		SSLMode:        "verify-full",
		SSLRootCert:    "/etc/ssl/ca.pem",
		ConnectTimeout: 7 * time.Second,
	}

	got, err := dbx.ParseURL(cfg.URL())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, cfg) {
		t.Fatalf("got %+v, want %+v", got, cfg)
	}
}

func TestParseURLErrors(t *testing.T) {
	for name, raw := range map[string]string{
		"scheme":            "mysql://localhost/app",
		"no scheme":         "localhost:5432/app",
		"port":              "postgres://localhost:abc/app",
		"connect_timeout":   "postgres://localhost/app?connect_timeout=soon",
		"negative timeout":  "postgres://localhost/app?connect_timeout=-1",
		"unknown parameter": "postgres://localhost/app?application_name=x",
		"invalid query":     "postgres://localhost/app?a=%zz",
		"invalid url":       "postgres://%zz",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := dbx.ParseURL(raw); err == nil {
				t.Fatalf("expected error for %q", raw)
			}
		})
	}
}

func TestURLSSLRootCert(t *testing.T) {
	u, err := url.Parse(dbx.Config{SSLMode: "verify-full", SSLRootCert: "/etc/ssl/ca.pem"}.URL())
	if err != nil {
		t.Fatal(err)
	}
	if got := u.Query().Get("sslrootcert"); got != "/etc/ssl/ca.pem" {
		t.Fatalf("got sslrootcert %q", got)
	}

	u, err = url.Parse(dbx.Config{}.URL())
	if err != nil {
		t.Fatal(err)
	}
	if u.Query().Has("sslrootcert") {
		t.Fatalf("empty SSLRootCert must not be in url: %s", u)
	}
}

func TestURLSSLRootCertReachesPgx(t *testing.T) {
	cfg := dbx.Config{SSLMode: "verify-full", SSLRootCert: "/nonexistent/ca.pem"}

	_, err := pgxpool.ParseConfig(cfg.URL())
	if err == nil || !strings.Contains(err.Error(), "/nonexistent/ca.pem") {
		t.Fatalf("expected pgx to read sslrootcert, got %v", err)
	}
}
