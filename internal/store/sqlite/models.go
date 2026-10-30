package sqlite

import "time"

// projectRow is the persistence representation of a project. Domain types live
// in feature packages and must not depend on GORM.
type projectRow struct {
	ID        int64     `gorm:"primaryKey;autoIncrement"`
	Name      string    `gorm:"not null"`
	RootPath  string    `gorm:"not null;uniqueIndex:idx_projects_root_path"`
	CreatedAt time.Time `gorm:"not null"`
}

func (projectRow) TableName() string {
	return "projects"
}

// taskRow is the persistence representation of a task.
type taskRow struct {
	ID               int64   `gorm:"primaryKey;autoIncrement"`
	ProjectID        int64   `gorm:"not null;index:idx_tasks_project_status,priority:1"`
	ParentID         *int64  `gorm:"index:idx_tasks_parent_id"`
	Title            string  `gorm:"not null"`
	Description      string  `gorm:"not null;default:''"`
	Status           string  `gorm:"not null;index:idx_tasks_project_status,priority:2"`
	ClaimedBy        *string `gorm:"index:idx_tasks_claimed_by"`
	ClaimedByHarness *string
	ClaimedByModel   *string
	ClaimedBySession *string
	ClaimedAt        *time.Time
	LastSummary      string    `gorm:"not null;default:''"`
	CreatedAt        time.Time `gorm:"not null"`
	UpdatedAt        time.Time `gorm:"not null"`
}

func (taskRow) TableName() string {
	return "tasks"
}
