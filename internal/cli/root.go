package cli

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/version"
)

// RegisterFunc registers a project.
type RegisterFunc func(context.Context, project.RegisterInput) (project.Project, error)

// MCPFunc runs the MCP stdio server.
type MCPFunc func(context.Context) error

// WebServeFunc launches the optional browser server.
type WebServeFunc func(context.Context, string) error

// UninstallOptions selects what an uninstall removes.
type UninstallOptions struct {
	RemoveBinary bool
	ClearConfig  bool
}

// UninstallFunc removes the selected Dyad installation pieces.
type UninstallFunc func(context.Context, UninstallOptions) error

// Deps carries the adapters and streams used by the command tree.
type Deps struct {
	Register    RegisterFunc
	Projects    ProjectDeps
	Tasks       TaskDeps
	Decisions   DecisionDeps
	Questions   QuestionDeps
	Releases    ReleaseDeps
	Attachments AttachmentDeps
	Search      SearchDeps
	Portability PortabilityDeps
	Sync        SyncDeps
	Resolve     ResolveDeps
	Version     version.Info
	MCP         MCPFunc
	WebServe    WebServeFunc
	TUI         TUIFunc
	GlobalTUI   TUIFunc
	Setup       SetupFunc
	Uninstall   UninstallFunc
	In          io.Reader
	Out         io.Writer
	Err         io.Writer
}

// ResolveDeps maps public project-local numbers to internal storage keys.
type ResolveDeps struct {
	Task     func(context.Context, core.TaskNumber) (core.TaskID, error)
	Decision func(context.Context, core.DecisionNumber) (core.DecisionID, error)
	Question func(context.Context, core.QuestionNumber) (core.QuestionID, error)
	Release  func(context.Context, core.ReleaseNumber) (core.ReleaseID, error)
}

// NewRootCommand builds the Dyad command tree.
func NewRootCommand(deps Deps) *cobra.Command {
	if deps.In == nil {
		deps.In = os.Stdin
	}
	if deps.Out == nil {
		deps.Out = os.Stdout
	}
	if deps.Err == nil {
		deps.Err = os.Stderr
	}
	if deps.Version.Version == "" {
		deps.Version = version.Current()
	}

	var (
		uninstall bool
		clear     bool
	)

	root := &cobra.Command{
		Use:   "dyad",
		Short: "Local-first coordination ledger for developers and AI agents",
		Long: "Local-first coordination ledger for developers and AI coding agents.\n\n" +
			"Run dyad with no arguments to open the interactive dashboard for the project " +
			"resolved from the current directory. Run dyad global for the cross-project Global Glance. Run dyad --help for the full command list.",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       deps.Version.String(),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if clear && !uninstall {
				return fmt.Errorf("%w: --clear requires --uninstall", core.ErrInvalidInput)
			}
			if uninstall {
				return runUninstall(cmd, deps, clear)
			}
			return launchTUI(cmd.Context(), deps)
		},
	}
	root.SetIn(deps.In)
	root.SetOut(deps.Out)
	root.SetErr(deps.Err)
	root.SetVersionTemplate("dyad {{.Version}}\n")
	root.Flags().BoolVar(&uninstall, "uninstall", false, "remove the dyad binary and all local data")
	root.Flags().BoolVar(&clear, "clear", false, "skip the uninstall confirmation prompt")
	root.AddCommand(newRegisterCommand(deps))
	root.AddCommand(newProjectCommand(deps))
	root.AddCommand(newTaskCommand(deps))
	root.AddCommand(newDecisionCommand(deps))
	root.AddCommand(newQuestionCommand(deps))
	root.AddCommand(newReleaseCommand(deps))
	root.AddCommand(newAttachmentCommand(deps))
	root.AddCommand(newSearchCommand(deps))
	root.AddCommand(newExportCommand(deps))
	root.AddCommand(newImportCommand(deps))
	root.AddCommand(newSyncCommand(deps))
	root.AddCommand(newMCPCommand(deps))
	if deps.WebServe != nil {
		root.AddCommand(newServeCommand(deps))
	}
	root.AddCommand(newTUICommand(deps))
	root.AddCommand(newGlobalCommand(deps))
	root.AddCommand(newSetupCommand(deps))
	root.AddCommand(newVersionCommand(deps))

	return root
}
