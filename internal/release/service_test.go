package release

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/core"
)

var testNow = time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

type fakeRepository struct {
	releases map[core.ReleaseID]Release
	nextID   core.ReleaseID
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{releases: make(map[core.ReleaseID]Release)}
}

func (r *fakeRepository) Create(_ context.Context, item Release) (Release, error) {
	r.nextID++
	item.ID = r.nextID
	r.releases[item.ID] = item
	return item, nil
}

func (r *fakeRepository) GetByNumber(_ context.Context, projectID core.ProjectID, number core.ReleaseNumber) (Release, error) {
	for _, item := range r.releases {
		if item.ProjectID == projectID && item.Number == number {
			return item, nil
		}
	}
	return Release{}, core.ErrNotFound
}

func (r *fakeRepository) Get(_ context.Context, id core.ReleaseID) (Release, error) {
	found, ok := r.releases[id]
	if !ok {
		return Release{}, core.ErrNotFound
	}
	return found, nil
}

func (r *fakeRepository) List(_ context.Context, projectID core.ProjectID, status *Status) ([]Release, error) {
	releases := make([]Release, 0)
	for _, item := range r.releases {
		if item.ProjectID != projectID {
			continue
		}
		if status != nil && item.Status != *status {
			continue
		}
		releases = append(releases, item)
	}
	sort.Slice(releases, func(i, j int) bool { return releases[i].ID < releases[j].ID })
	return releases, nil
}

func (r *fakeRepository) Cut(_ context.Context, id core.ReleaseID, from Status, update CutUpdate, at time.Time) (Release, error) {
	item, ok := r.releases[id]
	if !ok {
		return Release{}, core.ErrNotFound
	}
	if item.Status != from {
		return Release{}, core.ErrConflict
	}
	item.Status = StatusCut
	item.Forced = update.Forced
	item.CutAt = &at
	if update.GitCommit != nil {
		item.GitCommit = *update.GitCommit
	}
	if update.GitTag != nil {
		item.GitTag = *update.GitTag
	}
	if update.GitRemoteURL != nil {
		item.GitRemoteURL = *update.GitRemoteURL
	}
	item.UpdatedAt = at
	r.releases[id] = item
	return item, nil
}

type fakeBlockers struct {
	blockers map[core.ReleaseID][]Blocker
	err      error
}

func (f *fakeBlockers) CriticalOpenForRelease(_ context.Context, _ core.ProjectID, releaseID core.ReleaseID) ([]Blocker, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.blockers[releaseID], nil
}

func newTestService() (*Service, *fakeRepository, *fakeBlockers) {
	repo := newFakeRepository()
	blockers := &fakeBlockers{blockers: make(map[core.ReleaseID][]Blocker)}
	clock := core.ClockFunc(func() time.Time { return testNow })
	return NewService(repo, blockers, clock), repo, blockers
}

func TestDeclareDefaults(t *testing.T) {
	service, _, _ := newTestService()

	created, err := service.Declare(context.Background(), DeclareInput{
		ProjectID:    1,
		Name:         "  First release  ",
		VersionTag:   "  v1.0.0-beta  ",
		GitCommit:    "  abc123  ",
		GitTag:       "  v1.0.0-beta  ",
		GitRemoteURL: "  git@example.com:team/repo.git  ",
	})
	if err != nil {
		t.Fatalf("Declare() error = %v", err)
	}
	if created.ID == 0 || created.Status != StatusPlanned {
		t.Fatalf("created = %+v", created)
	}
	if created.Name != "First release" || created.VersionTag != "v1.0.0-beta" {
		t.Fatalf("trimmed name/version = %q / %q", created.Name, created.VersionTag)
	}
	if created.GitCommit != "abc123" || created.GitTag != "v1.0.0-beta" || created.GitRemoteURL != "git@example.com:team/repo.git" {
		t.Fatalf("git metadata = %+v", created)
	}
	if created.Forced || created.CutAt != nil {
		t.Fatalf("planned release has cut state = %+v", created)
	}
	if !created.CreatedAt.Equal(testNow) || !created.UpdatedAt.Equal(testNow) {
		t.Fatalf("timestamps = %v / %v", created.CreatedAt, created.UpdatedAt)
	}
}

func TestDeclareValidation(t *testing.T) {
	service, _, _ := newTestService()

	tests := []struct {
		name  string
		input DeclareInput
	}{
		{name: "missing project", input: DeclareInput{Name: "Release", VersionTag: "v1"}},
		{name: "missing name", input: DeclareInput{ProjectID: 1, VersionTag: "v1"}},
		{name: "missing version", input: DeclareInput{ProjectID: 1, Name: "Release"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := service.Declare(context.Background(), tt.input); !errors.Is(err, core.ErrInvalidInput) {
				t.Fatalf("Declare() error = %v, want ErrInvalidInput", err)
			}
		})
	}
}

func TestCutBlocksOpenCriticalQuestions(t *testing.T) {
	service, repo, blockers := newTestService()
	created, err := service.Declare(context.Background(), DeclareInput{ProjectID: 1, Name: "Release", VersionTag: "v1"})
	if err != nil {
		t.Fatalf("Declare() error = %v", err)
	}
	blockers.blockers[created.ID] = []Blocker{{QuestionID: core.QuestionID(4), Question: "Ship?"}}

	_, err = service.Cut(context.Background(), CutInput{ReleaseID: created.ID})
	var blocked *BlockedError
	if !errors.As(err, &blocked) {
		t.Fatalf("Cut() error = %v, want BlockedError", err)
	}
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("Cut() error = %v, want ErrConflict", err)
	}
	if len(blocked.Blockers) != 1 || blocked.Blockers[0].QuestionID != 4 {
		t.Fatalf("blockers = %+v", blocked.Blockers)
	}
	if repo.releases[created.ID].Status != StatusPlanned {
		t.Fatal("blocked cut changed release status")
	}
}

func TestCutForceRecordsOverride(t *testing.T) {
	service, _, blockers := newTestService()
	created, err := service.Declare(context.Background(), DeclareInput{
		ProjectID:  1,
		Name:       "Release",
		VersionTag: "v1",
		GitCommit:  "old",
		GitTag:     "v1",
	})
	if err != nil {
		t.Fatalf("Declare() error = %v", err)
	}
	blockers.blockers[created.ID] = []Blocker{{QuestionID: core.QuestionID(4), Question: "Ship?"}}

	commit := " new-sha "
	remote := "https://example.com/team/repo.git"
	cut, err := service.Cut(context.Background(), CutInput{
		ReleaseID:    created.ID,
		GitCommit:    &commit,
		GitRemoteURL: &remote,
		Force:        true,
	})
	if err != nil {
		t.Fatalf("Cut(force) error = %v", err)
	}
	if cut.Status != StatusCut || !cut.Forced {
		t.Fatalf("cut = %+v", cut)
	}
	if cut.GitCommit != "new-sha" || cut.GitTag != "v1" || cut.GitRemoteURL != "https://example.com/team/repo.git" {
		t.Fatalf("cut git metadata = %+v", cut)
	}
	if cut.CutAt == nil || !cut.CutAt.Equal(testNow) {
		t.Fatalf("CutAt = %v", cut.CutAt)
	}
	if _, err := service.Cut(context.Background(), CutInput{ReleaseID: created.ID}); !errors.Is(err, core.ErrInvalidTransition) {
		t.Fatalf("second Cut() error = %v, want ErrInvalidTransition", err)
	}
}

func TestCutCleanRelease(t *testing.T) {
	service, _, _ := newTestService()
	created, err := service.Declare(context.Background(), DeclareInput{ProjectID: 1, Name: "Release", VersionTag: "v1"})
	if err != nil {
		t.Fatalf("Declare() error = %v", err)
	}

	cut, err := service.Cut(context.Background(), CutInput{ReleaseID: created.ID})
	if err != nil {
		t.Fatalf("Cut() error = %v", err)
	}
	if cut.Status != StatusCut || cut.Forced {
		t.Fatalf("cut = %+v", cut)
	}
}

func TestGetListAndBlockers(t *testing.T) {
	service, _, blockers := newTestService()
	first, err := service.Declare(context.Background(), DeclareInput{ProjectID: 1, Name: "First", VersionTag: "v1"})
	if err != nil {
		t.Fatalf("Declare(first) error = %v", err)
	}
	if _, err := service.Declare(context.Background(), DeclareInput{ProjectID: 2, Name: "Other", VersionTag: "v2"}); err != nil {
		t.Fatalf("Declare(other) error = %v", err)
	}

	planned := StatusPlanned
	releases, err := service.List(context.Background(), ListInput{ProjectID: 1, Status: &planned})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(releases) != 1 || releases[0].ID != first.ID {
		t.Fatalf("List() = %+v", releases)
	}

	blockers.blockers[first.ID] = []Blocker{{QuestionID: core.QuestionID(7), Question: "Ready?"}}
	found, err := service.Blockers(context.Background(), first.ID)
	if err != nil {
		t.Fatalf("Blockers() error = %v", err)
	}
	if len(found) != 1 || found[0].QuestionID != 7 {
		t.Fatalf("Blockers() = %+v", found)
	}

	if _, err := service.Get(context.Background(), core.ReleaseID(99)); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Get(missing) error = %v, want ErrNotFound", err)
	}
}

func TestDetailsIncludesBlockers(t *testing.T) {
	service, _, blockers := newTestService()
	first, err := service.Declare(context.Background(), DeclareInput{ProjectID: 1, Name: "First", VersionTag: "v1"})
	if err != nil {
		t.Fatalf("Declare(first) error = %v", err)
	}
	if _, err := service.Declare(context.Background(), DeclareInput{ProjectID: 1, Name: "Second", VersionTag: "v2"}); err != nil {
		t.Fatalf("Declare(second) error = %v", err)
	}
	blockers.blockers[first.ID] = []Blocker{{QuestionID: core.QuestionID(4), Question: "Ship?"}}

	details, err := service.Details(context.Background(), 1)
	if err != nil {
		t.Fatalf("Details() error = %v", err)
	}
	if len(details) != 2 || details[0].Release.ID != first.ID {
		t.Fatalf("Details() = %+v", details)
	}
	if len(details[0].Blockers) != 1 || details[0].Blockers[0].QuestionID != 4 {
		t.Fatalf("Details first blockers = %+v", details[0].Blockers)
	}
	if len(details[1].Blockers) != 0 {
		t.Fatalf("Details second blockers = %+v", details[1].Blockers)
	}
}
