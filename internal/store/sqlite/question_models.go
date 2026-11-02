package sqlite

import "time"

// questionRow stores a contextual open question.
type questionRow struct {
	ID                   int64  `gorm:"primaryKey;autoIncrement"`
	ProjectID            int64  `gorm:"not null;index:idx_questions_project_status,priority:1"`
	Number               int64  `gorm:"not null;default:0"`
	TaskID               *int64 `gorm:"index:idx_questions_task_id"`
	ReleaseID            *int64 `gorm:"index:idx_questions_release_id"`
	Question             string `gorm:"not null"`
	Context              string `gorm:"not null;default:''"`
	Priority             string `gorm:"not null;index:idx_questions_priority"`
	Status               string `gorm:"not null;index:idx_questions_project_status,priority:2"`
	ResolutionDecisionID *int64 `gorm:"index:idx_questions_resolution_decision_id"`
	ResolvedAt           *time.Time
	CreatedAt            time.Time `gorm:"not null"`
	UpdatedAt            time.Time `gorm:"not null"`
}

func (questionRow) TableName() string {
	return "questions"
}

// questionPathScopeRow stores a question's relative path scope or glob.
type questionPathScopeRow struct {
	ID         int64  `gorm:"primaryKey;autoIncrement"`
	QuestionID int64  `gorm:"not null;uniqueIndex:idx_question_path_scopes_question_position,priority:1"`
	Position   int    `gorm:"not null;uniqueIndex:idx_question_path_scopes_question_position,priority:2"`
	Scope      string `gorm:"not null;index:idx_question_path_scopes_scope"`
}

func (questionPathScopeRow) TableName() string {
	return "question_path_scopes"
}
