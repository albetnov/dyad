package sqlite

import "time"

// decisionRow stores an architectural decision record. Options are persisted as
// JSON because they are ordered display content, not query dimensions.
type decisionRow struct {
	ID             int64  `gorm:"primaryKey;autoIncrement"`
	ProjectID      int64  `gorm:"not null;index:idx_decisions_project_status,priority:1"`
	Number         int64  `gorm:"not null;default:0"`
	Title          string `gorm:"not null"`
	Context        string `gorm:"not null;default:''"`
	OptionsJSON    string `gorm:"not null;default:'[]'"`
	Decision       string `gorm:"not null;default:''"`
	Consequences   string `gorm:"not null;default:''"`
	Status         string `gorm:"not null;index:idx_decisions_project_status,priority:2"`
	SupersedesID   *int64 `gorm:"index:idx_decisions_supersedes_id"`
	SupersededByID *int64 `gorm:"index:idx_decisions_superseded_by_id"`
	DecidedAt      *time.Time
	SupersededAt   *time.Time
	CreatedAt      time.Time `gorm:"not null"`
	UpdatedAt      time.Time `gorm:"not null"`
}

func (decisionRow) TableName() string {
	return "decisions"
}

// decisionPathScopeRow stores a decision's relative path scope or glob.
type decisionPathScopeRow struct {
	ID         int64  `gorm:"primaryKey;autoIncrement"`
	DecisionID int64  `gorm:"not null;uniqueIndex:idx_decision_path_scopes_decision_position,priority:1"`
	Position   int    `gorm:"not null;uniqueIndex:idx_decision_path_scopes_decision_position,priority:2"`
	Scope      string `gorm:"not null;index:idx_decision_path_scopes_scope"`
}

func (decisionPathScopeRow) TableName() string {
	return "decision_path_scopes"
}
