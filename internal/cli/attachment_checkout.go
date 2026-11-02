package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func newAttachmentCheckoutCommand(deps Deps) *cobra.Command {
	var (
		out    string
		asJSON bool
	)

	cmd := &cobra.Command{
		Use:   "checkout ATT-n",
		Short: "Write an attachment revision to a local file and print its path",
		Long: "Write an attachment revision to a local file, edit it with your own tools, " +
			"then store the result with `dyad attachment update ATT-n PATH`.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseAttachmentIDArg(args[0])
			if err != nil {
				return err
			}
			if deps.Attachments.Download == nil {
				return fmt.Errorf("attachment downloads are not configured")
			}

			dir := out
			temporary := false
			if dir == "" {
				dir, err = os.MkdirTemp("", "dyad-download-*")
				if err != nil {
					return fmt.Errorf("create download directory: %w", err)
				}
				temporary = true
			}

			download, err := deps.Attachments.Download(cmd.Context(), id, dir)
			if err != nil {
				if temporary {
					_ = os.RemoveAll(dir)
				}
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), attachmentDownloadToOutput(download))
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), download.Path)
			return err
		},
	}

	cmd.Flags().StringVar(&out, "out", "", "directory to write the file into; defaults to a fresh temporary directory")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
