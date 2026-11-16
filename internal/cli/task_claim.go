package cli

import (
	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/task"
)

func newTaskClaimCommand(deps Deps) *cobra.Command {
	var (
		agentLabel string
		harness    string
		model      string
		sessionID  string
		asJSON     bool
		takeover   bool
	)

	cmd := &cobra.Command{
		Use:   "claim TSK-n",
		Short: "Record a claim for a task",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			taskID, err := parseTaskIDArg(deps, cmd.Context(), args[0])
			if err != nil {
				return err
			}

			claimed, err := deps.Tasks.Claim(cmd.Context(), task.ClaimInput{
				TaskID: taskID,
				Agent: task.AgentInfo{
					Label:     agentLabel,
					Harness:   harness,
					Model:     model,
					SessionID: sessionID,
					Takeover:  takeover,
				},
			})
			if err != nil {
				return err
			}
			return writeTask(cmd.OutOrStdout(), claimed, asJSON)
		},
	}

	cmd.Flags().StringVar(&agentLabel, "agent", "", "self-reported agent label")
	cmd.Flags().StringVar(&harness, "harness", "", "self-reported harness or client name")
	cmd.Flags().StringVar(&model, "model", "", "self-reported model name")
	cmd.Flags().StringVar(&sessionID, "session", "", "session identifier for audit metadata")
	cmd.Flags().BoolVar(&takeover, "takeover", false, "explicitly replace an existing claimant")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
