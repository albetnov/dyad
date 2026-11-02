package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
)

func newAttachmentShowCommand(deps Deps) *cobra.Command {
	var (
		asJSON  bool
		content bool
		offset  int64
		limit   int
	)

	cmd := &cobra.Command{
		Use:   "show ATT-n",
		Short: "Show one attachment's metadata, or its bytes with --content",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseAttachmentIDArg(args[0])
			if err != nil {
				return err
			}

			if content {
				return writeAttachmentContent(cmd, deps, id, offset, limit, asJSON)
			}

			found, err := deps.Attachments.Get(cmd.Context(), id)
			if err != nil {
				return err
			}
			return writeAttachment(cmd.OutOrStdout(), found, asJSON)
		},
	}

	cmd.Flags().BoolVar(&content, "content", false, "write the stored bytes to stdout")
	cmd.Flags().Int64Var(&offset, "offset", 0, "byte offset for --content")
	cmd.Flags().IntVar(&limit, "limit", 0, "maximum bytes for --content; defaults to the read cap")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}

func writeAttachmentContent(cmd *cobra.Command, deps Deps, id core.AttachmentID, offset int64, limit int, asJSON bool) error {
	if asJSON {
		return fmt.Errorf("%w: --content and --json are exclusive", core.ErrInvalidInput)
	}
	if deps.Attachments.Read == nil {
		return fmt.Errorf("attachment reads are not configured")
	}

	if limit == 0 {
		limit = attachment.MaxReadLimit
	}
	result, err := deps.Attachments.Read(cmd.Context(), attachment.ReadInput{ID: id, Offset: offset, Limit: limit})
	if err != nil {
		return err
	}
	if _, err := cmd.OutOrStdout().Write(result.Data); err != nil {
		return err
	}
	if result.Truncated {
		if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "truncated at %d of %d bytes; continue with --offset %d\n",
			result.NextOffset, result.Size, result.NextOffset); err != nil {
			return err
		}
	}
	return nil
}
