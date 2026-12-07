// Package coordination contains the new Dyad's local ownership and guarded
// lifecycle domain. Repository documents remain the source of task state.
package coordination

import (
	"sort"
	"strings"
	"time"

	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/workspace"
)

// Lease is the local ownership record associated with one canonical task ID.
// Expired leases remain records until an operator explicitly recovers them.
type Lease struct {
	TaskID     string    `json:"task_id"`
	LeaseID    string    `json:"lease_id"`
	WorktreeID string    `json:"worktree_id"`
	SessionID  string    `json:"session_id"`
	TaskDigest string    `json:"task_digest"`
	AcquiredAt time.Time `json:"acquired_at"`
	Heartbeat  time.Time `json:"heartbeat_at"`
	ExpiresAt  time.Time `json:"expires_at"`
}

// Stale reports whether a lease has passed its renewal deadline. A stale
// lease is unverified and continues to reserve its task until explicit
// recovery; expiration never makes the task claimable by itself.
func (l Lease) Stale(now time.Time) bool {
	return !l.ExpiresAt.IsZero() && !now.Before(l.ExpiresAt)
}

// TaskReadiness describes whether one current task may be claimed.
type TaskReadiness struct {
	ID         string   `json:"id"`
	Path       string   `json:"path"`
	Title      string   `json:"title"`
	Status     string   `json:"status"`
	DependsOn  []string `json:"depends_on"`
	Ready      bool     `json:"ready"`
	Reasons    []string `json:"reasons,omitempty"`
	Claimed    bool     `json:"claimed"`
	ClaimStale bool     `json:"claim_stale,omitempty"`
	TaskDigest string   `json:"task_digest,omitempty"`
}

// Readiness is derived from a fresh workspace snapshot and local lease state.
// Valid is the workspace-level validation result; Tasks still reports
// individually ineligible tasks when unrelated documents are invalid.
type Readiness struct {
	Root        string                `json:"root"`
	WorkspaceID string                `json:"workspace_id,omitempty"`
	Valid       bool                  `json:"valid"`
	Tasks       []TaskReadiness       `json:"tasks"`
	Diagnostics []document.Diagnostic `json:"diagnostics"`
}

// ComputeReadiness derives claimable tasks from the current filesystem view.
// Only valid, unassigned tasks whose dependencies are done and which have no
// lease are ready. Parent relationships do not satisfy dependencies.
func ComputeReadiness(snapshot workspace.Snapshot, leases map[string]Lease, now time.Time) Readiness {
	result := Readiness{
		Root:        snapshot.Report.Root,
		WorkspaceID: snapshot.Report.WorkspaceID,
		Valid:       snapshot.Report.Valid,
		Tasks:       make([]TaskReadiness, 0),
		Diagnostics: append([]document.Diagnostic(nil), snapshot.Report.Diagnostics...),
	}

	files := make(map[string]workspace.SourceFile, len(snapshot.Files))
	for _, file := range snapshot.Files {
		files[file.Path] = file
	}
	errorsByPath := make(map[string][]string)
	for _, diagnostic := range snapshot.Report.Diagnostics {
		if diagnostic.Severity == document.SeverityError {
			errorsByPath[diagnostic.Path] = append(errorsByPath[diagnostic.Path], diagnostic.Code)
		}
	}

	documents := make(map[string]document.Document, len(snapshot.Documents))
	for _, doc := range snapshot.Documents {
		documents[doc.ID] = doc
	}
	for _, doc := range snapshot.Documents {
		if doc.Kind != document.KindTask {
			continue
		}
		status, _ := doc.Fields["status"].(string)
		title, _ := doc.Fields["title"].(string)
		dependencies := stringList(doc.Fields["depends_on"])
		file := files[doc.Path]
		item := TaskReadiness{
			ID:         doc.ID,
			Path:       doc.Path,
			Title:      title,
			Status:     status,
			DependsOn:  dependencies,
			Ready:      true,
			TaskDigest: file.Digest,
		}
		if !file.Valid || len(errorsByPath[doc.Path]) > 0 {
			item.Reasons = append(item.Reasons, "task document is invalid")
		}
		if status != "unassigned" {
			item.Reasons = append(item.Reasons, "task status is not unassigned")
		}
		for _, dependencyID := range dependencies {
			dependency, exists := documents[dependencyID]
			if !exists || dependency.Kind != document.KindTask {
				item.Reasons = append(item.Reasons, "dependency "+dependencyID+" is unavailable")
				continue
			}
			dependencyStatus, _ := dependency.Fields["status"].(string)
			dependencyFile := files[dependency.Path]
			if dependencyStatus != "done" || !dependencyFile.Valid || len(errorsByPath[dependency.Path]) > 0 {
				item.Reasons = append(item.Reasons, "dependency "+dependencyID+" is not complete")
			}
		}
		if lease, claimed := leases[doc.ID]; claimed {
			item.Claimed = true
			item.ClaimStale = lease.Stale(now)
			if item.ClaimStale {
				item.Reasons = append(item.Reasons, "ownership lease is stale and requires explicit recovery")
			} else {
				item.Reasons = append(item.Reasons, "task has an active ownership lease")
			}
		}
		item.Ready = len(item.Reasons) == 0
		result.Tasks = append(result.Tasks, item)
	}
	sort.Slice(result.Tasks, func(i, j int) bool { return result.Tasks[i].ID < result.Tasks[j].ID })
	return result
}

func stringList(value any) []string {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
			result = append(result, text)
		}
	}
	return result
}
