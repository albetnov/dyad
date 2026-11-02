package cli

import (
	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/question"
)

func newQuestionAddCommand(deps Deps) *cobra.Command {
	var (
		text         string
		context      string
		taskValue    string
		releaseValue string
		pathScopes   []string
		priority     string
		asJSON       bool
	)

	cmd := &cobra.Command{
		Use:   "add",
		Short: "Create an open question",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			taskID, err := parseParentID(deps, cmd.Context(), taskValue)
			if err != nil {
				return err
			}
			parsedPriority, err := parseQuestionPriority(priority)
			if err != nil {
				return err
			}
			releaseID, err := parseOptionalReleaseID(deps, cmd.Context(), releaseValue)
			if err != nil {
				return err
			}

			created, err := deps.Questions.Create(cmd.Context(), question.CreateInput{
				TaskID:     taskID,
				ReleaseID:  releaseID,
				PathScopes: pathScopes,
				Question:   text,
				Context:    context,
				Priority:   parsedPriority,
			})
			if err != nil {
				return err
			}
			return writeQuestion(cmd.OutOrStdout(), created, asJSON)
		},
	}

	cmd.Flags().StringVar(&text, "question", "", "question text")
	cmd.Flags().StringVar(&context, "context", "", "background context")
	cmd.Flags().StringVar(&taskValue, "task", "", "task anchor such as TSK-1")
	cmd.Flags().StringVar(&releaseValue, "release", "", "release anchor such as REL-1")
	cmd.Flags().StringArrayVar(&pathScopes, "path-scope", nil, "relative path scope or glob (repeatable)")
	cmd.Flags().StringVar(&priority, "priority", "medium", "priority: low, medium, high, critical")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")

	return cmd
}
