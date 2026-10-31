// Package tui implements Dyad's read-only terminal dashboard.
package tui

import (
	"context"
	"io"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/albetnov/dyad/internal/bundle"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/task"
)

// Loader loads the read-only data shown by the shell.
type Loader interface {
	Load(ctx context.Context) (project.Project, []task.Task, error)
	Detail(ctx context.Context, taskID core.TaskID) (bundle.Bundle, error)
}

// Options configures presentation derived from the process environment.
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
}

// Run starts the dashboard on out and blocks until the user quits.
func Run(ctx context.Context, loader Loader, out io.Writer, options Options) error {
	program := tea.NewProgram(New(ctx, loader, options), tea.WithContext(ctx), tea.WithOutput(out))
	_, err := program.Run()
	return err
}
