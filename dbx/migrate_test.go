package dbx_test

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ridge-sh/kit/dbx"
)

var testMigrations = fstest.MapFS{
	"00001_create_a.sql": {Data: []byte("-- +goose Up\nCREATE TABLE a (id int);\n-- +goose Down\nDROP TABLE a;\n")},
	"00002_create_b.sql": {Data: []byte("-- +goose Up\nCREATE TABLE b (id int);\n-- +goose Down\nDROP TABLE b;\n")},
}

var discard = slog.New(slog.DiscardHandler)

func TestNewMigratorNoMigrations(t *testing.T) {
	_, err := dbx.NewMigrator(dbx.Config{}, fstest.MapFS{}, discard)
	if err == nil {
		t.Fatal("expected error for empty fs")
	}
}

func TestMigrateUnreachable(t *testing.T) {
	cfg := dbx.Config{Host: "127.0.0.1", Port: 1, SSLMode: "disable", ConnectTimeout: time.Second}
	if err := dbx.Migrate(context.Background(), cfg, testMigrations, discard); err == nil {
		t.Fatal("expected error")
	}
}

func TestMigrator(t *testing.T) {
	ctx := context.Background()
	m, err := dbx.NewMigrator(testDatabase(t), testMigrations, discard)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })

	assertVersion(t, m, 0)
	assertApplied(t, m, false, false)

	if err := m.Down(ctx); err != nil {
		t.Fatalf("down with nothing applied: %v", err)
	}

	if err := m.Up(ctx); err != nil {
		t.Fatal(err)
	}
	assertVersion(t, m, 2)
	assertApplied(t, m, true, true)

	if err := m.Up(ctx); err != nil {
		t.Fatalf("second up: %v", err)
	}

	if err := m.Down(ctx); err != nil {
		t.Fatal(err)
	}
	assertVersion(t, m, 1)
	assertApplied(t, m, true, false)

	status, err := m.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if status[0].Name != "00001_create_a.sql" || status[0].AppliedAt.IsZero() {
		t.Fatalf("unexpected status %+v", status[0])
	}
}

func TestMigrate(t *testing.T) {
	cfg := testDatabase(t)
	if err := dbx.Migrate(context.Background(), cfg, testMigrations, discard); err != nil {
		t.Fatal(err)
	}

	m, err := dbx.NewMigrator(cfg, testMigrations, discard)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	assertVersion(t, m, 2)
}

func assertVersion(t *testing.T, m *dbx.Migrator, want int64) {
	t.Helper()
	got, err := m.Version(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got version %d, want %d", got, want)
	}
}

func assertApplied(t *testing.T, m *dbx.Migrator, want ...bool) {
	t.Helper()
	status, err := m.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(status) != len(want) {
		t.Fatalf("got %d migrations, want %d", len(status), len(want))
	}
	for i, s := range status {
		if s.Version != int64(i+1) || s.Applied != want[i] {
			t.Fatalf("migration %d: got %+v, want applied=%v", i+1, s, want[i])
		}
	}
}

func testDatabase(t *testing.T) dbx.Config {
	t.Helper()
	raw := os.Getenv("KIT_TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("KIT_TEST_DATABASE_URL not set")
	}

	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse KIT_TEST_DATABASE_URL: %v", err)
	}
	port, _ := strconv.Atoi(u.Port())
	password, _ := u.User.Password()
	cfg := dbx.Config{
		Host:     u.Hostname(),
		Port:     port,
		User:     u.User.Username(),
		Password: password,
		Database: u.Path[1:],
		SSLMode:  u.Query().Get("sslmode"),
	}

	admin, err := sql.Open("pgx", cfg.URL())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })

	name := fmt.Sprintf("kit_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec("CREATE DATABASE " + name); err != nil {
		t.Fatalf("create test database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP DATABASE " + name + " WITH (FORCE)"); err != nil {
			t.Errorf("drop test database: %v", err)
		}
	})

	cfg.Database = name
	return cfg
}
