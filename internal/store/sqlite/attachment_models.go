package sqlite

import "time"

// attachmentRow stores an attachment's metadata and the extracted text that
// feeds the full-text index.
type attachmentRow struct {
	ID        int64     `gorm:"primaryKey;autoIncrement"`
	ProjectID int64     `gorm:"not null;index:idx_attachments_project_task,priority:1"`
	TaskID    int64     `gorm:"not null;index:idx_attachments_project_task,priority:2"`
	Filename  string    `gorm:"not null"`
	Path      string    `gorm:"not null;uniqueIndex:idx_attachments_path"`
	MediaType string    `gorm:"not null"`
	Size      int64     `gorm:"not null"`
	Caption   string    `gorm:"not null;default:''"`
	Content   string    `gorm:"not null;default:''"`
	CreatedAt time.Time `gorm:"not null"`
}

func (attachmentRow) TableName() string {
	return "attachments"
}
