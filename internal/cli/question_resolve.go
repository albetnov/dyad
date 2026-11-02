package cli

import (
	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/question"
)

func newQuestionResolveCommand(deps Deps) *cobra.Command {
	var (
		chosen       string
		consequences string
		asJSON       bool
	)

	cmd := &cobra.Command{
		Use:   "resolve Q-n --decision <text>",
		Short: "Resolve a question into an accepted decision",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			questionID, err := parseQuestionIDArg(deps, cmd.Context(), args[0])
			if err != nil {
				return err
			}

			resolution, err := deps.Questions.Resolve(cmd.Context(), question.ResolveInput{
				QuestionID:   questionID,
				Decision:     chosen,
				Consequences: consequences,
			})
			if err != nil {
				return err
			}
			return writeQuestionResolution(cmd.OutOrStdout(), resolution, asJSON)
		},
	}

	cmd.Flags().StringVar(&chosen, "decision", "", "chosen decision that resolves the question")
	cmd.Flags().StringVar(&consequences, "consequences", "", "expected consequences")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
