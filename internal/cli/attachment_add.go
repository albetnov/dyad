package cli

import (
	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/attachment"
)

func newAttachmentAddCommand(deps Deps) *cobra.Command {
	var (
		caption string
		asJSON  bool
	)

	cmd := &cobra.Command{
		Use:   "add TSK-n PATH",
		Short: "Copy a file into the central attachment store and index it",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			taskID, err := parseTaskIDArg(deps, cmd.Context(), args[0])
			if err != nil {
				return err
			}

			created, err := deps.Attachments.Add(cmd.Context(), attachment.AddInput{
				TaskID:     &taskID,
				SourcePath: args[1],
				Caption:    caption,
			})
			if err != nil {
				return err
			}
			return writeAttachment(cmd.OutOrStdout(), created, asJSON)
		},
	}

	cmd.Flags().StringVar(&caption, "caption", "", "text summary indexed for visual assets")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
