package cli

import (
	"github.com/spf13/cobra"
)

func newDecisionShowCommand(deps Deps) *cobra.Command {
	var asJSON bool

	cmd := &cobra.Command{
		Use:   "show DEC-n",
		Short: "Show an architectural decision",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			decisionID, err := parseDecisionIDArg(deps, cmd.Context(), args[0])
			if err != nil {
				return err
			}

			found, err := deps.Decisions.Get(cmd.Context(), decisionID)
			if err != nil {
				return err
			}
			return writeDecision(cmd.OutOrStdout(), found, asJSON)
		},
	}

	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
