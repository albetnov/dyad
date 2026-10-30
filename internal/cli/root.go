package cli

import (
	"context"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/project"
)

// RegisterFunc registers a project.
type RegisterFunc func(context.Context, project.RegisterInput) (project.Project, error)

// MCPFunc runs the MCP stdio server.
type MCPFunc func(context.Context) error

// Deps carries the adapters and streams used by the command tree.
type Deps struct {
	Register RegisterFunc
	Tasks    TaskDeps
	MCP      MCPFunc
	Out      io.Writer
	Err      io.Writer
}

// NewRootCommand builds the Dyad command tree.
func NewRootCommand(deps Deps) *cobra.Command {
	if deps.Out == nil {
		deps.Out = os.Stdout
	}
	if deps.Err == nil {
		deps.Err = os.Stderr
	}

	root := &cobra.Command{
		Use:           "dyad",
		Short:         "Local-first project tracker for humans and agents",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	root.SetOut(deps.Out)
	root.SetErr(deps.Err)
	root.AddCommand(newRegisterCommand(deps))
	root.AddCommand(newTaskCommand(deps))
	root.AddCommand(newMCPCommand(deps))

	return root
}
