package previewcli

import (
	"fmt"
	"io"

	"github.com/albetnov/dyad/internal/contextresolve"
	"github.com/albetnov/dyad/internal/workspace"
	"github.com/spf13/cobra"
)

func newContextCommand(workspaceService *workspace.Service, out io.Writer) *cobra.Command {
	root := &cobra.Command{Use: "context", Short: "Discover the bounded context relevant to an assignment", Args: cobra.NoArgs}
	var repositoryPath string
	var targetPaths []string
	var limit int
	var asJSON bool
	resolve := &cobra.Command{
		Use:   "resolve [TASK_ID]",
		Short: "List the workspace documents and artifacts relevant to a task or path",
		Args:  cobra.MaximumNArgs(1),
		Long: "Returns a reading plan, not a concatenated context bundle. Read the listed files progressively; " +
			"the plan follows direct task relationships and does not expand arbitrary transitive references.",
		RunE: func(cmd *cobra.Command, args []string) error {
			taskID := ""
			if len(args) == 1 {
				taskID = args[0]
			}
			plan, err := contextresolve.NewService(workspaceService).Resolve(cmd.Context(), repositoryPath, taskID, targetPaths, limit)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(out, plan)
			}
			if _, err := fmt.Fprintf(out, "Workspace: %s\n", plan.WorkspaceID); err != nil {
				return err
			}
			if plan.TaskID != "" {
				if _, err := fmt.Fprintf(out, "Assignment: %s\n", plan.TaskID); err != nil {
					return err
				}
			}
			if len(plan.TargetPaths) > 0 {
				if _, err := fmt.Fprintf(out, "Target paths: %s\n", joinPaths(plan.TargetPaths)); err != nil {
					return err
				}
			}
			if _, err := fmt.Fprintln(out, "Read these files as needed:"); err != nil {
				return err
			}
			for _, item := range plan.Items {
				label := item.Path
				if item.Title != "" && item.Title != item.Path {
					label += " — " + item.Title
				}
				if item.LegacyID != "" {
					label += " (Classic " + item.LegacyID + ")"
				}
				if _, err := fmt.Fprintf(out, "  %-12s %s\n", item.Kind, label); err != nil {
					return err
				}
			}
			if plan.Truncated {
				_, err := fmt.Fprintf(out, "Plan truncated at %d entries; rerun with --limit up to %d.\n", limit, contextresolve.MaxLimit)
				return err
			}
			return nil
		},
	}
	resolve.Flags().StringVar(&repositoryPath, "path", ".", "repository path containing the workspace")
	resolve.Flags().StringArrayVar(&targetPaths, "for-path", nil, "workspace-relative target path; may be repeated")
	resolve.Flags().IntVar(&limit, "limit", contextresolve.DefaultLimit, "maximum number of referenced files in the plan")
	resolve.Flags().BoolVar(&asJSON, "json", false, "write a machine-readable reading plan")
	root.AddCommand(resolve)
	return root
}

func joinPaths(paths []string) string {
	result := ""
	for index, item := range paths {
		if index > 0 {
			result += ", "
		}
		result += item
	}
	return result
}
