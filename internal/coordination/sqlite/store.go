// Package sqlite implements local coordination persistence for the new Dyad.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/albetnov/dyad/internal/coordination"
	sqliteDriver "github.com/libtnb/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
	moderncSQLite "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

type leaseRow struct {
	TaskID     string `gorm:"primaryKey"`
	LeaseID    string `gorm:"uniqueIndex"`
	WorktreeID string
	SessionID  string
	TaskDigest string
	AcquiredAt time.Time
	Heartbeat  time.Time
	ExpiresAt  time.Time
}

func (leaseRow) TableName() string { return "coordination_leases" }

type operationRow struct {
	ID                    string `gorm:"primaryKey"`
	TaskID                string `gorm:"index"`
	Path                  string
	BaseDigest            string
	NewDigest             string
	ExpectedLeaseID       string
	AllowRevisionMismatch bool
	NoFileWrite           bool
	LeaseAfterJSON        []byte
	DeleteLeaseAfter      bool
	State                 string `gorm:"index"`
	CreatedAt             time.Time
}

func (operationRow) TableName() string { return "coordination_operations" }

type metaRow struct {
	Key   string `gorm:"primaryKey"`
	Value string
}

func (metaRow) TableName() string { return "coordination_meta" }

// Store is one coordinator database shared by all linked worktrees.
type Store struct {
	db  *gorm.DB
	sql *sql.DB
}

// Open opens an existing local coordinator database. It never creates a
// missing file; first use and recovery must pass through explicit bootstrap.
func Open(ctx context.Context, path string) (*Store, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve coordinator database path: %w", err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, coordination.ErrUnavailable
		}
		return nil, fmt.Errorf("inspect coordinator database: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("coordinator database is not a regular file")
	}
	dsn := path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(FULL)&_txlock=immediate"
	db, err := gorm.Open(sqliteDriver.Open(dsn), &gorm.Config{Logger: logger.Discard, TranslateError: true})
	if err != nil {
		return nil, fmt.Errorf("open coordinator database: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get coordinator connection pool: %w", err)
	}
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	store := &Store{db: db, sql: sqlDB}
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping coordinator database: %w", err)
	}
	if err := db.WithContext(ctx).AutoMigrate(&leaseRow{}, &operationRow{}, &metaRow{}); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("migrate coordinator database: %w", err)
	}
	if err := db.WithContext(ctx).Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_coordination_pending_task ON coordination_operations(task_id) WHERE state = 'pending'").Error; err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("index pending guarded operations: %w", err)
	}
	return store, nil
}

// Create initializes a coordinator database at path. It refuses to overwrite
// any existing file or symlink and is intended only for explicit bootstrap or
// acknowledged recovery.
func Create(ctx context.Context, path string) (*Store, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve coordinator database path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create coordinator state directory: %w", err)
	}
	if err := os.Chmod(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("protect coordinator state directory: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, coordination.ErrConflict
		}
		return nil, fmt.Errorf("create coordinator database: %w", err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return nil, fmt.Errorf("close new coordinator database: %w", err)
	}
	store, err := Open(ctx, path)
	if err != nil {
		_ = os.Remove(path)
		return nil, err
	}
	if err := gorm.G[metaRow](store.db).Create(ctx, &metaRow{Key: "schema", Value: "dyad/coordinator@1"}); err != nil {
		_ = store.Close()
		_ = os.Remove(path)
		return nil, fmt.Errorf("initialize coordinator metadata: %w", err)
	}
	return store, nil
}

// Close releases the database connection pool.
func (s *Store) Close() error {
	if s == nil || s.sql == nil {
		return nil
	}
	return s.sql.Close()
}

// SetIdentity records the identity bound to this database during explicit
// bootstrap or recovery. Existing values may only be rebound by the local
// recovery path after operator acknowledgement.
func (s *Store) SetIdentity(ctx context.Context, identity coordination.LocalIdentity) error {
	values := map[string]string{
		"coordinator_id": identity.CoordinatorID,
		"common_dir":     identity.CommonDir,
	}
	for key, value := range values {
		row := metaRow{Key: key, Value: value}
		if err := gorm.G[metaRow](s.db, clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoUpdates: clause.AssignmentColumns([]string{"value"})}).Create(ctx, &row); err != nil {
			return fmt.Errorf("save coordinator %s: %w", key, err)
		}
	}
	return nil
}

// CheckIdentity verifies that a coordinator database belongs to the local
// identity selected from Git administration metadata.
func (s *Store) CheckIdentity(ctx context.Context, identity coordination.LocalIdentity) error {
	rows, err := gorm.G[metaRow](s.db).Where("key IN ?", []string{"coordinator_id", "common_dir"}).Find(ctx)
	if err != nil {
		return fmt.Errorf("read coordinator identity: %w", err)
	}
	values := make(map[string]string, len(rows))
	for _, row := range rows {
		values[row.Key] = row.Value
	}
	if values["coordinator_id"] != identity.CoordinatorID || values["common_dir"] != identity.CommonDir {
		return coordination.ErrIdentityConflict
	}
	return nil
}

// Identity reads the identity metadata stored in this coordinator database.
func (s *Store) Identity(ctx context.Context) (string, string, error) {
	rows, err := gorm.G[metaRow](s.db).Where("key IN ?", []string{"coordinator_id", "common_dir"}).Find(ctx)
	if err != nil {
		return "", "", fmt.Errorf("read coordinator identity: %w", err)
	}
	values := make(map[string]string, len(rows))
	for _, row := range rows {
		values[row.Key] = row.Value
	}
	return values["coordinator_id"], values["common_dir"], nil
}

// Leases returns the current local claims. Stale leases are retained.
func (s *Store) Leases(ctx context.Context) (map[string]coordination.Lease, error) {
	rows, err := gorm.G[leaseRow](s.db).Find(ctx)
	if err != nil {
		return nil, fmt.Errorf("read coordination leases: %w", err)
	}
	leases := make(map[string]coordination.Lease, len(rows))
	for _, row := range rows {
		leases[row.TaskID] = toLease(row)
	}
	return leases, nil
}

// Lease reads the lease for one task without treating expiration as release.
func (s *Store) Lease(ctx context.Context, taskID string) (coordination.Lease, bool, error) {
	row, err := gorm.G[leaseRow](s.db).Where("task_id = ?", taskID).Take(ctx)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return coordination.Lease{}, false, nil
	}
	if err != nil {
		return coordination.Lease{}, false, fmt.Errorf("read task lease: %w", err)
	}
	return toLease(row), true, nil
}

// BeginOperation reserves a task and records a guarded filesystem write.
func (s *Store) BeginOperation(ctx context.Context, operation coordination.Operation) error {
	leaseJSON, err := json.Marshal(operation.LeaseAfter)
	if err != nil {
		return fmt.Errorf("encode operation lease effect: %w", err)
	}
	row := operationRow{
		ID: operation.ID, TaskID: operation.TaskID, Path: operation.Path,
		BaseDigest: operation.BaseDigest, NewDigest: operation.NewDigest,
		ExpectedLeaseID: operation.ExpectedLeaseID, AllowRevisionMismatch: operation.AllowRevisionMismatch, NoFileWrite: operation.NoFileWrite, LeaseAfterJSON: leaseJSON,
		DeleteLeaseAfter: operation.DeleteLeaseAfter, State: "pending", CreatedAt: operation.CreatedAt.UTC(),
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		current, leaseErr := gorm.G[leaseRow](tx).Where("task_id = ?", operation.TaskID).Take(ctx)
		if operation.ExpectedLeaseID == "" {
			if leaseErr == nil {
				return coordination.ErrConflict
			}
			if !errors.Is(leaseErr, gorm.ErrRecordNotFound) {
				return leaseErr
			}
		} else {
			if leaseErr != nil {
				if errors.Is(leaseErr, gorm.ErrRecordNotFound) {
					return coordination.ErrLeaseRequired
				}
				return leaseErr
			}
			if current.LeaseID != operation.ExpectedLeaseID || (!operation.AllowRevisionMismatch && current.TaskDigest != operation.BaseDigest) {
				return coordination.ErrConflict
			}
		}
		if err := gorm.G[operationRow](tx).Create(ctx, &row); err != nil {
			return translateWriteError(err)
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, coordination.ErrConflict) || errors.Is(err, coordination.ErrLeaseRequired) {
			return err
		}
		return fmt.Errorf("record guarded operation: %w", err)
	}
	return nil
}

// CommitOperation atomically applies the journal's lease effect and marks it
// committed. The caller must have verified that the source file equals its
// intended new digest before invoking this method.
func (s *Store) CommitOperation(ctx context.Context, operationID string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, err := gorm.G[operationRow](tx).Where("id = ? AND state = 'pending'", operationID).Take(ctx)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return coordination.ErrConflict
			}
			return fmt.Errorf("read pending guarded operation: %w", err)
		}
		current, leaseErr := gorm.G[leaseRow](tx).Where("task_id = ?", row.TaskID).Take(ctx)
		if row.ExpectedLeaseID == "" {
			if leaseErr == nil {
				return coordination.ErrConflict
			}
			if !errors.Is(leaseErr, gorm.ErrRecordNotFound) {
				return leaseErr
			}
		} else if leaseErr != nil || current.LeaseID != row.ExpectedLeaseID || (!row.AllowRevisionMismatch && current.TaskDigest != row.BaseDigest) {
			return coordination.ErrConflict
		}
		if row.DeleteLeaseAfter {
			if _, err := gorm.G[leaseRow](tx).Where("task_id = ?", row.TaskID).Delete(ctx); err != nil {
				return fmt.Errorf("release task lease: %w", err)
			}
		} else if len(row.LeaseAfterJSON) > 0 && string(row.LeaseAfterJSON) != "null" {
			var lease coordination.Lease
			if err := json.Unmarshal(row.LeaseAfterJSON, &lease); err != nil {
				return fmt.Errorf("decode guarded operation lease effect: %w", err)
			}
			if lease.TaskID != row.TaskID || lease.TaskDigest != row.NewDigest {
				return coordination.ErrConflict
			}
			leaseRecord := fromLease(lease)
			if err := gorm.G[leaseRow](tx, clause.OnConflict{Columns: []clause.Column{{Name: "task_id"}}, DoUpdates: clause.AssignmentColumns([]string{"lease_id", "worktree_id", "session_id", "task_digest", "acquired_at", "heartbeat", "expires_at"})}).Create(ctx, &leaseRecord); err != nil {
				return translateWriteError(err)
			}
		}
		if _, err := gorm.G[operationRow](tx).Where("id = ? AND state = 'pending'", operationID).Update(ctx, "state", "committed"); err != nil {
			return fmt.Errorf("finalize guarded operation: %w", err)
		}
		return nil
	})
}

// AbortOperation drops an operation whose source file still has its base
// digest, proving that the intended replacement did not reach disk.
func (s *Store) AbortOperation(ctx context.Context, operationID string) error {
	rowsAffected, err := gorm.G[operationRow](s.db).Where("id = ? AND state = 'pending'", operationID).Delete(ctx)
	if err != nil {
		return fmt.Errorf("discard unapplied guarded operation: %w", err)
	}
	if rowsAffected == 0 {
		return coordination.ErrConflict
	}
	return nil
}

// PendingOperations returns uncommitted filesystem intents in creation order.
func (s *Store) PendingOperations(ctx context.Context) ([]coordination.Operation, error) {
	rows, err := gorm.G[operationRow](s.db).Where("state = 'pending'").Order("created_at, id").Find(ctx)
	if err != nil {
		return nil, fmt.Errorf("read pending guarded operations: %w", err)
	}
	operations := make([]coordination.Operation, 0, len(rows))
	for _, row := range rows {
		var lease *coordination.Lease
		if len(row.LeaseAfterJSON) > 0 && string(row.LeaseAfterJSON) != "null" {
			var decoded coordination.Lease
			if err := json.Unmarshal(row.LeaseAfterJSON, &decoded); err != nil {
				return nil, fmt.Errorf("decode pending operation lease effect: %w", err)
			}
			lease = &decoded
		}
		operations = append(operations, coordination.Operation{
			ID: row.ID, TaskID: row.TaskID, Path: row.Path,
			BaseDigest: row.BaseDigest, NewDigest: row.NewDigest,
			ExpectedLeaseID: row.ExpectedLeaseID, AllowRevisionMismatch: row.AllowRevisionMismatch, NoFileWrite: row.NoFileWrite, LeaseAfter: lease,
			DeleteLeaseAfter: row.DeleteLeaseAfter, CreatedAt: row.CreatedAt,
		})
	}
	return operations, nil
}

// Heartbeat renews a matching, unexpired lease without changing the task file.
func (s *Store) Heartbeat(ctx context.Context, leaseID, expectedDigest string, now, expires time.Time) (coordination.Lease, error) {
	var result coordination.Lease
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, err := gorm.G[leaseRow](tx).Where("lease_id = ?", leaseID).Take(ctx)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return coordination.ErrLeaseRequired
			}
			return err
		}
		lease := toLease(row)
		if lease.TaskDigest != expectedDigest || lease.Stale(now) {
			return coordination.ErrConflict
		}
		if err := tx.Model(&row).UpdateColumns(map[string]any{"heartbeat": now.UTC(), "expires_at": expires.UTC()}).Error; err != nil {
			return translateWriteError(err)
		}
		row.Heartbeat = now.UTC()
		row.ExpiresAt = expires.UTC()
		result = toLease(row)
		return nil
	})
	if err != nil {
		if errors.Is(err, coordination.ErrConflict) || errors.Is(err, coordination.ErrLeaseRequired) {
			return coordination.Lease{}, err
		}
		return coordination.Lease{}, fmt.Errorf("renew task lease: %w", err)
	}
	return result, nil
}

// ReleaseLease removes one lease only when its unique token still owns it.
func (s *Store) ReleaseLease(ctx context.Context, leaseID string) error {
	rowsAffected, err := gorm.G[leaseRow](s.db).Where("lease_id = ?", leaseID).Delete(ctx)
	if err != nil {
		return fmt.Errorf("release task lease: %w", err)
	}
	if rowsAffected == 0 {
		return coordination.ErrLeaseRequired
	}
	return nil
}

// Transfer replaces an existing lease after the domain service has obtained
// explicit operator acknowledgement.
func (s *Store) Transfer(ctx context.Context, oldLeaseID, newLeaseID, worktreeID, sessionID, expectedDigest string, now time.Time, ttl time.Duration) (coordination.Lease, error) {
	var result coordination.Lease
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, err := gorm.G[leaseRow](tx).Where("lease_id = ?", oldLeaseID).Take(ctx)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return coordination.ErrLeaseRequired
			}
			return err
		}
		if row.TaskDigest != expectedDigest {
			return coordination.ErrConflict
		}
		row.LeaseID = newLeaseID
		row.WorktreeID = worktreeID
		row.SessionID = sessionID
		row.Heartbeat = now.UTC()
		row.ExpiresAt = now.Add(ttl).UTC()
		if err := tx.Model(&row).UpdateColumns(map[string]any{
			"lease_id":    row.LeaseID,
			"worktree_id": row.WorktreeID,
			"session_id":  row.SessionID,
			"heartbeat":   row.Heartbeat,
			"expires_at":  row.ExpiresAt,
		}).Error; err != nil {
			return translateWriteError(err)
		}
		result = toLease(row)
		return nil
	})
	if err != nil {
		if errors.Is(err, coordination.ErrConflict) || errors.Is(err, coordination.ErrLeaseRequired) {
			return coordination.Lease{}, err
		}
		return coordination.Lease{}, fmt.Errorf("transfer task lease: %w", err)
	}
	return result, nil
}

func toLease(row leaseRow) coordination.Lease {
	return coordination.Lease{
		TaskID: row.TaskID, LeaseID: row.LeaseID, WorktreeID: row.WorktreeID,
		SessionID: row.SessionID, TaskDigest: row.TaskDigest,
		AcquiredAt: row.AcquiredAt.UTC(), Heartbeat: row.Heartbeat.UTC(), ExpiresAt: row.ExpiresAt.UTC(),
	}
}

func fromLease(lease coordination.Lease) leaseRow {
	return leaseRow{
		TaskID: lease.TaskID, LeaseID: lease.LeaseID, WorktreeID: lease.WorktreeID,
		SessionID: lease.SessionID, TaskDigest: lease.TaskDigest,
		AcquiredAt: lease.AcquiredAt.UTC(), Heartbeat: lease.Heartbeat.UTC(), ExpiresAt: lease.ExpiresAt.UTC(),
	}
}

func translateWriteError(err error) error {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return coordination.ErrConflict
	}
	var sqliteErr *moderncSQLite.Error
	if errors.As(err, &sqliteErr) {
		code := sqliteErr.Code() & 0xff
		if code == sqlite3.SQLITE_CONSTRAINT || code == sqlite3.SQLITE_BUSY || code == sqlite3.SQLITE_LOCKED {
			return coordination.ErrConflict
		}
	}
	return err
}
