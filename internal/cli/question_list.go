package cli

import (
	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/question"
)

func newQuestionListCommand(deps Deps) *cobra.Command {
	var (
		statusValue  string
		releaseValue string
		asJSON       bool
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
			releaseID, err := parseOptionalReleaseID(deps, cmd.Context(), releaseValue)
			if err != nil {
				return err
			}

			questions, err := deps.Questions.List(cmd.Context(), question.ListInput{Status: status, ReleaseID: releaseID})
			if err != nil {
				return err
			}
			return writeQuestions(cmd.OutOrStdout(), questions, asJSON)
		},
	}

	cmd.Flags().StringVar(&statusValue, "status", "", "filter by question status")
	cmd.Flags().StringVar(&releaseValue, "release", "", "filter by release milestone ID")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
