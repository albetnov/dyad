package sqlite

import (
	"context"
	"fmt"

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
	row := attachmentRowFromAttachment(a, indexedText)
	if err := gorm.G[attachmentRow](r.db).Create(ctx, &row); err != nil {
		return attachment.Attachment{}, translateError(err)
	}
	return r.Get(ctx, core.AttachmentID(row.ID))
}

// CreateRevision inserts a revision and marks supersedes as superseded by it
// in one transaction.
func (r *AttachmentRepository) CreateRevision(ctx context.Context, a attachment.Attachment, indexedText string, supersedes core.AttachmentID) (attachment.Attachment, error) {
	row := attachmentRowFromAttachment(a, indexedText)
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := gorm.G[attachmentRow](tx).Create(ctx, &row); err != nil {
			return err
		}
		// Compare-and-swap: a revision that already has a successor cannot
		// gain another one, so two writers branching from the same base cannot
		// orphan a revision from the chain.
		updated, err := gorm.G[attachmentRow](tx).
			Where("id = ? AND superseded_by_id IS NULL", int64(supersedes)).
			Update(ctx, "superseded_by_id", row.ID)
		if err != nil {
			return err
		}
		if updated == 0 {
			if _, err := gorm.G[attachmentRow](tx).Where("id = ?", int64(supersedes)).First(ctx); err != nil {
				return err
			}
			return fmt.Errorf("%w: attachment %s is already superseded", core.ErrConflict, supersedes)
		}
		return nil
	})
	if err != nil {
		return attachment.Attachment{}, translateError(err)
	}
	return r.Get(ctx, core.AttachmentID(row.ID))
}

// Supersede marks id as superseded by supersededBy.
func (r *AttachmentRepository) Supersede(ctx context.Context, id, supersededBy core.AttachmentID) error {
	updated, err := gorm.G[attachmentRow](r.db).
		Where("id = ?", int64(id)).
		Update(ctx, "superseded_by_id", int64(supersededBy))
	if err != nil {
		return translateError(err)
	}
	if updated == 0 {
		return core.ErrNotFound
	}
	return nil
}

// DeleteRevisions removes the given revisions and applies relinks to surviving
// revisions in one transaction, then returns the removed rows.
func (r *AttachmentRepository) DeleteRevisions(ctx context.Context, ids []core.AttachmentID, relinks map[core.AttachmentID]*core.AttachmentID) ([]attachment.Attachment, error) {
	if len(ids) == 0 {
		return nil, fmt.Errorf("%w: at least one attachment id is required", core.ErrInvalidInput)
	}
	raw := make([]int64, 0, len(ids))
	for _, id := range ids {
		raw = append(raw, int64(id))
	}

	var deleted []attachment.Attachment
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for id, successor := range relinks {
			value := any(optionalAttachmentID(successor))
			if successor == nil {
				value = gorm.Expr("NULL")
			}
			updated, err := gorm.G[attachmentRow](tx).
				Where("id = ?", int64(id)).
				Update(ctx, "superseded_by_id", value)
			if err != nil {
				return err
			}
			if updated == 0 {
				return core.ErrNotFound
			}
		}

		rows, err := gorm.G[attachmentRow](tx).Where("id IN ?", raw).Find(ctx)
		if err != nil {
			return err
		}
		if len(rows) != len(raw) {
			return core.ErrNotFound
		}
		if _, err := gorm.G[attachmentRow](tx).Where("id IN ?", raw).Delete(ctx); err != nil {
			return err
		}

		deleted = make([]attachment.Attachment, 0, len(rows))
		for _, row := range rows {
			deleted = append(deleted, attachmentFromRow(row))
		}
		return nil
	})
	if err != nil {
		return nil, translateError(err)
	}
	return deleted, nil
}

// Get returns an attachment by ID.
func (r *AttachmentRepository) Get(ctx context.Context, id core.AttachmentID) (attachment.Attachment, error) {
	row, err := gorm.G[attachmentRow](r.db).
		Where("id = ?", int64(id)).
		First(ctx)
	if err != nil {
		return attachment.Attachment{}, translateError(err)
	}
	found := []attachment.Attachment{attachmentFromRow(row)}
	if err := attachAttachmentTaskNumbers(ctx, r.db, found); err != nil {
		return attachment.Attachment{}, err
	}
	return found[0], nil
}

// List returns attachments for a project, optionally limited to one task and
// to current revisions.
func (r *AttachmentRepository) List(ctx context.Context, input attachment.ListInput) ([]attachment.Attachment, error) {
	query := gorm.G[attachmentRow](r.db).Where("project_id = ?", int64(input.ProjectID))
	if input.TaskID != nil {
		query = query.Where("task_id = ?", int64(*input.TaskID))
	}
	if !input.IncludeSuperseded {
		query = query.Where("superseded_by_id IS NULL")
	}

	rows, err := query.Order("id ASC").Find(ctx)
	if err != nil {
		return nil, translateError(err)
	}

	attachments := make([]attachment.Attachment, 0, len(rows))
	for _, row := range rows {
		attachments = append(attachments, attachmentFromRow(row))
	}
	if err := attachAttachmentTaskNumbers(ctx, r.db, attachments); err != nil {
		return nil, err
	}
	return attachments, nil
}

func attachmentRowFromAttachment(a attachment.Attachment, indexedText string) attachmentRow {
	kind := a.StorageKind
	if kind == "" {
		kind = attachment.StorageFull
	}
	return attachmentRow{
		ID:             int64(a.ID),
		ProjectID:      int64(a.ProjectID),
		TaskID:         optionalInt64(a.TaskID),
		Filename:       a.Filename,
		Path:           a.Path,
		MediaType:      a.MediaType,
		Size:           a.Size,
		Caption:        a.Caption,
		Content:        indexedText,
		CreatedAt:      a.CreatedAt,
		SupersededByID: optionalAttachmentID(a.SupersededByID),
		StorageKind:    string(kind),
		DeltaBaseID:    optionalAttachmentID(a.DeltaBaseID),
	}
}

func attachmentFromRow(row attachmentRow) attachment.Attachment {
	return attachment.Attachment{
		ID:             core.AttachmentID(row.ID),
		ProjectID:      core.ProjectID(row.ProjectID),
		TaskID:         int64TaskID(row.TaskID),
		Filename:       row.Filename,
		Path:           row.Path,
		MediaType:      row.MediaType,
		Size:           row.Size,
		Caption:        row.Caption,
		CreatedAt:      row.CreatedAt,
		SupersededByID: attachmentIDFromInt64(row.SupersededByID),
		StorageKind:    attachment.StorageKind(row.StorageKind),
		DeltaBaseID:    attachmentIDFromInt64(row.DeltaBaseID),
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

func optionalAttachmentID(id *core.AttachmentID) *int64 {
	if id == nil {
		return nil
	}
	value := int64(*id)
	return &value
}

func attachmentIDFromInt64(id *int64) *core.AttachmentID {
	if id == nil {
		return nil
	}
	value := core.AttachmentID(*id)
	return &value
}
