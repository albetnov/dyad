package cli

import (
	"errors"

	"github.com/spf13/cobra"
)

func newMCPCommand(deps Deps) *cobra.Command {
	version := "1"
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Run the Model Context Protocol stdio server",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if version != "1" && version != "2" {
				return errors.New("unsupported MCP API version; supported versions are 1 and 2")
			}
			if deps.MCPVersion != nil {
				return deps.MCPVersion(cmd.Context(), version)
			}
			if deps.MCP == nil {
				return errors.New("mcp command is not configured")
			}
			if version != "1" {
				return errors.New("MCP API version 2 is not configured")
			}
			return deps.MCP(cmd.Context())
		},
	}
	cmd.Flags().StringVar(&version, "api-version", "1", "MCP contract version (1 or 2)")
	return cmd
}
