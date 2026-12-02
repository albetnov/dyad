package cli

import (
	"errors"
	"fmt"
	"net"
	"strconv"

	"github.com/spf13/cobra"
)

func newServeCommand(deps Deps) *cobra.Command {
	var listen string
	var port int
	command := &cobra.Command{
		Use:   "serve",
		Short: "Serve the Dyad web interface on your local network",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if deps.WebServe == nil {
				return errors.New("web server is not included in this build; rebuild with -tags dyad_web")
			}
			address := listen
			if cmd.Flags().Changed("port") {
				host, _, err := net.SplitHostPort(listen)
				if err != nil {
					return fmt.Errorf("parse listen address %q: %w", listen, err)
				}
				address = net.JoinHostPort(host, strconv.Itoa(port))
			}
			return deps.WebServe(cmd.Context(), address)
		},
	}
	command.Flags().StringVar(&listen, "listen", "0.0.0.0:3923", "network address to serve on")
	command.Flags().IntVar(&port, "port", 3923, "port to serve on (overrides the port in --listen)")
	return command
}
