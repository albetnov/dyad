// Package attachment stores files in Dyad's central attachment directory and
// records the metadata that the search index and execution bundles need.
package attachment

import (
	"time"

	"github.com/albetnov/dyad/internal/core"
)

// StorageKind selects how a revision's bytes are stored.
type StorageKind string

const (
	// StorageFull stores the revision as a complete file.
	StorageFull StorageKind = "full"
	// StorageDelta stores the revision as a patch over its base revision.
	StorageDelta StorageKind = "delta"
)

// Attachment is a file stored for a project task or for the project itself.
type Attachment struct {
	ID        core.AttachmentID
	ProjectID core.ProjectID
	// TaskID is the owning task, or nil when the file belongs to the project.
	TaskID    *core.TaskID
	Filename  string
	Path      string
	MediaType string
	// Size is the logical content size, before delta compression.
	Size      int64
	Caption   string
	CreatedAt time.Time

	// SupersededByID is the newer revision of this file, or nil when this is
	// the current revision.
	SupersededByID *core.AttachmentID
	// TaskNumber is the owning task's project-local number, resolved on read
	// for display.
	TaskNumber *core.TaskNumber
	// StorageKind is StorageFull for a complete file and StorageDelta for a
	// patch over DeltaBaseID.
	StorageKind StorageKind
	// DeltaBaseID is the revision a delta applies to.
	DeltaBaseID *core.AttachmentID
}

// OwnedByProject reports whether the file belongs to the project rather than a
// task.
func (a Attachment) OwnedByProject() bool {
	return a.TaskID == nil
}

// Superseded reports whether a newer revision replaced this one.
func (a Attachment) Superseded() bool {
	return a.SupersededByID != nil
}

// IsDelta reports whether the stored file is a patch over another revision.
func (a Attachment) IsDelta() bool {
	return a.StorageKind == StorageDelta
}

// URI is the stable reference used in bundles and search results. It resolves
// through the MCP resource template and the get_attachment tool, so a reader
// never needs the host path.
func (a Attachment) URI() string {
	return uriPrefix + a.ID.String()
}
