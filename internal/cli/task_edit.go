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
		title           string
		description     string
		parentValue     string
		releaseValue    string
		pathScopes      []string
		acceptance      []string
		decisionValues  []string
		clearDecisions  bool
		clearParent     bool
		clearRelease    bool
		clearPathScopes bool
		clearAcceptance bool
		asJSON          bool
	)

	cmd := &cobra.Command{
		Use:   "edit TSK-n [TSK-n...]",
		Short: "Update one or more tasks' metadata",
		Long: "Update titles, descriptions, parents, path scopes, or acceptance criteria. " +
			"Lifecycle status and claim metadata are not changed; use task update for status transitions. " +
			"Multiple IDs apply the same metadata changes to each task.",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			input := task.UpdateInfoInput{}
			changed := false
			if clearDecisions && cmd.Flags().Changed("decision") {
				return fmt.Errorf("%w: --decision and --clear-decisions cannot be used together", core.ErrInvalidInput)
			}
			if clearDecisions || cmd.Flags().Changed("decision") {
				ids := make([]core.DecisionID, 0, len(decisionValues))
				for _, value := range decisionValues {
					id, err := parseDecisionIDArg(deps, cmd.Context(), value)
					if err != nil {
						return err
					}
					ids = append(ids, id)
				}
				input.DecisionIDs = &ids
				changed = true
			}
			if cmd.Flags().Changed("title") {
				input.Title = &title
				changed = true
			}
			if cmd.Flags().Changed("description") {
				input.Description = &description
				changed = true
			}
			if clearPathScopes && cmd.Flags().Changed("path-scope") {
				return fmt.Errorf("%w: --path-scope and --clear-path-scopes cannot be used together", core.ErrInvalidInput)
			}
			if cmd.Flags().Changed("path-scope") {
				input.PathScopes = &pathScopes
				changed = true
			}
			if clearPathScopes {
				empty := []string{}
				input.PathScopes = &empty
				changed = true
			}
			if clearAcceptance && cmd.Flags().Changed("acceptance") {
				return fmt.Errorf("%w: --acceptance and --clear-acceptance cannot be used together", core.ErrInvalidInput)
			}
			if cmd.Flags().Changed("acceptance") {
				criteria := acceptanceCriteriaFromText(acceptance)
				input.AcceptanceCriteria = &criteria
				changed = true
			}
			if clearAcceptance {
				empty := []task.AcceptanceCriterion{}
				input.AcceptanceCriteria = &empty
				changed = true
			}
			if clearParent && cmd.Flags().Changed("parent") {
				return fmt.Errorf("%w: --parent and --clear-parent cannot be used together", core.ErrInvalidInput)
			}
			if cmd.Flags().Changed("parent") {
				if strings.TrimSpace(parentValue) == "" {
					input.ClearParent = true
				} else {
					parentID, err := parseTaskIDArg(deps, cmd.Context(), parentValue)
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
			if clearRelease && cmd.Flags().Changed("release") {
				return fmt.Errorf("%w: --release and --clear-release cannot be used together", core.ErrInvalidInput)
			}
			if cmd.Flags().Changed("release") {
				releaseID, err := parseOptionalReleaseID(deps, cmd.Context(), releaseValue)
				if err != nil {
					return err
				}
				if releaseID == nil {
					input.ClearRelease = true
				} else {
					input.ReleaseID = releaseID
				}
				changed = true
			}
			if clearRelease {
				input.ClearRelease = true
				changed = true
			}
			if !changed {
				return fmt.Errorf("%w: at least one task field or clear flag is required", core.ErrInvalidInput)
			}

			if len(args) == 1 {
				taskID, err := parseTaskIDArg(deps, cmd.Context(), args[0])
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
				taskID, number, err := parseTaskRef(deps, cmd.Context(), value)
				outcome := bulkTaskOutcome{Index: index, ID: number}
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
	cmd.Flags().StringArrayVar(&pathScopes, "path-scope", nil, "relative path scope or glob (repeatable)")
	cmd.Flags().StringArrayVar(&acceptance, "acceptance", nil, "acceptance criterion text (repeatable)")
	cmd.Flags().StringArrayVar(&decisionValues, "decision", nil, "replace explicit decision references (repeatable)")
	cmd.Flags().BoolVar(&clearDecisions, "clear-decisions", false, "remove all explicit decision references")
	cmd.Flags().StringVar(&parentValue, "parent", "", "new parent task ID; an empty value clears the parent")
	cmd.Flags().StringVar(&releaseValue, "release", "", "release milestone ID such as REL-1; an empty value clears the release")
	cmd.Flags().BoolVar(&clearParent, "clear-parent", false, "remove the parent task")
	cmd.Flags().BoolVar(&clearRelease, "clear-release", false, "remove the release milestone")
	cmd.Flags().BoolVar(&clearPathScopes, "clear-path-scopes", false, "remove all path scopes")
	cmd.Flags().BoolVar(&clearAcceptance, "clear-acceptance", false, "remove all acceptance criteria")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
