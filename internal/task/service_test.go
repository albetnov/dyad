package task

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/core"
)

var testNow = time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)

type fakeRepository struct {
	tasks  map[core.TaskID]Task
	nextID core.TaskID
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{tasks: make(map[core.TaskID]Task)}
}

func (r *fakeRepository) Create(_ context.Context, task Task) (Task, error) {
	r.nextID++
	task.ID = r.nextID
	r.tasks[task.ID] = task
	return task, nil
}

func (r *fakeRepository) Get(_ context.Context, id core.TaskID) (Task, error) {
	task, ok := r.tasks[id]
	if !ok {
		return Task{}, core.ErrNotFound
	}
	return task, nil
}

func (r *fakeRepository) List(_ context.Context, projectID core.ProjectID, status *Status) ([]Task, error) {
	var tasks []Task
	for _, task := range r.tasks {
		if task.ProjectID != projectID {
			continue
		}
		if status != nil && task.Status != *status {
			continue
		}
		tasks = append(tasks, task)
	}
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].ID < tasks[j].ID })
	return tasks, nil
}

func (r *fakeRepository) Claim(_ context.Context, id core.TaskID, agent AgentInfo, at time.Time) (Task, error) {
	task, ok := r.tasks[id]
	if !ok {
		return Task{}, core.ErrNotFound
	}
	if task.Status == StatusDone || task.Status == StatusCancelled {
		return Task{}, core.ErrConflict
	}

	if task.Status == StatusUnassigned {
		task.Status = StatusInProgress
	}
	task.ClaimedBy = optionalString(agent.Label)
	task.ClaimedByHarness = optionalString(agent.Harness)
	task.ClaimedByModel = optionalString(agent.Model)
	task.ClaimedBySession = optionalString(agent.SessionID)
	task.ClaimedAt = timePtr(at)
	task.UpdatedAt = at
	r.tasks[id] = task
	return task, nil
}

func (r *fakeRepository) UpdateStatus(_ context.Context, id core.TaskID, from Status, to Status, summary string, at time.Time) (Task, error) {
	task, ok := r.tasks[id]
	if !ok {
		return Task{}, core.ErrNotFound
	}
	if task.Status != from {
		return Task{}, core.ErrConflict
	}

	task.Status = to
	task.LastSummary = summary
	task.UpdatedAt = at
	r.tasks[id] = task
	return task, nil
}

func newTestService() (*Service, *fakeRepository) {
	repo := newFakeRepository()
	clock := core.ClockFunc(func() time.Time { return testNow })
	return NewService(repo, clock), repo
}

func addTestTask(t *testing.T, service *Service, projectID core.ProjectID, title string) Task {
	t.Helper()

	created, err := service.Add(context.Background(), AddInput{
		ProjectID: projectID,
		Title:     title,
	})
	if err != nil {
		t.Fatalf("Add(%q) error = %v", title, err)
	}
	return created
}

func taskIDPtr(id core.TaskID) *core.TaskID {
	return &id
}

func agentInfo(label string) AgentInfo {
	return AgentInfo{Label: label}
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	cloned := value
	return &cloned
}

func timePtr(value time.Time) *time.Time {
	cloned := value
	return &cloned
}

func TestAddDefaults(t *testing.T) {
	service, _ := newTestService()

	created, err := service.Add(context.Background(), AddInput{
		ProjectID:   1,
		Title:       "  Implement ledger  ",
		Description: "  details  ",
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	if created.ID == 0 {
		t.Fatal("ID = 0, want non-zero")
	}
	if created.Status != StatusUnassigned {
		t.Fatalf("Status = %q, want %q", created.Status, StatusUnassigned)
	}
	if created.Title != "Implement ledger" {
		t.Fatalf("Title = %q, want trimmed title", created.Title)
	}
	if created.Description != "details" {
		t.Fatalf("Description = %q, want trimmed description", created.Description)
	}
	if !created.CreatedAt.Equal(testNow) || !created.UpdatedAt.Equal(testNow) {
		t.Fatalf("timestamps = %v / %v, want %v", created.CreatedAt, created.UpdatedAt, testNow)
	}
	if created.ClaimedBy != nil || created.ClaimedAt != nil {
		t.Fatalf("claim metadata = %v / %v, want nil", created.ClaimedBy, created.ClaimedAt)
	}
}

func TestAddRequiresTitle(t *testing.T) {
	service, _ := newTestService()

	_, err := service.Add(context.Background(), AddInput{ProjectID: 1, Title: "   "})
	if err == nil {
		t.Fatal("Add() error = nil, want error")
	}
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("Add() error = %v, want ErrInvalidInput", err)
	}
}

func TestAddWithParent(t *testing.T) {
	service, _ := newTestService()
	parent := addTestTask(t, service, 1, "Parent")

	child, err := service.Add(context.Background(), AddInput{
		ProjectID: 1,
		ParentID:  taskIDPtr(parent.ID),
		Title:     "Child",
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	if child.ParentID == nil || *child.ParentID != parent.ID {
		t.Fatalf("ParentID = %v, want %v", child.ParentID, parent.ID)
	}

	_, err = service.Add(context.Background(), AddInput{
		ProjectID: 1,
		ParentID:  taskIDPtr(core.TaskID(99)),
		Title:     "Missing parent",
	})
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("missing parent error = %v, want ErrNotFound", err)
	}

	other := addTestTask(t, service, 2, "Other project")
	_, err = service.Add(context.Background(), AddInput{
		ProjectID: 1,
		ParentID:  taskIDPtr(other.ID),
		Title:     "Cross-project child",
	})
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("cross-project parent error = %v, want ErrInvalidInput", err)
	}
}

func TestList(t *testing.T) {
	service, _ := newTestService()
	first := addTestTask(t, service, 1, "First")
	addTestTask(t, service, 1, "Second")
	addTestTask(t, service, 2, "Other project")

	all, err := service.List(context.Background(), ListInput{ProjectID: 1})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("List() length = %d, want 2", len(all))
	}

	claimed, err := service.Claim(context.Background(), ClaimInput{TaskID: first.ID, Agent: agentInfo("agent-a")})
	if err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	if claimed.Status != StatusInProgress {
		t.Fatalf("Claim() status = %q, want %q", claimed.Status, StatusInProgress)
	}

	inProgress := StatusInProgress
	filtered, err := service.List(context.Background(), ListInput{ProjectID: 1, Status: &inProgress})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(filtered) != 1 || filtered[0].ID != first.ID {
		t.Fatalf("filtered tasks = %+v, want only %v", filtered, first.ID)
	}

	invalid := Status("finished")
	_, err = service.List(context.Background(), ListInput{ProjectID: 1, Status: &invalid})
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("invalid status error = %v, want ErrInvalidInput", err)
	}
}

func TestGetNotFound(t *testing.T) {
	service, _ := newTestService()

	_, err := service.Get(context.Background(), core.TaskID(99))
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Get() error = %v, want ErrNotFound", err)
	}
}

func TestClaim(t *testing.T) {
	service, _ := newTestService()
	created := addTestTask(t, service, 1, "Claim me")

	claimed, err := service.Claim(context.Background(), ClaimInput{TaskID: created.ID, Agent: agentInfo("agent-a")})
	if err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	if claimed.Status != StatusInProgress {
		t.Fatalf("Status = %q, want %q", claimed.Status, StatusInProgress)
	}
	if claimed.ClaimedBy == nil || *claimed.ClaimedBy != "agent-a" {
		t.Fatalf("ClaimedBy = %v, want agent-a", claimed.ClaimedBy)
	}
	if claimed.ClaimedAt == nil || !claimed.ClaimedAt.Equal(testNow) {
		t.Fatalf("ClaimedAt = %v, want %v", claimed.ClaimedAt, testNow)
	}
	if !claimed.UpdatedAt.Equal(testNow) {
		t.Fatalf("UpdatedAt = %v, want %v", claimed.UpdatedAt, testNow)
	}

	second, err := service.Claim(context.Background(), ClaimInput{TaskID: created.ID, Agent: agentInfo("agent-b")})
	if err != nil {
		t.Fatalf("second Claim() error = %v, want success", err)
	}
	if second.ClaimedBy == nil || *second.ClaimedBy != "agent-b" {
		t.Fatalf("second ClaimedBy = %v, want agent-b", second.ClaimedBy)
	}
	if second.Status != StatusInProgress {
		t.Fatalf("second Status = %q, want %q", second.Status, StatusInProgress)
	}
}

func TestClaimMetadata(t *testing.T) {
	service, _ := newTestService()
	created := addTestTask(t, service, 1, "Metadata")

	claimed, err := service.Claim(context.Background(), ClaimInput{
		TaskID: created.ID,
		Agent: AgentInfo{
			Label:     "claude",
			Harness:   "Claude Code",
			Model:     "claude-3-7-sonnet",
			SessionID: "sess-123",
		},
	})
	if err != nil {
		t.Fatalf("Claim() error = %v", err)
	}

	if claimed.ClaimedBy == nil || *claimed.ClaimedBy != "claude" {
		t.Fatalf("ClaimedBy = %v", claimed.ClaimedBy)
	}
	if claimed.ClaimedByHarness == nil || *claimed.ClaimedByHarness != "Claude Code" {
		t.Fatalf("ClaimedByHarness = %v", claimed.ClaimedByHarness)
	}
	if claimed.ClaimedByModel == nil || *claimed.ClaimedByModel != "claude-3-7-sonnet" {
		t.Fatalf("ClaimedByModel = %v", claimed.ClaimedByModel)
	}
	if claimed.ClaimedBySession == nil || *claimed.ClaimedBySession != "sess-123" {
		t.Fatalf("ClaimedBySession = %v", claimed.ClaimedBySession)
	}
}

func TestClaimWithoutLabel(t *testing.T) {
	service, _ := newTestService()
	created := addTestTask(t, service, 1, "No label")

	claimed, err := service.Claim(context.Background(), ClaimInput{TaskID: created.ID})
	if err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	if claimed.ClaimedBy != nil {
		t.Fatalf("ClaimedBy = %v, want nil", claimed.ClaimedBy)
	}
	if claimed.ClaimedAt == nil {
		t.Fatal("ClaimedAt = nil, want claim timestamp")
	}
}

func TestClaimBlockedTaskDoesNotBlock(t *testing.T) {
	service, _ := newTestService()
	created := addTestTask(t, service, 1, "Block me")
	if _, err := service.Claim(context.Background(), ClaimInput{TaskID: created.ID, Agent: agentInfo("agent-a")}); err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	if _, err := service.UpdateStatus(context.Background(), UpdateStatusInput{
		TaskID: created.ID,
		Status: StatusBlocked,
	}); err != nil {
		t.Fatalf("UpdateStatus() error = %v", err)
	}

	claimed, err := service.Claim(context.Background(), ClaimInput{TaskID: created.ID, Agent: agentInfo("agent-b")})
	if err != nil {
		t.Fatalf("Claim(blocked) error = %v, want success", err)
	}
	if claimed.Status != StatusBlocked {
		t.Fatalf("Status = %q, want %q", claimed.Status, StatusBlocked)
	}
	if claimed.ClaimedBy == nil || *claimed.ClaimedBy != "agent-b" {
		t.Fatalf("ClaimedBy = %v, want agent-b", claimed.ClaimedBy)
	}
}

func TestClaimTerminalTask(t *testing.T) {
	service, _ := newTestService()
	created := addTestTask(t, service, 1, "Done")
	if _, err := service.Claim(context.Background(), ClaimInput{TaskID: created.ID, Agent: agentInfo("agent-a")}); err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	if _, err := service.UpdateStatus(context.Background(), UpdateStatusInput{TaskID: created.ID, Status: StatusDone}); err != nil {
		t.Fatalf("UpdateStatus() error = %v", err)
	}

	_, err := service.Claim(context.Background(), ClaimInput{TaskID: created.ID, Agent: agentInfo("agent-b")})
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("Claim(done) error = %v, want ErrConflict", err)
	}
}

func TestUpdateStatus(t *testing.T) {
	service, _ := newTestService()
	created := addTestTask(t, service, 1, "Update me")
	if _, err := service.Claim(context.Background(), ClaimInput{TaskID: created.ID, Agent: agentInfo("agent-a")}); err != nil {
		t.Fatalf("Claim() error = %v", err)
	}

	updated, err := service.UpdateStatus(context.Background(), UpdateStatusInput{
		TaskID:  created.ID,
		Status:  StatusAwaitingReview,
		Summary: "  ready for review  ",
	})
	if err != nil {
		t.Fatalf("UpdateStatus() error = %v", err)
	}
	if updated.Status != StatusAwaitingReview {
		t.Fatalf("Status = %q, want %q", updated.Status, StatusAwaitingReview)
	}
	if updated.LastSummary != "ready for review" {
		t.Fatalf("LastSummary = %q, want trimmed summary", updated.LastSummary)
	}
	if !updated.UpdatedAt.Equal(testNow) {
		t.Fatalf("UpdatedAt = %v, want %v", updated.UpdatedAt, testNow)
	}
}

func TestUpdateStatusAllowsUnclaimedAgent(t *testing.T) {
	service, _ := newTestService()
	created := addTestTask(t, service, 1, "Final pass")
	if _, err := service.Claim(context.Background(), ClaimInput{TaskID: created.ID, Agent: agentInfo("agent-a")}); err != nil {
		t.Fatalf("Claim() error = %v", err)
	}

	updated, err := service.UpdateStatus(context.Background(), UpdateStatusInput{
		TaskID:  created.ID,
		Status:  StatusAwaitingReview,
		Summary: "finished by a subagent",
	})
	if err != nil {
		t.Fatalf("UpdateStatus() error = %v, want success", err)
	}
	if updated.Status != StatusAwaitingReview {
		t.Fatalf("Status = %q, want %q", updated.Status, StatusAwaitingReview)
	}
}

func TestUpdateStatusRejectsInvalidTransition(t *testing.T) {
	service, _ := newTestService()
	created := addTestTask(t, service, 1, "Unassigned")

	_, err := service.UpdateStatus(context.Background(), UpdateStatusInput{
		TaskID: created.ID,
		Status: StatusInProgress,
	})
	if !errors.Is(err, core.ErrInvalidTransition) {
		t.Fatalf("UpdateStatus() error = %v, want ErrInvalidTransition", err)
	}
}

func TestUpdateStatusAllowsHumanReview(t *testing.T) {
	service, _ := newTestService()
	created := addTestTask(t, service, 1, "Review me")
	if _, err := service.Claim(context.Background(), ClaimInput{TaskID: created.ID, Agent: agentInfo("agent-a")}); err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	if _, err := service.UpdateStatus(context.Background(), UpdateStatusInput{
		TaskID: created.ID,
		Status: StatusAwaitingReview,
	}); err != nil {
		t.Fatalf("UpdateStatus(awaiting_review) error = %v", err)
	}

	updated, err := service.UpdateStatus(context.Background(), UpdateStatusInput{
		TaskID: created.ID,
		Status: StatusDone,
	})
	if err != nil {
		t.Fatalf("UpdateStatus(done) error = %v", err)
	}
	if updated.Status != StatusDone {
		t.Fatalf("Status = %q, want %q", updated.Status, StatusDone)
	}
}

func TestUpdateStatusTerminal(t *testing.T) {
	service, _ := newTestService()
	created := addTestTask(t, service, 1, "Done")
	if _, err := service.Claim(context.Background(), ClaimInput{TaskID: created.ID, Agent: agentInfo("agent-a")}); err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	if _, err := service.UpdateStatus(context.Background(), UpdateStatusInput{
		TaskID: created.ID,
		Status: StatusDone,
	}); err != nil {
		t.Fatalf("UpdateStatus(done) error = %v", err)
	}

	_, err := service.UpdateStatus(context.Background(), UpdateStatusInput{
		TaskID: created.ID,
		Status: StatusInProgress,
	})
	if !errors.Is(err, core.ErrInvalidTransition) {
		t.Fatalf("terminal UpdateStatus() error = %v, want ErrInvalidTransition", err)
	}
}
