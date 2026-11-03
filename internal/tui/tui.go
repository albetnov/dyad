// Package tui implements Dyad's terminal dashboard.
package tui

import (
	"context"
	"io"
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
	"github.com/albetnov/dyad/internal/tui/termimage"
)

// Loader loads the data shown by the shell.
type Loader interface {
	Load(ctx context.Context) (project.Project, []task.Task, error)
	Detail(ctx context.Context, taskID core.TaskID) (bundle.Bundle, error)
	// PreviewAttachment reads a bounded text window for the reader card.
	PreviewAttachment(ctx context.Context, attachmentID core.AttachmentID) (attachment.Preview, error)
	// PreviewImageAttachment reads and normalizes a raster image for the
	// reader card.
	PreviewImageAttachment(ctx context.Context, attachmentID core.AttachmentID) (attachment.ImagePreview, error)
}

// Opener hands a stored file to the desktop's file manager. The shell only
// calls it from a tea.Cmd.
type Opener interface {
	OpenAttachment(ctx context.Context, item attachment.Attachment) error
}

// Editor applies the task mutations the shell can request. All calls happen
// inside tea.Cmd, never during Update.
type Editor interface {
	AddTask(ctx context.Context, input task.AddInput) (task.Task, error)
	UpdateTaskInfo(ctx context.Context, input task.UpdateInfoInput) (task.Task, error)
	UpdateTaskStatus(ctx context.Context, input task.UpdateStatusInput) (task.Task, error)
	ClaimTask(ctx context.Context, input task.ClaimInput) (task.Task, error)
	UnclaimTask(ctx context.Context, id core.TaskID) (task.Task, error)
	DeleteTask(ctx context.Context, id core.TaskID) error
}

// Catalog lists the project's decisions, questions, and releases for the
// drawers, and applies the release cut.
type Catalog interface {
	Decisions(ctx context.Context) ([]decision.Decision, error)
	Questions(ctx context.Context) ([]question.Question, error)
	Releases(ctx context.Context) ([]release.Detail, error)
	Attachments(ctx context.Context) ([]attachment.Attachment, error)
	CutRelease(ctx context.Context, input release.CutInput) (release.Release, error)
	Search(ctx context.Context, query string, limit int) ([]search.Result, error)
}

// Projects applies project-profile writes the Glance page can request.
type Projects interface {
	UpdateProjectDescription(ctx context.Context, id core.ProjectID, description string) (project.Project, error)
	AddProjectFile(ctx context.Context, id core.ProjectID, path, caption string) (attachment.Attachment, error)
}

// Backend groups the ports the shell consumes. Editor, Catalog, and Projects
// may be nil when the caller only wants the read-only surface.
type Backend struct {
	Loader   Loader
	Editor   Editor
	Catalog  Catalog
	Projects Projects
	Opener   Opener
}

// Options configures presentation and identity derived from the process
// environment.
type Options struct {
	// Color enables semantic colors. Set false when NO_COLOR is present.
	Color bool
	// Mouse enables mouse capture and click/wheel handling. Set false when
	// DYAD_NO_MOUSE is present.
	Mouse bool
	// Motion enables the refresh spinner and eased inspector scrolling. Set
	// false when DYAD_NO_MOTION is present.
	Motion bool
	// Now returns the time shown by claim windows. Leave nil to use time.Now.
	Now func() time.Time
	// Agent is the self-reported identity recorded by the claim action.
	Agent task.AgentInfo
	// Images is the resolved inline-image capability. The zero value keeps the
	// reader on its system-open path.
	Images termimage.Support
}

// Run starts the dashboard on out and blocks until the user quits.
func Run(ctx context.Context, backend Backend, out io.Writer, options Options) error {
	program := tea.NewProgram(New(ctx, backend, options), tea.WithContext(ctx), tea.WithOutput(out))
	_, err := program.Run()
	return err
}
