package export

import (
	"context"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/task"
)

// Dataset is a project's full normalized graph.
type Dataset struct {
	Project     project.Project
	Releases    []release.Release
	Decisions   []decision.Decision
	Tasks       []task.Task
	Questions   []question.Question
	Attachments []attachment.Attachment
}

// Inventory reports which project owns each existing record ID and the
// highest ID in every record family. The Number maps hold the target project's
// existing per-project numbers and the keys they belong to.
type Inventory struct {
	ReleaseOwners    map[core.ReleaseID]core.ProjectID
	DecisionOwners   map[core.DecisionID]core.ProjectID
	TaskOwners       map[core.TaskID]core.ProjectID
	QuestionOwners   map[core.QuestionID]core.ProjectID
	AttachmentOwners map[core.AttachmentID]core.ProjectID

	ReleaseNumbers  map[core.ReleaseNumber]core.ReleaseID
	DecisionNumbers map[core.DecisionNumber]core.DecisionID
	TaskNumbers     map[core.TaskNumber]core.TaskID
	QuestionNumbers map[core.QuestionNumber]core.QuestionID

	MaxReleaseID    core.ReleaseID
	MaxDecisionID   core.DecisionID
	MaxTaskID       core.TaskID
	MaxQuestionID   core.QuestionID
	MaxAttachmentID core.AttachmentID
}

// Action is the persistence operation chosen for one imported record.
type Action int

const (
	// ActionInsert creates a record that is missing locally.
	ActionInsert Action = iota
	// ActionUpdate replaces an existing target-project record.
	ActionUpdate
	// ActionSkip leaves an existing target-project record untouched.
	ActionSkip
)

// Record pairs an imported value with the operation that applies it.
type Record[T any] struct {
	Action Action
	Value  T
}

// AttachmentRecord carries the metadata and indexed text for one attachment.
type AttachmentRecord struct {
	Action      Action
	Value       attachment.Attachment
	IndexedText string
}

// Plan is one atomic import. All values already carry their final local IDs
// and the target project ID.
type Plan struct {
	ProjectID core.ProjectID

	// ProjectDescription replaces the target project's Markdown cover when
	// non-nil. Nil leaves the local description untouched.
	ProjectDescription *string

	// Replace deletes every record and structured context row owned by the
	// target project before inserting the snapshot graph.
	Replace bool

	Releases    []Record[release.Release]
	Decisions   []Record[decision.Decision]
	Tasks       []Record[task.Task]
	Questions   []Record[question.Question]
	Attachments []AttachmentRecord
}

// Repository loads normalized graphs and applies import plans atomically.
type Repository interface {
	// Load returns one project and all of its records ordered by ID.
	Load(ctx context.Context, projectID core.ProjectID) (Dataset, error)

	// Inventory reports record owners, the target project's existing numbers,
	// and the maximum ID of every stored record.
	Inventory(ctx context.Context, target core.ProjectID) (Inventory, error)

	// Apply writes an import plan in a single transaction.
	Apply(ctx context.Context, plan Plan) error
}
