package cli

import (
	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/attachment"
)

func newAttachmentUpdateCommand(deps Deps) *cobra.Command {
	var (
		caption string
		asJSON  bool
	)

	cmd := &cobra.Command{
		Use:   "update ATT-n PATH",
		Short: "Store a new revision and supersede the previous one",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseAttachmentIDArg(args[0])
			if err != nil {
				return err
			}

			input := attachment.UpdateInput{ID: id, SourcePath: args[1]}
			if cmd.Flags().Changed("caption") {
				input.Caption = &caption
			}

			updated, err := deps.Attachments.Update(cmd.Context(), input)
			if err != nil {
				return err
			}
			return writeAttachment(cmd.OutOrStdout(), updated, asJSON)
		},
	}

	cmd.Flags().StringVar(&caption, "caption", "", "replacement caption")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
