package cli

import (
	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/attachment"
)

func newAttachmentListCommand(deps Deps) *cobra.Command {
	var (
		asJSON            bool
		includeSuperseded bool
	)

	cmd := &cobra.Command{
		Use:   "list [TSK-n]",
		Short: "List current attachments in the current project",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			input := attachment.ListInput{IncludeSuperseded: includeSuperseded}
			if len(args) == 1 {
				taskID, err := parseTaskIDArg(deps, cmd.Context(), args[0])
				if err != nil {
					return err
				}
				input.TaskID = &taskID
			}

			attachments, err := deps.Attachments.List(cmd.Context(), input)
			if err != nil {
				return err
			}
			return writeAttachments(cmd.OutOrStdout(), attachments, asJSON)
		},
	}

	cmd.Flags().BoolVar(&includeSuperseded, "all", false, "include superseded revisions")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
