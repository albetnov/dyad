package cli

import (
	"github.com/spf13/cobra"
)

func newReleaseShowCommand(deps Deps) *cobra.Command {
	var asJSON bool

	cmd := &cobra.Command{
		Use:   "show REL-n",
		Short: "Show a release milestone and its critical-question blockers",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			releaseID, err := parseReleaseIDArg(deps, cmd.Context(), args[0])
			if err != nil {
				return err
			}

			found, err := deps.Releases.Get(cmd.Context(), releaseID)
			if err != nil {
				return err
			}
			blockers, err := deps.Releases.Blockers(cmd.Context(), releaseID)
			if err != nil {
				return err
			}
			return writeRelease(cmd.OutOrStdout(), found, blockers, asJSON)
		},
	}

	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
