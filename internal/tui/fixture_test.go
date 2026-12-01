package tui

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/bundle"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/search"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/editor"
)

// baseTime anchors every claim window so frames and durations are stable.
var baseTime = time.Date(2026, 10, 31, 14, 0, 0, 0, time.UTC)

var (
	fixtureImagePNGOnce sync.Once
	fixtureImagePNGData []byte
)

// fixedNow is 42 minutes after baseTime: the newest movement on the fixture.
func fixedNow() time.Time {
	return baseTime.Add(42 * time.Minute)
}

// fakeLoader serves the fixture and records mutations for assertions.
type fakeLoader struct {
	mu sync.Mutex

	project       project.Project
	tasks         []task.Task
	details       map[core.TaskID]bundle.Bundle
	decisions     []decision.Decision
	questions     []question.Question
	releases      []release.Detail
	attachments   []attachment.Attachment
	previews      map[core.AttachmentID]attachment.Preview
	previewErr    error
	imagePreviews map[core.AttachmentID]attachment.ImagePreview
	imageErr      error
	opened        []core.AttachmentID
	openErr       error
	cuts          []release.CutInput
	searchResults []search.Result
	searchErr     error
	searches      []string
	loadErr       error
	detailErr     error

	added         []task.AddInput
	infoUpdates   []task.UpdateInfoInput
	statusUpdates []task.UpdateStatusInput
	claims        []task.ClaimInput
	unclaims      []core.TaskID
	deleted       []core.TaskID
	deleteErr     error
	projectFiles  []string
}

func (f *fakeLoader) Load(context.Context) (project.Project, []task.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.loadErr != nil {
		return project.Project{}, nil, f.loadErr
	}
	return f.project, slices.Clone(f.tasks), nil
}

func (f *fakeLoader) Detail(_ context.Context, id core.TaskID) (bundle.Bundle, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.detailErr != nil {
		return bundle.Bundle{}, f.detailErr
	}
	if detail, ok := f.details[id]; ok {
		return detail, nil
	}
	return bundle.Bundle{Task: task.Task{ID: id, ProjectID: 1, Number: core.TaskNumber(id), Title: "Task " + id.String()}}, nil
}

func (f *fakeLoader) Decisions(context.Context) ([]decision.Decision, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.decisions, nil
}

func (f *fakeLoader) Questions(context.Context) ([]question.Question, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.questions, nil
}

func (f *fakeLoader) Attachments(context.Context) ([]attachment.Attachment, error) {
	return f.attachments, nil
}

func (f *fakeLoader) PreviewAttachment(_ context.Context, id core.AttachmentID) (attachment.Preview, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.previewErr != nil {
		return attachment.Preview{}, f.previewErr
	}
	if preview, ok := f.previews[id]; ok {
		return preview, nil
	}
	return attachment.Preview{}, core.ErrNotFound
}

func (f *fakeLoader) PreviewImageAttachment(_ context.Context, id core.AttachmentID) (attachment.ImagePreview, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.imageErr != nil {
		return attachment.ImagePreview{}, f.imageErr
	}
	if preview, ok := f.imagePreviews[id]; ok {
		return preview, nil
	}
	return attachment.ImagePreview{}, core.ErrNotFound
}

func (f *fakeLoader) OpenAttachment(_ context.Context, item attachment.Attachment) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.opened = append(f.opened, item.ID)
	return f.openErr
}

func (f *fakeLoader) UpdateProjectDescription(_ context.Context, _ core.ProjectID, description string) (project.Project, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.project.Description = description
	return f.project, nil
}

func (f *fakeLoader) AddProjectFile(_ context.Context, id core.ProjectID, source, caption string) (attachment.Attachment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.projectFiles = append(f.projectFiles, source)
	next := core.AttachmentID(1)
	for _, item := range f.attachments {
		next = max(next, item.ID+1)
	}
	created := attachment.Attachment{
		ID:        next,
		ProjectID: id,
		Filename:  filepath.Base(source),
		Path:      source,
		MediaType: attachment.MediaType(source),
		Caption:   caption,
		CreatedAt: fixedNow(),
	}
	f.attachments = append(f.attachments, created)
	return created, nil
}

func (f *fakeLoader) Releases(context.Context) ([]release.Detail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.releases), nil
}

func (f *fakeLoader) CutRelease(_ context.Context, input release.CutInput) (release.Release, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.cuts = append(f.cuts, input)
	for i, item := range f.releases {
		if item.Release.ID != input.ReleaseID {
			continue
		}
		if item.Release.Status != release.StatusPlanned {
			return release.Release{}, core.ErrInvalidTransition
		}
		if len(item.Blockers) > 0 && !input.Force {
			return release.Release{}, &release.BlockedError{ReleaseID: input.ReleaseID, Blockers: item.Blockers}
		}
		item.Release.Status = release.StatusCut
		item.Release.Forced = len(item.Blockers) > 0 && input.Force
		cutAt := fixedNow()
		item.Release.CutAt = &cutAt
		f.releases[i] = item
		return item.Release, nil
	}
	return release.Release{}, core.ErrNotFound
}

func (f *fakeLoader) Search(_ context.Context, query string, limit int) ([]search.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.searches = append(f.searches, query)
	if f.searchErr != nil {
		return nil, f.searchErr
	}
	needle := strings.ToLower(strings.TrimSpace(query))
	results := make([]search.Result, 0, len(f.searchResults))
	for _, result := range f.searchResults {
		haystack := strings.ToLower(result.ID + " " + result.Title + " " + result.Snippet + " " + result.ProjectName)
		if needle != "" && !strings.Contains(haystack, needle) {
			continue
		}
		results = append(results, result)
		if limit > 0 && len(results) >= limit {
			break
		}
	}
	return results, nil
}

func (f *fakeLoader) AddTask(_ context.Context, input task.AddInput) (task.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.added = append(f.added, input)
	next := core.TaskID(1)
	for _, existing := range f.tasks {
		next = max(next, existing.ID+1)
	}
	created := task.Task{
		ID:                 next,
		ProjectID:          input.ProjectID,
		Number:             core.TaskNumber(next),
		ParentID:           input.ParentID,
		Title:              input.Title,
		Description:        input.Description,
		PathScopes:         input.PathScopes,
		AcceptanceCriteria: input.AcceptanceCriteria,
		Status:             task.StatusUnassigned,
		CreatedAt:          baseTime,
		UpdatedAt:          baseTime,
	}
	f.tasks = append(f.tasks, created)
	return created, nil
}

func (f *fakeLoader) UpdateTaskInfo(_ context.Context, input task.UpdateInfoInput) (task.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.infoUpdates = append(f.infoUpdates, input)
	for i, existing := range f.tasks {
		if existing.ID != input.TaskID {
			continue
		}
		if input.Title != nil {
			existing.Title = *input.Title
		}
		if input.Description != nil {
			existing.Description = *input.Description
		}
		if input.PathScopes != nil {
			existing.PathScopes = *input.PathScopes
		}
		if input.AcceptanceCriteria != nil {
			existing.AcceptanceCriteria = *input.AcceptanceCriteria
		}
		if input.ClearParent {
			existing.ParentID = nil
		}
		if input.ParentID != nil {
			parent := *input.ParentID
			existing.ParentID = &parent
		}
		f.tasks[i] = existing
		return existing, nil
	}
	return task.Task{}, core.ErrNotFound
}

func (f *fakeLoader) UpdateTaskStatus(_ context.Context, input task.UpdateStatusInput) (task.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.statusUpdates = append(f.statusUpdates, input)
	for i, existing := range f.tasks {
		if existing.ID != input.TaskID {
			continue
		}
		if !task.CanTransition(existing.Status, input.Status) {
			return task.Task{}, core.ErrInvalidTransition
		}
		existing.Status = input.Status
		f.tasks[i] = existing
		return existing, nil
	}
	return task.Task{}, core.ErrNotFound
}

func (f *fakeLoader) ClaimTask(_ context.Context, input task.ClaimInput) (task.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.claims = append(f.claims, input)
	for i, existing := range f.tasks {
		if existing.ID != input.TaskID {
			continue
		}
		if task.IsTerminal(existing.Status) {
			return task.Task{}, core.ErrConflict
		}
		label := input.Agent.Label
		harness := input.Agent.Harness
		model := input.Agent.Model
		claimedAt := baseTime
		existing.ClaimedBy = &label
		existing.ClaimedByHarness = &harness
		existing.ClaimedByModel = &model
		existing.ClaimedAt = &claimedAt
		if existing.Status == task.StatusUnassigned {
			existing.Status = task.StatusInProgress
		}
		f.tasks[i] = existing
		return existing, nil
	}
	return task.Task{}, core.ErrNotFound
}

func (f *fakeLoader) DeleteTask(_ context.Context, id core.TaskID) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.deleteErr != nil {
		return f.deleteErr
	}
	for _, existing := range f.tasks {
		if existing.ParentID != nil && *existing.ParentID == id {
			return core.ErrConflict
		}
	}
	for i, existing := range f.tasks {
		if existing.ID != id {
			continue
		}
		f.tasks = append(f.tasks[:i], f.tasks[i+1:]...)
		f.deleted = append(f.deleted, id)
		delete(f.details, id)
		return nil
	}
	return core.ErrNotFound
}

func (f *fakeLoader) UnclaimTask(_ context.Context, id core.TaskID) (task.Task, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.unclaims = append(f.unclaims, id)
	for i, existing := range f.tasks {
		if existing.ID != id {
			continue
		}
		if task.IsTerminal(existing.Status) {
			return task.Task{}, core.ErrConflict
		}
		existing.Status = task.StatusUnassigned
		existing.ClaimedBy = nil
		existing.ClaimedByHarness = nil
		existing.ClaimedByModel = nil
		existing.ClaimedBySession = nil
		existing.ClaimedAt = nil
		f.tasks[i] = existing
		return existing, nil
	}
	return task.Task{}, core.ErrNotFound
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
	release1 := core.ReleaseID(1)
	release2 := core.ReleaseID(2)
	release3 := core.ReleaseID(3)

	tasks := []task.Task{
		{ID: 1, ProjectID: 1, Title: "Repo contract and module path", Status: task.StatusDone,
			ReleaseID: &release3, CreatedAt: baseTime, UpdatedAt: baseTime.Add(3 * time.Minute)},
		{
			ID:                      2,
			ProjectID:               1,
			Title:                   "OAuth middleware",
			Description:             "Refresh-token rotation for the **OAuth** flow.\n\n- Keep callbacks stable",
			Status:                  task.StatusInProgress,
			ReleaseID:               &release1,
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
			ReleaseID: &release1, ClaimedAt: &claim3, CreatedAt: baseTime.Add(2 * time.Minute), UpdatedAt: updated3},
		{ID: 4, ProjectID: 1, ParentID: &parent, Title: "FTS search", Status: task.StatusBlocked,
			ReleaseID: &release2, ClaimedAt: &claim4, CreatedAt: baseTime.Add(4 * time.Minute), UpdatedAt: updated4},
		{ID: 5, ProjectID: 1, Title: "TUI shell", Status: task.StatusUnassigned,
			ReleaseID: &release3, CreatedAt: baseTime.Add(5 * time.Minute), UpdatedAt: baseTime.Add(5 * time.Minute)},
	}
	return decorateFixtureTasks(tasks)
}

// decorateFixtureTasks mirrors what the repository does on read: every public
// number is present and every displayed reference resolves.
func decorateFixtureTasks(tasks []task.Task) []task.Task {
	for index := range tasks {
		item := &tasks[index]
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
	}
	return tasks
}

func fixtureDecisions() []decision.Decision {
	decisions := []decision.Decision{
		{
			ID: 1, ProjectID: 1, Title: "Use WAL mode", Status: decision.StatusAccepted,
			Context:  "Concurrent readers must not block the ledger writer.",
			Decision: "Enable WAL through the DSN and keep one connection.",
			OptionsConsidered: []string{
				"Default rollback journal",
				"WAL with a single process connection",
			},
			Consequences: "Readers see consistent snapshots; files need checkpointing.",
			PathScopes:   []string{"internal/store/**"},
		},
		{
			ID: 2, ProjectID: 1, Title: "Adopt relative path scopes", Status: decision.StatusProposed,
			Context:  "Scope matching depends on a stable base.",
			Decision: "Store scopes relative to the project root.",
		},
		{
			ID: 3, ProjectID: 1, Title: "Defer refresh token rotation", Status: decision.StatusAccepted,
			Context:  "Redis is unavailable in the runtime container.",
			Decision: "Ship rotation in v1.1.",
		},
	}
	for index := range decisions {
		decisions[index].Number = core.DecisionNumber(decisions[index].ID)
	}
	return decisions
}

func fixtureReleases() []release.Detail {
	cutAt := baseTime.Add(6 * time.Minute)
	details := []release.Detail{
		{Release: release.Release{
			ID: 1, ProjectID: 1, Name: "OAuth beta", VersionTag: "v1.0.0-beta",
			GitCommit: "4f2a9c1", GitTag: "v1.0.0-beta", GitRemoteURL: "git@example.com:maneku/app.git",
			Status: release.StatusPlanned, CreatedAt: baseTime, UpdatedAt: baseTime,
		}},
		{
			Release: release.Release{
				ID: 2, ProjectID: 1, Name: "Search GA", VersionTag: "v1.1.0",
				GitCommit: "8b31de0", GitRemoteURL: "git@example.com:maneku/app.git",
				Status: release.StatusPlanned, CreatedAt: baseTime, UpdatedAt: baseTime,
			},
			Blockers: []release.Blocker{
				{QuestionID: 4, Question: "Ship with the known auth gap?"},
			},
		},
		{Release: release.Release{
			ID: 3, ProjectID: 1, Name: "Foundation", VersionTag: "v0.9.0",
			GitCommit: "a71c0d4", GitTag: "v0.9.0", GitRemoteURL: "git@example.com:maneku/app.git",
			Status: release.StatusCut, Forced: true, CutAt: &cutAt,
			CreatedAt: baseTime, UpdatedAt: cutAt,
		}},
	}
	for index := range details {
		details[index].Release.Number = core.ReleaseNumber(details[index].Release.ID)
		for blockerIndex := range details[index].Blockers {
			details[index].Blockers[blockerIndex].QuestionNumber = core.QuestionNumber(details[index].Blockers[blockerIndex].QuestionID)
		}
	}
	return details
}

func fixtureQuestions() []question.Question {
	questions := []question.Question{
		{
			ID: 1, ProjectID: 1, Question: "Should claims expire?", Priority: question.PriorityHigh,
			Status:  question.StatusOpen,
			Context: "Stale claims may hide abandoned work.",
		},
		{
			ID: 2, ProjectID: 1, Question: "Which cookie flags?", Priority: question.PriorityMedium,
			Status:  question.StatusOpen,
			Context: "Security review needs an answer.",
		},
	}
	for index := range questions {
		questions[index].Number = core.QuestionNumber(questions[index].ID)
		if questions[index].TaskID != nil {
			questions[index].TaskNumber = new(core.TaskNumber(*questions[index].TaskID))
		}
	}
	return questions
}

func fixtureAttachments() []attachment.Attachment {
	attachments := []attachment.Attachment{
		{
			ID:        1,
			ProjectID: 1,
			TaskID:    ptrTaskID(2),
			Filename:  "oauth.md",
			Path:      "/home/dev/.config/dyad/attachments/proj_1/ab12-oauth.md",
			MediaType: "text/markdown",
			Size:      2048,
			Caption:   "OAuth flow and refresh-token notes",
			CreatedAt: baseTime,
		},
		{
			ID:        2,
			ProjectID: 1,
			TaskID:    ptrTaskID(2),
			Filename:  "dashboard.png",
			Path:      "/home/dev/.config/dyad/attachments/proj_1/cd34-dashboard.png",
			MediaType: "image/png",
			Size:      48213,
			Caption:   "Dashboard mock",
			CreatedAt: baseTime,
		},
	}
	for index := range attachments {
		if attachments[index].TaskID != nil {
			attachments[index].TaskNumber = new(core.TaskNumber(*attachments[index].TaskID))
		}
	}
	return attachments
}

// fixturePreviews supplies the reader window for the Markdown fixture. The
// section spans match the document's line numbers.
func fixturePreviews() map[core.AttachmentID]attachment.Preview {
	content := `# OAuth discovery

Refresh tokens rotate.

## Authorization code

The client redirects with a challenge.

### PKCE

Verifier and challenge travel separately.

## Refresh tokens

Rotate and revoke.

# Operations

Run the smoke check.`
	attachments := fixtureAttachments()
	return map[core.AttachmentID]attachment.Preview{
		1: {
			Attachment: attachments[0],
			Data:       []byte(content),
			Size:       int64(len(content)),
			Sections: []attachment.MarkdownSection{
				{ID: "oauth-discovery", Title: "OAuth discovery", Level: 1, StartLine: 1, EndLine: 16},
				{ID: "authorization-code", Title: "Authorization code", Level: 2, StartLine: 5, EndLine: 12},
				{ID: "pkce", Title: "PKCE", Level: 3, StartLine: 9, EndLine: 12},
				{ID: "refresh-tokens", Title: "Refresh tokens", Level: 2, StartLine: 13, EndLine: 16},
				{ID: "operations", Title: "Operations", Level: 1, StartLine: 17, EndLine: 19},
			},
		},
	}
}

func fixtureImagePreviews() map[core.AttachmentID]attachment.ImagePreview {
	item := fixtureAttachments()[1]
	return map[core.AttachmentID]attachment.ImagePreview{
		item.ID: {
			Attachment: item,
			PNG:        fixtureImagePNG(),
			Width:      640,
			Height:     480,
			Size:       item.Size,
		},
	}
}

// fixtureImagePNG returns shared immutable PNG bytes for the image preview
// fixture. Encoding the same 640x480 test image for every fake loader is slow
// under the race detector.
func fixtureImagePNG() []byte {
	fixtureImagePNGOnce.Do(func() {
		var data bytes.Buffer
		if err := png.Encode(&data, image.NewNRGBA(image.Rect(0, 0, 640, 480))); err != nil {
			panic(err)
		}
		fixtureImagePNGData = bytes.Clone(data.Bytes())
	})
	return fixtureImagePNGData
}

func fixtureSearchResults() []search.Result {
	return []search.Result{
		{
			Kind:        search.KindTask,
			ID:          "TSK-2",
			ProjectID:   1,
			ProjectName: "maneku",
			Title:       "OAuth middleware",
			Snippet:     "[OAuth] middleware rotates refresh tokens in the gateway.",
		},
		{
			Kind:        search.KindAttachment,
			ID:          "ATT-1",
			ProjectID:   1,
			ProjectName: "maneku",
			Title:       "oauth.md",
			Snippet:     "# [OAuth] discovery\nRefresh tokens rotate.",
		},
		{
			Kind:        search.KindTask,
			ID:          "TSK-12",
			ProjectID:   2,
			ProjectName: "atlas",
			Title:       "OAuth callback",
			Snippet:     "[OAuth] callback handler lives in the atlas gateway.",
		},
		{
			Kind:        search.KindDecision,
			ID:          "DEC-3",
			ProjectID:   1,
			ProjectName: "maneku",
			Title:       "Defer refresh token rotation",
			Snippet:     "Refresh tokens [rotate] in v1.1.",
		},
	}
}

func fixtureDetail() map[core.TaskID]bundle.Bundle {
	tasks := fixtureTasks()
	decisions := fixtureDecisions()
	questions := fixtureQuestions()
	return map[core.TaskID]bundle.Bundle{
		2: {
			Task:        tasks[1],
			Decisions:   []decision.Decision{decisions[0], decisions[2]},
			Questions:   questions,
			Attachments: fixtureAttachments(),
		},
	}
}

func newFakeLoader() *fakeLoader {
	tasks := fixtureTasks()
	// Most TUI tests focus on actions for a particular task and rely on the
	// fixture's ID order. Dedicated tree tests cover creation-time ordering.
	for i := range tasks {
		tasks[i].CreatedAt = baseTime
	}
	return &fakeLoader{
		project:       fixtureProject(),
		tasks:         tasks,
		details:       fixtureDetail(),
		decisions:     fixtureDecisions(),
		questions:     fixtureQuestions(),
		releases:      fixtureReleases(),
		attachments:   fixtureAttachments(),
		previews:      fixturePreviews(),
		imagePreviews: fixtureImagePreviews(),
		searchResults: fixtureSearchResults(),
	}
}

func newTestModel(t *testing.T, options Options) (Model, *fakeLoader) {
	t.Helper()
	loader := newFakeLoader()
	backend := Backend{Loader: loader, Editor: loader, Catalog: loader, Opener: loader}
	return docketModel(New(context.Background(), backend, options)), loader
}

// docketModel starts an existing model on the task docket. Glance is the
// shipped initial page; docket-focused tests opt into it explicitly.
func docketModel(m Model) Model {
	m.page = PageDocket
	m.relayout()
	return m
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

// runCmds executes a command, flattening tea.BatchMsg into its messages.
func runCmds(t *testing.T, cmd tea.Cmd) []tea.Msg {
	t.Helper()
	if cmd == nil {
		return nil
	}
	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}
	var messages []tea.Msg
	for _, child := range batch {
		messages = append(messages, runCmds(t, child)...)
	}
	return messages
}

// typeText sends each rune as a key press.
func typeText(t *testing.T, m Model, text string) Model {
	t.Helper()
	for _, r := range text {
		m, _ = send(t, m, keyPress(r))
	}
	return m
}

// applySaved sends a form save result and replays the refresh load.
func applySaved(t *testing.T, m Model, msg editor.SavedMsg) Model {
	t.Helper()
	next, cmd := send(t, m, msg)
	return replayLoads(t, next, cmd)
}

// applyDeleted sends a delete result and replays the refresh load.
func applyDeleted(t *testing.T, m Model, msg editor.DeletedMsg) Model {
	t.Helper()
	next, cmd := send(t, m, msg)
	return replayLoads(t, next, cmd)
}

// applyClaim sends a claim result and replays the refresh load.
func applyClaim(t *testing.T, m Model, msg claimMsg) Model {
	t.Helper()
	next, cmd := send(t, m, msg)
	return replayLoads(t, next, cmd)
}

// applyUnclaim sends an unclaim result and replays the refresh load.
func applyUnclaim(t *testing.T, m Model, msg unclaimMsg) Model {
	t.Helper()
	next, cmd := send(t, m, msg)
	return replayLoads(t, next, cmd)
}

// replayLoads applies the refresh load a successful mutation returns.
func replayLoads(t *testing.T, next Model, cmd tea.Cmd) Model {
	t.Helper()
	for _, result := range runCmds(t, cmd) {
		if loaded, ok := result.(loadedMsg); ok {
			var detailCmd tea.Cmd
			next, detailCmd = send(t, next, loaded)
			if detailCmd != nil {
				next, _ = send(t, next, runCmd(t, detailCmd))
			}
		}
	}
	return next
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

// spreadIntake spreads creation timestamps across the fourteen-day window so
// the tally shows a shape instead of a single column. Rankings driven by
// UpdatedAt, priority, or ID keep their order.
func spreadIntake(loader *fakeLoader) {
	for index := range loader.tasks {
		loader.tasks[index].CreatedAt = baseTime.AddDate(0, 0, -2*index)
	}
	for index := range loader.questions {
		loader.questions[index].CreatedAt = baseTime.AddDate(0, 0, -2-2*index)
	}
	for index := range loader.releases {
		day := 1 + 4*(len(loader.releases)-1-index)
		loader.releases[index].Release.CreatedAt = baseTime.AddDate(0, 0, -day)
	}
	for index := range loader.attachments {
		day := 1 + 3*(len(loader.attachments)-1-index)
		loader.attachments[index].CreatedAt = baseTime.AddDate(0, 0, -day)
	}
}

// glanceModel builds the shipped initial page with every queue loaded.
func glanceModel(t *testing.T, options Options, width, height int) (Model, *fakeLoader) {
	t.Helper()
	loader := newFakeLoader()
	loader.project.Description = "## Local-first ledger\n\nOne database for **tasks, decisions, and questions**, addressed by humans and agents.\n\nFiles live in XDG. Nothing is written into the repository."
	spreadIntake(loader)
	backend := Backend{Loader: loader, Editor: loader, Catalog: loader, Projects: loader, Opener: loader}
	m := New(context.Background(), backend, options)
	m, _ = send(t, m, tea.WindowSizeMsg{Width: width, Height: height})
	m, _ = send(t, m, loadedMsgFor(t, loader))
	m, _ = send(t, m, recordsMsg{
		decisions: loader.decisions,
		questions: loader.questions,
		releases:  loader.releases,
	})
	m, _ = send(t, m, attachmentsMsg{attachments: loader.attachments})
	return m, loader
}

func ptrTaskID(id core.TaskID) *core.TaskID { return &id }

// leader opens the key index and presses each key in order.
func leader(t *testing.T, m Model, keys ...rune) Model {
	t.Helper()
	m, _ = send(t, m, specialKey(tea.KeySpace))
	for _, k := range keys {
		m, _ = send(t, m, keyPress(k))
	}
	return m
}

// leaderCmd opens the key index and returns the command from the last key.
func leaderCmd(t *testing.T, m Model, keys ...rune) (Model, tea.Cmd) {
	t.Helper()
	m, _ = send(t, m, specialKey(tea.KeySpace))
	var cmd tea.Cmd
	for _, k := range keys {
		m, cmd = send(t, m, keyPress(k))
	}
	return m, cmd
}
