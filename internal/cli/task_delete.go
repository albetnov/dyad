package cli

import "github.com/spf13/cobra"

func newTaskDeleteCommand(deps Deps) *cobra.Command {
	var asJSON bool

	cmd := &cobra.Command{
		Use:   "delete TSK-n",
		Short: "Delete a task that has no child tasks",
		Long:  "Delete a task by ID. Tasks with children are rejected; reparent or delete the children first.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			taskID, err := parseTaskIDArg(args[0])
			if err != nil {
				return err
			}

			if err := deps.Tasks.Delete(cmd.Context(), taskID); err != nil {
				return err
			}
			return writeDeletedTask(cmd.OutOrStdout(), taskID, asJSON)
		},
	}

	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
