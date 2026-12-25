package cli

import (
	"fmt"
	"io"

	"github.com/albetnov/dyad/internal/workspace"
	"github.com/spf13/cobra"
)

// digestPrefixShort renders the first 12 hex chars of a digest for previews.
func digestPrefixShort(digest string) string {
	if len(digest) > 12 {
		return digest[:12]
	}
	return digest
}

func writeSealPlan(out io.Writer, plan *workspace.SealPlan, applied bool) error {
	verb := "Archive preview"
	if applied {
		verb = "Sealed"
	}
	if _, err := fmt.Fprintf(out, "%s: %d task(s), %d bytes -> %s\n", verb, len(plan.Candidates), plan.TotalBytes, plan.PackPath); err != nil {
		return err
	}
	for _, candidate := range plan.Candidates {
		if _, err := fmt.Fprintf(out, "  %s  %s  (sha256:%s…)\n", candidate.ID, candidate.Path, digestPrefixShort(candidate.Digest)); err != nil {
			return err
		}
	}
	if len(plan.Referrers) > 0 {
		if _, err := fmt.Fprintf(out, "Referenced by hot tasks: %s\n", joinIDs(plan.Referrers)); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(out, "Pack sha256: %s\n", plan.PackSHA256); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(out, "Manifest: %s\n", ".dyad/archive/manifest.yaml"); err != nil {
		return err
	}
	if !applied {
		if _, err := fmt.Fprintln(out, "Preview only: nothing written. Rerun with --apply to seal."); err != nil {
			return err
		}
	}
	return nil
}

func joinIDs(ids []string) string {
	result := ""
	for i, id := range ids {
		if i > 0 {
			result += ", "
		}
		result += id
	}
	return result
}

func newTaskArchiveCommand(service *workspace.Service, out, errOut io.Writer) *cobra.Command {
	var path string
	var release string
	var allTerminal, apply, yes, asJSON bool
	cmd := &cobra.Command{
		Use:   "archive",
		Short: "Seal terminal tasks into a confirmed archive pack (protocol v2)",
		Long:  "Preview by default. Sealing modifies durable records, so --apply always requires confirmation: an interactive prompt on a terminal, or --yes when non-interactive. There is no automatic compaction.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := workspace.SealOptions{ReleaseTag: release, AllTerminal: allTerminal}
			plan, err := service.PlanSeal(cmd.Context(), path, opts)
			if err != nil {
				return err
			}
			if !apply {
				if asJSON {
					return writeJSON(out, plan)
				}
				return writeSealPlan(out, plan, false)
			}
			if !yes {
				confirmed := confirmOperator(cmd, false, errOut, fmt.Sprintf("Seal %d task(s) into %s?", len(plan.Candidates), plan.PackPath))
				if !confirmed {
					if setupTerminal(cmd.InOrStdin()) {
						_, _ = fmt.Fprintln(out, "Cancelled; nothing sealed.")
						return nil
					}
					return fmt.Errorf("non-interactive sealing requires --yes alongside --apply")
				}
			}
			applied, err := service.ApplySeal(cmd.Context(), path, plan)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(out, applied)
			}
			return writeSealPlan(out, applied, true)
		},
	}
	cmd.Flags().StringVar(&path, "path", ".", "repository path to archive")
	cmd.Flags().StringVar(&release, "release", "", "release tag naming the pack and selecting its terminal tasks")
	cmd.Flags().BoolVar(&allTerminal, "all-terminal", false, "seal every terminal task regardless of release")
	cmd.Flags().BoolVar(&apply, "apply", false, "apply the seal after confirmation (default is preview only)")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "confirm sealing without an interactive prompt (required non-interactively with --apply)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "write a machine-readable plan")
	return cmd
}

func newTaskUnarchiveCommand(service *workspace.Service, out, errOut io.Writer) *cobra.Command {
	var path string
	var apply, yes, asJSON bool
	cmd := &cobra.Command{
		Use:   "unarchive [TASK_ID|PATH]",
		Short: "Restore one sealed task to a hot file (protocol v2)",
		Long:  "Preview by default. Unarchiving rewrites the pack and manifest, so --apply always requires confirmation, as with sealing. A sealed task has no hot path, so the canonical UUIDv7 is the practical reference; a path is accepted only if it resolves to a hot task.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Sealed tasks have no hot file to resolve from, so a path
			// reference only works for hot tasks; UUID is primary here.
			id, err := service.ResolveTaskRef(cmd.Context(), path, args[0])
			if err != nil {
				// Fall back to the raw argument: for a sealed task the
				// planner validates the UUID itself and reports clearly.
				id = args[0]
			}
			plan, err := service.PlanUnarchive(cmd.Context(), path, id)
			if err != nil {
				return err
			}
			if !apply {
				if asJSON {
					return writeJSON(out, plan)
				}
				if _, err := fmt.Fprintf(out, "Unarchive preview: %s -> %s (pack %s)\n", plan.ID, plan.DestinationPath, plan.PackPath); err != nil {
					return err
				}
				_, err := fmt.Fprintln(out, "Preview only: nothing written. Rerun with --apply to unarchive.")
				return err
			}
			if !yes {
				confirmed := confirmOperator(cmd, false, errOut, fmt.Sprintf("Restore sealed task %s to %s?", plan.ID, plan.DestinationPath))
				if !confirmed {
					if setupTerminal(cmd.InOrStdin()) {
						_, _ = fmt.Fprintln(out, "Cancelled; nothing unarchived.")
						return nil
					}
					return fmt.Errorf("non-interactive unarchiving requires --yes alongside --apply")
				}
			}
			applied, err := service.ApplyUnarchive(cmd.Context(), path, plan)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(out, applied)
			}
			_, err = fmt.Fprintf(out, "Unarchived %s -> %s\n", applied.ID, applied.DestinationPath)
			return err
		},
	}
	cmd.Flags().StringVar(&path, "path", ".", "repository path to unarchive from")
	cmd.Flags().BoolVar(&apply, "apply", false, "apply the unarchive after confirmation (default is preview only)")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "confirm unarchiving without an interactive prompt (required non-interactively with --apply)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "write a machine-readable plan")
	return cmd
}
