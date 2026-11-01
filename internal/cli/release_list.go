package cli

import (
	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/release"
)

func newReleaseListCommand(deps Deps) *cobra.Command {
	var (
		statusValue string
		asJSON      bool
	)

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List release milestones in the current project",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			status, err := parseOptionalReleaseStatus(statusValue)
			if err != nil {
				return err
			}

			releases, err := deps.Releases.List(cmd.Context(), release.ListInput{Status: status})
			if err != nil {
				return err
			}
			return writeReleases(cmd.OutOrStdout(), releases, asJSON)
		},
	}

	cmd.Flags().StringVar(&statusValue, "status", "", "filter by release status: planned, cut")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
