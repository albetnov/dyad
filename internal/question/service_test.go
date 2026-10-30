package question

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/task"
)

var testNow = time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)

type fakeRepository struct {
	questions map[core.QuestionID]Question
	nextID    core.QuestionID
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{questions: make(map[core.QuestionID]Question)}
}

func (r *fakeRepository) Create(_ context.Context, q Question) (Question, error) {
	r.nextID++
	q.ID = r.nextID
	r.questions[q.ID] = q
	return q, nil
}

func (r *fakeRepository) Get(_ context.Context, id core.QuestionID) (Question, error) {
	q, ok := r.questions[id]
	if !ok {
		return Question{}, core.ErrNotFound
	}
	return q, nil
}

func (r *fakeRepository) List(_ context.Context, projectID core.ProjectID, status *Status) ([]Question, error) {
	var questions []Question
	for _, q := range r.questions {
		if q.ProjectID != projectID {
			continue
		}
		if status != nil && q.Status != *status {
			continue
		}
		questions = append(questions, q)
	}
	sort.Slice(questions, func(i, j int) bool { return questions[i].ID < questions[j].ID })
	return questions, nil
}

func (r *fakeRepository) Resolve(_ context.Context, id core.QuestionID, decisionID core.DecisionID, at time.Time) (Question, error) {
	q, ok := r.questions[id]
	if !ok {
		return Question{}, core.ErrNotFound
	}
	if q.Status != StatusOpen {
		return Question{}, core.ErrConflict
	}
	q.Status = StatusResolved
	q.ResolutionDecisionID = decisionIDPtr(decisionID)
	q.ResolvedAt = timePtr(at)
	q.UpdatedAt = at
	r.questions[id] = q
	return q, nil
}

type fakeTasks struct {
	tasks map[core.TaskID]task.Task
}

func (f *fakeTasks) Get(_ context.Context, id core.TaskID) (task.Task, error) {
	t, ok := f.tasks[id]
	if !ok {
		return task.Task{}, core.ErrNotFound
	}
	return t, nil
}

type fakePromoter struct {
	input    decision.CreateInput
	decision decision.Decision
	err      error
}

func (f *fakePromoter) CreateAccepted(_ context.Context, input decision.CreateInput) (decision.Decision, error) {
	f.input = input
	if f.err != nil {
		return decision.Decision{}, f.err
	}
	return f.decision, nil
}

func newTestService() (*Service, *fakeRepository, *fakeTasks, *fakePromoter) {
	repo := newFakeRepository()
	tasks := &fakeTasks{tasks: map[core.TaskID]task.Task{
		1: {ID: 1, ProjectID: 1, Title: "Task"},
		2: {ID: 2, ProjectID: 2, Title: "Other task"},
	}}
	promoter := &fakePromoter{decision: decision.Decision{
		ID:        1,
		ProjectID: 1,
		Status:    decision.StatusAccepted,
	}}
	clock := core.ClockFunc(func() time.Time { return testNow })
	return NewService(repo, tasks, promoter, clock), repo, tasks, promoter
}

func decisionIDPtr(id core.DecisionID) *core.DecisionID {
	return &id
}

func taskIDPtr(id core.TaskID) *core.TaskID {
	return &id
}

func timePtr(value time.Time) *time.Time {
	return &value
}

func TestCreateDefaults(t *testing.T) {
	service, _, _, _ := newTestService()

	created, err := service.Create(context.Background(), CreateInput{
		ProjectID:  1,
		TaskID:     taskIDPtr(1),
		PathScopes: []string{"  src/**  ", "./src/**"},
		Question:   "  Should tokens rotate?  ",
		Context:    "  Security review  ",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if created.ID == 0 || created.Status != StatusOpen || created.Priority != PriorityMedium {
		t.Fatalf("created = %+v", created)
	}
	if created.Question != "Should tokens rotate?" || created.Context != "Security review" {
		t.Fatalf("trimmed fields = %+v", created)
	}
	if created.TaskID == nil || *created.TaskID != 1 {
		t.Fatalf("TaskID = %v", created.TaskID)
	}
	if len(created.PathScopes) != 1 || created.PathScopes[0] != "src/**" {
		t.Fatalf("PathScopes = %v", created.PathScopes)
	}
	if !created.CreatedAt.Equal(testNow) || !created.UpdatedAt.Equal(testNow) {
		t.Fatalf("timestamps = %v / %v", created.CreatedAt, created.UpdatedAt)
	}
}

func TestCreateValidation(t *testing.T) {
	service, _, _, _ := newTestService()

	tests := []struct {
		name  string
		input CreateInput
	}{
		{name: "missing project", input: CreateInput{Question: "Question"}},
		{name: "missing question", input: CreateInput{ProjectID: 1}},
		{name: "invalid priority", input: CreateInput{ProjectID: 1, Question: "Question", Priority: "urgent"}},
		{name: "invalid scope", input: CreateInput{ProjectID: 1, Question: "Question", PathScopes: []string{"/absolute"}}},
		{name: "cross-project task", input: CreateInput{ProjectID: 1, Question: "Question", TaskID: taskIDPtr(2)}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := service.Create(context.Background(), tt.input)
			if !errors.Is(err, core.ErrInvalidInput) {
				t.Fatalf("Create() error = %v, want ErrInvalidInput", err)
			}
		})
	}

	_, err := service.Create(context.Background(), CreateInput{
		ProjectID: 1,
		Question:  "Question",
		TaskID:    taskIDPtr(99),
	})
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Create(missing task) error = %v, want ErrNotFound", err)
	}
}

func TestResolvePromotesAcceptedDecision(t *testing.T) {
	service, _, _, promoter := newTestService()
	created, err := service.Create(context.Background(), CreateInput{
		ProjectID:  1,
		TaskID:     taskIDPtr(1),
		PathScopes: []string{"src/auth/**"},
		Question:   "Should tokens rotate?",
		Context:    "Security review",
		Priority:   PriorityHigh,
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	resolution, err := service.Resolve(context.Background(), ResolveInput{
		QuestionID:   created.ID,
		Decision:     "Rotate refresh tokens",
		Consequences: "Requires token storage",
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if resolution.Question.Status != StatusResolved {
		t.Fatalf("question status = %q", resolution.Question.Status)
	}
	if resolution.Question.ResolutionDecisionID == nil || *resolution.Question.ResolutionDecisionID != promoter.decision.ID {
		t.Fatalf("resolution decision = %v", resolution.Question.ResolutionDecisionID)
	}
	if promotion := promoter.input; promotion.Title != "Should tokens rotate?" ||
		promotion.Context != "Security review" ||
		promotion.Decision != "Rotate refresh tokens" ||
		promotion.Consequences != "Requires token storage" ||
		len(promotion.PathScopes) != 1 ||
		promotion.PathScopes[0] != "src/auth/**" {
		t.Fatalf("promotion input = %+v", promotion)
	}
	if resolution.Decision.ID != promoter.decision.ID {
		t.Fatalf("resolution decision = %+v", resolution.Decision)
	}

	if _, err := service.Resolve(context.Background(), ResolveInput{
		QuestionID: created.ID,
		Decision:   "Again",
	}); !errors.Is(err, core.ErrInvalidTransition) {
		t.Fatalf("second Resolve() error = %v, want ErrInvalidTransition", err)
	}
}

func TestResolveValidation(t *testing.T) {
	service, _, _, promoter := newTestService()
	created, err := service.Create(context.Background(), CreateInput{ProjectID: 1, Question: "Question"})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if _, err := service.Resolve(context.Background(), ResolveInput{QuestionID: created.ID}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("Resolve(empty decision) error = %v, want ErrInvalidInput", err)
	}

	promoter.err = core.ErrConflict
	if _, err := service.Resolve(context.Background(), ResolveInput{QuestionID: created.ID, Decision: "Decision"}); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("Resolve(promoter error) error = %v, want ErrConflict", err)
	}
}

func TestMatching(t *testing.T) {
	service, _, _, _ := newTestService()
	taskAnchored, err := service.Create(context.Background(), CreateInput{ProjectID: 1, TaskID: taskIDPtr(1), Question: "Task question"})
	if err != nil {
		t.Fatalf("Create(task) error = %v", err)
	}
	scoped, err := service.Create(context.Background(), CreateInput{ProjectID: 1, Question: "Scoped question", PathScopes: []string{"src/**"}})
	if err != nil {
		t.Fatalf("Create(scoped) error = %v", err)
	}
	unrelated, err := service.Create(context.Background(), CreateInput{ProjectID: 1, Question: "Docs question", PathScopes: []string{"docs/**"}})
	if err != nil {
		t.Fatalf("Create(unrelated) error = %v", err)
	}
	global, err := service.Create(context.Background(), CreateInput{ProjectID: 1, Question: "Global question"})
	if err != nil {
		t.Fatalf("Create(global) error = %v", err)
	}
	if _, err := service.Resolve(context.Background(), ResolveInput{QuestionID: unrelated.ID, Decision: "Resolved"}); err != nil {
		t.Fatalf("Resolve(unrelated) error = %v", err)
	}

	matches, err := service.Matching(context.Background(), 1, 1, []string{"src/auth/*"})
	if err != nil {
		t.Fatalf("Matching() error = %v", err)
	}
	found := make(map[core.QuestionID]bool)
	for _, q := range matches {
		found[q.ID] = true
	}
	if !found[taskAnchored.ID] || !found[scoped.ID] || !found[global.ID] {
		t.Fatalf("matches = %+v", matches)
	}
	if found[unrelated.ID] {
		t.Fatalf("resolved/unrelated question matched: %+v", matches)
	}
}

func TestGetAndList(t *testing.T) {
	service, _, _, _ := newTestService()
	first, err := service.Create(context.Background(), CreateInput{ProjectID: 1, Question: "First"})
	if err != nil {
		t.Fatalf("Create(first) error = %v", err)
	}
	second, err := service.Create(context.Background(), CreateInput{ProjectID: 1, Question: "Second"})
	if err != nil {
		t.Fatalf("Create(second) error = %v", err)
	}
	if _, err := service.Create(context.Background(), CreateInput{ProjectID: 2, Question: "Other"}); err != nil {
		t.Fatalf("Create(other) error = %v", err)
	}

	got, err := service.Get(context.Background(), first.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got.ID != first.ID {
		t.Fatalf("Get() = %+v", got)
	}

	all, err := service.List(context.Background(), ListInput{ProjectID: 1})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(all) != 2 || all[0].ID != first.ID || all[1].ID != second.ID {
		t.Fatalf("List() = %+v", all)
	}

	resolved := StatusResolved
	filtered, err := service.List(context.Background(), ListInput{ProjectID: 1, Status: &resolved})
	if err != nil {
		t.Fatalf("List(filtered) error = %v", err)
	}
	if len(filtered) != 0 {
		t.Fatalf("filtered = %+v", filtered)
	}
}
