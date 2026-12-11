// Package cli provides the command surface for Dyad.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/albetnov/dyad/internal/config"
	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/index"
	indexsqlite "github.com/albetnov/dyad/internal/index/sqlite"
	"github.com/albetnov/dyad/internal/setup"
	"github.com/albetnov/dyad/internal/version"
	"github.com/albetnov/dyad/internal/workspace"
	"github.com/spf13/cobra"
)

var (
	errValidation   = errors.New("workspace validation failed")
	errInitConflict = errors.New("workspace initialization conflict")
)

// NewSetupService creates the setup service used by CLI adapters.
func NewSetupService() *setup.Service {
	git := gitCLI{}
	return setup.NewService(git, workspace.NewService(git))
}

type initFailure struct {
	Root        string                `json:"root"`
	Valid       bool                  `json:"valid"`
	Diagnostics []document.Diagnostic `json:"diagnostics"`
}

// NewRootCommand creates the command tree with isolated filesystem
// behavior and injectable output streams for tests and embedding.
func NewRootCommand(out, errOut io.Writer, extensions ...*cobra.Command) *cobra.Command {
	if out == nil {
		out = os.Stdout
	}
	if errOut == nil {
		errOut = os.Stderr
	}
	service := workspace.NewService(gitCLI{})
	if paths, err := config.ResolvePaths(); err == nil {
		if file, err := config.Load(paths); err == nil {
			service.SetArchivePreferences(workspace.ArchivePreferences{
				Suggest:       file.Archive.Suggest,
				MinCandidates: file.Archive.MinCandidates,
			})
		}
	}
	git := gitCLI{}
	root := &cobra.Command{
		Use:           "dyad",
		Short:         "Git-backed workspace tools for Dyad",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
	}
	root.SetOut(out)
	root.SetErr(errOut)
	root.AddCommand(
		newVersionCommand(out),
		newInitCommand(service, out),
		newSetupCommand(setup.NewService(git, service), out),
		newTeardownCommand(setup.NewService(git, service), out),
		newValidateCommand(service, out),
		newDoctorCommand(service, out),
		newContextCommand(service, out),
		newSearchCommand(git, out),
		newIndexCommand(git, out),
		newReadyCommand(git, out),
		newQuestionCommand(service, out),
		newPrepareCommand(service, out),
		newCoordinationCommand(git, out, errOut),
		newTaskCoordinationCommand(git, service, out, errOut),
		newTUICommand(git, out, errOut),
	)
	root.AddCommand(extensions...)
	return root
}

func newVersionCommand(out io.Writer) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the Dyad build version",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			_, err := fmt.Fprintf(out, "dyad %s\n", version.Current().String())
			return err
		},
	}
}

func newIndexService(ctx context.Context, git workspace.Git, start string) (*index.Service, *indexsqlite.Store, error) {
	root, err := git.TopLevel(ctx, start)
	if err != nil {
		return nil, nil, fmt.Errorf("discover Git repository: %w", err)
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve repository root: %w", err)
	}
	store, err := indexsqlite.Open(ctx, root)
	if err != nil {
		return nil, nil, fmt.Errorf("open new Dyad index: %w", err)
	}
	return index.NewService(workspace.NewService(git), store), store, nil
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

func newSearchCommand(git workspace.Git, out io.Writer) *cobra.Command {
	var start string
	var limit int
	var asJSON bool
	var includeArchived bool
	cmd := &cobra.Command{
		Use:   "search QUERY",
		Short: "Search current workspace documents and promoted text artifacts",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, store, err := newIndexService(cmd.Context(), git, start)
			if err != nil {
				return err
			}
			defer store.Close()
			result, err := service.SearchWithOptions(cmd.Context(), start, args[0], limit, index.SearchOptions{IncludeArchived: includeArchived})
			if err != nil {
				var stale *index.StaleIndexError
				if !errors.As(err, &stale) {
					return err
				}
				result.State = stale.State
			}
			if asJSON {
				if err := writeJSON(out, result); err != nil {
					return err
				}
			} else if err := writeSearchReport(out, result); err != nil {
				return err
			}
			if err != nil || !result.State.Valid || result.State.Stale {
				return errValidation
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&start, "path", ".", "repository path to search")
	cmd.Flags().IntVar(&limit, "limit", 20, "maximum number of results (1-100)")
	cmd.Flags().BoolVar(&includeArchived, "include-archived", false, "include sealed archive records in results")
	cmd.Flags().BoolVar(&asJSON, "json", false, "write a machine-readable result")
	return cmd
}

func newIndexCommand(git workspace.Git, out io.Writer) *cobra.Command {
	root := &cobra.Command{Use: "index", Short: "Inspect and rebuild the disposable workspace index", Args: cobra.NoArgs}
	var asJSON bool
	status := &cobra.Command{
		Use:   "status [PATH]",
		Short: "Refresh the current checkout and show index validity",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			start := "."
			if len(args) == 1 {
				start = args[0]
			}
			service, store, err := newIndexService(cmd.Context(), git, start)
			if err != nil {
				return err
			}
			defer store.Close()
			state, err := service.Status(cmd.Context(), start)
			if err != nil {
				var stale *index.StaleIndexError
				if !errors.As(err, &stale) {
					return err
				}
				state = stale.State
			}
			if asJSON {
				if err := writeJSON(out, state); err != nil {
					return err
				}
			} else if err := writeIndexStatus(out, state); err != nil {
				return err
			}
			if err != nil || !state.Valid || state.Stale {
				return errValidation
			}
			return nil
		},
	}
	status.Flags().BoolVar(&asJSON, "json", false, "write a machine-readable result")
	root.AddCommand(status)

	var rebuildJSON bool
	rebuild := &cobra.Command{
		Use:   "rebuild [PATH]",
		Short: "Discard and reconstruct the derived index from current workspace files",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			start := "."
			if len(args) == 1 {
				start = args[0]
			}
			service, store, err := newIndexService(cmd.Context(), git, start)
			if err != nil {
				return err
			}
			defer store.Close()
			state, err := service.Rebuild(cmd.Context(), start)
			if err != nil {
				var stale *index.StaleIndexError
				if !errors.As(err, &stale) {
					return err
				}
				state = stale.State
			}
			if rebuildJSON {
				if err := writeJSON(out, state); err != nil {
					return err
				}
			} else if err := writeIndexStatus(out, state); err != nil {
				return err
			}
			if err != nil || !state.Valid || state.Stale {
				return errValidation
			}
			return nil
		},
	}
	rebuild.Flags().BoolVar(&rebuildJSON, "json", false, "write a machine-readable result")
	root.AddCommand(rebuild)
	return root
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
	docCount := fmt.Sprintf("%d documents", report.Documents)
	if report.SealedDocuments > 0 {
		docCount += fmt.Sprintf(", %d sealed", report.SealedDocuments)
	}
	if _, err := fmt.Fprintf(out, "Workspace %s at %s: %s (%s)\n", report.WorkspaceID, report.Root, status, docCount); err != nil {
		return err
	}
	for _, diagnostic := range report.Diagnostics {
		if err := writeDiagnostic(out, diagnostic); err != nil {
			return err
		}
	}
	return nil
}

func writeSearchReport(out io.Writer, result index.SearchResult) error {
	indexStatus := "fresh"
	if result.State.Stale {
		indexStatus = "stale"
	}
	if _, err := fmt.Fprintf(out, "Search %q: %d result(s) (index %s, generation %d, %d documents, %d text artifacts)\n", result.Query, len(result.Results), indexStatus, result.State.Generation, result.State.Documents, result.State.Artifacts); err != nil {
		return err
	}
	if result.State.Rebuilt {
		if _, err := fmt.Fprintln(out, "Derived index was rebuilt from workspace files."); err != nil {
			return err
		}
	}
	for _, hit := range result.Results {
		if _, err := fmt.Fprintf(out, "%s %s  %s\n  %s\n", hit.Kind, hit.ID, hit.Title, hit.Path); err != nil {
			return err
		}
		if hit.Snippet != "" {
			if _, err := fmt.Fprintf(out, "  %s\n", hit.Snippet); err != nil {
				return err
			}
		}
	}
	return writeIndexDiagnostics(out, result.State)
}

func writeIndexStatus(out io.Writer, state index.State) error {
	status := "valid and fresh"
	if state.Stale {
		status = "stale"
	} else if !state.Valid {
		status = "invalid or incomplete"
	}
	docCount := fmt.Sprintf("%d documents", state.Documents)
	if state.SealedDocuments > 0 {
		docCount += fmt.Sprintf(", %d sealed", state.SealedDocuments)
	}
	if _, err := fmt.Fprintf(out, "Index %s at %s (generation %d; %s, %d text artifacts, %d invalid documents, %d relationships)\n", status, state.Root, state.Generation, docCount, state.Artifacts, state.InvalidDocuments, state.Edges); err != nil {
		return err
	}
	if state.WorkspaceID != "" {
		if _, err := fmt.Fprintf(out, "Workspace %s\n", state.WorkspaceID); err != nil {
			return err
		}
	}
	if !state.LastSync.IsZero() {
		if _, err := fmt.Fprintf(out, "Refreshed %s\n", state.LastSync.Format(time.RFC3339)); err != nil {
			return err
		}
	}
	if state.Rebuilt {
		if _, err := fmt.Fprintln(out, "The index was recovered or explicitly rebuilt from workspace files."); err != nil {
			return err
		}
	}
	return writeIndexDiagnostics(out, state)
}

func writeIndexDiagnostics(out io.Writer, state index.State) error {
	for _, diagnostic := range state.Diagnostics {
		if err := writeDiagnostic(out, diagnostic); err != nil {
			return err
		}
	}
	for _, diagnostic := range state.IndexDiagnostics {
		if err := writeDiagnostic(out, diagnostic); err != nil {
			return err
		}
	}
	return nil
}

func writeDiagnostic(out io.Writer, diagnostic document.Diagnostic) error {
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
	_, err := fmt.Fprintf(out, " [%s] %s\n  fix: %s\n", diagnostic.Code, diagnostic.Message, diagnostic.Remediation)
	return err
}

// Execute runs the Dyad CLI and returns its process exit code.
func Execute(ctx context.Context, args []string, out, errOut io.Writer) int {
	return ExecuteWithCommands(ctx, args, out, errOut)
}

// ExecuteWithCommands composes the CLI surface with commands owned by
// narrow edge adapters, such as the read-only Classic migration command.
func ExecuteWithCommands(ctx context.Context, args []string, out, errOut io.Writer, extensions ...*cobra.Command) int {
	command := NewRootCommand(out, errOut, extensions...)
	command.SetArgs(args)
	if err := command.ExecuteContext(ctx); err != nil {
		if errors.Is(err, errCoordinationReported) {
			return 1
		}
		if errors.Is(err, errValidation) || errors.Is(err, errQuestionReported) {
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
