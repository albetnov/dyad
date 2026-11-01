// Package attachment stores files in Dyad's central attachment directory and
// records the metadata that the search index and execution bundles need.
package attachment

import (
	"time"

	"github.com/albetnov/dyad/internal/core"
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
	Size      int64
	Caption   string
	CreatedAt time.Time
}

// OwnedByProject reports whether the file belongs to the project rather than a
// task.
func (a Attachment) OwnedByProject() bool {
	return a.TaskID == nil
}

// URI is the stable reference used in bundles and search results. The local
// path remains available for direct reads.
func (a Attachment) URI() string {
	return "dyad://attachment/" + a.ID.String()
}
