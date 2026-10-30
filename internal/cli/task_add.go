package cli

import (
	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/task"
)

func newTaskAddCommand(deps Deps) *cobra.Command {
	var (
		description string
		parentValue string
		pathScopes  []string
		acceptance  []string
		asJSON      bool
	)

	cmd := &cobra.Command{
		Use:     "add <title> [title...]",
		Aliases: []string{"create"},
		Short:   "Create one or more tasks in the current project",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			parentID, err := parseParentID(parentValue)
			if err != nil {
				return err
			}

			if len(args) == 1 {
				created, err := deps.Tasks.Add(cmd.Context(), task.AddInput{
					Title:              args[0],
					Description:        description,
					PathScopes:         pathScopes,
					AcceptanceCriteria: acceptanceCriteriaFromText(acceptance),
					ParentID:           parentID,
				})
				if err != nil {
					return err
				}
				return writeTask(cmd.OutOrStdout(), created, asJSON)
			}

			results := make([]bulkTaskOutcome, len(args))
			for index, title := range args {
				created, err := deps.Tasks.Add(cmd.Context(), task.AddInput{
					Title:              title,
					Description:        description,
					PathScopes:         pathScopes,
					AcceptanceCriteria: acceptanceCriteriaFromText(acceptance),
					ParentID:           parentID,
				})
				results[index] = bulkTaskOutcome{
					Index: index,
					Task:  created,
					Err:   err,
				}
			}
			if err := writeBulkTasks(cmd.OutOrStdout(), results, asJSON); err != nil {
				return err
			}
			return bulkTaskError(results)
		},
	}

	cmd.Flags().StringVar(&description, "description", "", "task description")
	cmd.Flags().StringVar(&parentValue, "parent", "", "parent task ID")
	cmd.Flags().StringArrayVar(&pathScopes, "path-scope", nil, "relative path scope or glob (repeatable)")
	cmd.Flags().StringArrayVar(&acceptance, "acceptance", nil, "acceptance criterion text (repeatable)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
