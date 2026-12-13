package cli

import (
	"io"
	"path/filepath"

	"github.com/albetnov/dyad/internal/coordination"
	"github.com/albetnov/dyad/internal/hook"
	"github.com/albetnov/dyad/internal/workspace"
	"github.com/spf13/cobra"
)

// newHookCommand adapts harness hook payloads on stdin to the hook service.
// It is a machine-facing entrypoint for agent harnesses, not a user
// workflow: it always exits successfully and fails open (silent) on any
// problem so a broken hook cannot derail an agent session.
func newHookCommand(service *workspace.Service, git gitCLI, in io.Reader, out io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:    "hook",
		Short:  "Agent harness hook entrypoint (reads one JSON payload from stdin)",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			raw, err := io.ReadAll(io.LimitReader(in, 4<<20))
			if err != nil {
				return nil
			}
			payload, ok := hook.ParsePayload(raw)
			if !ok {
				return nil
			}
			var store hook.StateStore
			if stateRoot, err := coordination.StateRoot(); err == nil {
				store = hook.NewFileStore(filepath.Join(coordination.CoordinatorStateDir(stateRoot), "hooks"))
			}
			result := hook.NewService(service, git, store).Handle(cmd.Context(), payload)
			switch {
			case result.PostToolUseContext != "":
				return writeJSON(out, map[string]any{
					"hookSpecificOutput": map[string]any{
						"hookEventName":     "PostToolUse",
						"additionalContext": result.PostToolUseContext,
					},
				})
			case result.BlockReason != "":
				return writeJSON(out, map[string]any{
					"decision": "block",
					"reason":   result.BlockReason,
				})
			case result.SystemMessage != "":
				return writeJSON(out, map[string]any{
					"systemMessage": result.SystemMessage,
				})
			default:
				return nil
			}
		},
	}
}
