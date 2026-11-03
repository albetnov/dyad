package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/export"
	"github.com/albetnov/dyad/internal/ledgersync"
	"github.com/albetnov/dyad/internal/project"
)

// SyncDeps carries the automatic raw-ledger synchronization use cases.
type SyncDeps struct {
	Enable  func(context.Context, ledgersync.EnableInput) (ledgersync.EnableResult, error)
	Disable func(context.Context) (project.Project, error)
}

type syncEnableOutput struct {
	ProjectID   string        `json:"project_id"`
	ProjectName string        `json:"project_name"`
	Enabled     bool          `json:"enabled"`
	Path        string        `json:"path"`
	Counts      export.Counts `json:"counts"`
}

type syncDisableOutput struct {
	ProjectID   string `json:"project_id"`
	ProjectName string `json:"project_name"`
	Enabled     bool   `json:"enabled"`
}

func newSyncCommand(deps Deps) *cobra.Command {
	var (
		off    bool
		asJSON bool
	)

	cmd := &cobra.Command{
		Use:   "sync [PATH]",
		Short: "Enable or disable automatic raw-ledger export",
		Long: "Enable automatic raw-ledger export for the current project. The raw directory " +
			"is written to PATH (default .dyad/ledger under the project root) after every " +
			"successful ledger mutation. Dyad never runs Git; commit the mirror yourself if " +
			"you want it in history. --off stops automatic export without deleting the directory.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if off {
				if len(args) == 1 {
					return fmt.Errorf("%w: --off does not accept a path", core.ErrInvalidInput)
				}
				current, err := deps.Sync.Disable(cmd.Context())
				if err != nil {
					return err
				}
				return writeSyncDisabled(cmd.OutOrStdout(), current, asJSON)
			}

			path := ""
			if len(args) == 1 {
				path = strings.TrimSpace(args[0])
			}
			result, err := deps.Sync.Enable(cmd.Context(), ledgersync.EnableInput{Path: path})
			if err != nil {
				return err
			}
			return writeSyncEnabled(cmd.OutOrStdout(), result, asJSON)
		},
	}

	cmd.Flags().BoolVar(&off, "off", false, "stop automatic export without deleting the mirror")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")
	return cmd
}

func writeSyncEnabled(w io.Writer, result ledgersync.EnableResult, asJSON bool) error {
	if asJSON {
		return writeJSON(w, syncEnableOutput{
			ProjectID:   result.Project.ID.String(),
			ProjectName: result.Project.Name,
			Enabled:     true,
			Path:        result.Settings.MirrorPath,
			Counts:      result.Result.Counts,
		})
	}

	_, err := fmt.Fprintf(
		w,
		"Sync enabled for %s (%s) at %s: %s.\n",
		result.Project.ID,
		result.Project.Name,
		result.Settings.MirrorPath,
		describeCounts(result.Result.Counts),
	)
	return err
}

func writeSyncDisabled(w io.Writer, current project.Project, asJSON bool) error {
	if asJSON {
		return writeJSON(w, syncDisableOutput{
			ProjectID:   current.ID.String(),
			ProjectName: current.Name,
			Enabled:     false,
		})
	}
	_, err := fmt.Fprintf(w, "Sync disabled for %s (%s).\n", current.ID, current.Name)
	return err
}
