package cli

import (
	"fmt"
	"io"

	"github.com/albetnov/dyad/internal/workspace"
	"github.com/spf13/cobra"
)

// newDecisionCommand exposes guarded decision lifecycle changes so agents do
// not hand-write status, decided_at, or supersession links.
func newDecisionCommand(service *workspace.Service, out io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:   "decision",
		Short: "Apply guarded lifecycle changes to decisions",
		Long:  "Use these commands for decision status and supersession. Edit decision content directly; lifecycle metadata and timestamps are tool-owned.",
		Args:  cobra.NoArgs,
	}

	accept := &cobra.Command{Use: "accept DECISION_ID", Short: "Accept a proposed decision and record decided_at", Args: cobra.ExactArgs(1)}
	var acceptPath string
	var acceptJSON bool
	accept.RunE = func(cmd *cobra.Command, args []string) error {
		record, err := service.AcceptDecision(cmd.Context(), acceptPath, args[0])
		if err != nil {
			return err
		}
		if acceptJSON {
			return writeJSON(out, record)
		}
		_, err = fmt.Fprintf(out, "Accepted decision %s at %s (updated_at %s)\n", record.ID, record.DecidedAt, record.UpdatedAt)
		return err
	}
	accept.Flags().StringVar(&acceptPath, "path", ".", "repository path containing the workspace")
	accept.Flags().BoolVar(&acceptJSON, "json", false, "write a machine-readable result")

	reject := &cobra.Command{Use: "reject DECISION_ID", Short: "Reject a proposed decision and record decided_at", Args: cobra.ExactArgs(1)}
	var rejectPath string
	var rejectJSON bool
	reject.RunE = func(cmd *cobra.Command, args []string) error {
		record, err := service.RejectDecision(cmd.Context(), rejectPath, args[0])
		if err != nil {
			return err
		}
		if rejectJSON {
			return writeJSON(out, record)
		}
		_, err = fmt.Fprintf(out, "Rejected decision %s at %s (updated_at %s)\n", record.ID, record.DecidedAt, record.UpdatedAt)
		return err
	}
	reject.Flags().StringVar(&rejectPath, "path", ".", "repository path containing the workspace")
	reject.Flags().BoolVar(&rejectJSON, "json", false, "write a machine-readable result")

	supersede := &cobra.Command{Use: "supersede PREVIOUS_ID SUCCESSOR_ID", Short: "Supersede a decision with a successor and reciprocal links", Args: cobra.ExactArgs(2)}
	var supersedePath string
	var supersedeAccepted, supersedeJSON bool
	supersede.RunE = func(cmd *cobra.Command, args []string) error {
		result, err := service.SupersedeDecision(cmd.Context(), supersedePath, args[0], args[1], workspace.SupersedeDecisionInput{Accepted: supersedeAccepted})
		if err != nil {
			return err
		}
		if supersedeJSON {
			return writeJSON(out, result)
		}
		_, err = fmt.Fprintf(out, "Superseded decision %s with %s (%s) at %s\n", result.Previous.ID, result.Successor.ID, result.Successor.Status, result.Previous.SupersededAt)
		return err
	}
	supersede.Flags().StringVar(&supersedePath, "path", ".", "repository path containing the workspace")
	supersede.Flags().BoolVar(&supersedeAccepted, "accepted", false, "record explicit human agreement for the successor decision")
	supersede.Flags().BoolVar(&supersedeJSON, "json", false, "write a machine-readable result")

	root.AddCommand(accept, reject, supersede)
	return root
}

// newReleaseCommand exposes guarded release lifecycle changes.
func newReleaseCommand(service *workspace.Service, out io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:   "release",
		Short: "Apply guarded lifecycle changes to releases",
		Long:  "Use these commands for release status and cut metadata. Edit release content directly; lifecycle metadata and timestamps are tool-owned.",
		Args:  cobra.NoArgs,
	}

	cut := &cobra.Command{Use: "cut RELEASE_ID", Short: "Cut a planned release and record cut_at and Git metadata", Args: cobra.ExactArgs(1)}
	var cutPath, gitCommit, gitTag, gitRemote string
	var cutJSON bool
	cut.RunE = func(cmd *cobra.Command, args []string) error {
		record, err := service.CutRelease(cmd.Context(), cutPath, args[0], workspace.CutReleaseInput{
			GitCommit: gitCommit, GitTag: gitTag, GitRemoteURL: gitRemote,
		})
		if err != nil {
			return err
		}
		if cutJSON {
			return writeJSON(out, record)
		}
		_, err = fmt.Fprintf(out, "Cut release %s (%s) at %s\n", record.ID, record.VersionTag, record.CutAt)
		return err
	}
	cut.Flags().StringVar(&cutPath, "path", ".", "repository path containing the workspace")
	cut.Flags().StringVar(&gitCommit, "git-commit", "", "Git commit SHA recorded for the cut")
	cut.Flags().StringVar(&gitTag, "git-tag", "", "Git tag recorded for the cut")
	cut.Flags().StringVar(&gitRemote, "git-remote", "", "Git remote URL recorded for the cut")
	cut.Flags().BoolVar(&cutJSON, "json", false, "write a machine-readable result")

	root.AddCommand(cut)
	return root
}
