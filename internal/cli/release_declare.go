package cli

import (
	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/release"
)

func newReleaseDeclareCommand(deps Deps) *cobra.Command {
	var (
		name         string
		version      string
		gitCommit    string
		gitTag       string
		gitRemoteURL string
		asJSON       bool
	)

	cmd := &cobra.Command{
		Use:     "declare",
		Aliases: []string{"create"},
		Short:   "Declare a planned release milestone",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			created, err := deps.Releases.Declare(cmd.Context(), release.DeclareInput{
				Name:         name,
				VersionTag:   version,
				GitCommit:    gitCommit,
				GitTag:       gitTag,
				GitRemoteURL: gitRemoteURL,
			})
			if err != nil {
				return err
			}
			return writeRelease(cmd.OutOrStdout(), created, nil, asJSON)
		},
	}

	cmd.Flags().StringVar(&name, "name", "", "release name")
	cmd.Flags().StringVar(&version, "version", "", "release version tag such as v1.0.0-beta")
	cmd.Flags().StringVar(&gitCommit, "git-commit", "", "passive Git commit SHA")
	cmd.Flags().StringVar(&gitTag, "git-tag", "", "passive Git tag")
	cmd.Flags().StringVar(&gitRemoteURL, "git-remote", "", "passive Git remote URL")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
