package hook

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// SessionState is ephemeral per-session hook bookkeeping: which managed
// documents were touched, their digests at the last clean full validation,
// and the diagnostic fingerprint already blocked on. It is dedup/trigger
// state only — it never carries a validation verdict.
type SessionState struct {
	Root               string            `json:"root"`
	SessionID          string            `json:"session_id"`
	Touched            map[string]string `json:"touched"`
	CleanDigests       map[string]string `json:"clean_digests"`
	BlockedFingerprint string            `json:"blocked_fingerprint,omitempty"`
}

// StateStore loads and saves SessionState.
type StateStore interface {
	Load(root, sessionID string) SessionState
	Save(state SessionState) error
}

// FileStore persists session states as one JSON file per (root, session)
// under an XDG state directory. Missing or corrupt files load as empty
// state so hooks degrade to stateless behavior instead of failing.
type FileStore struct {
	Dir string
}

// NewFileStore returns a FileStore rooted at dir (created on demand).
func NewFileStore(dir string) *FileStore {
	return &FileStore{Dir: dir}
}

func (s *FileStore) path(root, sessionID string) string {
	key := sha256.Sum256([]byte(root + "\x00" + sessionID))
	return filepath.Join(s.Dir, hex.EncodeToString(key[:])+".json")
}

func emptyState(root, sessionID string) SessionState {
	return SessionState{
		Root:         root,
		SessionID:    sessionID,
		Touched:      map[string]string{},
		CleanDigests: map[string]string{},
	}
}

// Load reads the state for root+session, or an empty state when the file is
// absent or corrupt.
func (s *FileStore) Load(root, sessionID string) SessionState {
	state := emptyState(root, sessionID)
	if s == nil || s.Dir == "" {
		return state
	}
	raw, err := os.ReadFile(s.path(root, sessionID))
	if err != nil {
		return state
	}
	var decoded SessionState
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded.Root != root || decoded.SessionID != sessionID {
		return state
	}
	if decoded.Touched == nil {
		decoded.Touched = map[string]string{}
	}
	if decoded.CleanDigests == nil {
		decoded.CleanDigests = map[string]string{}
	}
	return decoded
}

// Save atomically writes state, creating the directory (0700) and files
// (0600) privately, and prunes session files older than seven days.
func (s *FileStore) Save(state SessionState) error {
	if s == nil || s.Dir == "" {
		return nil
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	target := s.path(state.Root, state.SessionID)
	temp, err := os.CreateTemp(s.Dir, ".hook-state-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(0o600); err != nil {
		temp.Close()
		return err
	}
	if _, err := temp.Write(raw); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempName, target); err != nil {
		return err
	}
	s.prune()
	return nil
}

func (s *FileStore) prune() {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-7 * 24 * time.Hour)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err == nil && info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(s.Dir, entry.Name()))
		}
	}
}
