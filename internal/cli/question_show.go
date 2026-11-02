package cli

import (
	"github.com/spf13/cobra"
)

func newQuestionShowCommand(deps Deps) *cobra.Command {
	var asJSON bool

	cmd := &cobra.Command{
		Use:   "show Q-n",
		Short: "Show a contextual open question",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			questionID, err := parseQuestionIDArg(deps, cmd.Context(), args[0])
			if err != nil {
				return err
			}

			found, err := deps.Questions.Get(cmd.Context(), questionID)
			if err != nil {
				return err
			}
			return writeQuestion(cmd.OutOrStdout(), found, asJSON)
		},
	}

	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
