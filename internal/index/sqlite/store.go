// Package sqlite implements the new Dyad's disposable per-worktree index.
package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	sqliteDriver "github.com/libtnb/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	moderncSQLite "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

var errCorruptIndex = errors.New("derived index database is corrupt")

// Store owns one disposable new-Dyad index database.
type Store struct {
	gorm    *gorm.DB
	sql     *sql.DB
	path    string
	rebuilt bool
}

type fileRow struct {
	Key                  string `gorm:"primaryKey"`
	Path                 string `gorm:"index"`
	Digest               string
	Kind                 string `gorm:"index"`
	RecordID             string `gorm:"index"`
	Title                string
	Text                 string
	Size                 int64
	ModifiedAt           int64
	Valid                bool `gorm:"index"`
	Sealed               bool `gorm:"index"`
	ParsedJSON           []byte
	ParseDiagnosticsJSON []byte
	DiagnosticsJSON      []byte
}

func (fileRow) TableName() string { return "index_files" }

type parseCacheRow struct {
	Path        string `gorm:"primaryKey"`
	Digest      string `gorm:"primaryKey"`
	Document    []byte
	Diagnostics []byte
}

func (parseCacheRow) TableName() string { return "index_parse_cache" }

type searchRow struct {
	Key      string `gorm:"primaryKey"`
	Path     string `gorm:"index"`
	Kind     string `gorm:"index"`
	RecordID string `gorm:"index"`
	Title    string
	Body     string
	Sealed   bool `gorm:"index"`
}

func (searchRow) TableName() string { return "index_search_docs" }

type edgeRow struct {
	SourceID   string `gorm:"uniqueIndex:idx_index_edges,priority:1;index"`
	TargetID   string `gorm:"uniqueIndex:idx_index_edges,priority:2;index"`
	SourcePath string `gorm:"uniqueIndex:idx_index_edges,priority:3"`
	Field      string `gorm:"uniqueIndex:idx_index_edges,priority:4"`
	Kind       string `gorm:"uniqueIndex:idx_index_edges,priority:5"`
}

func (edgeRow) TableName() string { return "index_edges" }

type metaRow struct {
	Key   string `gorm:"primaryKey"`
	Value string
}

func (metaRow) TableName() string { return "index_meta" }

// PathForWorktree returns the XDG user-cache path for one canonical worktree
// path. It refuses any cache location that resolves inside the repository.
func PathForWorktree(root string) (string, error) {
	_, dir, err := WorktreeIndexLocation(root)
	if err != nil {
		return "", err
	}
	if pathWithin(root, dir) {
		return "", fmt.Errorf("derived index directory resolves inside the worktree; set XDG_CACHE_HOME outside the repository")
	}
	return filepath.Join(dir, "index.sqlite"), nil
}

// WorktreeIndexLocation returns the canonical user-cache root and the lexical
// per-worktree index directory beneath it. Existing symlinks in the derived
// path are rejected instead of being resolved to a different destination.
func WorktreeIndexLocation(root string) (string, string, error) {
	root, err := canonicalExistingPath(root)
	if err != nil {
		return "", "", fmt.Errorf("resolve worktree root: %w", err)
	}
	cacheRoot, err := os.UserCacheDir()
	if err != nil {
		return "", "", fmt.Errorf("resolve user cache directory: %w", err)
	}
	cacheRoot, err = canonicalPathForCreate(cacheRoot)
	if err != nil {
		return "", "", fmt.Errorf("resolve user cache path: %w", err)
	}
	if pathWithin(root, cacheRoot) {
		return "", "", fmt.Errorf("user cache directory resolves inside the worktree; set XDG_CACHE_HOME outside the repository")
	}
	key := sha256.Sum256([]byte(root))
	dir := filepath.Join(cacheRoot, "dyad", "new", "index", fmt.Sprintf("%x", key[:]))
	if err := rejectIndexPathLinks(cacheRoot, dir); err != nil {
		return "", "", err
	}
	return cacheRoot, dir, nil
}

func rejectIndexPathLinks(cacheRoot, dir string) error {
	rel, err := filepath.Rel(cacheRoot, dir)
	if err != nil || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("derived index directory escapes the user cache root")
	}
	current := cacheRoot
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		current = filepath.Join(current, part)
		info, statErr := os.Lstat(current)
		if errors.Is(statErr, os.ErrNotExist) {
			continue
		}
		if statErr != nil {
			return fmt.Errorf("inspect derived index path %s: %w", current, statErr)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("derived index path component %s is a symlink", current)
		}
		if !info.IsDir() {
			return fmt.Errorf("derived index path component %s is not a directory", current)
		}
	}
	return nil
}

// Open opens or creates the derived index. A missing or corrupt database is
// recreated; all project content is then rebuilt by the index service.
func Open(ctx context.Context, root string) (*Store, error) {
	root, err := canonicalExistingPath(root)
	if err != nil {
		return nil, fmt.Errorf("resolve worktree root: %w", err)
	}
	path, err := PathForWorktree(root)
	if err != nil {
		return nil, err
	}
	if err := prepareIndexPath(path, root); err != nil {
		return nil, err
	}
	_, statErr := os.Lstat(path)
	missing := errors.Is(statErr, os.ErrNotExist)
	if statErr != nil && !missing {
		return nil, fmt.Errorf("inspect derived index file: %w", statErr)
	}
	if missing {
		// A deleted database can leave sidecars behind if a process was interrupted.
		// They belong to the disposable index and must not be replayed into a new DB.
		if err := removeCorruptFiles(path); err != nil {
			return nil, fmt.Errorf("remove orphaned derived index files: %w", err)
		}
	}
	store, err := openAt(ctx, path)
	if err == nil {
		store.rebuilt = missing
		return store, nil
	}
	if !isCorrupt(err) {
		return nil, err
	}
	if err := removeCorruptFiles(path); err != nil {
		return nil, fmt.Errorf("remove corrupt derived index: %w", err)
	}
	store, err = openAt(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("recreate corrupt derived index: %w", err)
	}
	store.rebuilt = true
	return store, nil
}

// Close closes the SQLite connection pool.
func (s *Store) Close() error {
	if s == nil || s.sql == nil {
		return nil
	}
	return s.sql.Close()
}

func openAt(ctx context.Context, path string) (*Store, error) {
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("index path %s is not a regular file", path)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("inspect index file: %w", err)
	}
	dsn := path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)"
	gormDB, err := gorm.Open(sqliteDriver.Open(dsn), &gorm.Config{Logger: logger.Discard, TranslateError: true})
	if err != nil {
		return nil, fmt.Errorf("open derived index: %w", err)
	}
	sqlDB, err := gormDB.DB()
	if err != nil {
		return nil, fmt.Errorf("get derived index connection pool: %w", err)
	}
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	store := &Store{gorm: gormDB, sql: sqlDB, path: path}
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping derived index: %w", err)
	}
	if err := store.checkIntegrity(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	if err := store.migrate(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	if err := store.checkFTSIntegrity(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("protect derived index file: %w", err)
	}
	return store, nil
}

func (s *Store) checkIntegrity(ctx context.Context) error {
	var result string
	if err := s.gorm.WithContext(ctx).Raw("PRAGMA quick_check").Scan(&result).Error; err != nil {
		return fmt.Errorf("check derived index integrity: %w", err)
	}
	if !strings.EqualFold(result, "ok") {
		return fmt.Errorf("%w: integrity check reported %q", errCorruptIndex, result)
	}
	return nil
}

func (s *Store) migrate(ctx context.Context) error {
	db := s.gorm.WithContext(ctx)
	if err := db.AutoMigrate(&fileRow{}, &parseCacheRow{}, &searchRow{}, &edgeRow{}, &metaRow{}); err != nil {
		return fmt.Errorf("migrate derived index: %w", err)
	}
	statements := []string{
		`CREATE VIRTUAL TABLE IF NOT EXISTS index_search_fts USING fts5(title, body, content='index_search_docs', content_rowid='rowid')`,
		`CREATE TRIGGER IF NOT EXISTS index_search_ai AFTER INSERT ON index_search_docs BEGIN INSERT INTO index_search_fts(rowid,title,body) VALUES (new.rowid,new.title,new.body); END`,
		`CREATE TRIGGER IF NOT EXISTS index_search_ad AFTER DELETE ON index_search_docs BEGIN INSERT INTO index_search_fts(index_search_fts,rowid,title,body) VALUES ('delete',old.rowid,old.title,old.body); END`,
		`CREATE TRIGGER IF NOT EXISTS index_search_au AFTER UPDATE ON index_search_docs BEGIN INSERT INTO index_search_fts(index_search_fts,rowid,title,body) VALUES ('delete',old.rowid,old.title,old.body); INSERT INTO index_search_fts(rowid,title,body) VALUES (new.rowid,new.title,new.body); END`,
	}
	for _, statement := range statements {
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("create full-text index: %w", err)
		}
	}
	// Databases created before the sealed column existed gained it via
	// AutoMigrate with NULL in every pre-existing row. NULL is neither
	// sealed nor unsealed: "sealed = 0" filters silently dropped those
	// documents from search and status counts, and Synchronize could not
	// repair them because a NULL scans back as false and compared equal.
	// Backfill them to unsealed (the only value possible before sealing
	// existed) on every open.
	for _, statement := range []string{
		`UPDATE index_files SET sealed = 0 WHERE sealed IS NULL`,
		`UPDATE index_search_docs SET sealed = 0 WHERE sealed IS NULL`,
	} {
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("backfill legacy sealed flags: %w", err)
		}
	}
	return nil
}

func (s *Store) checkFTSIntegrity(ctx context.Context) error {
	if err := s.gorm.WithContext(ctx).Exec(`INSERT INTO index_search_fts(index_search_fts) VALUES ('integrity-check')`).Error; err != nil {
		return fmt.Errorf("check full-text index integrity: %w", err)
	}
	return nil
}

func isCorrupt(err error) bool {
	if errors.Is(err, errCorruptIndex) {
		return true
	}
	var sqliteErr *moderncSQLite.Error
	if !errors.As(err, &sqliteErr) {
		return false
	}
	code := sqliteErr.Code() & 0xff
	return code == sqlite3.SQLITE_CORRUPT || code == sqlite3.SQLITE_NOTADB
}

func prepareIndexPath(path, root string) error {
	dir := filepath.Dir(path)
	canonicalDir, err := canonicalPathForCreate(dir)
	if err != nil {
		return fmt.Errorf("resolve derived index directory: %w", err)
	}
	if pathWithin(root, canonicalDir) {
		return fmt.Errorf("derived index directory resolves inside the worktree; set XDG_CACHE_HOME outside the repository")
	}
	dir = canonicalDir
	if pathWithin(root, dir) {
		return fmt.Errorf("derived index path resolves inside the worktree")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create derived index directory: %w", err)
	}
	if err := os.Chmod(canonicalDir, 0o700); err != nil {
		return fmt.Errorf("protect derived index directory: %w", err)
	}
	return nil
}

func removeCorruptFiles(path string) error {
	for _, candidate := range []string{path, path + "-wal", path + "-shm"} {
		info, err := os.Lstat(candidate)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return fmt.Errorf("refuse to remove non-regular index file %s", candidate)
		}
		if err := os.Remove(candidate); err != nil {
			return err
		}
	}
	return nil
}

func canonicalExistingPath(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", err
	}
	return filepath.Clean(resolved), nil
}

func canonicalPathForCreate(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	current := absolute
	var suffix []string
	for {
		resolved, resolveErr := filepath.EvalSymlinks(current)
		if resolveErr == nil {
			for index := len(suffix) - 1; index >= 0; index-- {
				resolved = filepath.Join(resolved, suffix[index])
			}
			return filepath.Clean(resolved), nil
		}
		if !errors.Is(resolveErr, os.ErrNotExist) {
			return "", resolveErr
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", fmt.Errorf("no existing parent directory for %s", path)
		}
		suffix = append(suffix, filepath.Base(current))
		current = parent
	}
}

func pathWithin(parent, candidate string) bool {
	relative, err := filepath.Rel(parent, candidate)
	return err == nil && (relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))))
}
