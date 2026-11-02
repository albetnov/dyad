package sqlite

import "time"

// releaseRow stores a release milestone and its passive Git metadata.
type releaseRow struct {
	ID           int64  `gorm:"primaryKey;autoIncrement"`
	ProjectID    int64  `gorm:"not null;uniqueIndex:idx_releases_project_version,priority:1"`
	Number       int64  `gorm:"not null;default:0"`
	Name         string `gorm:"not null"`
	VersionTag   string `gorm:"not null;uniqueIndex:idx_releases_project_version,priority:2"`
	GitCommit    string `gorm:"not null;default:''"`
	GitTag       string `gorm:"not null;default:''"`
	GitRemoteURL string `gorm:"not null;default:''"`
	Status       string `gorm:"not null;index:idx_releases_project_status,priority:2"`
	Forced       bool   `gorm:"not null;default:false"`
	CutAt        *time.Time
	CreatedAt    time.Time `gorm:"not null"`
	UpdatedAt    time.Time `gorm:"not null"`
}

func (releaseRow) TableName() string {
	return "releases"
}
