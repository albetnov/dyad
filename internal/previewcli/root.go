// Package previewcli provides the isolated command surface for the new Dyad.
package previewcli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/workspace"
	"github.com/spf13/cobra"
)

var (
	errValidation   = errors.New("workspace validation failed")
	errInitConflict = errors.New("workspace initialization conflict")
)

type initFailure struct {
	Root        string                `json:"root"`
	Valid       bool                  `json:"valid"`
	Diagnostics []document.Diagnostic `json:"diagnostics"`
}

// NewRootCommand creates the preview command tree with isolated filesystem
// behavior and injectable output streams for tests and embedding.
func NewRootCommand(out, errOut io.Writer) *cobra.Command {
	if out == nil {
		out = os.Stdout
	}
	if errOut == nil {
		errOut = os.Stderr
	}
	service := workspace.NewService(gitCLI{})
	root := &cobra.Command{
		Use:           "dyad-preview",
		Short:         "Git-backed workspace tools for the new Dyad preview",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
	}
	root.SetOut(out)
	root.SetErr(errOut)
	root.AddCommand(newInitCommand(service, out), newValidateCommand(service, out))
	return root
}

func newInitCommand(service *workspace.Service, out io.Writer) *cobra.Command {
	var dryRun, asJSON bool
	cmd := &cobra.Command{
		Use:   "init [PATH]",
		Short: "Initialize a Git-backed Dyad workspace without overwriting data",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			start := "."
			if len(args) == 1 {
				start = args[0]
			}
			result, err := service.Init(cmd.Context(), start, dryRun)
			if err != nil {
				var conflict *workspace.InitConflictError
				if errors.As(err, &conflict) {
					if asJSON {
						if writeErr := writeJSON(out, initFailure{Root: result.Root, Diagnostics: []document.Diagnostic{conflict.Diagnostic}}); writeErr != nil {
							return writeErr
						}
					} else if _, writeErr := fmt.Fprintf(out, "error [%s]: %s\n  fix: %s\n", conflict.Diagnostic.Code, conflict.Diagnostic.Message, conflict.Diagnostic.Remediation); writeErr != nil {
						return writeErr
					}
					return errInitConflict
				}
				return err
			}
			if asJSON {
				return writeJSON(out, result)
			}
			if result.Noop {
				_, err = fmt.Fprintf(out, "Dyad workspace already valid at %s (%s).\n", result.Root, result.Workspace)
				return err
			}
			if dryRun {
				if _, err = fmt.Fprintf(out, "Would initialize Dyad workspace at %s\n", result.Root); err != nil {
					return err
				}
			} else if _, err = fmt.Fprintf(out, "Initialized Dyad workspace at %s (%s)\n", result.Root, result.Workspace); err != nil {
				return err
			}
			for _, path := range result.Files {
				if _, err = fmt.Fprintf(out, "  %s\n", path); err != nil {
					return err
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "show the exact initialization plan without writing files")
	cmd.Flags().BoolVar(&asJSON, "json", false, "write a machine-readable result")
	return cmd
}

func newValidateCommand(service *workspace.Service, out io.Writer) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "validate [PATH]",
		Short: "Validate the current checkout's Dyad workspace and references",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			start := "."
			if len(args) == 1 {
				start = args[0]
			}
			report, err := service.Validate(cmd.Context(), start)
			if err != nil {
				return err
			}
			if asJSON {
				if err := writeJSON(out, report); err != nil {
					return err
				}
			} else if err := writeHumanReport(out, report); err != nil {
				return err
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

func writeJSON(out io.Writer, value any) error {
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func writeHumanReport(out io.Writer, report workspace.Report) error {
	status := "valid"
	if !report.Valid {
		status = "invalid"
	}
	if _, err := fmt.Fprintf(out, "Workspace %s at %s: %s (%d documents)\n", report.WorkspaceID, report.Root, status, report.Documents); err != nil {
		return err
	}
	for _, diagnostic := range report.Diagnostics {
		if _, err := fmt.Fprintf(out, "%s: %s", diagnostic.Severity, diagnostic.Path); err != nil {
			return err
		}
		if diagnostic.Line > 0 {
			if _, err := fmt.Fprintf(out, ":%d", diagnostic.Line); err != nil {
				return err
			}
		}
		if diagnostic.Field != "" {
			if _, err := fmt.Fprintf(out, " (%s)", diagnostic.Field); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintf(out, " [%s] %s\n  fix: %s\n", diagnostic.Code, diagnostic.Message, diagnostic.Remediation); err != nil {
			return err
		}
	}
	return nil
}

// Execute runs the preview CLI and returns its process exit code.
func Execute(ctx context.Context, args []string, out, errOut io.Writer) int {
	command := NewRootCommand(out, errOut)
	command.SetArgs(args)
	if err := command.ExecuteContext(ctx); err != nil {
		if errors.Is(err, errValidation) {
			return 1
		}
		if errors.Is(err, errInitConflict) {
			return 2
		}
		fmt.Fprintln(errOut, err)
		return 2
	}
	return 0
}
