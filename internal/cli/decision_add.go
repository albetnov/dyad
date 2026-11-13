package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/workflow"
)

func newDecisionAddCommand(deps Deps) *cobra.Command {
	var (
		title        string
		context      string
		options      []string
		chosen       string
		consequences string
		pathScopes   []string
		status       string
		requestID    string
		supersedes   string
		asJSON       bool
	)

	cmd := &cobra.Command{
		Use:   "add",
		Short: "Record a proposed or accepted architectural decision",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			create := decision.CreateInput{
				Title:             title,
				Context:           context,
				OptionsConsidered: options,
				Decision:          chosen,
				Consequences:      consequences,
				PathScopes:        pathScopes,
			}
			parsedStatus, err := decision.ParseStatus(status)
			if err != nil {
				return err
			}
			var created decision.Decision
			if parsedStatus == decision.StatusAccepted || strings.TrimSpace(supersedes) != "" {
				if strings.TrimSpace(requestID) == "" {
					return fmt.Errorf("%w: --request-id is required for accepted or superseding decisions", core.ErrInvalidInput)
				}
				var supersedesID *core.DecisionID
				if strings.TrimSpace(supersedes) != "" {
					id, err := parseDecisionIDArg(deps, cmd.Context(), supersedes)
					if err != nil {
						return err
					}
					supersedesID = &id
				}
				if deps.Decisions.Record == nil {
					return fmt.Errorf("decision workflow is not configured")
				}
				created, err = deps.Decisions.Record(cmd.Context(), workflow.RecordDecisionInput{RequestID: requestID, Create: create, Status: parsedStatus, SupersedesID: supersedesID})
			} else {
				if parsedStatus != decision.StatusProposed {
					return fmt.Errorf("%w: decision add supports proposed or accepted", core.ErrInvalidInput)
				}
				created, err = deps.Decisions.Create(cmd.Context(), create)
			}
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
	cmd.Flags().StringVar(&status, "status", "proposed", "decision status: proposed or accepted")
	cmd.Flags().StringVar(&requestID, "request-id", "", "required stable identifier for accepted or superseding decisions")
	cmd.Flags().StringVar(&supersedes, "supersedes", "", "accepted decision to replace; requires --status accepted")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
