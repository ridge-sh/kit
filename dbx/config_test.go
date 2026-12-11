package dbx_test

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ridge-sh/kit/dbx"
)

func TestConfigURLDefaults(t *testing.T) {
	got := dbx.Config{Database: "app"}.URL()
	want := "postgres://localhost:5432/app?connect_timeout=5&sslmode=prefer"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestConfigURL(t *testing.T) {
	got := dbx.Config{
		Host:           "db.internal",
		Port:           6543,
		User:           "app",
		Password:       "secret",
		Database:       "app",
		SSLMode:        "require",
		ConnectTimeout: 10 * time.Second,
	}.URL()
	want := "postgres://app:secret@db.internal:6543/app?connect_timeout=10&sslmode=require"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestConfigURLEscapesCredentials(t *testing.T) {
	cfg := dbx.Config{User: "app user", Password: "p@ss:w/rd?#%", Database: "app"}

	u, err := url.Parse(cfg.URL())
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	if u.User.Username() != cfg.User {
		t.Fatalf("got user %q, want %q", u.User.Username(), cfg.User)
	}
	if p, _ := u.User.Password(); p != cfg.Password {
		t.Fatalf("got password %q, want %q", p, cfg.Password)
	}
}

func TestConfigURLWithoutUser(t *testing.T) {
	u, err := url.Parse(dbx.Config{Password: "ignored"}.URL())
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	if u.User != nil {
		t.Fatalf("expected no user info, got %q", u.User.String())
	}
}

func TestConfigURLIPv6Host(t *testing.T) {
	u, err := url.Parse(dbx.Config{Host: "::1"}.URL())
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	if u.Host != "[::1]:5432" {
		t.Fatalf("got host %q", u.Host)
	}
}

func TestConfigURLRoundsConnectTimeoutUp(t *testing.T) {
	tests := []struct {
		timeout time.Duration
		want    string
	}{
		{1500 * time.Millisecond, "2"},
		{100 * time.Millisecond, "1"},
		{3 * time.Second, "3"},
		{0, "5"},
		{-time.Second, "5"},
	}
	for _, tt := range tests {
		u, err := url.Parse(dbx.Config{ConnectTimeout: tt.timeout}.URL())
		if err != nil {
			t.Fatalf("parse url: %v", err)
		}
		if got := u.Query().Get("connect_timeout"); got != tt.want {
			t.Errorf("timeout %v: got %q, want %q", tt.timeout, got, tt.want)
		}
	}
}

func TestConfigURLParsesWithPgx(t *testing.T) {
	cfg := dbx.Config{
		Host:           "db.internal",
		Port:           6543,
		User:           "app",
		Password:       "p@ss:w/rd",
		Database:       "app",
		SSLMode:        "disable",
		ConnectTimeout: 3 * time.Second,
	}

	pc, err := pgxpool.ParseConfig(cfg.URL())
	if err != nil {
		t.Fatalf("parse config: %v", err)
	}
	cc := pc.ConnConfig
	if cc.Host != cfg.Host || cc.Port != uint16(cfg.Port) || cc.User != cfg.User ||
		cc.Password != cfg.Password || cc.Database != cfg.Database {
		t.Fatalf("unexpected conn config: %+v", cc)
	}
	if cc.ConnectTimeout != cfg.ConnectTimeout {
		t.Fatalf("got connect timeout %v, want %v", cc.ConnectTimeout, cfg.ConnectTimeout)
	}
	if cc.TLSConfig != nil {
		t.Fatalf("expected no TLS for sslmode=disable")
	}
}

func TestConnectUnreachable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := dbx.Connect(ctx, dbx.Config{
		Host:           "127.0.0.1",
		Port:           1,
		SSLMode:        "disable",
		ConnectTimeout: time.Second,
	})
	if err == nil {
		pool.Close()
		t.Fatal("expected error")
	}
}

func TestConnectInvalidSSLMode(t *testing.T) {
	_, err := dbx.Connect(context.Background(), dbx.Config{SSLMode: "nonsense"})
	if err == nil {
		t.Fatal("expected error")
	}
}
