package tui

import (
	"context"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/albetnov/dyad/internal/bundle"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/task"
)

// baseTime anchors every claim window so frames and durations are stable.
var baseTime = time.Date(2026, 10, 31, 14, 0, 0, 0, time.UTC)

// fixedNow is 42 minutes after baseTime: the newest movement on the fixture.
func fixedNow() time.Time {
	return baseTime.Add(42 * time.Minute)
}

// fakeLoader serves the fixture.
type fakeLoader struct {
	project   project.Project
	tasks     []task.Task
	details   map[core.TaskID]bundle.Bundle
	loadErr   error
	detailErr error
}

func (f *fakeLoader) Load(context.Context) (project.Project, []task.Task, error) {
	if f.loadErr != nil {
		return project.Project{}, nil, f.loadErr
	}
	return f.project, f.tasks, nil
}

func (f *fakeLoader) Detail(_ context.Context, id core.TaskID) (bundle.Bundle, error) {
	if f.detailErr != nil {
		return bundle.Bundle{}, f.detailErr
	}
	if detail, ok := f.details[id]; ok {
		return detail, nil
	}
	return bundle.Bundle{Task: task.Task{ID: id, ProjectID: 1, Title: "Task " + id.String()}}, nil
}

func fixtureProject() project.Project {
	return project.Project{ID: 1, Name: "maneku", RootPath: "/home/dev/maneku"}
}

func fixtureTasks() []task.Task {
	parent := core.TaskID(2)
	claimedBy := "agent-a"
	harness := "omp"
	model := "deepseek-v4.1-flash"
	ratio := 0.6
	reason := core.DecisionID(3)

	claim2 := baseTime
	claim3 := baseTime.Add(2 * time.Minute)
	claim4 := baseTime.Add(4 * time.Minute)
	updated2 := baseTime.Add(36 * time.Minute)
	updated3 := baseTime.Add(22 * time.Minute)
	updated4 := baseTime.Add(40 * time.Minute)

	return []task.Task{
		{ID: 1, ProjectID: 1, Title: "Repo contract and module path", Status: task.StatusDone,
			CreatedAt: baseTime, UpdatedAt: baseTime.Add(3 * time.Minute)},
		{
			ID:                      2,
			ProjectID:               1,
			Title:                   "OAuth middleware",
			Status:                  task.StatusInProgress,
			PathScopes:              []string{"src/auth/**", "tests/auth_test.go"},
			AcceptanceCriteria:      []task.AcceptanceCriterion{{Text: "Unit tests pass", Satisfied: true}, {Text: "Integration test passes"}},
			CompletionRatio:         &ratio,
			PartialReasonDecisionID: &reason,
			ClaimedBy:               &claimedBy,
			ClaimedByHarness:        &harness,
			ClaimedByModel:          &model,
			ClaimedAt:               &claim2,
			CreatedAt:               baseTime,
			UpdatedAt:               updated2,
		},
		{ID: 3, ProjectID: 1, ParentID: &parent, Title: "Route wiring", Status: task.StatusAwaitingReview,
			ClaimedAt: &claim3, CreatedAt: baseTime.Add(2 * time.Minute), UpdatedAt: updated3},
		{ID: 4, ProjectID: 1, ParentID: &parent, Title: "FTS search", Status: task.StatusBlocked,
			ClaimedAt: &claim4, CreatedAt: baseTime.Add(4 * time.Minute), UpdatedAt: updated4},
		{ID: 5, ProjectID: 1, Title: "TUI shell", Status: task.StatusUnassigned,
			CreatedAt: baseTime.Add(5 * time.Minute), UpdatedAt: baseTime.Add(5 * time.Minute)},
	}
}

func fixtureDetail() map[core.TaskID]bundle.Bundle {
	tasks := fixtureTasks()
	return map[core.TaskID]bundle.Bundle{
		2: {
			Task: tasks[1],
			Decisions: []decision.Decision{
				{ID: 1, ProjectID: 1, Title: "Use WAL mode", Status: decision.StatusAccepted},
				{ID: 3, ProjectID: 1, Title: "Defer refresh token rotation", Status: decision.StatusAccepted},
			},
			Questions: []question.Question{
				{ID: 1, ProjectID: 1, Question: "Should claims expire?", Priority: question.PriorityHigh},
				{ID: 2, ProjectID: 1, Question: "Which cookie flags?", Priority: question.PriorityMedium},
			},
		},
	}
}

func newFakeLoader() *fakeLoader {
	return &fakeLoader{project: fixtureProject(), tasks: fixtureTasks(), details: fixtureDetail()}
}

func newTestModel(t *testing.T, options Options) (Model, *fakeLoader) {
	t.Helper()
	loader := newFakeLoader()
	return New(context.Background(), loader, options), loader
}

// send applies one message and returns the resulting model and command.
func send(t *testing.T, m Model, msg tea.Msg) (Model, tea.Cmd) {
	t.Helper()
	updated, cmd := m.Update(msg)
	next, ok := updated.(Model)
	if !ok {
		t.Fatalf("Update() returned %T, want tui.Model", updated)
	}
	return next, cmd
}

// runCmd executes a command once and returns its message.
func runCmd(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()
	if cmd == nil {
		t.Fatal("command is nil, want a message")
	}
	return cmd()
}

func loadedMsgFor(t *testing.T, loader *fakeLoader) loadedMsg {
	t.Helper()
	proj, tasks, err := loader.Load(context.Background())
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	return loadedMsg{project: proj, tasks: tasks}
}

// sizedLoaded builds a loaded model at the given terminal size without running
// the load command.
func sizedLoaded(t *testing.T, options Options, width, height int) (Model, *fakeLoader) {
	t.Helper()
	m, loader := newTestModel(t, options)
	m, _ = send(t, m, tea.WindowSizeMsg{Width: width, Height: height})
	m, _ = send(t, m, loadedMsgFor(t, loader))
	return m, loader
}
