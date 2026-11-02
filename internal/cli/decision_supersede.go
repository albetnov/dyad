package cli

import (
	"github.com/spf13/cobra"
)

func newDecisionSupersedeCommand(deps Deps) *cobra.Command {
	var (
		supersededByValue string
		asJSON            bool
	)

	cmd := &cobra.Command{
		Use:   "supersede DEC-n --by DEC-n",
		Short: "Mark an accepted decision as superseded by another accepted decision",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			decisionID, err := parseDecisionIDArg(deps, cmd.Context(), args[0])
			if err != nil {
				return err
			}
			supersededBy, err := parseDecisionIDArg(deps, cmd.Context(), supersededByValue)
			if err != nil {
				return err
			}

			updated, err := deps.Decisions.Supersede(cmd.Context(), decisionID, supersededBy)
			if err != nil {
				return err
			}
			return writeDecision(cmd.OutOrStdout(), updated, asJSON)
		},
	}

	cmd.Flags().StringVar(&supersededByValue, "by", "", "accepted replacement decision ID")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
