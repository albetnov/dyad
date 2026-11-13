package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/workflow"
)

// DecisionDeps carries decision use cases used by the CLI. The app fills in
// the current project before create and list calls.
type DecisionDeps struct {
	Create    func(context.Context, decision.CreateInput) (decision.Decision, error)
	Record    func(context.Context, workflow.RecordDecisionInput) (decision.Decision, error)
	List      func(context.Context, decision.ListInput) ([]decision.Decision, error)
	Get       func(context.Context, core.DecisionID) (decision.Decision, error)
	Accept    func(context.Context, core.DecisionID) (decision.Decision, error)
	Reject    func(context.Context, core.DecisionID) (decision.Decision, error)
	Supersede func(context.Context, core.DecisionID, core.DecisionID) (decision.Decision, error)
}

func newDecisionCommand(deps Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "decision",
		Short: "Create and manage architectural decision records",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	cmd.AddCommand(
		newDecisionAddCommand(deps),
		newDecisionListCommand(deps),
		newDecisionShowCommand(deps),
		newDecisionAcceptCommand(deps),
		newDecisionRejectCommand(deps),
		newDecisionSupersedeCommand(deps),
	)
	return cmd
}

func parseDecisionIDArg(deps Deps, ctx context.Context, value string) (core.DecisionID, error) {
	number, err := core.ParseDecisionNumber(value)
	if err != nil {
		return 0, fmt.Errorf("invalid decision number: %w", err)
	}
	if deps.Resolve.Decision == nil {
		return 0, fmt.Errorf("decision resolution is not configured")
	}
	id, err := deps.Resolve.Decision(ctx, number)
	if err != nil {
		return 0, fmt.Errorf("resolve decision %s: %w", number, err)
	}
	return id, nil
}

func parseOptionalDecisionStatus(value string) (*decision.Status, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	status, err := decision.ParseStatus(value)
	if err != nil {
		return nil, err
	}
	return &status, nil
}
