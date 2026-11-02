package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newVersionCommand(deps Deps) *cobra.Command {
	var asJSON bool

	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print the dyad build version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), deps.Version)
			}
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "dyad %s\n", deps.Version.String())
			return err
		},
	}

	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
