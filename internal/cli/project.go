package cli

import (
	"context"
	"errors"

	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/project"
)

// errProjectProfileUnavailable is reported when the command tree has no
// project profile adapter.
var errProjectProfileUnavailable = errors.New("project profile is unavailable")

// ProjectDeps carries the project profile use cases used by the CLI. The app
// resolves the current project before these calls.
type ProjectDeps struct {
	Current           func(context.Context) (project.Project, error)
	UpdateDescription func(context.Context, core.ProjectID, string) (project.Project, error)
}

func newProjectCommand(deps Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "project",
		Short: "Inspect and describe the current project",
		Long: "Inspect the registered project, edit its Markdown cover description, " +
			"and attach files that belong to the project rather than a task.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	cmd.AddCommand(
		newProjectShowCommand(deps),
		newProjectDescribeCommand(deps),
		newProjectAttachCommand(deps),
	)
	return cmd
}
