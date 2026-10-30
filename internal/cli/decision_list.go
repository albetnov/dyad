package cli

import (
	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/decision"
)

func newDecisionListCommand(deps Deps) *cobra.Command {
	var (
		statusValue string
		asJSON      bool
	)

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List decisions in the current project",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			status, err := parseOptionalDecisionStatus(statusValue)
			if err != nil {
				return err
			}

			decisions, err := deps.Decisions.List(cmd.Context(), decision.ListInput{Status: status})
			if err != nil {
				return err
			}
			return writeDecisions(cmd.OutOrStdout(), decisions, asJSON)
		},
	}

	cmd.Flags().StringVar(&statusValue, "status", "", "filter by decision status")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
