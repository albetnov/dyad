package project

import (
	"time"

	"github.com/albetnov/dyad/internal/core"
)

// Project is a registered repository.
type Project struct {
	ID   core.ProjectID
	Name string
	// Description is the project's Markdown cover text. It is authored on the
	// Glance page and travels with the project in exports.
	Description string
	RootPath    string
	CreatedAt   time.Time
}
