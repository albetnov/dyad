package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
)

// AttachmentDeps carries attachment use cases used by the CLI. The app fills in
// the current project before add and list calls.
type AttachmentDeps struct {
	Add       func(context.Context, attachment.AddInput) (attachment.Attachment, error)
	List      func(context.Context, attachment.ListInput) ([]attachment.Attachment, error)
	Get       func(context.Context, core.AttachmentID) (attachment.Attachment, error)
	Read      func(context.Context, attachment.ReadInput) (attachment.Content, error)
	Download  func(context.Context, core.AttachmentID, string) (attachment.Download, error)
	Update    func(context.Context, attachment.UpdateInput) (attachment.Attachment, error)
	Supersede func(context.Context, core.AttachmentID, core.AttachmentID) (attachment.Attachment, error)
	Delete    func(context.Context, core.AttachmentID) (attachment.DeleteResult, error)
}

func newAttachmentCommand(deps Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "attachment",
		Short: "Store, inspect, and read files attached to tasks",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	cmd.AddCommand(
		newAttachmentAddCommand(deps),
		newAttachmentListCommand(deps),
		newAttachmentShowCommand(deps),
		newAttachmentPathCommand(deps),
		newAttachmentCheckoutCommand(deps),
		newAttachmentUpdateCommand(deps),
		newAttachmentSupersedeCommand(deps),
		newAttachmentDeleteCommand(deps),
	)
	return cmd
}

func parseAttachmentIDArg(value string) (core.AttachmentID, error) {
	id, err := attachment.ParseReference(value)
	if err != nil {
		return 0, fmt.Errorf("invalid attachment id: %w", err)
	}
	return id, nil
}
