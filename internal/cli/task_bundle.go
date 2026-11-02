package cli

import (
	"github.com/spf13/cobra"
)

func newTaskBundleCommand(deps Deps) *cobra.Command {
	var asJSON bool

	cmd := &cobra.Command{
		Use:   "bundle TSK-n",
		Short: "Render a prompt-ready execution bundle for a task",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			taskID, err := parseTaskIDArg(deps, cmd.Context(), args[0])
			if err != nil {
				return err
			}

			bundle, err := deps.Tasks.Bundle(cmd.Context(), taskID)
			if err != nil {
				return err
			}
			return writeBundle(cmd.OutOrStdout(), bundle, asJSON)
		},
	}

	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
