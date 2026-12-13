package cli

import (
	"fmt"
	"io"

	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/setup"
	"github.com/albetnov/dyad/internal/workspace"
	"github.com/spf13/cobra"
)

type doctorArchiveInfo struct {
	Suggest       bool  `json:"suggest"`
	MinCandidates int   `json:"min_candidates"`
	Eligible      int   `json:"eligible"`
	EligibleBytes int64 `json:"eligible_bytes"`
	Suggested     bool  `json:"suggested"`
}

type doctorReport struct {
	Root        string                `json:"root"`
	WorkspaceID string                `json:"workspace_id,omitempty"`
	Valid       bool                  `json:"valid"`
	Diagnostics []document.Diagnostic `json:"diagnostics"`
	Archive     doctorArchiveInfo     `json:"archive"`
	Hooks       []setup.HookStatus    `json:"hooks,omitempty"`
}

func newDoctorCommand(service *workspace.Service, setupService *setup.Service, out io.Writer) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "doctor [PATH]",
		Short: "Report workspace diagnostics, including an archive-compaction suggestion when warranted",
		Long:  "Runs workspace validation and reports configuration. When enough terminal tasks are eligible for archive sealing and archive suggestions are enabled, prints a single archive_candidate warning; the hint never prompts and never blocks other commands, and can be disabled with [archive] suggest = false.",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			start := "."
			if len(args) == 1 {
				start = args[0]
			}
			cfg, _, _, err := service.EffectiveArchiveConfig(cmd.Context(), start)
			if err != nil {
				return err
			}
			report, err := service.Validate(cmd.Context(), start)
			if err != nil {
				return err
			}
			count, totalBytes, err := service.ArchiveCandidates(cmd.Context(), start)
			if err != nil {
				return err
			}
			info := doctorArchiveInfo{
				Suggest:       cfg.Suggest,
				MinCandidates: cfg.MinCandidates,
				Eligible:      count,
				EligibleBytes: totalBytes,
			}
			diagnostics := append([]document.Diagnostic(nil), report.Diagnostics...)
			if cfg.Suggest && count > 0 && count >= cfg.MinCandidates {
				info.Suggested = true
				diagnostics = append(diagnostics, document.Diagnostic{
					Code:        "archive_candidate",
					Severity:    document.SeverityWarning,
					Path:        ".dyad/tasks",
					Message:     fmt.Sprintf("%d terminal tasks (%d bytes) are eligible for archive compaction", count, totalBytes),
					Remediation: "Preview with `dyad task archive --release <tag>` (sealing always confirms explicitly), or disable with [archive] suggest = false in .dyad/config.toml.",
				})
			}
			hookStatuses, _ := setupService.HookStatus(cmd.Context(), start, "project", resolvedDyadBinary())
			full := doctorReport{
				Root:        report.Root,
				WorkspaceID: report.WorkspaceID,
				Valid:       report.Valid,
				Diagnostics: diagnostics,
				Archive:     info,
				Hooks:       hookStatuses,
			}
			if asJSON {
				if err := writeJSON(out, full); err != nil {
					return err
				}
			} else {
				if err := writeHumanReport(out, report); err != nil {
					return err
				}
				// writeHumanReport prints report.Diagnostics; reprint the
				// archive hint (and any appended diagnostics) only.
				for _, diag := range diagnostics[len(report.Diagnostics):] {
					if err := writeDiagnostic(out, diag); err != nil {
						return err
					}
				}
				for _, hookStatus := range hookStatuses {
					if hookStatus.State == "missing" {
						continue
					}
					if _, err := fmt.Fprintf(out, "hook wiring (%s): %s (%s)\n", hookStatus.Client, hookStatus.State, hookStatus.Path); err != nil {
						return err
					}
				}
			}
			if !report.Valid {
				return errValidation
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "write a machine-readable report")
	return cmd
}
