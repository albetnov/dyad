package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/albetnov/dyad/internal/workspace"
	"github.com/spf13/cobra"
)

// newPrepareCommand creates the "dyad prepare task|decision" commands.
// Prepare creates a new validated managed document in its initial state
// (task: unassigned, decision: proposed unless --accepted) with generated
// identity and timestamps, so agents and humans do not hand-author
// frontmatter. Direct filesystem authoring remains supported.
func newPrepareCommand(service *workspace.Service, out io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:   "prepare",
		Short: "Create a new validated task or decision document in its initial state",
		Long: "Prepare writes a complete, validated .dyad document with generated UUIDv7 " +
			"identity and timestamps. A prepared task starts unassigned; a prepared " +
			"decision starts proposed unless --accepted records explicit human agreement. " +
			"Use `dyad question raise` to file an open question.",
		Args: cobra.NoArgs,
	}
	root.AddCommand(newPrepareTaskCommand(service, out))
	root.AddCommand(newPrepareDecisionCommand(service, out))
	return root
}

func readPrepareBody(cmd *cobra.Command, body, bodyFile string) (string, error) {
	if body != "" && bodyFile != "" {
		return "", fmt.Errorf("--body and --body-file are mutually exclusive")
	}
	if bodyFile == "" {
		return body, nil
	}
	if bodyFile == "-" {
		data, err := io.ReadAll(cmd.InOrStdin())
		if err != nil {
			return "", fmt.Errorf("read body from stdin: %w", err)
		}
		return string(data), nil
	}
	data, err := os.ReadFile(bodyFile)
	if err != nil {
		return "", fmt.Errorf("read body file %s: %w", bodyFile, err)
	}
	return string(data), nil
}

func newPrepareTaskCommand(service *workspace.Service, out io.Writer) *cobra.Command {
	var path, title, body, bodyFile, parent, release string
	var criteria, dependsOn, decisionRefs, scopes []string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "task",
		Short: "Create a new validated task document (status unassigned) in .dyad/tasks",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			bodyText, err := readPrepareBody(cmd, body, bodyFile)
			if err != nil {
				return err
			}
			result, err := service.PrepareTask(cmd.Context(), path, workspace.TaskInput{
				Title: title, Body: bodyText, AcceptanceCriteria: criteria,
				ParentID: parent, DependsOn: dependsOn, DecisionRefs: decisionRefs,
				ReleaseID: release, PathScopes: scopes,
			})
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(out, result)
			}
			task := result.Task
			if _, err := fmt.Fprintf(out, "Prepared task %s (%s) at %s\nTitle: %s\n", task.ID, task.Status, task.Path, task.Title); err != nil {
				return err
			}
			if _, err := fmt.Fprintf(out, "Acceptance criteria: %d\n", len(task.AcceptanceCriteria)); err != nil {
				return err
			}
			for _, criterion := range task.AcceptanceCriteria {
				if _, err := fmt.Fprintf(out, "  - %s\n", criterion.Text); err != nil {
					return err
				}
			}
			for _, warning := range result.Warnings {
				if _, err := fmt.Fprintf(out, "warning: %s\n", warning); err != nil {
					return err
				}
			}
			for _, similar := range result.Similar {
				if _, err := fmt.Fprintf(out, "Similar task %s (%s): %s (%s)\n", similar.ID, similar.Status, similar.Title, similar.Path); err != nil {
					return err
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&path, "path", ".", "repository path containing the workspace")
	cmd.Flags().StringVar(&title, "title", "", "task title (required)")
	cmd.Flags().StringArrayVar(&criteria, "criteria", nil, "acceptance criterion text; may be repeated (at least one required)")
	cmd.Flags().StringVar(&parent, "parent", "", "parent task UUIDv7")
	cmd.Flags().StringArrayVar(&dependsOn, "depends-on", nil, "dependency task UUIDv7; may be repeated")
	cmd.Flags().StringArrayVar(&decisionRefs, "decision-ref", nil, "linked decision UUIDv7; may be repeated")
	cmd.Flags().StringVar(&release, "release", "", "release UUIDv7 this task belongs to")
	cmd.Flags().StringArrayVar(&scopes, "scope", nil, "workspace-relative path scope; may be repeated")
	cmd.Flags().StringVar(&body, "body", "", "Markdown body for the task document")
	cmd.Flags().StringVar(&bodyFile, "body-file", "", "read the Markdown body from a file, or - for stdin")
	cmd.Flags().BoolVar(&asJSON, "json", false, "write a machine-readable result")
	return cmd
}

func newPrepareDecisionCommand(service *workspace.Service, out io.Writer) *cobra.Command {
	var path, title, contextText, decision, consequences, body, bodyFile string
	var options, scopes []string
	var accepted, asJSON bool
	cmd := &cobra.Command{
		Use:   "decision",
		Short: "Create a new validated decision document in .dyad/decisions",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			bodyText, err := readPrepareBody(cmd, body, bodyFile)
			if err != nil {
				return err
			}
			result, err := service.PrepareDecision(cmd.Context(), path, workspace.DecisionInput{
				Title: title, Context: contextText, OptionsConsidered: options,
				Decision: decision, Consequences: consequences, PathScopes: scopes,
				Body: bodyText, Accepted: accepted,
			})
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(out, result)
			}
			record := result.Decision
			if _, err := fmt.Fprintf(out, "Prepared decision %s (%s) at %s\nTitle: %s\n", record.ID, record.Status, record.Path, record.Title); err != nil {
				return err
			}
			if record.Decision != "" {
				if _, err := fmt.Fprintf(out, "Decision: %s\n", record.Decision); err != nil {
					return err
				}
			}
			if !accepted {
				if _, err := fmt.Fprintln(out, "Decision is proposed; it takes effect only when a human accepts it."); err != nil {
					return err
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&path, "path", ".", "repository path containing the workspace")
	cmd.Flags().StringVar(&title, "title", "", "decision title (required)")
	cmd.Flags().StringVar(&contextText, "context", "", "context or problem the decision addresses")
	cmd.Flags().StringArrayVar(&options, "option", nil, "option considered; may be repeated")
	cmd.Flags().StringVar(&decision, "decision", "", "chosen decision text")
	cmd.Flags().StringVar(&consequences, "consequences", "", "expected consequences")
	cmd.Flags().StringArrayVar(&scopes, "scope", nil, "workspace-relative path scope; may be repeated")
	cmd.Flags().BoolVar(&accepted, "accepted", false, "record that a human explicitly agreed to this decision")
	cmd.Flags().StringVar(&body, "body", "", "Markdown body for the decision document")
	cmd.Flags().StringVar(&bodyFile, "body-file", "", "read the Markdown body from a file, or - for stdin")
	cmd.Flags().BoolVar(&asJSON, "json", false, "write a machine-readable result")
	return cmd
}
