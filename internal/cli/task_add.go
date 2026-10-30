package cli

import (
	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/task"
)

func newTaskAddCommand(deps Deps) *cobra.Command {
	var (
		description string
		parentValue string
		asJSON      bool
	)

	cmd := &cobra.Command{
		Use:     "add <title>",
		Aliases: []string{"create"},
		Short:   "Create a task in the current project",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			parentID, err := parseParentID(parentValue)
			if err != nil {
				return err
			}

			created, err := deps.Tasks.Add(cmd.Context(), task.AddInput{
				Title:       args[0],
				Description: description,
				ParentID:    parentID,
			})
			if err != nil {
				return err
			}
			return writeTask(cmd.OutOrStdout(), created, asJSON)
		},
	}

	cmd.Flags().StringVar(&description, "description", "", "task description")
	cmd.Flags().StringVar(&parentValue, "parent", "", "parent task ID")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
