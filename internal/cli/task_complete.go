package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/core"
)

func newTaskCompleteCommand(deps Deps) *cobra.Command {
	var summary, requestID string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "complete TSK-n",
		Short: "Complete a task after satisfying its acceptance criteria",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(summary) == "" {
				return fmt.Errorf("%w: --summary is required", core.ErrInvalidInput)
			}
			id, err := parseTaskIDArg(deps, cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if strings.TrimSpace(requestID) == "" {
				return fmt.Errorf("%w: --request-id is required", core.ErrInvalidInput)
			}
			if deps.Tasks.Complete == nil {
				return fmt.Errorf("task completion workflow is not configured")
			}
			updated, err := deps.Tasks.Complete(cmd.Context(), id, strings.TrimSpace(requestID), strings.TrimSpace(summary))
			if err != nil {
				return err
			}
			return writeTask(cmd.OutOrStdout(), updated, asJSON)
		},
	}
	cmd.Flags().StringVar(&summary, "summary", "", "required completion summary")
	cmd.Flags().StringVar(&requestID, "request-id", "", "required stable identifier for retry-safe completion")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")
	return cmd
}
