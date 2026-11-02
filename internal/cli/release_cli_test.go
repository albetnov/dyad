package cli

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/task"
)

func testTime() time.Time {
	return time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
}

func testRelease() release.Release {
	cutAt := testTime()
	return release.Release{
		ID:           core.ReleaseID(1),
		ProjectID:    core.ProjectID(1),
		Number:       core.ReleaseNumber(1),
		Name:         "Release one",
		VersionTag:   "v1.0.0-beta",
		GitCommit:    "abc123",
		GitTag:       "v1.0.0-beta",
		GitRemoteURL: "https://example.com/team/repo.git",
		Status:       release.StatusCut,
		Forced:       true,
		CutAt:        &cutAt,
		CreatedAt:    testTime(),
		UpdatedAt:    testTime(),
	}
}

func TestReleaseDeclareCommand(t *testing.T) {
	var got release.DeclareInput
	deps := Deps{
		Releases: ReleaseDeps{
			Declare: func(_ context.Context, input release.DeclareInput) (release.Release, error) {
				got = input
				return release.Release{
					ID:         core.ReleaseID(1),
					ProjectID:  core.ProjectID(1),
					Number:     core.ReleaseNumber(1),
					Name:       input.Name,
					VersionTag: input.VersionTag,
					Status:     release.StatusPlanned,
					CreatedAt:  testTime(),
					UpdatedAt:  testTime(),
				}, nil
			},
		},
	}

	out, errOut, err := execute(t, deps, "release", "declare",
		"--name", "Release one",
		"--version", "v1.0.0-beta",
		"--git-commit", "abc123",
		"--git-tag", "v1.0.0-beta",
		"--git-remote", "https://example.com/team/repo.git",
		"--json",
	)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if errOut != "" {
		t.Fatalf("stderr = %q, want empty", errOut)
	}
	if got.Name != "Release one" || got.VersionTag != "v1.0.0-beta" {
		t.Fatalf("Declare input = %+v", got)
	}
	if got.GitCommit != "abc123" || got.GitTag != "v1.0.0-beta" || got.GitRemoteURL != "https://example.com/team/repo.git" {
		t.Fatalf("Declare Git input = %+v", got)
	}

	var output releaseOutput
	if err := json.Unmarshal([]byte(out), &output); err != nil {
		t.Fatalf("decode JSON output %q: %v", out, err)
	}
	if output.ID != "REL-1" || output.Status != "planned" || output.VersionTag != "v1.0.0-beta" {
		t.Fatalf("JSON output = %+v", output)
	}
}

func TestReleaseListAndShowCommands(t *testing.T) {
	item := testRelease()
	deps := Deps{
		Releases: ReleaseDeps{
			List: func(_ context.Context, input release.ListInput) ([]release.Release, error) {
				if input.Status == nil || *input.Status != release.StatusCut {
					t.Fatalf("List status = %v, want cut", input.Status)
				}
				return []release.Release{item}, nil
			},
			Get: func(_ context.Context, id core.ReleaseID) (release.Release, error) {
				if id != item.ID {
					t.Fatalf("Get id = %v, want %v", id, item.ID)
				}
				return item, nil
			},
			Blockers: func(_ context.Context, id core.ReleaseID) ([]release.Blocker, error) {
				if id != item.ID {
					t.Fatalf("Blockers id = %v, want %v", id, item.ID)
				}
				return []release.Blocker{
					{QuestionID: core.QuestionID(4), QuestionNumber: core.QuestionNumber(4), Question: "Ship?"},
				}, nil
			},
		},
	}

	out, _, err := execute(t, deps, "release", "list", "--status", "cut", "--json")
	if err != nil {
		t.Fatalf("list Execute() error = %v", err)
	}
	var list []releaseOutput
	if err := json.Unmarshal([]byte(out), &list); err != nil {
		t.Fatalf("decode list JSON %q: %v", out, err)
	}
	if len(list) != 1 || list[0].ID != "REL-1" || list[0].Status != "cut" {
		t.Fatalf("list output = %+v", list)
	}

	out, _, err = execute(t, deps, "release", "show", "REL-1", "--json")
	if err != nil {
		t.Fatalf("show Execute() error = %v", err)
	}
	var shown releaseOutput
	if err := json.Unmarshal([]byte(out), &shown); err != nil {
		t.Fatalf("decode show JSON %q: %v", out, err)
	}
	if !shown.Forced || shown.CutAt == "" {
		t.Fatalf("show cut state = %+v", shown)
	}
	if len(shown.Blockers) != 1 || shown.Blockers[0].QuestionID != "Q-4" {
		t.Fatalf("show blockers = %+v", shown.Blockers)
	}
}

func TestReleaseCutCommand(t *testing.T) {
	var got release.CutInput
	deps := Deps{
		Releases: ReleaseDeps{
			Cut: func(_ context.Context, input release.CutInput) (release.Release, error) {
				got = input
				return testRelease(), nil
			},
			Blockers: func(_ context.Context, _ core.ReleaseID) ([]release.Blocker, error) {
				return nil, nil
			},
		},
	}

	_, _, err := execute(t, deps, "release", "cut", "REL-1",
		"--git-commit", "new",
		"--git-tag", "v1",
		"--git-remote", "https://example.com/repo.git",
		"--force",
	)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got.ReleaseID != 1 || !got.Force {
		t.Fatalf("Cut input = %+v", got)
	}
	if got.GitCommit == nil || *got.GitCommit != "new" ||
		got.GitTag == nil || *got.GitTag != "v1" ||
		got.GitRemoteURL == nil || *got.GitRemoteURL != "https://example.com/repo.git" {
		t.Fatalf("Cut Git input = %+v", got)
	}
}

func TestTaskCommandsPassRelease(t *testing.T) {
	releaseID := core.ReleaseID(3)
	var add task.AddInput
	var update task.UpdateInfoInput
	var list task.ListInput
	deps := Deps{
		Tasks: TaskDeps{
			Add: func(_ context.Context, input task.AddInput) (task.Task, error) {
				add = input
				return task.Task{ID: 1, Title: input.Title, ReleaseID: input.ReleaseID}, nil
			},
			UpdateInfo: func(_ context.Context, input task.UpdateInfoInput) (task.Task, error) {
				update = input
				return task.Task{ID: 1, Title: "Task", ReleaseID: input.ReleaseID}, nil
			},
			List: func(_ context.Context, input task.ListInput) ([]task.Task, error) {
				list = input
				return nil, nil
			},
		},
	}

	if _, _, err := execute(t, deps, "task", "add", "Task", "--release", "REL-3"); err != nil {
		t.Fatalf("task add error = %v", err)
	}
	if add.ReleaseID == nil || *add.ReleaseID != releaseID {
		t.Fatalf("Add ReleaseID = %v, want %v", add.ReleaseID, releaseID)
	}

	if _, _, err := execute(t, deps, "task", "edit", "TSK-1", "--release", "REL-3"); err != nil {
		t.Fatalf("task edit error = %v", err)
	}
	if update.ReleaseID == nil || *update.ReleaseID != releaseID {
		t.Fatalf("UpdateInfo ReleaseID = %v, want %v", update.ReleaseID, releaseID)
	}

	if _, _, err := execute(t, deps, "task", "edit", "TSK-1", "--clear-release"); err != nil {
		t.Fatalf("task edit clear error = %v", err)
	}
	if !update.ClearRelease {
		t.Fatal("UpdateInfo ClearRelease = false, want true")
	}

	if _, _, err := execute(t, deps, "task", "list", "--release", "REL-3"); err != nil {
		t.Fatalf("task list error = %v", err)
	}
	if list.ReleaseID == nil || *list.ReleaseID != releaseID {
		t.Fatalf("List ReleaseID = %v, want %v", list.ReleaseID, releaseID)
	}
}

func TestReleaseCutCommandReportsConflict(t *testing.T) {
	deps := Deps{
		Releases: ReleaseDeps{
			Cut: func(_ context.Context, _ release.CutInput) (release.Release, error) {
				return release.Release{}, &release.BlockedError{
					ReleaseID: 1,
					Blockers:  []release.Blocker{{QuestionID: core.QuestionID(4), QuestionNumber: core.QuestionNumber(4)}},
				}
			},
		},
	}

	_, _, err := execute(t, deps, "release", "cut", "REL-1")
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("Execute() error = %v, want ErrConflict", err)
	}
}
