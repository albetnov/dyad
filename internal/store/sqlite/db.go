package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/libtnb/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/albetnov/dyad/internal/core"
)

// DB owns the GORM handle and the underlying SQL connection pool.
type DB struct {
	Gorm *gorm.DB
	SQL  *sql.DB
}

// Options configures a SQLite database instance.
type Options struct {
	Path   string
	Clock  core.Clock
	Logger logger.Interface
}

// Open opens Dyad's central SQLite database and applies the schema.
func Open(ctx context.Context, opts Options) (*DB, error) {
	if opts.Path == "" {
		return nil, fmt.Errorf("open sqlite: empty path")
	}

	clock := opts.Clock
	if clock == nil {
		clock = core.SystemClock{}
	}

	gormLogger := opts.Logger
	if gormLogger == nil {
		gormLogger = newLogger()
	}

	if err := os.MkdirAll(filepath.Dir(opts.Path), 0o700); err != nil {
		return nil, fmt.Errorf("create database directory: %w", err)
	}

	dsn := opts.Path +
		"?_pragma=journal_mode(WAL)" +
		"&_pragma=busy_timeout(5000)" +
		"&_pragma=foreign_keys(1)" +
		"&_pragma=synchronous(NORMAL)"

	gormDB, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		NowFunc:        clock.Now,
		TranslateError: true,
		Logger:         gormLogger,
	})
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}

	sqlDB, err := gormDB.DB()
	if err != nil {
		return nil, fmt.Errorf("get sql connection pool: %w", err)
	}

	// SQLite has one writer. Serializing this process's access keeps ordinary
	// CLI and MCP writes predictable; cross-process contention is handled by
	// the busy timeout in the DSN.
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)

	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping sqlite database: %w", err)
	}

	if err := Migrate(ctx, gormDB); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}

	return &DB{Gorm: gormDB, SQL: sqlDB}, nil
}

// Close closes the underlying SQL connection pool.
func (db *DB) Close() error {
	if db == nil || db.SQL == nil {
		return nil
	}
	return db.SQL.Close()
}

func newLogger() logger.Interface {
	return logger.New(
		log.New(os.Stderr, "", log.LstdFlags),
		logger.Config{
			SlowThreshold:             200 * time.Millisecond,
			LogLevel:                  logger.Warn,
			IgnoreRecordNotFoundError: true,
			Colorful:                  false,
		},
	)
}
