package workflow_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"gorm.io/gorm/logger"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/bundle"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/store/sqlite"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/workflow"
)

func TestReplaySurvivesServiceRecreationAndFailuresAreNotStored(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "ledger.db")
	db, err := sqlite.Open(ctx, sqlite.Options{Path: path, Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	projects := sqlite.NewProjectRepository(db.Gorm)
	p, err := projects.Upsert(ctx, project.Project{Name: "one", RootPath: "/tmp/workflow-one"})
	if err != nil {
		t.Fatal(err)
	}
	ds := decision.NewService(sqlite.NewDecisionRepository(db.Gorm), nil)
	ts := task.NewService(sqlite.NewTaskRepository(db.Gorm), ds, sqlite.NewReleaseRepository(db.Gorm), nil)
	item, err := ts.Add(ctx, task.AddInput{ProjectID: p.ID, Title: "replay", AcceptanceCriteria: []task.AcceptanceCriterion{{Text: "checked"}}})
	if err != nil {
		t.Fatal(err)
	}
	runner := sqlite.NewWorkflowRunner(db.Gorm, nil)
	runner.ContextLoader = func(context.Context, core.TaskID, *task.Service, *question.Service, *attachment.Service) (bundle.Bundle, error) {
		return bundle.Bundle{}, errors.New("context read failed")
	}
	firstService := workflow.New(runner)
	in := workflow.StartInput{ProjectID: p.ID, TaskID: item.ID, RequestID: "start-key", Agent: task.AgentInfo{Label: "agent", SessionID: "session-before-restart"}}
	if _, _, err := firstService.Start(ctx, in); err == nil {
		t.Fatal("Start succeeded despite context assembly failure")
	}
	unchanged, err := ts.Get(ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.ClaimedAt != nil || unchanged.Status != task.StatusUnassigned {
		t.Fatalf("failed start left claim behind: %+v", unchanged)
	}
	parent, err := ts.Add(ctx, task.AddInput{ProjectID: p.ID, Title: "reopen parent"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ts.Claim(ctx, task.ClaimInput{TaskID: parent.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := ts.Add(ctx, task.AddInput{ProjectID: p.ID, ParentID: &parent.ID, Title: "original child"}); err != nil {
		t.Fatal(err)
	}
	if _, err := ts.UpdateStatus(ctx, task.UpdateStatusInput{TaskID: parent.ID, Status: task.StatusDone, Summary: "previous completion"}); err != nil {
		t.Fatal(err)
	}
	reopen := workflow.ReopenInput{
		ProjectID: p.ID, TaskID: parent.ID, RequestID: "reopen-start-key",
		Reason: "context failure should roll back", Start: true,
	}
	if _, err := firstService.Reopen(ctx, reopen); err == nil {
		t.Fatal("Reopen succeeded despite context assembly failure")
	}
	unchanged, err = ts.Get(ctx, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.Status != task.StatusDone {
		t.Fatalf("failed reopen left parent active: %+v", unchanged)
	}
	allTasks, err := ts.List(ctx, task.ListInput{ProjectID: p.ID})
	if err != nil || len(allTasks) != 3 {
		t.Fatalf("failed reopen task count = %d, error %v; want no child persisted", len(allTasks), err)
	}
	runner.ContextLoader = nil
	started, _, err := firstService.Start(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := firstService.Reopen(ctx, reopen)
	if err != nil {
		t.Fatal(err)
	}
	if !reopened.FollowUp || reopened.Task.Status != task.StatusUnassigned || reopened.WorkTask.Status != task.StatusInProgress {
		t.Fatalf("successful reopen after retry = %+v", reopened)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = sqlite.Open(ctx, sqlite.Options{Path: path, Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	runner = sqlite.NewWorkflowRunner(db.Gorm, nil)
	ds = decision.NewService(sqlite.NewDecisionRepository(db.Gorm), nil)
	ts = task.NewService(sqlite.NewTaskRepository(db.Gorm), ds, sqlite.NewReleaseRepository(db.Gorm), nil)
	retry := in
	retry.RequestID = " start-key "
	retry.Agent.SessionID = "session-after-restart"
	restarted, _, err := workflow.New(runner).Start(ctx, retry)
	if err != nil {
		t.Fatal(err)
	}
	if started.ClaimedAt == nil || restarted.ClaimedAt == nil || !started.ClaimedAt.Equal(*restarted.ClaimedAt) {
		t.Fatalf("replay changed claim time: %v / %v", started.ClaimedAt, restarted.ClaimedAt)
	}
	createStart := workflow.CreateStartInput{
		ProjectID: p.ID,
		RequestID: "create-start-key",
		Add:       task.AddInput{Title: "create replay"},
		Agent:     task.AgentInfo{SessionID: "create-session-before-restart"},
	}
	created, _, err := workflow.New(runner).CreateStart(ctx, createStart)
	if err != nil {
		t.Fatal(err)
	}
	createStart.Agent.SessionID = "create-session-after-restart"
	recreated, _, err := workflow.New(runner).CreateStart(ctx, createStart)
	if err != nil {
		t.Fatal(err)
	}
	if recreated.ID != created.ID {
		t.Fatalf("create-start replay created another task: %s / %s", created.ID, recreated.ID)
	}
	parallel := in
	parallel.RequestID = "parallel-key"
	type startResponse struct {
		result task.Task
		err    error
	}
	responses := make(chan startResponse, 2)
	for range 2 {
		go func() {
			result, _, err := workflow.New(runner).Start(ctx, parallel)
			responses <- startResponse{result, err}
		}()
	}
	firstParallel, secondParallel := <-responses, <-responses
	if firstParallel.err != nil || secondParallel.err != nil {
		t.Fatalf("concurrent duplicate errors = %v, %v", firstParallel.err, secondParallel.err)
	}
	if firstParallel.result.ClaimedAt == nil || secondParallel.result.ClaimedAt == nil || !firstParallel.result.ClaimedAt.Equal(*secondParallel.result.ClaimedAt) {
		t.Fatalf("concurrent replay changed claim time: %v / %v", firstParallel.result.ClaimedAt, secondParallel.result.ClaimedAt)
	}
	conflicting := in
	conflicting.Agent.Label = "different"
	if _, _, err := workflow.New(runner).Start(ctx, conflicting); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("conflicting replay error = %v", err)
	}
	if _, err := workflow.New(runner).Complete(ctx, workflow.CompleteInput{ProjectID: p.ID, TaskID: item.ID, RequestID: "complete-key", Summary: "done"}); !errors.Is(err, core.ErrUnmetCriteria) {
		t.Fatalf("unmet completion error = %v", err)
	}
	satisfied := []task.AcceptanceCriterion{{Text: "checked", Satisfied: true}}
	if _, err := ts.UpdateInfo(ctx, task.UpdateInfoInput{TaskID: item.ID, AcceptanceCriteria: &satisfied}); err != nil {
		t.Fatal(err)
	}
	completed, err := workflow.New(runner).Complete(ctx, workflow.CompleteInput{ProjectID: p.ID, TaskID: item.ID, RequestID: "complete-key", Summary: "done"})
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := workflow.New(runner).Complete(ctx, workflow.CompleteInput{ProjectID: p.ID, TaskID: item.ID, RequestID: "complete-key", Summary: "done"})
	if err != nil {
		t.Fatal(err)
	}
	if completed.Status != task.StatusDone || !replayed.UpdatedAt.Equal(completed.UpdatedAt) {
		t.Fatalf("completion replay differs: %+v / %+v", completed, replayed)
	}
}
