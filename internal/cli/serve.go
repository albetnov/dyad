package cli

import (
	"errors"

	"github.com/spf13/cobra"
)

func newServeCommand(deps Deps) *cobra.Command {
	var listen string
	command := &cobra.Command{
		Use:   "serve",
		Short: "Serve the Dyad web interface on your local network",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if deps.WebServe == nil {
				return errors.New("web server is not included in this build; rebuild with -tags dyad_web")
			}
			return deps.WebServe(cmd.Context(), listen)
		},
	}
	command.Flags().StringVar(&listen, "listen", "0.0.0.0:3923", "network address to serve on")
	return command
}
