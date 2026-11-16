package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/task"
)

func newTaskUpdateCommand(deps Deps) *cobra.Command {
	var (
		statusValue     string
		summary         string
		completionRatio float64
		partialReason   string
		asJSON          bool
	)

	cmd := &cobra.Command{
		Use:   "update TSK-n",
		Short: "Update a task's status",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			taskID, err := parseTaskIDArg(deps, cmd.Context(), args[0])
			if err != nil {
				return err
			}
			status, err := parseRequiredStatus(statusValue)
			if err != nil {
				return err
			}

			input := task.UpdateStatusInput{
				TaskID:  taskID,
				Status:  status,
				Summary: summary,
			}
			if cmd.Flags().Changed("completion-ratio") {
				input.CompletionRatio = &completionRatio
			}
			if strings.TrimSpace(partialReason) != "" {
				decisionID, err := parseDecisionIDArg(deps, cmd.Context(), partialReason)
				if err != nil {
					return err
				}
				input.PartialReasonDecisionID = &decisionID
			}

			updated, err := deps.Tasks.UpdateStatus(cmd.Context(), input)
			if err != nil {
				return err
			}
			return writeTask(cmd.OutOrStdout(), updated, asJSON)
		},
	}

	cmd.Flags().StringVar(&statusValue, "status", "", "new task status")
	cmd.Flags().StringVar(&summary, "summary", "", "status update summary")
	cmd.Flags().Float64Var(&completionRatio, "completion-ratio", 0, "partial completion ratio between 0.1 and 0.9; without a decision include a remaining-work summary")
	cmd.Flags().StringVar(&partialReason, "partial-reason", "", "optional accepted decision such as DEC-1 justifying deferred scope")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
