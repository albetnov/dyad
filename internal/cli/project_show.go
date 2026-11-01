package cli

import (
	"github.com/spf13/cobra"
)

func newProjectShowCommand(deps Deps) *cobra.Command {
	var asJSON bool

	cmd := &cobra.Command{
		Use:   "show",
		Short: "Show the current project profile",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if deps.Projects.Current == nil {
				return errProjectProfileUnavailable
			}
			current, err := deps.Projects.Current(cmd.Context())
			if err != nil {
				return err
			}
			return writeProjectProfile(cmd.OutOrStdout(), current, asJSON)
		},
	}

	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
