package dbx

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// Migrator runs goose migrations embedded in fs against
// PostgreSQL. It owns its connection, call Close when done.
type Migrator struct {
	db     *sql.DB
	p      *goose.Provider
	logger *slog.Logger
}

// MigrationStatus describes one migration from fs and
// whether it is applied in the database.
type MigrationStatus struct {
	Version   int64
	Name      string
	Applied   bool
	AppliedAt time.Time
}

// NewMigrator opens a connection for migrations from fs. A
// nil logger uses slog.Default.
func NewMigrator(cfg Config, fsys fs.FS, logger *slog.Logger) (*Migrator, error) {
	if logger == nil {
		logger = slog.Default()
	}

	db, err := sql.Open("pgx", cfg.URL())
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	p, err := goose.NewProvider(goose.DialectPostgres, db, fsys)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("create migration provider: %w", err)
	}
	return &Migrator{db: db, p: p, logger: logger}, nil
}

// Close closes the migration connection.
func (m *Migrator) Close() error {
	return m.db.Close()
}

// Up applies all pending migrations and logs every applied
// version.
func (m *Migrator) Up(ctx context.Context) error {
	results, err := m.p.Up(ctx)
	if err != nil {
		return fmt.Errorf("migrate up: %w", err)
	}
	if len(results) == 0 {
		m.logger.Info("no pending migrations")
	}
	for _, r := range results {
		m.logResult(r)
	}
	return nil
}

// Down rolls back the most recently applied migration. It
// does nothing when no migration is applied.
func (m *Migrator) Down(ctx context.Context) error {
	r, err := m.p.Down(ctx)
	if errors.Is(err, goose.ErrNoNextVersion) {
		m.logger.Info("no migration to roll back")
		return nil
	}
	if err != nil {
		return fmt.Errorf("migrate down: %w", err)
	}
	m.logResult(r)
	return nil
}

// Version returns the highest applied migration version, or
// 0 when no migration is applied.
func (m *Migrator) Version(ctx context.Context) (int64, error) {
	v, err := m.p.GetDBVersion(ctx)
	if err != nil {
		return 0, fmt.Errorf("migration version: %w", err)
	}
	return v, nil
}

// Status returns all migrations from fs ordered by version.
func (m *Migrator) Status(ctx context.Context) ([]MigrationStatus, error) {
	list, err := m.p.Status(ctx)
	if err != nil {
		return nil, fmt.Errorf("migration status: %w", err)
	}

	out := make([]MigrationStatus, 0, len(list))
	for _, s := range list {
		out = append(out, MigrationStatus{
			Version:   s.Source.Version,
			Name:      path.Base(s.Source.Path),
			Applied:   s.State == goose.StateApplied,
			AppliedAt: s.AppliedAt,
		})
	}
	return out, nil
}

func (m *Migrator) logResult(r *goose.MigrationResult) {
	m.logger.Info("migration "+r.Direction,
		"version", r.Source.Version,
		"name", path.Base(r.Source.Path),
		"duration", r.Duration,
	)
}

// Migrate applies all pending migrations from fs. It opens
// and closes its own connection. A nil logger uses
// slog.Default.
func Migrate(ctx context.Context, cfg Config, fsys fs.FS, logger *slog.Logger) error {
	m, err := NewMigrator(cfg, fsys, logger)
	if err != nil {
		return err
	}
	defer m.Close()
	return m.Up(ctx)
}
