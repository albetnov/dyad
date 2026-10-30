package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
)

func newTaskUpdateCommand(deps Deps) *cobra.Command {
	var (
		statusValue string
		actor       string
		summary     string
		asJSON      bool
	)

	cmd := &cobra.Command{
		Use:   "update TSK-n",
		Short: "Update a task's status",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			taskID, err := parseTaskIDArg(args[0])
			if err != nil {
				return err
			}
			status, err := parseRequiredStatus(statusValue)
			if err != nil {
				return err
			}
			if strings.TrimSpace(actor) == "" {
				return fmt.Errorf("%w: --actor is required", core.ErrInvalidInput)
			}

			updated, err := deps.Tasks.UpdateStatus(cmd.Context(), task.UpdateStatusInput{
				TaskID:  taskID,
				Actor:   actor,
				Status:  status,
				Summary: summary,
			})
			if err != nil {
				return err
			}
			return writeTask(cmd.OutOrStdout(), updated, asJSON)
		},
	}

	cmd.Flags().StringVar(&statusValue, "status", "", "new task status")
	cmd.Flags().StringVar(&actor, "actor", "", "agent or human identifier")
	cmd.Flags().StringVar(&summary, "summary", "", "status update summary")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
