package cli

import (
	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/task"
)

func newTaskListCommand(deps Deps) *cobra.Command {
	var (
		statusValue string
		asJSON      bool
	)

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List tasks in the current project",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			status, err := parseOptionalStatus(statusValue)
			if err != nil {
				return err
			}

			tasks, err := deps.Tasks.List(cmd.Context(), task.ListInput{Status: status})
			if err != nil {
				return err
			}
			return writeTasks(cmd.OutOrStdout(), tasks, asJSON)
		},
	}

	cmd.Flags().StringVar(&statusValue, "status", "", "filter by task status")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
