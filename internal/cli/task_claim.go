package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
)

func newTaskClaimCommand(deps Deps) *cobra.Command {
	var (
		agentID string
		asJSON  bool
	)

	cmd := &cobra.Command{
		Use:   "claim TSK-n",
		Short: "Claim an unassigned task",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			taskID, err := parseTaskIDArg(args[0])
			if err != nil {
				return err
			}
			if strings.TrimSpace(agentID) == "" {
				return fmt.Errorf("%w: --agent is required", core.ErrInvalidInput)
			}

			claimed, err := deps.Tasks.Claim(cmd.Context(), task.ClaimInput{
				TaskID:  taskID,
				AgentID: agentID,
			})
			if err != nil {
				return err
			}
			return writeTask(cmd.OutOrStdout(), claimed, asJSON)
		},
	}

	cmd.Flags().StringVar(&agentID, "agent", "", "agent identifier")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
