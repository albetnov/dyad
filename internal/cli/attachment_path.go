package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newAttachmentPathCommand(deps Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "path ATT-n",
		Short: "Print the stored path of one attachment",
		Long:  "Print the stored path for a local reader. Agents should read attachments through MCP get_attachment instead.",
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
			_, err = fmt.Fprintln(cmd.OutOrStdout(), found.Path)
			return err
		},
	}

	return cmd
}
