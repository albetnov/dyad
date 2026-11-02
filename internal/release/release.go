// Package release models milestone releases and their guarded cut.
package release

import (
	"fmt"
	"strings"
	"time"

	"github.com/albetnov/dyad/internal/core"
)

// Status is a release milestone's lifecycle state.
type Status string

const (
	// StatusPlanned marks a declared milestone that has not been cut.
	StatusPlanned Status = "planned"
	// StatusCut marks a milestone that was cut, subject to the critical-question
	// guardrail.
	StatusCut Status = "cut"
)

// String returns the persisted status value.
func (s Status) String() string {
	return string(s)
}

// Valid reports whether s is a known release status.
func (s Status) Valid() bool {
	return s == StatusPlanned || s == StatusCut
}

// ParseStatus parses a case-insensitive release status.
func ParseStatus(value string) (Status, error) {
	status := Status(strings.ToLower(strings.TrimSpace(value)))
	if !status.Valid() {
		return "", fmt.Errorf("%w: invalid release status %q", core.ErrInvalidInput, value)
	}
	return status, nil
}

// Release is a milestone grouping tasks and questions with passive Git
// metadata. Git values are caller-supplied; Dyad never runs Git for them.
type Release struct {
	ID           core.ReleaseID
	ProjectID    core.ProjectID
	Number       core.ReleaseNumber
	Name         string
	VersionTag   string
	GitCommit    string
	GitTag       string
	GitRemoteURL string
	Status       Status

	// Forced reports that the cut overrode open critical questions.
	Forced bool
	CutAt  *time.Time

	CreatedAt time.Time
	UpdatedAt time.Time
}

// Blocker is an open critical question that prevents cutting a release.
type Blocker struct {
	QuestionID core.QuestionID
	TaskID     *core.TaskID
	Question   string

	// QuestionNumber and TaskNumber are display values resolved from the
	// loaded question.
	QuestionNumber core.QuestionNumber
	TaskNumber     *core.TaskNumber
}

// Detail is a release with the blockers that currently affect its cut.
type Detail struct {
	Release  Release
	Blockers []Blocker
}
