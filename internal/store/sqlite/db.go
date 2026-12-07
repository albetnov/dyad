package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/url"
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

// OpenReadOnly opens a Classic ledger without applying migrations or creating
// its parent directory. SQLite itself enforces read-only access; callers must
// not use this handle for writes.
func OpenReadOnly(ctx context.Context, opts Options) (*DB, error) {
	if opts.Path == "" {
		return nil, fmt.Errorf("open sqlite read-only: empty path")
	}
	info, err := os.Lstat(opts.Path)
	if err != nil {
		return nil, fmt.Errorf("inspect sqlite source: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("open sqlite read-only: source must be a regular file, not a symlink")
	}
	abs, err := filepath.Abs(opts.Path)
	if err != nil {
		return nil, fmt.Errorf("resolve sqlite source: %w", err)
	}
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(abs)}
	query := url.Values{}
	query.Set("mode", "ro")
	query.Add("_pragma", "query_only(1)")
	query.Add("_pragma", "busy_timeout(5000)")
	uri.RawQuery = query.Encode()

	clock := opts.Clock
	if clock == nil {
		clock = core.SystemClock{}
	}
	gormLogger := opts.Logger
	if gormLogger == nil {
		gormLogger = newLogger()
	}
	gormDB, err := gorm.Open(sqlite.Open(uri.String()), &gorm.Config{
		NowFunc:        clock.Now,
		TranslateError: true,
		Logger:         gormLogger,
	})
	if err != nil {
		return nil, fmt.Errorf("open sqlite source read-only: %w", err)
	}
	sqlDB, err := gormDB.DB()
	if err != nil {
		return nil, fmt.Errorf("get read-only sqlite connection pool: %w", err)
	}
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping read-only sqlite source: %w", err)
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
