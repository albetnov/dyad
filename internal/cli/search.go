package cli

import (
	"context"
	"strings"

	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/search"
)

// SearchDeps carries cross-project full-text search.
type SearchDeps struct {
	Search func(context.Context, search.Input) ([]search.Result, error)
}

func newSearchCommand(deps Deps) *cobra.Command {
	var (
		kindValue string
		projectID string
		limit     int
		asJSON    bool
	)

	cmd := &cobra.Command{
		Use:   "search QUERY...",
		Short: "Search tasks, decisions, questions, and attachments across projects",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			input := search.Input{
				Text:  strings.Join(args, " "),
				Kind:  kindValue,
				Limit: limit,
			}
			if strings.TrimSpace(projectID) != "" {
				parsed, err := core.ParseProjectID(projectID)
				if err != nil {
					return err
				}
				input.ProjectID = &parsed
			}

			results, err := deps.Search.Search(cmd.Context(), input)
			if err != nil {
				return err
			}
			return writeSearchResults(cmd.OutOrStdout(), results, asJSON)
		},
	}

	cmd.Flags().StringVar(&kindValue, "kind", "", "filter by record kind: task, decision, question, attachment")
	cmd.Flags().StringVar(&projectID, "project", "", "filter by project identifier such as PROJ-1")
	cmd.Flags().IntVar(&limit, "limit", 20, "maximum number of results")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
