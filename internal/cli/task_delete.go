package cli

import "github.com/spf13/cobra"

func newTaskDeleteCommand(deps Deps) *cobra.Command {
	var asJSON bool

	cmd := &cobra.Command{
		Use:   "delete TSK-n [TSK-n...]",
		Short: "Delete one or more tasks that have no child tasks",
		Long: "Delete tasks by ID in input order. Tasks with children are rejected; reparent or delete " +
			"the children first. Partial success is reported per task.",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				taskID, number, err := parseTaskRef(deps, cmd.Context(), args[0])
				if err != nil {
					return err
				}
				if err := deps.Tasks.Delete(cmd.Context(), taskID); err != nil {
					return err
				}
				return writeDeletedTask(cmd.OutOrStdout(), number, asJSON)
			}

			results := make([]bulkTaskOutcome, len(args))
			for index, value := range args {
				taskID, number, err := parseTaskRef(deps, cmd.Context(), value)
				outcome := bulkTaskOutcome{Index: index, ID: number}
				if err == nil {
					err = deps.Tasks.Delete(cmd.Context(), taskID)
					outcome.Deleted = err == nil
				}
				outcome.Err = err
				results[index] = outcome
			}
			if err := writeBulkTasks(cmd.OutOrStdout(), results, asJSON); err != nil {
				return err
			}
			return bulkTaskError(results)
		},
	}

	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
