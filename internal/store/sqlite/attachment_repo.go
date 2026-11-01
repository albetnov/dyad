package sqlite

import (
	"context"

	"gorm.io/gorm"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
)

// AttachmentRepository is the GORM-backed attachment repository.
type AttachmentRepository struct {
	db *gorm.DB
}

// NewAttachmentRepository constructs an attachment repository.
func NewAttachmentRepository(db *gorm.DB) *AttachmentRepository {
	return &AttachmentRepository{db: db}
}

var _ attachment.Repository = (*AttachmentRepository)(nil)

// Create inserts attachment metadata and the text indexed into search.
func (r *AttachmentRepository) Create(ctx context.Context, a attachment.Attachment, indexedText string) (attachment.Attachment, error) {
	row := attachmentRow{
		ProjectID: int64(a.ProjectID),
		TaskID:    optionalInt64(a.TaskID),
		Filename:  a.Filename,
		Path:      a.Path,
		MediaType: a.MediaType,
		Size:      a.Size,
		Caption:   a.Caption,
		Content:   indexedText,
		CreatedAt: a.CreatedAt,
	}
	if err := gorm.G[attachmentRow](r.db).Create(ctx, &row); err != nil {
		return attachment.Attachment{}, translateError(err)
	}
	return r.Get(ctx, core.AttachmentID(row.ID))
}

// Get returns an attachment by ID.
func (r *AttachmentRepository) Get(ctx context.Context, id core.AttachmentID) (attachment.Attachment, error) {
	row, err := gorm.G[attachmentRow](r.db).
		Where("id = ?", int64(id)).
		First(ctx)
	if err != nil {
		return attachment.Attachment{}, translateError(err)
	}
	return attachmentFromRow(row), nil
}

// List returns attachments for a project, optionally limited to one task.
func (r *AttachmentRepository) List(ctx context.Context, projectID core.ProjectID, taskID *core.TaskID) ([]attachment.Attachment, error) {
	query := gorm.G[attachmentRow](r.db).Where("project_id = ?", int64(projectID))
	if taskID != nil {
		query = query.Where("task_id = ?", int64(*taskID))
	}

	rows, err := query.Order("id ASC").Find(ctx)
	if err != nil {
		return nil, translateError(err)
	}

	attachments := make([]attachment.Attachment, 0, len(rows))
	for _, row := range rows {
		attachments = append(attachments, attachmentFromRow(row))
	}
	return attachments, nil
}

func attachmentFromRow(row attachmentRow) attachment.Attachment {
	return attachment.Attachment{
		ID:        core.AttachmentID(row.ID),
		ProjectID: core.ProjectID(row.ProjectID),
		TaskID:    int64TaskID(row.TaskID),
		Filename:  row.Filename,
		Path:      row.Path,
		MediaType: row.MediaType,
		Size:      row.Size,
		Caption:   row.Caption,
		CreatedAt: row.CreatedAt,
	}
}

func optionalInt64(id *core.TaskID) *int64 {
	if id == nil {
		return nil
	}
	value := int64(*id)
	return &value
}

func int64TaskID(id *int64) *core.TaskID {
	if id == nil {
		return nil
	}
	value := core.TaskID(*id)
	return &value
}
