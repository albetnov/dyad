package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/question"
)

// QuestionDeps carries question use cases used by the CLI. The app fills in
// the current project before create and list calls.
type QuestionDeps struct {
	Create  func(context.Context, question.CreateInput) (question.Question, error)
	List    func(context.Context, question.ListInput) ([]question.Question, error)
	Get     func(context.Context, core.QuestionID) (question.Question, error)
	Resolve func(context.Context, question.ResolveInput) (question.Resolution, error)
}

func newQuestionCommand(deps Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "question",
		Short: "Create and resolve contextual open questions",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}

	cmd.AddCommand(
		newQuestionAddCommand(deps),
		newQuestionListCommand(deps),
		newQuestionShowCommand(deps),
		newQuestionResolveCommand(deps),
	)
	return cmd
}

func parseQuestionIDArg(deps Deps, ctx context.Context, value string) (core.QuestionID, error) {
	number, err := core.ParseQuestionNumber(value)
	if err != nil {
		return 0, fmt.Errorf("invalid question number: %w", err)
	}
	if deps.Resolve.Question == nil {
		return 0, fmt.Errorf("question resolution is not configured")
	}
	id, err := deps.Resolve.Question(ctx, number)
	if err != nil {
		return 0, fmt.Errorf("resolve question %s: %w", number, err)
	}
	return id, nil
}

func parseOptionalQuestionStatus(value string) (*question.Status, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	status, err := question.ParseStatus(value)
	if err != nil {
		return nil, err
	}
	return &status, nil
}

func parseQuestionPriority(value string) (question.Priority, error) {
	if strings.TrimSpace(value) == "" {
		return question.PriorityMedium, nil
	}
	return question.ParsePriority(value)
}
