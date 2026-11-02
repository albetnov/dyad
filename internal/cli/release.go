package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/release"
)

// ReleaseDeps carries release use cases used by the CLI. The app fills in the
// current project before declare and list calls.
type ReleaseDeps struct {
	Declare  func(context.Context, release.DeclareInput) (release.Release, error)
	List     func(context.Context, release.ListInput) ([]release.Release, error)
	Get      func(context.Context, core.ReleaseID) (release.Release, error)
	Blockers func(context.Context, core.ReleaseID) ([]release.Blocker, error)
	Cut      func(context.Context, release.CutInput) (release.Release, error)
}

func newReleaseCommand(deps Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "release",
		Short: "Declare, inspect, and cut release milestones",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	cmd.AddCommand(
		newReleaseDeclareCommand(deps),
		newReleaseListCommand(deps),
		newReleaseShowCommand(deps),
		newReleaseCutCommand(deps),
	)
	return cmd
}

func parseReleaseIDArg(deps Deps, ctx context.Context, value string) (core.ReleaseID, error) {
	number, err := core.ParseReleaseNumber(value)
	if err != nil {
		return 0, fmt.Errorf("invalid release number: %w", err)
	}
	if deps.Resolve.Release == nil {
		return 0, fmt.Errorf("release resolution is not configured")
	}
	id, err := deps.Resolve.Release(ctx, number)
	if err != nil {
		return 0, fmt.Errorf("resolve release %s: %w", number, err)
	}
	return id, nil
}

func parseOptionalReleaseStatus(value string) (*release.Status, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	status, err := release.ParseStatus(value)
	if err != nil {
		return nil, err
	}
	return &status, nil
}

func parseOptionalReleaseID(deps Deps, ctx context.Context, value string) (*core.ReleaseID, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	id, err := parseReleaseIDArg(deps, ctx, value)
	if err != nil {
		return nil, err
	}
	return &id, nil
}
