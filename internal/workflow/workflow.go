// Package workflow owns compound ledger operations and their replay contract.
package workflow

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/albetnov/dyad/internal/bundle"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/task"
)

type ReplayKey struct {
	ProjectID                     core.ProjectID
	Version, Operation, RequestID string
}
type ReplayRecord struct {
	Hash   string
	Result []byte
}
type ReplayStore interface {
	Find(context.Context, ReplayKey) (ReplayRecord, bool, error)
	Save(context.Context, ReplayKey, ReplayRecord) error
}
type UnitOfWork struct {
	Tasks           *task.Service
	Decisions       *decision.Service
	Replay          ReplayStore
	ValidateContext func(context.Context, core.TaskID) error
	LoadContext     func(context.Context, core.TaskID) (bundle.Bundle, error)
}
type Transaction interface {
	Run(context.Context, func(UnitOfWork) error) error
}

type Service struct {
	tx   Transaction
	hook core.ChangeHook
}

func New(tx Transaction) *Service                  { return &Service{tx: tx} }
func (s *Service) SetChangeHook(h core.ChangeHook) { s.hook = h }

type StartInput struct {
	ProjectID core.ProjectID
	TaskID    core.TaskID
	RequestID string
	Agent     task.AgentInfo
}

func (s *Service) Start(ctx context.Context, in StartInput) (task.Task, bundle.Bundle, error) {
	if strings.TrimSpace(in.RequestID) == "" {
		return task.Task{}, bundle.Bundle{}, fmt.Errorf("%w: request_id is required", core.ErrInvalidInput)
	}
	in.RequestID = strings.TrimSpace(in.RequestID)
	key := ReplayKey{in.ProjectID, "2", "start_task", in.RequestID}
	type startResult struct {
		Task    task.Task
		Context bundle.Bundle
	}
	var result startResult
	replayed := false
	err := s.tx.Run(ctx, func(u UnitOfWork) error {
		var replayErr error
		result, replayed, replayErr = replay(ctx, u.Replay, key, in, func() (startResult, error) {
			current, err := u.Tasks.Get(ctx, in.TaskID)
			if err != nil {
				return startResult{}, err
			}
			if current.ProjectID != in.ProjectID {
				return startResult{}, core.ErrNotFound
			}
			claimed, err := u.Tasks.Claim(ctx, task.ClaimInput{TaskID: in.TaskID, Agent: in.Agent})
			if err != nil {
				return startResult{}, err
			}
			var contextBundle bundle.Bundle
			if u.LoadContext != nil {
				contextBundle, err = u.LoadContext(ctx, claimed.ID)
			} else if u.ValidateContext != nil {
				err = u.ValidateContext(ctx, claimed.ID)
			}
			if err != nil {
				return startResult{}, err
			}
			return startResult{Task: claimed, Context: contextBundle}, nil
		})
		return replayErr
	})
	if err == nil && !replayed {
		s.hook.Notify(ctx, in.ProjectID)
	}
	return result.Task, result.Context, err
}

type CreateStartInput struct {
	ProjectID core.ProjectID
	RequestID string
	Add       task.AddInput
	Agent     task.AgentInfo
}

func (s *Service) CreateStart(ctx context.Context, in CreateStartInput) (task.Task, bundle.Bundle, error) {
	if strings.TrimSpace(in.RequestID) == "" {
		return task.Task{}, bundle.Bundle{}, fmt.Errorf("%w: request_id is required", core.ErrInvalidInput)
	}
	in.RequestID = strings.TrimSpace(in.RequestID)
	in.Add.ProjectID = in.ProjectID
	key := ReplayKey{in.ProjectID, "2", "create_task_start", in.RequestID}
	type startResult struct {
		Task    task.Task
		Context bundle.Bundle
	}
	var result startResult
	replayed := false
	err := s.tx.Run(ctx, func(u UnitOfWork) error {
		var e error
		result, replayed, e = replay(ctx, u.Replay, key, in, func() (startResult, error) {
			created, err := u.Tasks.Add(ctx, in.Add)
			if err != nil {
				return startResult{}, err
			}
			claimed, err := u.Tasks.Claim(ctx, task.ClaimInput{TaskID: created.ID, Agent: in.Agent})
			if err != nil {
				return startResult{}, err
			}
			var contextBundle bundle.Bundle
			if u.LoadContext != nil {
				contextBundle, err = u.LoadContext(ctx, claimed.ID)
			} else if u.ValidateContext != nil {
				err = u.ValidateContext(ctx, claimed.ID)
			}
			if err != nil {
				return startResult{}, err
			}
			return startResult{Task: claimed, Context: contextBundle}, nil
		})
		return e
	})
	if err == nil && !replayed {
		s.hook.Notify(ctx, in.ProjectID)
	}
	return result.Task, result.Context, err
}

type CompleteInput struct {
	ProjectID          core.ProjectID
	TaskID             core.TaskID
	RequestID, Summary string
	Criteria           *[]task.AcceptanceCriterion
}

func (s *Service) Complete(ctx context.Context, in CompleteInput) (task.Task, error) {
	if strings.TrimSpace(in.RequestID) == "" || strings.TrimSpace(in.Summary) == "" {
		return task.Task{}, fmt.Errorf("%w: request_id and summary are required", core.ErrInvalidInput)
	}
	in.RequestID = strings.TrimSpace(in.RequestID)
	in.Summary = strings.TrimSpace(in.Summary)
	key := ReplayKey{in.ProjectID, "2", "complete_task", in.RequestID}
	var result task.Task
	replayed := false
	err := s.tx.Run(ctx, func(u UnitOfWork) error {
		var e error
		result, replayed, e = replay(ctx, u.Replay, key, in, func() (task.Task, error) {
			current, err := u.Tasks.Get(ctx, in.TaskID)
			if err != nil {
				return task.Task{}, err
			}
			if current.ProjectID != in.ProjectID {
				return task.Task{}, core.ErrNotFound
			}
			criteria := current.AcceptanceCriteria
			if in.Criteria != nil {
				criteria = *in.Criteria
			}
			for _, c := range criteria {
				if !c.Satisfied {
					return task.Task{}, fmt.Errorf("%w: %s", core.ErrUnmetCriteria, c.Text)
				}
			}
			if in.Criteria != nil {
				if _, err = u.Tasks.UpdateInfo(ctx, task.UpdateInfoInput{TaskID: in.TaskID, AcceptanceCriteria: in.Criteria}); err != nil {
					return task.Task{}, err
				}
			}
			return u.Tasks.UpdateStatus(ctx, task.UpdateStatusInput{TaskID: in.TaskID, Status: task.StatusDone, Summary: strings.TrimSpace(in.Summary)})
		})
		return e
	})
	if err == nil && !replayed {
		s.hook.Notify(ctx, in.ProjectID)
	}
	return result, err
}

// CompleteStatus applies v2 completion checks and the status transition in one transaction.
func (s *Service) CompleteStatus(ctx context.Context, projectID core.ProjectID, taskID core.TaskID, summary string) (task.Task, error) {
	var result task.Task
	err := s.tx.Run(ctx, func(u UnitOfWork) error {
		current, err := u.Tasks.Get(ctx, taskID)
		if err != nil {
			return err
		}
		if current.ProjectID != projectID {
			return core.ErrNotFound
		}
		for _, criterion := range current.AcceptanceCriteria {
			if !criterion.Satisfied {
				return fmt.Errorf("%w: %s", core.ErrUnmetCriteria, criterion.Text)
			}
		}
		result, err = u.Tasks.UpdateStatus(ctx, task.UpdateStatusInput{TaskID: taskID, Status: task.StatusDone, Summary: strings.TrimSpace(summary)})
		return err
	})
	if err == nil {
		s.hook.Notify(ctx, projectID)
	}
	return result, err
}

type RecordDecisionInput struct {
	ProjectID    core.ProjectID
	RequestID    string
	Create       decision.CreateInput
	Status       decision.Status
	SupersedesID *core.DecisionID
}

func (s *Service) RecordDecision(ctx context.Context, in RecordDecisionInput) (decision.Decision, error) {
	if strings.TrimSpace(in.RequestID) == "" {
		return decision.Decision{}, fmt.Errorf("%w: request_id is required", core.ErrInvalidInput)
	}
	in.RequestID = strings.TrimSpace(in.RequestID)
	in.Create.ProjectID = in.ProjectID
	key := ReplayKey{in.ProjectID, "2", "record_decision", in.RequestID}
	var result decision.Decision
	replayed := false
	err := s.tx.Run(ctx, func(u UnitOfWork) error {
		var e error
		result, replayed, e = replay(ctx, u.Replay, key, in, func() (decision.Decision, error) {
			in.Create.ProjectID = in.ProjectID
			if in.SupersedesID != nil && in.Status != decision.StatusAccepted {
				return decision.Decision{}, fmt.Errorf("%w: supersedes_id requires accepted status", core.ErrInvalidInput)
			}
			if in.Status == decision.StatusAccepted {
				created, err := u.Decisions.CreateAccepted(ctx, in.Create)
				if err != nil {
					return decision.Decision{}, err
				}
				if in.SupersedesID != nil {
					if _, err = u.Decisions.Supersede(ctx, *in.SupersedesID, created.ID); err != nil {
						return decision.Decision{}, err
					}
				}
				return created, nil
			}
			if in.Status != decision.StatusProposed {
				return decision.Decision{}, fmt.Errorf("%w: invalid decision status", core.ErrInvalidInput)
			}
			return u.Decisions.Create(ctx, in.Create)
		})
		return e
	})
	if err == nil && !replayed {
		s.hook.Notify(ctx, in.ProjectID)
	}
	return result, err
}

func replay[T any](ctx context.Context, store ReplayStore, key ReplayKey, input any, write func() (T, error)) (T, bool, error) {
	var zero T
	encoded, err := json.Marshal(input)
	if err != nil {
		return zero, false, err
	}
	sum := sha256.Sum256(encoded)
	hash := hex.EncodeToString(sum[:])
	old, ok, err := store.Find(ctx, key)
	if err != nil {
		return zero, false, err
	}
	if ok {
		if old.Hash != hash {
			return zero, true, core.ErrConflict
		}
		if err := json.Unmarshal(old.Result, &zero); err != nil {
			return zero, true, fmt.Errorf("decode replay result: %w", err)
		}
		return zero, true, nil
	}
	result, err := write()
	if err != nil {
		return zero, false, err
	}
	payload, err := json.Marshal(result)
	if err != nil {
		return zero, false, err
	}
	if err := store.Save(ctx, key, ReplayRecord{Hash: hash, Result: payload}); err != nil {
		return zero, false, err
	}
	return result, false, nil
}
