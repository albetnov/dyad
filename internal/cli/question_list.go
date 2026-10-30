package cli

import (
	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/question"
)

func newQuestionListCommand(deps Deps) *cobra.Command {
	var (
		statusValue string
		asJSON      bool
	)

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List open questions in the current project",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			status, err := parseOptionalQuestionStatus(statusValue)
			if err != nil {
				return err
			}

			questions, err := deps.Questions.List(cmd.Context(), question.ListInput{Status: status})
			if err != nil {
				return err
			}
			return writeQuestions(cmd.OutOrStdout(), questions, asJSON)
		},
	}

	cmd.Flags().StringVar(&statusValue, "status", "", "filter by question status")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
