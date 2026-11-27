package cli

import (
	"errors"

	"github.com/spf13/cobra"
)

func newMCPCommand(deps Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Run the Model Context Protocol stdio server",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if deps.MCP == nil {
				return errors.New("mcp command is not configured")
			}
			return deps.MCP(cmd.Context())
		},
	}
	cmd.Flags().String("api-version", "", "Ignored.")
	return cmd
}
