package cli

import (
	"errors"

	"github.com/spf13/cobra"
)

func newGlobalCommand(deps Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "global",
		Short: "Open the cross-project Global Glance",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if deps.GlobalTUI == nil {
				return errors.New("global glance is not configured")
			}
			return deps.GlobalTUI(cmd.Context())
		},
	}
}
