package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
)

func newTaskEditCommand(deps Deps) *cobra.Command {
	var (
		title       string
		description string
		parentValue string
		clearParent bool
		asJSON      bool
	)

	cmd := &cobra.Command{
		Use:   "edit TSK-n [TSK-n...]",
		Short: "Update one or more tasks' titles, descriptions, or parents",
		Long: "Update editable task metadata. Lifecycle status and claim metadata are not changed; " +
			"use task update for status transitions. Multiple IDs apply the same metadata changes to each task.",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			input := task.UpdateInfoInput{}
			changed := false
			if cmd.Flags().Changed("title") {
				input.Title = &title
				changed = true
			}
			if cmd.Flags().Changed("description") {
				input.Description = &description
				changed = true
			}
			if clearParent && cmd.Flags().Changed("parent") {
				return fmt.Errorf("%w: --parent and --clear-parent cannot be used together", core.ErrInvalidInput)
			}
			if cmd.Flags().Changed("parent") {
				if strings.TrimSpace(parentValue) == "" {
					input.ClearParent = true
				} else {
					parentID, err := parseTaskIDArg(parentValue)
					if err != nil {
						return err
					}
					input.ParentID = &parentID
				}
				changed = true
			}
			if clearParent {
				input.ClearParent = true
				changed = true
			}
			if !changed {
				return fmt.Errorf("%w: at least one of --title, --description, --parent, or --clear-parent is required", core.ErrInvalidInput)
			}

			if len(args) == 1 {
				taskID, err := parseTaskIDArg(args[0])
				if err != nil {
					return err
				}
				input.TaskID = taskID
				updated, err := deps.Tasks.UpdateInfo(cmd.Context(), input)
				if err != nil {
					return err
				}
				return writeTask(cmd.OutOrStdout(), updated, asJSON)
			}

			results := make([]bulkTaskOutcome, len(args))
			for index, value := range args {
				taskID, err := parseTaskIDArg(value)
				outcome := bulkTaskOutcome{Index: index, ID: taskID}
				if err != nil {
					outcome.Err = err
					results[index] = outcome
					continue
				}
				input.TaskID = taskID
				updated, err := deps.Tasks.UpdateInfo(cmd.Context(), input)
				outcome.Task = updated
				outcome.Err = err
				results[index] = outcome
			}
			if err := writeBulkTasks(cmd.OutOrStdout(), results, asJSON); err != nil {
				return err
			}
			return bulkTaskError(results)
		},
	}

	cmd.Flags().StringVar(&title, "title", "", "new task title")
	cmd.Flags().StringVar(&description, "description", "", "new task description; an empty value clears it")
	cmd.Flags().StringVar(&parentValue, "parent", "", "new parent task ID; an empty value clears the parent")
	cmd.Flags().BoolVar(&clearParent, "clear-parent", false, "remove the parent task")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
