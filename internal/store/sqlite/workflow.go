package sqlite

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/bundle"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/workflow"
)

type mcpReplayRow struct {
	ProjectID   int64  `gorm:"primaryKey;autoIncrement:false"`
	Version     string `gorm:"primaryKey;size:16"`
	Operation   string `gorm:"primaryKey;size:64"`
	RequestID   string `gorm:"primaryKey;size:255"`
	RequestHash string `gorm:"not null;size:64"`
	Result      []byte `gorm:"not null"`
}

func (mcpReplayRow) TableName() string { return "mcp_replays" }

type workflowReplayRepository struct{ db *gorm.DB }

func (r workflowReplayRepository) Find(ctx context.Context, key workflow.ReplayKey) (workflow.ReplayRecord, bool, error) {
	row, err := gorm.G[mcpReplayRow](r.db).Where("project_id = ? AND version = ? AND operation = ? AND request_id = ?", int64(key.ProjectID), key.Version, key.Operation, key.RequestID).First(ctx)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return workflow.ReplayRecord{}, false, nil
		}
		return workflow.ReplayRecord{}, false, translateError(err)
	}
	return workflow.ReplayRecord{Hash: row.RequestHash, Result: row.Result}, true, nil
}
func (r workflowReplayRepository) Save(ctx context.Context, key workflow.ReplayKey, record workflow.ReplayRecord) error {
	row := mcpReplayRow{ProjectID: int64(key.ProjectID), Version: key.Version, Operation: key.Operation, RequestID: key.RequestID, RequestHash: record.Hash, Result: record.Result}
	if err := gorm.G[mcpReplayRow](r.db).Create(ctx, &row); err != nil {
		return translateError(err)
	}
	return nil
}

// WorkflowRunner provides transaction-bound domain services to compound MCP writes.
type WorkflowRunner struct {
	db            *gorm.DB
	clock         core.Clock
	ContextLoader func(context.Context, core.TaskID, *task.Service, *question.Service, *attachment.Service) (bundle.Bundle, error)
}

func NewWorkflowRunner(db *gorm.DB, clock core.Clock) *WorkflowRunner {
	if clock == nil {
		clock = core.SystemClock{}
	}
	return &WorkflowRunner{db: db, clock: clock}
}
func (r *WorkflowRunner) Run(ctx context.Context, fn func(workflow.UnitOfWork) error) error {
	if r == nil || r.db == nil {
		return fmt.Errorf("workflow transaction: nil database")
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		decisions := decision.NewService(NewDecisionRepository(tx), r.clock)
		tasks := task.NewService(NewTaskRepository(tx), decisions, NewReleaseRepository(tx), r.clock)
		releases := NewReleaseRepository(tx)
		questions := question.NewService(NewQuestionRepository(tx), tasks, releases, decisions, r.clock)
		attachments := attachment.NewService(NewAttachmentRepository(tx), tasks, r.clock, "")
		loadContext := func(ctx context.Context, id core.TaskID) (bundle.Bundle, error) {
			if r.ContextLoader != nil {
				return r.ContextLoader(ctx, id, tasks, questions, attachments)
			}
			return bundle.Build(ctx, id, tasks, questions, attachments)
		}
		return fn(workflow.UnitOfWork{Tasks: tasks, Decisions: decisions, Replay: workflowReplayRepository{db: tx}, LoadContext: loadContext})
	})
}
