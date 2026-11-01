package cli

import (
	"github.com/spf13/cobra"
)

func newAttachmentShowCommand(deps Deps) *cobra.Command {
	var asJSON bool

	cmd := &cobra.Command{
		Use:   "show ATT-n",
		Short: "Show one attachment's metadata",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseAttachmentIDArg(args[0])
			if err != nil {
				return err
			}

			found, err := deps.Attachments.Get(cmd.Context(), id)
			if err != nil {
				return err
			}
			return writeAttachment(cmd.OutOrStdout(), found, asJSON)
		},
	}

	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
