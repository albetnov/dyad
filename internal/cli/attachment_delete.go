package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
)

func newAttachmentDeleteCommand(deps Deps) *cobra.Command {
	var (
		confirm bool
		asJSON  bool
	)

	cmd := &cobra.Command{
		Use:   "delete ATT-n",
		Short: "Permanently delete an attachment revision or a text revision chain",
		Long: "Delete stored bytes. A text attachment is stored as line deltas, so deleting any of its " +
			"revisions removes the whole chain; a non-text attachment deletes only the given revision " +
			"and relinks the chain.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseAttachmentIDArg(args[0])
			if err != nil {
				return err
			}
			if !confirm {
				return fmt.Errorf("%w: attachment deletion is permanent; pass --yes to confirm", core.ErrInvalidInput)
			}
			if deps.Attachments.Delete == nil {
				return fmt.Errorf("attachment deletion is not configured")
			}

			result, err := deps.Attachments.Delete(cmd.Context(), id)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), attachmentDeleteToOutput(result))
			}

			labels := make([]string, 0, len(result.Deleted))
			for _, deleted := range result.Deleted {
				labels = append(labels, deleted.String())
			}
			if len(labels) > 1 {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Deleted %d revisions: %s\n", len(labels), strings.Join(labels, ", ")); err != nil {
					return err
				}
			} else if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Deleted %s\n", strings.Join(labels, ", ")); err != nil {
				return err
			}
			if result.Current != nil {
				_, err := fmt.Fprintf(cmd.OutOrStdout(), "%s is now current\n", *result.Current)
				return err
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&confirm, "yes", false, "confirm the permanent deletion")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}

func attachmentDeleteToOutput(result attachment.DeleteResult) attachmentDeleteOutput {
	deleted := make([]string, 0, len(result.Deleted))
	for _, id := range result.Deleted {
		deleted = append(deleted, id.String())
	}
	output := attachmentDeleteOutput{Deleted: deleted}
	if result.Current != nil {
		output.Current = result.Current.String()
	}
	return output
}
