package cli

import (
	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/attachment"
)

func newProjectAttachCommand(deps Deps) *cobra.Command {
	var (
		caption string
		asJSON  bool
	)

	cmd := &cobra.Command{
		Use:   "attach PATH",
		Short: "Copy a file into the attachment store for the project itself",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if deps.Attachments.Add == nil {
				return errProjectProfileUnavailable
			}
			created, err := deps.Attachments.Add(cmd.Context(), attachment.AddInput{
				SourcePath: args[0],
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
