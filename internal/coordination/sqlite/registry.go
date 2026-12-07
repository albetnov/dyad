package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/albetnov/dyad/internal/coordination"
	sqliteDriver "github.com/libtnb/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	moderncSQLite "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

type bindingRow struct {
	CoordinatorID string `gorm:"primaryKey"`
	CommonDir     string `gorm:"uniqueIndex"`
}

func (bindingRow) TableName() string { return "coordination_bindings" }

// Registry binds local coordinator IDs to exactly one Git common directory.
// It is deliberately separate from each coordinator's lease database so loss
// of that database remains detectable.
type Registry struct {
	db  *gorm.DB
	sql *sql.DB
}

// OpenRegistry opens the XDG binding registry. create is used only during
// explicit bootstrap or recovery.
func OpenRegistry(ctx context.Context, path string, create bool) (*Registry, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve coordination registry path: %w", err)
	}
	if create {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("create coordination registry directory: %w", err)
		}
		if err := os.Chmod(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("protect coordination registry directory: %w", err)
		}
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
		if err != nil && !errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("create coordination registry: %w", err)
		}
		if file != nil {
			if err := file.Close(); err != nil {
				return nil, fmt.Errorf("close coordination registry: %w", err)
			}
		}
	}
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, coordination.ErrUnavailable
		}
		return nil, fmt.Errorf("inspect coordination registry: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("coordination registry is not a regular file")
	}
	dsn := path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(FULL)&_txlock=immediate"
	db, err := gorm.Open(sqliteDriver.Open(dsn), &gorm.Config{Logger: logger.Discard, TranslateError: true})
	if err != nil {
		return nil, fmt.Errorf("open coordination registry: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get coordination registry connection pool: %w", err)
	}
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping coordination registry: %w", err)
	}
	if err := db.WithContext(ctx).AutoMigrate(&bindingRow{}); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("migrate coordination registry: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("protect coordination registry: %w", err)
	}
	return &Registry{db: db, sql: sqlDB}, nil
}

// Close closes the registry connection pool.
func (r *Registry) Close() error {
	if r == nil || r.sql == nil {
		return nil
	}
	return r.sql.Close()
}

// ByID returns the common-directory binding for a coordinator ID.
func (r *Registry) ByID(ctx context.Context, id string) (string, bool, error) {
	row, err := gorm.G[bindingRow](r.db).Where("coordinator_id = ?", id).Take(ctx)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read coordinator binding: %w", err)
	}
	return row.CommonDir, true, nil
}

// ByCommonDir returns the coordinator ID already bound to a Git common dir.
func (r *Registry) ByCommonDir(ctx context.Context, commonDir string) (string, bool, error) {
	row, err := gorm.G[bindingRow](r.db).Where("common_dir = ?", commonDir).Take(ctx)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read Git common-directory binding: %w", err)
	}
	return row.CoordinatorID, true, nil
}

// Bind records a coordinator/common-directory pair. allowRebind is reserved
// for acknowledged recovery after a repository relocation or ID repair.
func (r *Registry) Bind(ctx context.Context, id, commonDir string, allowRebind bool) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		byID, err := gorm.G[bindingRow](tx).Where("coordinator_id = ?", id).Take(ctx)
		if err == nil {
			if byID.CommonDir == commonDir {
				return nil
			}
			if !allowRebind {
				return coordination.ErrIdentityConflict
			}
			occupied, occupiedErr := gorm.G[bindingRow](tx).Where("common_dir = ?", commonDir).Take(ctx)
			if occupiedErr == nil && occupied.CoordinatorID != id {
				if _, err := gorm.G[bindingRow](tx).Where("coordinator_id = ?", occupied.CoordinatorID).Delete(ctx); err != nil {
					return err
				}
			}
			_, err := gorm.G[bindingRow](tx).Where("coordinator_id = ?", id).Update(ctx, "common_dir", commonDir)
			return err
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		byDir, err := gorm.G[bindingRow](tx).Where("common_dir = ?", commonDir).Take(ctx)
		if err == nil {
			if byDir.CoordinatorID == id {
				return nil
			}
			if !allowRebind {
				return coordination.ErrIdentityConflict
			}
			_, err := gorm.G[bindingRow](tx).Where("common_dir = ?", commonDir).Update(ctx, "coordinator_id", id)
			return err
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err := gorm.G[bindingRow](tx).Create(ctx, &bindingRow{CoordinatorID: id, CommonDir: commonDir}); err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return coordination.ErrIdentityConflict
			}
			return err
		}
		return nil
	})
}

// RegistryPath returns the independent XDG registry file path.
func RegistryPath(stateRoot string) string {
	return filepath.Join(coordination.CoordinatorStateDir(stateRoot), "registry.sqlite")
}

// IsCorrupt reports SQLite corruption errors without matching error strings.
func IsCorrupt(err error) bool {
	var sqliteErr *moderncSQLite.Error
	if !errors.As(err, &sqliteErr) {
		return false
	}
	code := sqliteErr.Code() & 0xff
	return code == sqlite3.SQLITE_CORRUPT || code == sqlite3.SQLITE_NOTADB
}
