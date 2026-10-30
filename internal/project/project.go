package project

import (
	"time"

	"github.com/albetnov/dyad/internal/core"
)

// Project is a registered repository.
type Project struct {
	ID        core.ProjectID
	Name      string
	RootPath  string
	CreatedAt time.Time
}
