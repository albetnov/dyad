package cli

import (
	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/project"
)

func newRegisterCommand(deps Deps) *cobra.Command {
	var (
		name   string
		asJSON bool
	)

	cmd := &cobra.Command{
		Use:   "register",
		Short: "Register the current repository with Dyad",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			registered, err := deps.Register(cmd.Context(), project.RegisterInput{Name: name})
			if err != nil {
				return err
			}
			return writeProject(cmd.OutOrStdout(), registered, asJSON)
		},
	}

	cmd.Flags().StringVar(&name, "name", "", "project name (defaults to the directory name)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
