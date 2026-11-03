package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/export"
)

// PortabilityDeps carries snapshot export and import use cases. The app fills
// in the current project and the destination file.
type PortabilityDeps struct {
	Export func(context.Context, export.ExportInput) (export.ExportResult, error)
	Import func(context.Context, export.ImportInput) (export.ImportResult, error)
}

type exportResultOutput struct {
	ProjectID   string        `json:"project_id"`
	ProjectName string        `json:"project_name"`
	Path        string        `json:"path,omitempty"`
	Format      string        `json:"format"`
	Counts      export.Counts `json:"counts"`
}

type importResultOutput struct {
	ProjectID   string `json:"project_id"`
	ProjectName string `json:"project_name"`
	Strategy    string `json:"strategy"`
	Created     int    `json:"created"`
	Updated     int    `json:"updated"`
	Skipped     int    `json:"skipped"`
	Deleted     int    `json:"deleted"`
	Attachments int    `json:"attachments"`
}

func newExportCommand(deps Deps) *cobra.Command {
	var (
		output string
		asJSON bool
		raw    bool
	)

	cmd := &cobra.Command{
		Use:   "export [PATH]",
		Short: "Export the current project to a .dyadpack archive, sanitized JSON, or raw ledger directory",
		Long: "Export a normalized project snapshot. A .dyadpack archive carries attachments; " +
			"a sanitized JSON export carries the task, decision, question, and release graph; " +
			"--raw writes one deterministic JSON file per record plus attachment payloads. " +
			"Without PATH the archive is written to the XDG exports directory, JSON goes to stdout, " +
			"and --raw requires an explicit destination directory.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := output
			if len(args) == 1 {
				if path != "" {
					return fmt.Errorf("%w: pass either PATH or --output, not both", core.ErrInvalidInput)
				}
				path = args[0]
			}
			if raw && asJSON {
				return fmt.Errorf("%w: --raw cannot be combined with --json", core.ErrInvalidInput)
			}
			if raw && strings.TrimSpace(path) == "" {
				return fmt.Errorf("%w: --raw requires a destination directory", core.ErrInvalidInput)
			}

			result, err := deps.Portability.Export(cmd.Context(), export.ExportInput{
				Path:   path,
				Writer: cmd.OutOrStdout(),
				JSON:   asJSON,
				Raw:    raw,
			})
			if err != nil {
				return err
			}
			if asJSON && result.Path == "" {
				return nil
			}
			return writeExportResult(cmd.OutOrStdout(), result, asJSON, raw)
		},
	}

	cmd.Flags().StringVarP(&output, "output", "o", "", "write the snapshot or raw ledger directory to this path")
	cmd.Flags().BoolVar(&asJSON, "json", false, "write sanitized JSON instead of a .dyadpack archive")
	cmd.Flags().BoolVar(&raw, "raw", false, "write a deterministic per-record ledger directory")
	return cmd
}

func newImportCommand(deps Deps) *cobra.Command {
	var (
		strategy string
		asJSON   bool
	)

	cmd := &cobra.Command{
		Use:   "import PATH",
		Short: "Import a .dyadpack archive or sanitized JSON snapshot",
		Long: "Import a snapshot into the project resolved from $PWD. An unregistered repository " +
			"is registered with the snapshot's project name. Strategies: upsert updates conflicting " +
			"records and keeps local-only records; overwrite replaces the project graph; skip keeps " +
			"conflicting records and inserts only missing ones.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			parsed, err := export.ParseStrategy(strategy)
			if err != nil {
				return err
			}
			result, err := deps.Portability.Import(cmd.Context(), export.ImportInput{
				Path:     args[0],
				Strategy: parsed,
			})
			if err != nil {
				return err
			}
			return writeImportResult(cmd.OutOrStdout(), result, asJSON)
		},
	}

	cmd.Flags().StringVar(&strategy, "strategy", string(export.StrategyUpsert), "conflict strategy: upsert, overwrite, or skip")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable JSON")
	return cmd
}

func writeExportResult(w io.Writer, result export.ExportResult, asJSON, raw bool) error {
	if raw {
		_, err := fmt.Fprintf(
			w,
			"Raw exported %s (%s) to %s: %s.\n",
			result.Project.ID,
			result.Project.Name,
			result.Path,
			describeCounts(result.Counts),
		)
		return err
	}

	format := "dyadpack"
	if asJSON {
		format = "json"
	}
	if asJSON {
		return writeJSON(w, exportResultOutput{
			ProjectID:   result.Project.ID.String(),
			ProjectName: result.Project.Name,
			Path:        result.Path,
			Format:      format,
			Counts:      result.Counts,
		})
	}

	_, err := fmt.Fprintf(
		w,
		"Exported %s (%s) to %s: %s.\n",
		result.Project.ID,
		result.Project.Name,
		result.Path,
		describeCounts(result.Counts),
	)
	return err
}

func writeImportResult(w io.Writer, result export.ImportResult, asJSON bool) error {
	if asJSON {
		return writeJSON(w, importResultOutput{
			ProjectID:   result.Project.ID.String(),
			ProjectName: result.Project.Name,
			Strategy:    result.Strategy.String(),
			Created:     result.Created,
			Updated:     result.Updated,
			Skipped:     result.Skipped,
			Deleted:     result.Deleted,
			Attachments: result.Attachments,
		})
	}

	_, err := fmt.Fprintf(
		w,
		"Imported into %s (%s) with %s: %d created, %d updated, %d skipped, %d deleted, %d attachment(s).\n",
		result.Project.ID,
		result.Project.Name,
		result.Strategy,
		result.Created,
		result.Updated,
		result.Skipped,
		result.Deleted,
		result.Attachments,
	)
	return err
}

func describeCounts(counts export.Counts) string {
	return fmt.Sprintf(
		"%d release(s), %d decision(s), %d task(s), %d question(s), %d attachment(s)",
		counts.Releases,
		counts.Decisions,
		counts.Tasks,
		counts.Questions,
		counts.Attachments,
	)
}
