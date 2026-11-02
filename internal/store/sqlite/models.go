package sqlite

import "time"

// projectRow is the persistence representation of a project. Domain types live
// in feature packages and must not depend on GORM.
type projectRow struct {
	ID          int64     `gorm:"primaryKey;autoIncrement"`
	Name        string    `gorm:"not null"`
	Description string    `gorm:"not null;default:''"`
	RootPath    string    `gorm:"not null;uniqueIndex:idx_projects_root_path"`
	CreatedAt   time.Time `gorm:"not null"`
}

func (projectRow) TableName() string {
	return "projects"
}

// taskRow is the persistence representation of a task.
type taskRow struct {
	ID               int64   `gorm:"primaryKey;autoIncrement"`
	ProjectID        int64   `gorm:"not null;index:idx_tasks_project_status,priority:1"`
	Number           int64   `gorm:"not null;default:0"`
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

	CompletionRatio         *float64
	PartialReasonDecisionID *int64
	ReleaseID               *int64 `gorm:"index:idx_tasks_release_id"`
}

func (taskRow) TableName() string {
	return "tasks"
}

// taskPathScopeRow stores a task's relative path scope or glob.
type taskPathScopeRow struct {
	ID       int64  `gorm:"primaryKey;autoIncrement"`
	TaskID   int64  `gorm:"not null;uniqueIndex:idx_task_path_scopes_task_position,priority:1"`
	Position int    `gorm:"not null;uniqueIndex:idx_task_path_scopes_task_position,priority:2"`
	Scope    string `gorm:"not null;index:idx_task_path_scopes_scope"`
}

func (taskPathScopeRow) TableName() string {
	return "task_path_scopes"
}

// taskAcceptanceCriterionRow stores an ordered acceptance criterion.
type taskAcceptanceCriterionRow struct {
	ID        int64  `gorm:"primaryKey;autoIncrement"`
	TaskID    int64  `gorm:"not null;uniqueIndex:idx_task_acceptance_criteria_task_position,priority:1"`
	Position  int    `gorm:"not null;uniqueIndex:idx_task_acceptance_criteria_task_position,priority:2"`
	Text      string `gorm:"not null"`
	Satisfied bool   `gorm:"not null;default:false"`
}

func (taskAcceptanceCriterionRow) TableName() string {
	return "task_acceptance_criteria"
}
