package cli

import (
	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/decision"
)

func newDecisionAddCommand(deps Deps) *cobra.Command {
	var (
		title        string
		context      string
		options      []string
		chosen       string
		consequences string
		pathScopes   []string
		asJSON       bool
	)

	cmd := &cobra.Command{
		Use:   "add",
		Short: "Create a proposed architectural decision",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			created, err := deps.Decisions.Create(cmd.Context(), decision.CreateInput{
				Title:             title,
				Context:           context,
				OptionsConsidered: options,
				Decision:          chosen,
				Consequences:      consequences,
				PathScopes:        pathScopes,
			})
			if err != nil {
				return err
			}
			return writeDecision(cmd.OutOrStdout(), created, asJSON)
		},
	}

	cmd.Flags().StringVar(&title, "title", "", "decision title")
	cmd.Flags().StringVar(&context, "context", "", "background context")
	cmd.Flags().StringArrayVar(&options, "option", nil, "considered option (repeatable)")
	cmd.Flags().StringVar(&chosen, "decision", "", "chosen decision")
	cmd.Flags().StringVar(&consequences, "consequences", "", "expected consequences")
	cmd.Flags().StringArrayVar(&pathScopes, "path-scope", nil, "relative path scope or glob (repeatable)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
