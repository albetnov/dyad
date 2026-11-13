package decision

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
	decisions map[core.DecisionID]Decision
	nextID    core.DecisionID
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{decisions: make(map[core.DecisionID]Decision)}
}

func (r *fakeRepository) Create(_ context.Context, d Decision) (Decision, error) {
	r.nextID++
	d.ID = r.nextID
	r.decisions[d.ID] = d
	return d, nil
}

func (r *fakeRepository) GetByNumber(_ context.Context, projectID core.ProjectID, number core.DecisionNumber) (Decision, error) {
	for _, item := range r.decisions {
		if item.ProjectID == projectID && item.Number == number {
			return item, nil
		}
	}
	return Decision{}, core.ErrNotFound
}

func (r *fakeRepository) Get(_ context.Context, id core.DecisionID) (Decision, error) {
	d, ok := r.decisions[id]
	if !ok {
		return Decision{}, core.ErrNotFound
	}
	return d, nil
}

func (r *fakeRepository) List(_ context.Context, projectID core.ProjectID, status *Status) ([]Decision, error) {
	var decisions []Decision
	for _, d := range r.decisions {
		if d.ProjectID != projectID {
			continue
		}
		if status != nil && d.Status != *status {
			continue
		}
		decisions = append(decisions, d)
	}
	sort.Slice(decisions, func(i, j int) bool { return decisions[i].ID < decisions[j].ID })
	return decisions, nil
}

func (r *fakeRepository) UpdateStatus(_ context.Context, id core.DecisionID, from Status, to Status, at time.Time) (Decision, error) {
	d, ok := r.decisions[id]
	if !ok {
		return Decision{}, core.ErrNotFound
	}
	if d.Status != from {
		return Decision{}, core.ErrConflict
	}
	d.Status = to
	d.DecidedAt = timePtr(at)
	d.UpdatedAt = at
	r.decisions[id] = d
	return d, nil
}

func (r *fakeRepository) Supersede(_ context.Context, oldID core.DecisionID, newID core.DecisionID, at time.Time) (Decision, error) {
	oldDecision, oldOK := r.decisions[oldID]
	newDecision, newOK := r.decisions[newID]
	if !oldOK || !newOK {
		return Decision{}, core.ErrNotFound
	}
	if oldDecision.Status != StatusAccepted || newDecision.Status != StatusAccepted {
		return Decision{}, core.ErrConflict
	}
	oldDecision.Status = StatusSuperseded
	oldDecision.SupersededByID = decisionIDPtr(newID)
	oldDecision.SupersededAt = timePtr(at)
	oldDecision.UpdatedAt = at
	newDecision.SupersedesID = decisionIDPtr(oldID)
	newDecision.UpdatedAt = at
	r.decisions[oldID] = oldDecision
	r.decisions[newID] = newDecision
	return oldDecision, nil
}

func newTestService() (*Service, *fakeRepository) {
	repo := newFakeRepository()
	clock := core.ClockFunc(func() time.Time { return testNow })
	return NewService(repo, clock), repo
}

func decisionIDPtr(id core.DecisionID) *core.DecisionID {
	return &id
}

func timePtr(value time.Time) *time.Time {
	return &value
}

func createTestDecision(t *testing.T, service *Service, projectID core.ProjectID, title string) Decision {
	t.Helper()
	created, err := service.Create(context.Background(), CreateInput{
		ProjectID: projectID,
		Title:     title,
		Decision:  "Do the thing",
	})
	if err != nil {
		t.Fatalf("Create(%q) error = %v", title, err)
	}
	return created
}

func TestCreateDefaults(t *testing.T) {
	service, _ := newTestService()

	created, err := service.Create(context.Background(), CreateInput{
		ProjectID:         1,
		Title:             "  Use SQLite  ",
		Context:           "  local-first  ",
		OptionsConsidered: []string{"  Postgres  ", "DuckDB"},
		Decision:          "  Use embedded SQLite  ",
		Consequences:      "  no server  ",
		PathScopes:        []string{"  internal/store/**  ", "./internal/store/*.go"},
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if created.ID == 0 || created.Status != StatusProposed {
		t.Fatalf("created = %+v", created)
	}
	if created.Title != "Use SQLite" || created.Context != "local-first" {
		t.Fatalf("trimmed fields = %+v", created)
	}
	if created.Decision != "Use embedded SQLite" || created.Consequences != "no server" {
		t.Fatalf("decision fields = %+v", created)
	}
	if len(created.OptionsConsidered) != 2 || created.OptionsConsidered[1] != "DuckDB" {
		t.Fatalf("options = %+v", created.OptionsConsidered)
	}
	if len(created.PathScopes) != 2 ||
		created.PathScopes[0] != "internal/store/**" ||
		created.PathScopes[1] != "internal/store/*.go" {
		t.Fatalf("path scopes = %v", created.PathScopes)
	}
	if !created.CreatedAt.Equal(testNow) || !created.UpdatedAt.Equal(testNow) {
		t.Fatalf("timestamps = %v / %v", created.CreatedAt, created.UpdatedAt)
	}
}

func TestCreateValidation(t *testing.T) {
	service, _ := newTestService()

	tests := []struct {
		name  string
		input CreateInput
	}{
		{name: "missing project", input: CreateInput{Title: "Title", Decision: "Decision"}},
		{name: "missing title", input: CreateInput{ProjectID: 1, Decision: "Decision"}},
		{name: "missing decision", input: CreateInput{ProjectID: 1, Title: "Title"}},
		{name: "empty option", input: CreateInput{ProjectID: 1, Title: "Title", Decision: "Decision", OptionsConsidered: []string{" "}}},
		{name: "invalid path scope", input: CreateInput{ProjectID: 1, Title: "Title", Decision: "Decision", PathScopes: []string{"/absolute"}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := service.Create(context.Background(), tt.input)
			if !errors.Is(err, core.ErrInvalidInput) {
				t.Fatalf("Create() error = %v, want ErrInvalidInput", err)
			}
		})
	}
}

func TestCreateAccepted(t *testing.T) {
	service, _ := newTestService()
	created, err := service.CreateAccepted(context.Background(), CreateInput{
		ProjectID: 1,
		Title:     "Accepted immediately",
		Decision:  "Do it",
	})
	if err != nil {
		t.Fatalf("CreateAccepted() error = %v", err)
	}
	if created.Status != StatusAccepted || created.DecidedAt == nil {
		t.Fatalf("CreateAccepted() = %+v", created)
	}
}

func TestLifecycle(t *testing.T) {
	service, _ := newTestService()
	proposed := createTestDecision(t, service, 1, "Accept me")

	accepted, err := service.Accept(context.Background(), proposed.ID)
	if err != nil {
		t.Fatalf("Accept() error = %v", err)
	}
	if accepted.Status != StatusAccepted || accepted.DecidedAt == nil {
		t.Fatalf("accepted = %+v", accepted)
	}
	if _, err := service.Accept(context.Background(), accepted.ID); !errors.Is(err, core.ErrInvalidTransition) {
		t.Fatalf("second Accept() error = %v, want ErrInvalidTransition", err)
	}
	if _, err := service.Reject(context.Background(), accepted.ID); !errors.Is(err, core.ErrInvalidTransition) {
		t.Fatalf("Reject(accepted) error = %v, want ErrInvalidTransition", err)
	}

	proposed = createTestDecision(t, service, 1, "Reject me")
	rejected, err := service.Reject(context.Background(), proposed.ID)
	if err != nil {
		t.Fatalf("Reject() error = %v", err)
	}
	if rejected.Status != StatusRejected || rejected.DecidedAt == nil {
		t.Fatalf("rejected = %+v", rejected)
	}
}

func TestSupersede(t *testing.T) {
	service, _ := newTestService()
	oldDecision := createTestDecision(t, service, 1, "Old")
	replacement := createTestDecision(t, service, 1, "New")
	if _, err := service.Accept(context.Background(), oldDecision.ID); err != nil {
		t.Fatalf("Accept(old) error = %v", err)
	}
	if _, err := service.Accept(context.Background(), replacement.ID); err != nil {
		t.Fatalf("Accept(new) error = %v", err)
	}

	superseded, err := service.Supersede(context.Background(), oldDecision.ID, replacement.ID)
	if err != nil {
		t.Fatalf("Supersede() error = %v", err)
	}
	if superseded.Status != StatusSuperseded {
		t.Fatalf("superseded status = %q", superseded.Status)
	}
	if superseded.SupersededByID == nil || *superseded.SupersededByID != replacement.ID {
		t.Fatalf("superseded by = %v, want %v", superseded.SupersededByID, replacement.ID)
	}
	if superseded.SupersededAt == nil || !superseded.SupersededAt.Equal(testNow) {
		t.Fatalf("superseded at = %v, want %v", superseded.SupersededAt, testNow)
	}

	updatedReplacement, err := service.Get(context.Background(), replacement.ID)
	if err != nil {
		t.Fatalf("Get(replacement) error = %v", err)
	}
	if updatedReplacement.SupersedesID == nil || *updatedReplacement.SupersedesID != oldDecision.ID {
		t.Fatalf("replacement supersedes = %v, want %v", updatedReplacement.SupersedesID, oldDecision.ID)
	}
}

func TestSupersedeValidation(t *testing.T) {
	service, _ := newTestService()
	oldDecision := createTestDecision(t, service, 1, "Old")
	replacement := createTestDecision(t, service, 1, "New")

	if _, err := service.Supersede(context.Background(), oldDecision.ID, replacement.ID); !errors.Is(err, core.ErrInvalidTransition) {
		t.Fatalf("Supersede(proposed) error = %v, want ErrInvalidTransition", err)
	}
	if _, err := service.Accept(context.Background(), oldDecision.ID); err != nil {
		t.Fatalf("Accept(old) error = %v", err)
	}
	if _, err := service.Supersede(context.Background(), oldDecision.ID, replacement.ID); !errors.Is(err, core.ErrInvalidTransition) {
		t.Fatalf("Supersede(proposed replacement) error = %v, want ErrInvalidTransition", err)
	}
	if _, err := service.Accept(context.Background(), replacement.ID); err != nil {
		t.Fatalf("Accept(new) error = %v", err)
	}
	if _, err := service.Supersede(context.Background(), oldDecision.ID, oldDecision.ID); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("Supersede(self) error = %v, want ErrInvalidInput", err)
	}
	if _, err := service.Supersede(context.Background(), oldDecision.ID, replacement.ID); err != nil {
		t.Fatalf("Supersede() error = %v", err)
	}
	if _, err := service.Supersede(context.Background(), oldDecision.ID, replacement.ID); !errors.Is(err, core.ErrInvalidTransition) {
		t.Fatalf("second Supersede() error = %v, want ErrInvalidTransition", err)
	}
}

func TestMatching(t *testing.T) {
	service, _ := newTestService()
	projectDecision := createTestDecision(t, service, 1, "Project level")
	if _, err := service.Accept(context.Background(), projectDecision.ID); err != nil {
		t.Fatalf("Accept(project-level) error = %v", err)
	}

	sourceDecision, err := service.Create(context.Background(), CreateInput{
		ProjectID:  1,
		Title:      "Source decision",
		Decision:   "Use source layout",
		PathScopes: []string{"src/**"},
	})
	if err != nil {
		t.Fatalf("Create(source) error = %v", err)
	}
	if _, err := service.Accept(context.Background(), sourceDecision.ID); err != nil {
		t.Fatalf("Accept(source) error = %v", err)
	}
	unrelatedDecision, err := service.Create(context.Background(), CreateInput{
		ProjectID:  1,
		Title:      "Docs decision",
		Decision:   "Use docs layout",
		PathScopes: []string{"docs/**"},
	})
	if err != nil {
		t.Fatalf("Create(unrelated) error = %v", err)
	}
	if _, err := service.Accept(context.Background(), unrelatedDecision.ID); err != nil {
		t.Fatalf("Accept(unrelated) error = %v", err)
	}

	matches, err := service.Matching(context.Background(), 1, []string{"src/auth/*"})
	if err != nil {
		t.Fatalf("Matching() error = %v", err)
	}
	found := make(map[core.DecisionID]bool)
	for _, d := range matches {
		found[d.ID] = true
	}
	if !found[sourceDecision.ID] {
		t.Fatalf("matches = %+v, want scoped source decision", matches)
	}
	if found[projectDecision.ID] {
		t.Fatalf("unscoped project decision matched: %+v", matches)
	}
	if found[unrelatedDecision.ID] {
		t.Fatalf("unrelated decision matched: %+v", matches)
	}

	// Rejected and superseded decisions must not match.
	rejected := createTestDecision(t, service, 1, "Rejected")
	if _, err := service.Reject(context.Background(), rejected.ID); err != nil {
		t.Fatalf("Reject() error = %v", err)
	}
	matches, err = service.Matching(context.Background(), 1, nil)
	if err != nil {
		t.Fatalf("Matching(nil) error = %v", err)
	}
	for _, d := range matches {
		if d.ID == rejected.ID {
			t.Fatalf("rejected decision matched: %+v", matches)
		}
	}
}

func TestGetAndList(t *testing.T) {
	service, _ := newTestService()
	first := createTestDecision(t, service, 1, "First")
	second := createTestDecision(t, service, 1, "Second")
	createTestDecision(t, service, 2, "Other project")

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

	accepted := StatusAccepted
	filtered, err := service.List(context.Background(), ListInput{ProjectID: 1, Status: &accepted})
	if err != nil {
		t.Fatalf("List(filtered) error = %v", err)
	}
	if len(filtered) != 0 {
		t.Fatalf("filtered = %+v, want empty", filtered)
	}

	_, err = service.Get(context.Background(), 99)
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Get(missing) error = %v, want ErrNotFound", err)
	}
}
