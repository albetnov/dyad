// Package attachment stores files in Dyad's central attachment directory and
// records the metadata that the search index and execution bundles need.
package attachment

import (
	"time"

	"github.com/albetnov/dyad/internal/core"
)

// Attachment is a file stored for a project task.
type Attachment struct {
	ID        core.AttachmentID
	ProjectID core.ProjectID
	TaskID    core.TaskID
	Filename  string
	Path      string
	MediaType string
	Size      int64
	Caption   string
	CreatedAt time.Time
}

// URI is the stable reference used in bundles and search results. The local
// path remains available for direct reads.
func (a Attachment) URI() string {
	return "dyad://attachment/" + a.ID.String()
}
