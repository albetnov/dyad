package bundle_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/bundle"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/task"
)

type fakeTaskBundler struct {
	bundle task.ExecutionBundle
	err    error
	gotID  core.TaskID
}

func (f *fakeTaskBundler) Bundle(_ context.Context, id core.TaskID) (task.ExecutionBundle, error) {
	f.gotID = id
	return f.bundle, f.err
}

type fakeQuestionMatcher struct {
	questions []question.Question
	err       error
	projectID core.ProjectID
	taskID    core.TaskID
	releaseID *core.ReleaseID
	scopes    []string
}

func (f *fakeQuestionMatcher) Matching(_ context.Context, projectID core.ProjectID, taskID core.TaskID, releaseID *core.ReleaseID, scopes []string) ([]question.Question, error) {
	f.projectID = projectID
	f.taskID = taskID
	f.releaseID = releaseID
	f.scopes = scopes
	return f.questions, f.err
}

type fakeAttachmentLister struct {
	attachments []attachment.Attachment
	err         error
	got         attachment.ListInput
}

func (f *fakeAttachmentLister) List(_ context.Context, input attachment.ListInput) ([]attachment.Attachment, error) {
	f.got = input
	return f.attachments, f.err
}

func baseTask() task.ExecutionBundle {
	return task.ExecutionBundle{
		Task: task.Task{
			ID:         core.TaskID(7),
			ProjectID:  core.ProjectID(1),
			Number:     core.TaskNumber(7),
			Title:      "Task",
			Status:     task.StatusInProgress,
			PathScopes: []string{"src/**"},
		},
	}
}

func TestBuildEnrichesAndSorts(t *testing.T) {
	tasks := &fakeTaskBundler{bundle: baseTask()}
	questions := &fakeQuestionMatcher{questions: []question.Question{
		{ID: core.QuestionID(2), Number: core.QuestionNumber(2), Question: "Project-wide?", Priority: question.PriorityMedium},
		{
			ID:         core.QuestionID(1),
			Number:     core.QuestionNumber(1),
			TaskID:     ptrTaskID(7),
			TaskNumber: new(core.TaskNumber(7)),
			Question:   "Should claims expire?",
			Context:    "Audit metadata ages.",
			Priority:   question.PriorityHigh,
		},
	}}

	attachments := &fakeAttachmentLister{attachments: []attachment.Attachment{
		{
			ID:        core.AttachmentID(2),
			ProjectID: core.ProjectID(1),
			TaskID:    ptrTaskID(7),
			Filename:  "schema.json",
			MediaType: "application/json",
		},
		{
			ID:        core.AttachmentID(1),
			ProjectID: core.ProjectID(1),
			TaskID:    ptrTaskID(7),
			Filename:  "mock.png",
			MediaType: "image/png",
			Caption:   "A mock of the dashboard.",
		},
	}}

	got, err := bundle.Build(context.Background(), core.TaskID(7), tasks, questions, attachments)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}

	if tasks.gotID != 7 {
		t.Fatalf("task bundler ID = %v, want 7", tasks.gotID)
	}
	if questions.projectID != 1 || questions.taskID != 7 {
		t.Fatalf("question matcher args = (%v, %v)", questions.projectID, questions.taskID)
	}
	if attachments.got.ProjectID != 1 || attachments.got.TaskID == nil || *attachments.got.TaskID != 7 {
		t.Fatalf("attachment lister args = %+v", attachments.got)
	}

	if got.Task.ID != 7 || got.Parent != nil || len(got.Children) != 0 {
		t.Fatalf("task portion = %+v", got)
	}

	if len(got.Decisions) != 0 {
		t.Fatalf("bundle included project-wide decisions: %+v", got.Decisions)
	}

	gotQuestionIDs := make([]core.QuestionID, 0, len(got.Questions))
	for _, q := range got.Questions {
		gotQuestionIDs = append(gotQuestionIDs, q.ID)
	}
	if len(gotQuestionIDs) != 2 || gotQuestionIDs[0] != 1 || gotQuestionIDs[1] != 2 {
		t.Fatalf("question IDs = %v, want [1 2]", gotQuestionIDs)
	}

	gotAttachmentIDs := make([]core.AttachmentID, 0, len(got.Attachments))
	for _, item := range got.Attachments {
		gotAttachmentIDs = append(gotAttachmentIDs, item.ID)
	}
	if len(gotAttachmentIDs) != 2 || gotAttachmentIDs[0] != 1 || gotAttachmentIDs[1] != 2 {
		t.Fatalf("attachment IDs = %v, want [1 2]", gotAttachmentIDs)
	}

	want := `# TSK-7 — Task

- Status: in_progress
- Project: PROJ-1

## Description

_None._

## Path scopes

- src/**

## Acceptance criteria

_None._

## Child tasks

_None._

## Open questions

### Q-1 — Should claims expire? (high)

- Task: TSK-7
- Context: Audit metadata ages.

### Q-2 — Project-wide? (medium)

## Attachments

### ATT-1 — mock.png

- URI: dyad://attachment/ATT-1
- Media type: image/png
- Caption: A mock of the dashboard.

### ATT-2 — schema.json

- URI: dyad://attachment/ATT-2
- Media type: application/json`

	if markdown := got.Markdown(); markdown != want {
		t.Fatalf("Markdown() mismatch\n--- got ---\n%s\n--- want ---\n%s", markdown, want)
	}
}

func TestBuildEmptySections(t *testing.T) {
	got, err := bundle.Build(context.Background(), core.TaskID(7),
		&fakeTaskBundler{bundle: baseTask()},
		&fakeQuestionMatcher{},
		&fakeAttachmentLister{},
	)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}

	if len(got.Decisions) != 0 || len(got.Questions) != 0 || len(got.Attachments) != 0 {
		t.Fatalf("decisions = %v, questions = %v, attachments = %v", got.Decisions, got.Questions, got.Attachments)
	}

	markdown := got.Markdown()
	for _, want := range []string{"## Open questions\n\n_None._", "## Attachments\n\n_None."} {
		if !strings.Contains(markdown, want) {
			t.Fatalf("Markdown() = %q, missing %q", markdown, want)
		}
	}
}

func TestBuildErrors(t *testing.T) {
	tests := []struct {
		name        string
		tasks       *fakeTaskBundler
		questions   *fakeQuestionMatcher
		attachments *fakeAttachmentLister
		wantErr     error
		wantText    string
	}{
		{
			name:        "task error",
			tasks:       &fakeTaskBundler{err: core.ErrNotFound},
			questions:   &fakeQuestionMatcher{},
			attachments: &fakeAttachmentLister{},
			wantErr:     core.ErrNotFound,
		},
		{
			name:        "question error",
			tasks:       &fakeTaskBundler{bundle: baseTask()},
			questions:   &fakeQuestionMatcher{err: errors.New("question boom")},
			attachments: &fakeAttachmentLister{},
			wantText:    "match questions: question boom",
		},
		{
			name:        "attachment error",
			tasks:       &fakeTaskBundler{bundle: baseTask()},
			questions:   &fakeQuestionMatcher{},
			attachments: &fakeAttachmentLister{err: errors.New("attachment boom")},
			wantText:    "list attachments: attachment boom",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := bundle.Build(context.Background(), core.TaskID(7), tt.tasks, tt.questions, tt.attachments)
			if err == nil {
				t.Fatal("Build() error = nil, want error")
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("Build() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantText != "" && !strings.Contains(err.Error(), tt.wantText) {
				t.Fatalf("Build() error = %q, want substring %q", err, tt.wantText)
			}
		})
	}
}

func TestBuildPassesReleaseToQuestionMatcher(t *testing.T) {
	base := baseTask()
	base.Task.PathScopes = []string{"internal/store/**"}
	releaseID := core.ReleaseID(3)
	releaseNumber := core.ReleaseNumber(3)
	base.Task.ReleaseID = &releaseID
	base.Task.ReleaseNumber = &releaseNumber

	questions := &fakeQuestionMatcher{}
	got, err := bundle.Build(
		context.Background(),
		core.TaskID(7),
		&fakeTaskBundler{bundle: base},
		questions,
		&fakeAttachmentLister{},
	)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if questions.releaseID == nil || *questions.releaseID != releaseID {
		t.Fatalf("question matcher release = %v, want %v", questions.releaseID, releaseID)
	}
	if len(questions.scopes) != 1 || questions.scopes[0] != "internal/store/**" {
		t.Fatalf("question matcher scopes = %v", questions.scopes)
	}
	if got.Task.ReleaseID == nil || *got.Task.ReleaseID != releaseID {
		t.Fatalf("bundle task release = %v, want %v", got.Task.ReleaseID, releaseID)
	}
	if !strings.Contains(got.Markdown(), "- Release: REL-3") {
		t.Fatalf("bundle Markdown missing release:\n%s", got.Markdown())
	}
}

func ptrTaskID(id core.TaskID) *core.TaskID { return &id }
