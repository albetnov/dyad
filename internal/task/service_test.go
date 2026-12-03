package task

import (
	"context"
	"errors"
	"math"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/release"
)

var testNow = time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)

type fakeRepository struct {
	tasks  map[core.TaskID]Task
	nextID core.TaskID
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{tasks: make(map[core.TaskID]Task)}
}

func (r *fakeRepository) decorate(item Task) Task {
	item.Number = core.TaskNumber(item.ID)
	if item.ParentID != nil {
		item.ParentNumber = new(core.TaskNumber(*item.ParentID))
	}
	if item.ReleaseID != nil {
		item.ReleaseNumber = new(core.ReleaseNumber(*item.ReleaseID))
	}
	if item.PartialReasonDecisionID != nil {
		item.PartialReasonDecisionNumber = new(core.DecisionNumber(*item.PartialReasonDecisionID))
	}
	return item
}

func (r *fakeRepository) Create(_ context.Context, task Task) (Task, error) {
	r.nextID++
	task.ID = r.nextID
	r.tasks[task.ID] = task
	return r.decorate(task), nil
}

func (r *fakeRepository) GetByNumber(_ context.Context, projectID core.ProjectID, number core.TaskNumber) (Task, error) {
	for _, item := range r.tasks {
		if item.ProjectID == projectID && item.Number == number {
			return r.decorate(item), nil
		}
	}
	return Task{}, core.ErrNotFound
}

func (r *fakeRepository) Get(_ context.Context, id core.TaskID) (Task, error) {
	task, ok := r.tasks[id]
	if !ok {
		return Task{}, core.ErrNotFound
	}
	return r.decorate(task), nil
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
		tasks = append(tasks, r.decorate(task))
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

	if task.HasClaim() && !agent.Takeover {
		matches := task.ClaimedBySession != nil && agent.SessionID != "" && *task.ClaimedBySession == agent.SessionID && ((task.ClaimedBy == nil && agent.Label == "") || (task.ClaimedBy != nil && *task.ClaimedBy == agent.Label))
		matches = matches || (task.ClaimedBySession == nil && agent.SessionID == "" && agent.Label != "" && task.ClaimedBy != nil && *task.ClaimedBy == agent.Label)
		if !matches {
			return Task{}, core.ErrConflict
		}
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
	return r.decorate(task), nil
}

func (r *fakeRepository) Unclaim(_ context.Context, id core.TaskID, at time.Time) (Task, error) {
	task, ok := r.tasks[id]
	if !ok {
		return Task{}, core.ErrNotFound
	}
	if IsTerminal(task.Status) {
		return Task{}, core.ErrConflict
	}
	task.Status = StatusUnassigned
	task.ClaimedBy = nil
	task.ClaimedByHarness = nil
	task.ClaimedByModel = nil
	task.ClaimedBySession = nil
	task.ClaimedAt = nil
	task.UpdatedAt = at
	r.tasks[id] = task
	return r.decorate(task), nil
}

func (r *fakeRepository) UpdateStatus(_ context.Context, id core.TaskID, from Status, update StatusUpdate, at time.Time) (Task, error) {
	task, ok := r.tasks[id]
	if !ok {
		return Task{}, core.ErrNotFound
	}
	if task.Status != from {
		return Task{}, core.ErrConflict
	}

	task.Status = update.Status
	task.LastSummary = update.Summary
	task.CompletionRatio = update.CompletionRatio
	task.PartialReasonDecisionID = update.PartialReasonDecisionID
	task.UpdatedAt = at
	r.tasks[id] = task
	return r.decorate(task), nil
}

func (r *fakeRepository) Reopen(_ context.Context, id core.TaskID, reason string, criteria []AcceptanceCriterion, at time.Time) (Task, error) {
	item, ok := r.tasks[id]
	if !ok {
		return Task{}, core.ErrNotFound
	}
	if item.Status != StatusDone {
		return Task{}, core.ErrConflict
	}
	item.Status = StatusUnassigned
	item.LastSummary = reason
	item.AcceptanceCriteria = append([]AcceptanceCriterion(nil), criteria...)
	item.ClaimedBy = nil
	item.ClaimedByHarness = nil
	item.ClaimedByModel = nil
	item.ClaimedBySession = nil
	item.ClaimedAt = nil
	item.CompletionRatio = nil
	item.PartialReasonDecisionID = nil
	item.UpdatedAt = at
	r.tasks[id] = item
	return r.decorate(item), nil
}

func (r *fakeRepository) UpdateInfo(_ context.Context, id core.TaskID, update InfoUpdate, at time.Time) (Task, error) {
	task, ok := r.tasks[id]
	if !ok {
		return Task{}, core.ErrNotFound
	}

	if update.Title != nil {
		task.Title = *update.Title
	}
	if update.Description != nil {
		task.Description = *update.Description
	}
	if update.PathScopes != nil {
		task.PathScopes = append([]string{}, (*update.PathScopes)...)
	}
	if update.AcceptanceCriteria != nil {
		task.AcceptanceCriteria = append([]AcceptanceCriterion{}, (*update.AcceptanceCriteria)...)
	}
	if update.DecisionIDs != nil {
		task.DecisionIDs = append([]core.DecisionID{}, (*update.DecisionIDs)...)
	}
	if update.ClearParent {
		task.ParentID = nil
	} else if update.ParentID != nil {
		parentID := *update.ParentID
		task.ParentID = &parentID
	}
	if update.ClearRelease {
		task.ReleaseID = nil
	} else if update.ReleaseID != nil {
		releaseID := *update.ReleaseID
		task.ReleaseID = &releaseID
	}
	task.UpdatedAt = at
	r.tasks[id] = task
	return r.decorate(task), nil
}

func (r *fakeRepository) Delete(_ context.Context, id core.TaskID) error {
	if _, ok := r.tasks[id]; !ok {
		return core.ErrNotFound
	}
	delete(r.tasks, id)
	return nil
}

func (r *fakeRepository) HasChildren(_ context.Context, id core.TaskID) (bool, error) {
	for _, task := range r.tasks {
		if task.ParentID != nil && *task.ParentID == id {
			return true, nil
		}
	}
	return false, nil
}

type fakeDecisionLookup struct {
	decisions map[core.DecisionID]decision.Decision
	err       error
}

func (f *fakeDecisionLookup) Get(_ context.Context, id core.DecisionID) (decision.Decision, error) {
	if f.err != nil {
		return decision.Decision{}, f.err
	}
	found, ok := f.decisions[id]
	if !ok {
		return decision.Decision{}, core.ErrNotFound
	}
	return found, nil
}

type fakeReleaseLookup struct {
	releases map[core.ReleaseID]release.Release
	err      error
}

func (f *fakeReleaseLookup) Get(_ context.Context, id core.ReleaseID) (release.Release, error) {
	if f.err != nil {
		return release.Release{}, f.err
	}
	found, ok := f.releases[id]
	if !ok {
		return release.Release{}, core.ErrNotFound
	}
	return found, nil
}

func newTestService() (*Service, *fakeRepository) {
	service, repo, _ := newTestServiceWithDecisions()
	return service, repo
}

func newTestServiceWithDecisions() (*Service, *fakeRepository, *fakeDecisionLookup) {
	repo := newFakeRepository()
	decisions := &fakeDecisionLookup{decisions: make(map[core.DecisionID]decision.Decision)}
	releases := &fakeReleaseLookup{releases: map[core.ReleaseID]release.Release{
		1: {ID: 1, ProjectID: 1, Name: "Release", VersionTag: "v1", Status: release.StatusPlanned},
		2: {ID: 2, ProjectID: 2, Name: "Other", VersionTag: "v2", Status: release.StatusPlanned},
	}}
	clock := core.ClockFunc(func() time.Time { return testNow })
	return NewService(repo, decisions, releases, clock), repo, decisions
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

func TestAddStructuredContext(t *testing.T) {
	service, _ := newTestService()

	created, err := service.Add(context.Background(), AddInput{
		ProjectID: 1,
		Title:     "Context",
		PathScopes: []string{
			"  src/**  ",
			"./tests/*.go",
			"src/**",
			`internal\store\*.go`,
		},
		AcceptanceCriteria: []AcceptanceCriterion{
			{Text: "  Tests pass  "},
			{Text: "Docs updated", Satisfied: true},
		},
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	wantScopes := []string{"src/**", "tests/*.go", "internal/store/*.go"}
	if len(created.PathScopes) != len(wantScopes) {
		t.Fatalf("PathScopes = %v, want %v", created.PathScopes, wantScopes)
	}
	for i, want := range wantScopes {
		if created.PathScopes[i] != want {
			t.Fatalf("PathScopes[%d] = %q, want %q", i, created.PathScopes[i], want)
		}
	}
	if len(created.AcceptanceCriteria) != 2 {
		t.Fatalf("AcceptanceCriteria = %+v", created.AcceptanceCriteria)
	}
	if created.AcceptanceCriteria[0].Text != "Tests pass" || created.AcceptanceCriteria[0].Satisfied {
		t.Fatalf("first criterion = %+v", created.AcceptanceCriteria[0])
	}
	if created.AcceptanceCriteria[1].Text != "Docs updated" || !created.AcceptanceCriteria[1].Satisfied {
		t.Fatalf("second criterion = %+v", created.AcceptanceCriteria[1])
	}
}

func TestAddRejectsInvalidStructuredContext(t *testing.T) {
	service, _ := newTestService()

	tests := []struct {
		name  string
		input AddInput
	}{
		{
			name:  "empty path scope",
			input: AddInput{ProjectID: 1, Title: "Task", PathScopes: []string{"  "}},
		},
		{
			name:  "absolute path scope",
			input: AddInput{ProjectID: 1, Title: "Task", PathScopes: []string{"/etc/passwd"}},
		},
		{
			name:  "parent traversal",
			input: AddInput{ProjectID: 1, Title: "Task", PathScopes: []string{"src/../secret"}},
		},
		{
			name:  "home path scope",
			input: AddInput{ProjectID: 1, Title: "Task", PathScopes: []string{"~/secret"}},
		},
		{
			name:  "empty acceptance criterion",
			input: AddInput{ProjectID: 1, Title: "Task", AcceptanceCriteria: []AcceptanceCriterion{{Text: "  "}}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := service.Add(context.Background(), tt.input)
			if !errors.Is(err, core.ErrInvalidInput) {
				t.Fatalf("Add() error = %v, want ErrInvalidInput", err)
			}
		})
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
	statuses, err := service.List(context.Background(), ListInput{ProjectID: 1, Statuses: []Status{StatusUnassigned, StatusInProgress}})
	if err != nil {
		t.Fatalf("List(statuses) error = %v", err)
	}
	if len(statuses) != 2 || statuses[0].ID != first.ID {
		t.Fatalf("List(statuses) = %+v, want the in-progress and unassigned tasks", statuses)
	}

	invalid := Status("finished")
	_, err = service.List(context.Background(), ListInput{ProjectID: 1, Status: &invalid})
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("invalid status error = %v, want ErrInvalidInput", err)
	}
	_, err = service.List(context.Background(), ListInput{ProjectID: 1, Status: &inProgress, Statuses: []Status{StatusUnassigned}})
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("conflicting status filters error = %v, want ErrInvalidInput", err)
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

	_, err = service.Claim(context.Background(), ClaimInput{TaskID: created.ID, Agent: agentInfo("agent-b")})
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("competing claim: %v", err)
	}
	second, err := service.Claim(context.Background(), ClaimInput{TaskID: created.ID, Agent: AgentInfo{Label: "agent-b", Takeover: true}})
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

	claimed, err := service.Claim(context.Background(), ClaimInput{TaskID: created.ID, Agent: AgentInfo{Label: "agent-b", Takeover: true}})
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

func TestUnclaim(t *testing.T) {
	service, _ := newTestService()
	created := addTestTask(t, service, 1, "Crashed agent")
	claimed, err := service.Claim(context.Background(), ClaimInput{
		TaskID: created.ID,
		Agent:  AgentInfo{Label: "agent-a", Harness: "h", Model: "m", SessionID: "s"},
	})
	if err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	if claimed.Status != StatusInProgress {
		t.Fatalf("claimed status = %q", claimed.Status)
	}

	cleared, err := service.Unclaim(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("Unclaim() error = %v", err)
	}
	if cleared.Status != StatusUnassigned {
		t.Fatalf("status = %q, want unassigned", cleared.Status)
	}
	if cleared.HasClaim() {
		t.Fatalf("claim metadata was not cleared: %+v", cleared)
	}
}

func TestUnclaimTerminalTask(t *testing.T) {
	service, repo := newTestService()
	created := addTestTask(t, service, 1, "Finished")
	done := repo.tasks[created.ID]
	done.Status = StatusDone
	repo.tasks[created.ID] = done

	if _, err := service.Unclaim(context.Background(), created.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("Unclaim(done) error = %v, want ErrConflict", err)
	}
}

func TestUnclaimUnclaimedTaskIsIdempotent(t *testing.T) {
	service, _ := newTestService()
	created := addTestTask(t, service, 1, "Open")

	cleared, err := service.Unclaim(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("Unclaim() error = %v", err)
	}
	if !cleared.UpdatedAt.Equal(created.UpdatedAt) {
		t.Fatalf("UpdatedAt moved from %v to %v", created.UpdatedAt, cleared.UpdatedAt)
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

func TestReopenResetsCriteriaAndRequiresReason(t *testing.T) {
	service, repo := newTestService()
	created, err := service.Add(context.Background(), AddInput{
		ProjectID:          1,
		Title:              "Verify outcome",
		AcceptanceCriteria: []AcceptanceCriterion{{Text: "Original criterion", Satisfied: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	done := repo.tasks[created.ID]
	done.Status = StatusDone
	done.LastSummary = "Previously completed"
	repo.tasks[created.ID] = done
	if _, err := service.Reopen(context.Background(), ReopenInput{TaskID: created.ID}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("Reopen(without reason) error = %v, want invalid input", err)
	}
	updated, err := service.Reopen(context.Background(), ReopenInput{
		TaskID:                created.ID,
		Reason:                "A required edge case failed",
		NewAcceptanceCriteria: []AcceptanceCriterion{{Text: "Edge case passes", Satisfied: true}},
	})
	if err != nil {
		t.Fatalf("Reopen() error = %v", err)
	}
	if updated.Status != StatusUnassigned || updated.LastSummary != "A required edge case failed" {
		t.Fatalf("reopened task = %+v", updated)
	}
	if len(updated.AcceptanceCriteria) != 2 || updated.AcceptanceCriteria[0].Satisfied || updated.AcceptanceCriteria[1].Satisfied {
		t.Fatalf("reopened criteria = %+v, want both unverified", updated.AcceptanceCriteria)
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

func stringPtr(value string) *string {
	return &value
}

func TestUpdateInfo(t *testing.T) {
	service, _ := newTestService()
	created := addTestTask(t, service, 1, "Original")
	claimed, err := service.Claim(context.Background(), ClaimInput{TaskID: created.ID, Agent: agentInfo("agent-a")})
	if err != nil {
		t.Fatalf("Claim() error = %v", err)
	}

	updated, err := service.UpdateInfo(context.Background(), UpdateInfoInput{
		TaskID:      created.ID,
		Title:       stringPtr("  Updated title  "),
		Description: stringPtr("  Updated details  "),
	})
	if err != nil {
		t.Fatalf("UpdateInfo() error = %v", err)
	}
	if updated.Title != "Updated title" {
		t.Fatalf("Title = %q, want trimmed title", updated.Title)
	}
	if updated.Description != "Updated details" {
		t.Fatalf("Description = %q, want trimmed description", updated.Description)
	}
	if updated.Status != claimed.Status {
		t.Fatalf("Status = %q, want preserved %q", updated.Status, claimed.Status)
	}
	if updated.ClaimedBy == nil || *updated.ClaimedBy != "agent-a" {
		t.Fatalf("ClaimedBy = %v, want agent-a", updated.ClaimedBy)
	}
	if updated.LastSummary != claimed.LastSummary {
		t.Fatalf("LastSummary = %q, want preserved %q", updated.LastSummary, claimed.LastSummary)
	}
	if !updated.UpdatedAt.Equal(testNow) {
		t.Fatalf("UpdatedAt = %v, want %v", updated.UpdatedAt, testNow)
	}
}

func TestUpdateInfoPartialAndClearDescription(t *testing.T) {
	service, _ := newTestService()
	parent := addTestTask(t, service, 1, "Parent")
	created, err := service.Add(context.Background(), AddInput{
		ProjectID:   1,
		ParentID:    taskIDPtr(parent.ID),
		Title:       "Child",
		Description: "Details",
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	updated, err := service.UpdateInfo(context.Background(), UpdateInfoInput{
		TaskID: created.ID,
		Title:  stringPtr("Renamed"),
	})
	if err != nil {
		t.Fatalf("UpdateInfo(title) error = %v", err)
	}
	if updated.Title != "Renamed" || updated.Description != "Details" {
		t.Fatalf("partial update = %+v", updated)
	}
	if updated.ParentID == nil || *updated.ParentID != parent.ID {
		t.Fatalf("ParentID = %v, want preserved %v", updated.ParentID, parent.ID)
	}

	updated, err = service.UpdateInfo(context.Background(), UpdateInfoInput{
		TaskID:      created.ID,
		Description: stringPtr(""),
	})
	if err != nil {
		t.Fatalf("UpdateInfo(clear description) error = %v", err)
	}
	if updated.Description != "" {
		t.Fatalf("Description = %q, want empty", updated.Description)
	}
}

func TestUpdateInfoStructuredContext(t *testing.T) {
	service, _ := newTestService()
	created, err := service.Add(context.Background(), AddInput{
		ProjectID:          1,
		Title:              "Context",
		PathScopes:         []string{"src/**"},
		AcceptanceCriteria: []AcceptanceCriterion{{Text: "Original"}},
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	scopes := []string{"  tests/**  ", "docs/*.md", "tests/**"}
	criteria := []AcceptanceCriterion{
		{Text: "  New criterion  "},
		{Text: "Already done", Satisfied: true},
	}
	updated, err := service.UpdateInfo(context.Background(), UpdateInfoInput{
		TaskID:             created.ID,
		PathScopes:         &scopes,
		AcceptanceCriteria: &criteria,
	})
	if err != nil {
		t.Fatalf("UpdateInfo() error = %v", err)
	}
	wantScopes := []string{"tests/**", "docs/*.md"}
	if len(updated.PathScopes) != len(wantScopes) {
		t.Fatalf("PathScopes = %v, want %v", updated.PathScopes, wantScopes)
	}
	for i, want := range wantScopes {
		if updated.PathScopes[i] != want {
			t.Fatalf("PathScopes[%d] = %q, want %q", i, updated.PathScopes[i], want)
		}
	}
	if len(updated.AcceptanceCriteria) != 2 ||
		updated.AcceptanceCriteria[0].Text != "New criterion" ||
		!updated.AcceptanceCriteria[1].Satisfied {
		t.Fatalf("AcceptanceCriteria = %+v", updated.AcceptanceCriteria)
	}

	title := "Renamed"
	updated, err = service.UpdateInfo(context.Background(), UpdateInfoInput{
		TaskID: created.ID,
		Title:  &title,
	})
	if err != nil {
		t.Fatalf("UpdateInfo(title) error = %v", err)
	}
	if len(updated.PathScopes) != 2 || len(updated.AcceptanceCriteria) != 2 {
		t.Fatalf("structured context was not preserved: %+v", updated)
	}

	emptyScopes := []string{}
	emptyCriteria := []AcceptanceCriterion{}
	updated, err = service.UpdateInfo(context.Background(), UpdateInfoInput{
		TaskID:             created.ID,
		PathScopes:         &emptyScopes,
		AcceptanceCriteria: &emptyCriteria,
	})
	if err != nil {
		t.Fatalf("UpdateInfo(clear context) error = %v", err)
	}
	if len(updated.PathScopes) != 0 || len(updated.AcceptanceCriteria) != 0 {
		t.Fatalf("structured context was not cleared: %+v", updated)
	}
}

func TestUpdateInfoRejectsInvalidStructuredContext(t *testing.T) {
	service, _ := newTestService()
	created := addTestTask(t, service, 1, "Context")
	invalidScopes := []string{"/absolute"}
	invalidCriteria := []AcceptanceCriterion{{Text: " "}}

	_, err := service.UpdateInfo(context.Background(), UpdateInfoInput{
		TaskID:     created.ID,
		PathScopes: &invalidScopes,
	})
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("UpdateInfo(path scopes) error = %v, want ErrInvalidInput", err)
	}

	_, err = service.UpdateInfo(context.Background(), UpdateInfoInput{
		TaskID:             created.ID,
		AcceptanceCriteria: &invalidCriteria,
	})
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("UpdateInfo(criteria) error = %v, want ErrInvalidInput", err)
	}
}

func TestUpdateInfoParentAndClearParent(t *testing.T) {
	service, _ := newTestService()
	first := addTestTask(t, service, 1, "First")
	second := addTestTask(t, service, 1, "Second")
	created := addTestTask(t, service, 1, "Child")

	updated, err := service.UpdateInfo(context.Background(), UpdateInfoInput{
		TaskID:   created.ID,
		ParentID: taskIDPtr(first.ID),
	})
	if err != nil {
		t.Fatalf("UpdateInfo(parent) error = %v", err)
	}
	if updated.ParentID == nil || *updated.ParentID != first.ID {
		t.Fatalf("ParentID = %v, want %v", updated.ParentID, first.ID)
	}

	updated, err = service.UpdateInfo(context.Background(), UpdateInfoInput{
		TaskID:   created.ID,
		ParentID: taskIDPtr(second.ID),
	})
	if err != nil {
		t.Fatalf("UpdateInfo(reparent) error = %v", err)
	}
	if updated.ParentID == nil || *updated.ParentID != second.ID {
		t.Fatalf("ParentID = %v, want %v", updated.ParentID, second.ID)
	}

	updated, err = service.UpdateInfo(context.Background(), UpdateInfoInput{
		TaskID:      created.ID,
		ClearParent: true,
	})
	if err != nil {
		t.Fatalf("UpdateInfo(clear parent) error = %v", err)
	}
	if updated.ParentID != nil {
		t.Fatalf("ParentID = %v, want nil", updated.ParentID)
	}
}

func TestUpdateInfoRejectsInvalidParent(t *testing.T) {
	service, _ := newTestService()
	root := addTestTask(t, service, 1, "Root")
	middle := addTestTask(t, service, 1, "Middle")
	leaf, err := service.Add(context.Background(), AddInput{
		ProjectID: 1,
		ParentID:  taskIDPtr(middle.ID),
		Title:     "Leaf",
	})
	if err != nil {
		t.Fatalf("Add(leaf) error = %v", err)
	}
	if _, err := service.UpdateInfo(context.Background(), UpdateInfoInput{
		TaskID:   middle.ID,
		ParentID: taskIDPtr(root.ID),
	}); err != nil {
		t.Fatalf("UpdateInfo(middle parent) error = %v", err)
	}

	tests := []struct {
		name     string
		taskID   core.TaskID
		parentID core.TaskID
		wantErr  error
	}{
		{name: "missing parent", taskID: leaf.ID, parentID: 99, wantErr: core.ErrNotFound},
		{name: "self parent", taskID: leaf.ID, parentID: leaf.ID, wantErr: core.ErrInvalidInput},
		{name: "cycle", taskID: root.ID, parentID: leaf.ID, wantErr: core.ErrInvalidInput},
	}

	other := addTestTask(t, service, 2, "Other project")
	tests = append(tests, struct {
		name     string
		taskID   core.TaskID
		parentID core.TaskID
		wantErr  error
	}{name: "cross-project parent", taskID: leaf.ID, parentID: other.ID, wantErr: core.ErrInvalidInput})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := service.UpdateInfo(context.Background(), UpdateInfoInput{
				TaskID:   tt.taskID,
				ParentID: taskIDPtr(tt.parentID),
			})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("UpdateInfo() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestUpdateInfoValidation(t *testing.T) {
	service, _ := newTestService()
	created := addTestTask(t, service, 1, "Task")

	tests := []struct {
		name  string
		input UpdateInfoInput
	}{
		{name: "no fields", input: UpdateInfoInput{TaskID: created.ID}},
		{name: "empty title", input: UpdateInfoInput{TaskID: created.ID, Title: stringPtr("   ")}},
		{name: "parent and clear parent", input: UpdateInfoInput{TaskID: created.ID, ParentID: taskIDPtr(created.ID), ClearParent: true}},
		{name: "missing task id", input: UpdateInfoInput{Title: stringPtr("Title")}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := service.UpdateInfo(context.Background(), tt.input)
			if !errors.Is(err, core.ErrInvalidInput) {
				t.Fatalf("UpdateInfo() error = %v, want ErrInvalidInput", err)
			}
		})
	}

	_, err := service.UpdateInfo(context.Background(), UpdateInfoInput{
		TaskID: 99,
		Title:  stringPtr("Missing"),
	})
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("UpdateInfo(missing) error = %v, want ErrNotFound", err)
	}
}

func TestBundle(t *testing.T) {
	service, _ := newTestService()
	parent := addTestTask(t, service, 1, "Parent")
	first, err := service.Add(context.Background(), AddInput{
		ProjectID:          1,
		ParentID:           taskIDPtr(parent.ID),
		Title:              "First child",
		PathScopes:         []string{"src/**"},
		AcceptanceCriteria: []AcceptanceCriterion{{Text: "Tests pass"}},
	})
	if err != nil {
		t.Fatalf("Add(first child) error = %v", err)
	}
	second, err := service.Add(context.Background(), AddInput{
		ProjectID: 1,
		ParentID:  taskIDPtr(parent.ID),
		Title:     "Second child",
	})
	if err != nil {
		t.Fatalf("Add(second child) error = %v", err)
	}
	if _, err := service.Add(context.Background(), AddInput{
		ProjectID: 2,
		Title:     "Other project",
	}); err != nil {
		t.Fatalf("Add(other project) error = %v", err)
	}
	if _, err := service.Claim(context.Background(), ClaimInput{
		TaskID: first.ID,
		Agent:  AgentInfo{Label: "agent-a", Harness: "OpenCode", Model: "model-x"},
	}); err != nil {
		t.Fatalf("Claim() error = %v", err)
	}

	bundle, err := service.Bundle(context.Background(), parent.ID)
	if err != nil {
		t.Fatalf("Bundle(parent) error = %v", err)
	}
	if bundle.Task.ID != parent.ID {
		t.Fatalf("bundle task = %v, want %v", bundle.Task.ID, parent.ID)
	}
	if bundle.Parent != nil {
		t.Fatalf("bundle parent = %+v, want nil", bundle.Parent)
	}
	if len(bundle.Children) != 2 || bundle.Children[0].ID != first.ID || bundle.Children[1].ID != second.ID {
		t.Fatalf("bundle children = %+v", bundle.Children)
	}

	childBundle, err := service.Bundle(context.Background(), first.ID)
	if err != nil {
		t.Fatalf("Bundle(child) error = %v", err)
	}
	if childBundle.Parent == nil || childBundle.Parent.ID != parent.ID {
		t.Fatalf("child parent = %+v, want %v", childBundle.Parent, parent.ID)
	}
	if len(childBundle.Task.PathScopes) != 1 || childBundle.Task.PathScopes[0] != "src/**" {
		t.Fatalf("child path scopes = %v", childBundle.Task.PathScopes)
	}
	if len(childBundle.Task.AcceptanceCriteria) != 1 {
		t.Fatalf("child acceptance criteria = %+v", childBundle.Task.AcceptanceCriteria)
	}
	if childBundle.Task.ClaimedBy == nil || *childBundle.Task.ClaimedBy != "agent-a" {
		t.Fatalf("child claim = %+v", childBundle.Task)
	}
	if len(childBundle.Children) != 0 {
		t.Fatalf("child children = %+v, want empty", childBundle.Children)
	}
	if !strings.Contains(childBundle.Markdown(), "src/**") ||
		!strings.Contains(childBundle.Markdown(), "Tests pass") ||
		!strings.Contains(childBundle.Markdown(), "[self-reported]") {
		t.Fatalf("bundle Markdown missing context:\n%s", childBundle.Markdown())
	}

	_, err = service.Bundle(context.Background(), 99)
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Bundle(missing) error = %v, want ErrNotFound", err)
	}
}

func TestDelete(t *testing.T) {
	service, _ := newTestService()
	created := addTestTask(t, service, 1, "Delete me")

	if err := service.Delete(context.Background(), created.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := service.Get(context.Background(), created.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Get(deleted) error = %v, want ErrNotFound", err)
	}

	err := service.Delete(context.Background(), created.ID)
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("second Delete() error = %v, want ErrNotFound", err)
	}
}

func TestDeleteWithChildren(t *testing.T) {
	service, _ := newTestService()
	parent := addTestTask(t, service, 1, "Parent")
	if _, err := service.Add(context.Background(), AddInput{
		ProjectID: 1,
		ParentID:  taskIDPtr(parent.ID),
		Title:     "Child",
	}); err != nil {
		t.Fatalf("Add(child) error = %v", err)
	}

	err := service.Delete(context.Background(), parent.ID)
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("Delete(parent) error = %v, want ErrConflict", err)
	}
	if _, err := service.Get(context.Background(), parent.ID); err != nil {
		t.Fatalf("parent was deleted: %v", err)
	}
}

func TestDeleteInvalidID(t *testing.T) {
	service, _ := newTestService()
	if err := service.Delete(context.Background(), 0); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("Delete() error = %v, want ErrInvalidInput", err)
	}
}

func claimedTestTask(t *testing.T, service *Service, projectID core.ProjectID) Task {
	t.Helper()

	created := addTestTask(t, service, projectID, "Partial work")
	if _, err := service.Claim(context.Background(), ClaimInput{TaskID: created.ID, Agent: agentInfo("agent-a")}); err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	return created
}

func acceptedDecision(id core.DecisionID, projectID core.ProjectID) decision.Decision {
	return decision.Decision{ID: id, ProjectID: projectID, Status: decision.StatusAccepted}
}

func TestUpdateStatusPartialTracking(t *testing.T) {
	service, _, decisions := newTestServiceWithDecisions()
	decisions.decisions[1] = acceptedDecision(1, 1)
	created := claimedTestTask(t, service, 1)

	updated, err := service.UpdateStatus(context.Background(), UpdateStatusInput{
		TaskID:                  created.ID,
		Status:                  StatusAwaitingReview,
		Summary:                 "shipped 60%",
		CompletionRatio:         new(0.6),
		PartialReasonDecisionID: new(core.DecisionID(1)),
	})
	if err != nil {
		t.Fatalf("UpdateStatus() error = %v", err)
	}
	if updated.CompletionRatio == nil || *updated.CompletionRatio != 0.6 {
		t.Fatalf("CompletionRatio = %v, want 0.6", updated.CompletionRatio)
	}
	if updated.PartialReasonDecisionID == nil || *updated.PartialReasonDecisionID != 1 {
		t.Fatalf("PartialReasonDecisionID = %v, want DEC-1", updated.PartialReasonDecisionID)
	}
}

func TestUpdateStatusKeepsPartialTracking(t *testing.T) {
	service, _, decisions := newTestServiceWithDecisions()
	decisions.decisions[1] = acceptedDecision(1, 1)
	created := claimedTestTask(t, service, 1)

	if _, err := service.UpdateStatus(context.Background(), UpdateStatusInput{
		TaskID:                  created.ID,
		Status:                  StatusAwaitingReview,
		CompletionRatio:         new(0.4),
		PartialReasonDecisionID: new(core.DecisionID(1)),
	}); err != nil {
		t.Fatalf("UpdateStatus(partial) error = %v", err)
	}

	updated, err := service.UpdateStatus(context.Background(), UpdateStatusInput{
		TaskID: created.ID,
		Status: StatusInProgress,
	})
	if err != nil {
		t.Fatalf("UpdateStatus(in_progress) error = %v", err)
	}
	if updated.CompletionRatio == nil || *updated.CompletionRatio != 0.4 {
		t.Fatalf("CompletionRatio = %v, want retained 0.4", updated.CompletionRatio)
	}
	if updated.PartialReasonDecisionID == nil || *updated.PartialReasonDecisionID != 1 {
		t.Fatalf("PartialReasonDecisionID = %v, want retained DEC-1", updated.PartialReasonDecisionID)
	}
}

func TestUpdateStatusTerminalClearsPartialTracking(t *testing.T) {
	service, _, decisions := newTestServiceWithDecisions()
	decisions.decisions[1] = acceptedDecision(1, 1)
	created := claimedTestTask(t, service, 1)

	if _, err := service.UpdateStatus(context.Background(), UpdateStatusInput{
		TaskID:                  created.ID,
		Status:                  StatusAwaitingReview,
		CompletionRatio:         new(0.8),
		PartialReasonDecisionID: new(core.DecisionID(1)),
	}); err != nil {
		t.Fatalf("UpdateStatus(partial) error = %v", err)
	}

	updated, err := service.UpdateStatus(context.Background(), UpdateStatusInput{
		TaskID: created.ID,
		Status: StatusDone,
	})
	if err != nil {
		t.Fatalf("UpdateStatus(done) error = %v", err)
	}
	if updated.CompletionRatio != nil || updated.PartialReasonDecisionID != nil {
		t.Fatalf("terminal tracking = (%v, %v), want nil", updated.CompletionRatio, updated.PartialReasonDecisionID)
	}
}

func TestUpdateStatusPartialValidation(t *testing.T) {
	tests := []struct {
		name       string
		ratio      *float64
		reason     *core.DecisionID
		prepare    func(*fakeDecisionLookup)
		wantErr    error
		wantDetail string
	}{
		{
			name:       "ratio below range",
			ratio:      new(0.05),
			reason:     new(core.DecisionID(1)),
			wantErr:    core.ErrInvalidInput,
			wantDetail: "completion ratio",
		},
		{
			name:       "ratio above range",
			ratio:      new(0.95),
			reason:     new(core.DecisionID(1)),
			wantErr:    core.ErrInvalidInput,
			wantDetail: "completion ratio",
		},
		{
			name:       "ratio complete",
			ratio:      new(1.0),
			reason:     new(core.DecisionID(1)),
			wantErr:    core.ErrInvalidInput,
			wantDetail: "completion ratio",
		},
		{
			name:       "ratio not a number",
			ratio:      new(math.NaN()),
			reason:     new(core.DecisionID(1)),
			wantErr:    core.ErrInvalidInput,
			wantDetail: "completion ratio",
		},
		{
			name:       "ratio without reason",
			ratio:      new(0.5),
			wantErr:    core.ErrInvalidInput,
			wantDetail: "requires a remaining-work summary",
		},
		{
			name:       "reason without ratio",
			reason:     new(core.DecisionID(1)),
			wantErr:    core.ErrInvalidInput,
			wantDetail: "requires a completion ratio",
		},
		{
			name:   "reason not accepted",
			ratio:  new(0.5),
			reason: new(core.DecisionID(1)),
			prepare: func(lookup *fakeDecisionLookup) {
				lookup.decisions[1] = decision.Decision{ID: 1, ProjectID: 1, Status: decision.StatusProposed}
			},
			wantErr:    core.ErrInvalidInput,
			wantDetail: "an accepted decision is required",
		},
		{
			name:   "reason in another project",
			ratio:  new(0.5),
			reason: new(core.DecisionID(1)),
			prepare: func(lookup *fakeDecisionLookup) {
				lookup.decisions[1] = acceptedDecision(1, 2)
			},
			wantErr:    core.ErrConflict,
			wantDetail: "belongs to another project",
		},
		{
			name:    "reason missing",
			ratio:   new(0.5),
			reason:  new(core.DecisionID(1)),
			wantErr: core.ErrNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, _, decisions := newTestServiceWithDecisions()
			if tt.prepare != nil {
				tt.prepare(decisions)
			}
			created := claimedTestTask(t, service, 1)

			_, err := service.UpdateStatus(context.Background(), UpdateStatusInput{
				TaskID:                  created.ID,
				Status:                  StatusAwaitingReview,
				CompletionRatio:         tt.ratio,
				PartialReasonDecisionID: tt.reason,
			})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("UpdateStatus() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantDetail != "" && !strings.Contains(err.Error(), tt.wantDetail) {
				t.Fatalf("UpdateStatus() error = %q, want substring %q", err, tt.wantDetail)
			}
		})
	}
}

func TestUpdateStatusRejectsPartialOnTerminal(t *testing.T) {
	service, _, decisions := newTestServiceWithDecisions()
	decisions.decisions[1] = acceptedDecision(1, 1)
	created := claimedTestTask(t, service, 1)

	_, err := service.UpdateStatus(context.Background(), UpdateStatusInput{
		TaskID:                  created.ID,
		Status:                  StatusDone,
		CompletionRatio:         new(0.5),
		PartialReasonDecisionID: new(core.DecisionID(1)),
	})
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("UpdateStatus(done, partial) error = %v, want ErrInvalidInput", err)
	}
}

func TestBundlePartialTracking(t *testing.T) {
	service, _, decisions := newTestServiceWithDecisions()
	decisions.decisions[1] = acceptedDecision(1, 1)
	created := claimedTestTask(t, service, 1)

	if _, err := service.UpdateStatus(context.Background(), UpdateStatusInput{
		TaskID:                  created.ID,
		Status:                  StatusAwaitingReview,
		CompletionRatio:         new(0.6),
		PartialReasonDecisionID: new(core.DecisionID(1)),
	}); err != nil {
		t.Fatalf("UpdateStatus() error = %v", err)
	}

	bundle, err := service.Bundle(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("Bundle() error = %v", err)
	}
	markdown := bundle.Markdown()
	for _, want := range []string{"- Completion ratio: 0.6", "- Partial reason: DEC-1"} {
		if !strings.Contains(markdown, want) {
			t.Fatalf("bundle Markdown missing %q:\n%s", want, markdown)
		}
	}
}

func TestAddWithRelease(t *testing.T) {
	service, _ := newTestService()

	created, err := service.Add(context.Background(), AddInput{
		ProjectID: 1,
		Title:     "Ship release",
		ReleaseID: releaseIDPtr(1),
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	if created.ReleaseID == nil || *created.ReleaseID != 1 {
		t.Fatalf("ReleaseID = %v, want 1", created.ReleaseID)
	}

	if _, err := service.Add(context.Background(), AddInput{
		ProjectID: 1,
		Title:     "Cross-project release",
		ReleaseID: releaseIDPtr(2),
	}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("Add(cross-project release) error = %v, want ErrInvalidInput", err)
	}
	if _, err := service.Add(context.Background(), AddInput{
		ProjectID: 1,
		Title:     "Missing release",
		ReleaseID: releaseIDPtr(99),
	}); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Add(missing release) error = %v, want ErrNotFound", err)
	}
}

func TestUpdateInfoReleaseAndListFilter(t *testing.T) {
	service, _ := newTestService()
	first := addTestTask(t, service, 1, "First")
	second := addTestTask(t, service, 1, "Second")

	updated, err := service.UpdateInfo(context.Background(), UpdateInfoInput{
		TaskID:    first.ID,
		ReleaseID: releaseIDPtr(1),
	})
	if err != nil {
		t.Fatalf("UpdateInfo(set release) error = %v", err)
	}
	if updated.ReleaseID == nil || *updated.ReleaseID != 1 {
		t.Fatalf("ReleaseID = %v, want 1", updated.ReleaseID)
	}

	tasks, err := service.List(context.Background(), ListInput{ProjectID: 1, ReleaseID: releaseIDPtr(1)})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(tasks) != 1 || tasks[0].ID != first.ID {
		t.Fatalf("List(release) = %+v", tasks)
	}

	cleared, err := service.UpdateInfo(context.Background(), UpdateInfoInput{
		TaskID:       second.ID,
		ClearRelease: true,
	})
	if err != nil {
		t.Fatalf("UpdateInfo(clear release) error = %v", err)
	}
	if cleared.ReleaseID != nil {
		t.Fatalf("cleared ReleaseID = %v, want nil", cleared.ReleaseID)
	}

	if _, err := service.UpdateInfo(context.Background(), UpdateInfoInput{
		TaskID:       first.ID,
		ReleaseID:    releaseIDPtr(1),
		ClearRelease: true,
	}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("UpdateInfo(conflicting release) error = %v, want ErrInvalidInput", err)
	}
}

func TestListFacets(t *testing.T) {
	service, repo := newTestService()

	claimed, err := service.Add(context.Background(), AddInput{
		ProjectID:          1,
		Title:              "Claimed",
		AcceptanceCriteria: []AcceptanceCriterion{{Text: "done", Satisfied: true}, {Text: "pending"}},
	})
	if err != nil {
		t.Fatalf("Add(claimed) error = %v", err)
	}
	released, err := service.Add(context.Background(), AddInput{
		ProjectID: 1,
		Title:     "Released",
	})
	if err != nil {
		t.Fatalf("Add(released) error = %v", err)
	}
	met, err := service.Add(context.Background(), AddInput{
		ProjectID:          1,
		Title:              "Met",
		AcceptanceCriteria: []AcceptanceCriterion{{Text: "done", Satisfied: true}},
	})
	if err != nil {
		t.Fatalf("Add(met) error = %v", err)
	}
	if _, err := service.UpdateInfo(context.Background(), UpdateInfoInput{
		TaskID:    released.ID,
		ReleaseID: releaseIDPtr(1),
	}); err != nil {
		t.Fatalf("UpdateInfo(release) error = %v", err)
	}
	if _, err := service.Claim(context.Background(), ClaimInput{TaskID: claimed.ID, Agent: agentInfo("agent-a")}); err != nil {
		t.Fatalf("Claim() error = %v", err)
	}

	ratio := 0.5
	stored := repo.tasks[met.ID]
	stored.CompletionRatio = &ratio
	repo.tasks[met.ID] = stored

	staleAt := testNow.Add(-25 * time.Hour)
	stale := Task{
		ID:        900,
		ProjectID: 1,
		Number:    900,
		Status:    StatusInProgress,
		ClaimedBy: stringPtr("agent-z"),
		ClaimedAt: &staleAt,
		UpdatedAt: staleAt,
	}
	repo.tasks[stale.ID] = stale

	ownerUnclaimed := OwnerUnclaimed
	ownerClaimed := OwnerClaimed
	ownerMine := OwnerMine
	ownerStale := OwnerStale
	criteriaUnmet := CriteriaUnmet
	criteriaMet := CriteriaMet
	criteriaPartial := CriteriaPartial

	cases := []struct {
		name  string
		input ListInput
		want  []core.TaskID
	}{
		{name: "unreleased", input: ListInput{ProjectID: 1, UnassignedRelease: true}, want: []core.TaskID{claimed.ID, met.ID, stale.ID}},
		{name: "release", input: ListInput{ProjectID: 1, ReleaseID: releaseIDPtr(1)}, want: []core.TaskID{released.ID}},
		{name: "unclaimed", input: ListInput{ProjectID: 1, Owner: &ownerUnclaimed}, want: []core.TaskID{released.ID, met.ID}},
		{name: "claimed", input: ListInput{ProjectID: 1, Owner: &ownerClaimed}, want: []core.TaskID{claimed.ID, stale.ID}},
		{name: "mine", input: ListInput{ProjectID: 1, Owner: &ownerMine, Claimant: "agent-a"}, want: []core.TaskID{claimed.ID}},
		{name: "mine with unknown claimant", input: ListInput{ProjectID: 1, Owner: &ownerMine, Claimant: "agent-b"}, want: nil},
		{name: "stale", input: ListInput{ProjectID: 1, Owner: &ownerStale}, want: []core.TaskID{stale.ID}},
		{name: "criteria unmet", input: ListInput{ProjectID: 1, Criteria: &criteriaUnmet}, want: []core.TaskID{claimed.ID}},
		{name: "criteria met", input: ListInput{ProjectID: 1, Criteria: &criteriaMet}, want: []core.TaskID{met.ID}},
		{name: "criteria partial", input: ListInput{ProjectID: 1, Criteria: &criteriaPartial}, want: []core.TaskID{met.ID}},
		{name: "combined facets", input: ListInput{ProjectID: 1, UnassignedRelease: true, Criteria: &criteriaMet}, want: []core.TaskID{met.ID}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tasks, err := service.List(context.Background(), tc.input)
			if err != nil {
				t.Fatalf("List() error = %v", err)
			}
			if got := taskIDs(tasks); !slices.Equal(got, tc.want) {
				t.Fatalf("List() ids = %v, want %v", got, tc.want)
			}
		})
	}

	invalidOwner := OwnerFilter("anyone")
	invalidCriteria := CriteriaFilter("all")
	for name, input := range map[string]ListInput{
		"release conflicts with unreleased": {ProjectID: 1, ReleaseID: releaseIDPtr(1), UnassignedRelease: true},
		"invalid owner":                     {ProjectID: 1, Owner: &invalidOwner},
		"invalid criteria":                  {ProjectID: 1, Criteria: &invalidCriteria},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := service.List(context.Background(), input); !errors.Is(err, core.ErrInvalidInput) {
				t.Fatalf("List() error = %v, want ErrInvalidInput", err)
			}
		})
	}
}

func taskIDs(tasks []Task) []core.TaskID {
	ids := make([]core.TaskID, 0, len(tasks))
	for _, item := range tasks {
		ids = append(ids, item.ID)
	}
	if len(ids) == 0 {
		return nil
	}
	return ids
}

func releaseIDPtr(id core.ReleaseID) *core.ReleaseID {
	return &id
}

func TestTaskDecisionReferenceValidation(t *testing.T) {
	service, _, decisions := newTestServiceWithDecisions()
	item := addTestTask(t, service, 1, "Task")
	decisions.decisions[1] = acceptedDecision(1, 1)
	decisions.decisions[2] = acceptedDecision(2, 2)
	decisions.decisions[3] = decision.Decision{ID: 3, ProjectID: 1, Status: decision.StatusProposed}
	for _, tc := range []struct {
		name string
		ids  []core.DecisionID
		want error
	}{
		{"cross project", []core.DecisionID{2}, core.ErrConflict},
		{"proposed", []core.DecisionID{3}, core.ErrInvalidInput},
		{"missing", []core.DecisionID{4}, core.ErrNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := service.UpdateInfo(context.Background(), UpdateInfoInput{TaskID: item.ID, DecisionIDs: &tc.ids})
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
	ids := []core.DecisionID{1, 1}
	updated, err := service.UpdateInfo(context.Background(), UpdateInfoInput{TaskID: item.ID, DecisionIDs: &ids})
	if err != nil || len(updated.DecisionIDs) != 1 {
		t.Fatalf("update = %+v, %v", updated, err)
	}
	first := decisions.decisions[1]
	first.Status = decision.StatusSuperseded
	first.SupersededByID = new(core.DecisionID(1))
	decisions.decisions[1] = first
	if _, err := service.Bundle(context.Background(), item.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("cycle error = %v", err)
	}
}
