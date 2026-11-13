package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
)

func newTaskStartCommand(deps Deps) *cobra.Command {
	var requestID, agent, harness, model string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "start TSK-n",
		Short: "Claim a task and return its execution context",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(requestID) == "" {
				return fmt.Errorf("%w: --request-id is required", core.ErrInvalidInput)
			}
			if deps.Tasks.Start == nil {
				return fmt.Errorf("task start workflow is not configured")
			}
			id, err := parseTaskIDArg(deps, cmd.Context(), args[0])
			if err != nil {
				return err
			}
			contextBundle, err := deps.Tasks.Start(cmd.Context(), id, strings.TrimSpace(requestID), task.AgentInfo{Label: agent, Harness: harness, Model: model})
			if err != nil {
				return err
			}
			return writeBundle(cmd.OutOrStdout(), contextBundle, asJSON)
		},
	}
	cmd.Flags().StringVar(&requestID, "request-id", "", "required stable identifier for retry-safe start")
	cmd.Flags().StringVar(&agent, "agent", "", "self-reported agent label")
	cmd.Flags().StringVar(&harness, "harness", "", "self-reported harness name")
	cmd.Flags().StringVar(&model, "model", "", "self-reported model name")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")
	return cmd
}
