package cli

import (
	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/release"
)

func newReleaseCutCommand(deps Deps) *cobra.Command {
	var (
		gitCommit    string
		gitTag       string
		gitRemoteURL string
		force        bool
		asJSON       bool
	)

	cmd := &cobra.Command{
		Use:   "cut REL-n",
		Short: "Cut a planned release after checking critical open questions",
		Long: "Cut a planned release milestone. The cut is rejected while open critical questions are " +
			"tagged to the release or anchored to tasks assigned to it. --force overrides the guardrail " +
			"and records that the cut was forced.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			releaseID, err := parseReleaseIDArg(deps, cmd.Context(), args[0])
			if err != nil {
				return err
			}

			input := release.CutInput{
				ReleaseID: releaseID,
				Force:     force,
			}
			if cmd.Flags().Changed("git-commit") {
				input.GitCommit = &gitCommit
			}
			if cmd.Flags().Changed("git-tag") {
				input.GitTag = &gitTag
			}
			if cmd.Flags().Changed("git-remote") {
				input.GitRemoteURL = &gitRemoteURL
			}

			cut, err := deps.Releases.Cut(cmd.Context(), input)
			if err != nil {
				return err
			}
			blockers, err := deps.Releases.Blockers(cmd.Context(), releaseID)
			if err != nil {
				return err
			}
			return writeRelease(cmd.OutOrStdout(), cut, blockers, asJSON)
		},
	}

	cmd.Flags().StringVar(&gitCommit, "git-commit", "", "passive Git commit SHA")
	cmd.Flags().StringVar(&gitTag, "git-tag", "", "passive Git tag")
	cmd.Flags().StringVar(&gitRemoteURL, "git-remote", "", "passive Git remote URL")
	cmd.Flags().BoolVar(&force, "force", false, "cut despite open critical questions")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
