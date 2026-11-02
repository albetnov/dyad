package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/core"
)

func newAttachmentSupersedeCommand(deps Deps) *cobra.Command {
	var (
		by     string
		asJSON bool
	)

	cmd := &cobra.Command{
		Use:   "supersede ATT-n --by ATT-m",
		Short: "Mark an attachment as replaced by a newer revision",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseAttachmentIDArg(args[0])
			if err != nil {
				return err
			}
			if by == "" {
				return fmt.Errorf("%w: --by is required", core.ErrInvalidInput)
			}
			successor, err := parseAttachmentIDArg(by)
			if err != nil {
				return err
			}

			updated, err := deps.Attachments.Supersede(cmd.Context(), id, successor)
			if err != nil {
				return err
			}
			return writeAttachment(cmd.OutOrStdout(), updated, asJSON)
		},
	}

	cmd.Flags().StringVar(&by, "by", "", "newer attachment identifier")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
