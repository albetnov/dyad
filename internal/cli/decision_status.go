package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
)

type decisionTransitionFunc func(context.Context, core.DecisionID) (decision.Decision, error)

func newDecisionAcceptCommand(deps Deps) *cobra.Command {
	return newDecisionTransitionCommand(deps, "accept", "Accept a proposed decision", deps.Decisions.Accept)
}

func newDecisionRejectCommand(deps Deps) *cobra.Command {
	return newDecisionTransitionCommand(deps, "reject", "Reject a proposed decision", deps.Decisions.Reject)
}

func newDecisionTransitionCommand(deps Deps, use, short string, transition decisionTransitionFunc) *cobra.Command {
	var asJSON bool

	cmd := &cobra.Command{
		Use:   use + " DEC-n",
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			decisionID, err := parseDecisionIDArg(deps, cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if transition == nil {
				return fmt.Errorf("decision transition is not configured")
			}

			updated, err := transition(cmd.Context(), decisionID)
			if err != nil {
				return err
			}
			return writeDecision(cmd.OutOrStdout(), updated, asJSON)
		},
	}

	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
