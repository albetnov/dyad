package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"charm.land/huh/v2"
	"github.com/albetnov/dyad/internal/classicmigration"
	classicreader "github.com/albetnov/dyad/internal/classicmigration/classic"
	"github.com/albetnov/dyad/internal/config"
	"github.com/albetnov/dyad/internal/setup"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"
)

type migrationCommandResult struct {
	Report  classicmigration.Report       `json:"report"`
	Apply   *classicmigration.ApplyResult `json:"apply,omitempty"`
	Cutover []cutoverResult               `json:"cutover,omitempty"`
}

type cutoverResult struct {
	Setup        setup.Result    `json:"setup"`
	MCP          setup.MCPResult `json:"mcp"`
	options      setup.Options
	selected     []string
	configureMCP bool
}

func planCutovers(cmd *cobra.Command, service *setup.Service, roots, agents []string, userSkills, userMCP, forceReplace bool) ([]cutoverResult, error) {
	var results []cutoverResult
	for index, root := range roots {
		for _, scope := range []string{"project", "user"} {
			if scope == "user" && (index != 0 || (!userSkills && !userMCP)) {
				continue
			}
			options := setup.Options{Scope: scope, Migrating: true, ForceReplace: forceReplace, Instructions: scope == "project", Skills: scope == "project" || userSkills}
			preview, err := service.Run(cmd.Context(), root, true, options)
			if err != nil {
				return nil, fmt.Errorf("preview %s agent instructions and skills: %w", scope, err)
			}
			if cmd.Flags().Changed("apply") && len(preview.Conflicts) > 0 {
				return nil, fmt.Errorf("%s agent skill cutover has conflicts: %s", scope, strings.Join(preview.Conflicts, "; "))
			}
			target, err := filepath.EvalSymlinks(root)
			if err != nil {
				return nil, err
			}
			repository, err := filepath.EvalSymlinks(preview.Root)
			if err != nil {
				return nil, err
			}
			if target != repository {
				return nil, fmt.Errorf("migration destination %s must be a Git repository root for agent cutover", root)
			}
			configureMCP := scope == "project" || userMCP
			var mcp setup.MCPResult
			selected := agents
			if configureMCP {
				if len(selected) == 0 {
					selected, err = service.ClassicMCPSelection(root, scope)
					if err != nil {
						return nil, err
					}
					if scope == "project" {
						detected, err := service.DefaultMCPSelection(scope)
						if err != nil {
							return nil, err
						}
						for _, id := range detected {
							found := false
							for _, existing := range selected {
								if existing == id {
									found = true
									break
								}
							}
							if !found {
								selected = append(selected, id)
							}
						}
					}
				}
				mcp, err = service.MigrateMCP(cmd.Context(), root, scope, selected, "dyad", true, "")
				if err != nil {
					return nil, fmt.Errorf("preview %s MCP: %w", scope, err)
				}
				if cmd.Flags().Changed("apply") {
					for _, action := range mcp.Actions {
						if action.Action == "unavailable" {
							return nil, fmt.Errorf("%s MCP client is unavailable; install it before applying migration", action.Client)
						}
					}
				}
			}
			results = append(results, cutoverResult{Setup: preview, MCP: mcp, options: options, selected: selected, configureMCP: configureMCP})
		}
	}
	return results, nil
}

func applyCutovers(cmd *cobra.Command, service *setup.Service, results []cutoverResult, _ []string, _, _ bool) error {
	for i := range results {
		item := &results[i]
		item.options.ExpectedPlan = item.Setup.PlanDigest
		result, err := service.Run(cmd.Context(), item.Setup.Root, false, item.options)
		if err != nil {
			return err
		}
		item.Setup = result
		if item.configureMCP {
			mcp, err := service.MigrateMCP(cmd.Context(), item.Setup.Root, item.options.Scope, item.selected, "dyad", false, item.MCP.PlanDigest)
			if err != nil {
				return err
			}
			item.MCP = mcp
		}
	}
	return nil
}

// NewCommand creates the read-only Classic migration command subtree.
func NewCommand(out io.Writer, services ...*setup.Service) *cobra.Command {
	root := &cobra.Command{Use: "migrate", Short: "Export preserved Classic data into new-Dyad workspaces", Args: cobra.NoArgs}
	var databasePath, attachmentsPath, configPath, destination string
	var projectArgs, archiveArgs []string
	var apply, asJSON, all, userSkills, userMCP, forceAgentCutover bool
	var agents []string
	var onboarding *setup.Service
	if len(services) > 0 {
		onboarding = services[0]
	}
	classic := &cobra.Command{
		Use:   "classic",
		Short: "Dry-run or explicitly apply a one-way Classic migration",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if all && len(projectArgs) > 0 {
				return fmt.Errorf("--all cannot be combined with --project")
			}
			if onboarding == nil {
				return fmt.Errorf("migration agent setup service is unavailable")
			}
			paths, err := config.ResolvePaths()
			if err != nil {
				return err
			}
			if databasePath == "" {
				databasePath = paths.DBPath
			}
			if attachmentsPath == "" {
				attachmentsPath = paths.AttachmentsDir
			}
			if configPath == "" {
				configPath = paths.ConfigPath()
			}
			projectIDs, err := parseProjectIDs(projectArgs)
			if err != nil {
				return err
			}
			var selectionPath string
			if !all && len(projectIDs) == 0 {
				selectionPath, err = os.Getwd()
				if err != nil {
					return fmt.Errorf("determine current directory: %w", err)
				}
			}
			archiveTables, err := parseArchiveTables(archiveArgs)
			if err != nil {
				return err
			}
			source, err := classicreader.Open(cmd.Context(), databasePath, attachmentsPath, configPath)
			if err != nil {
				return err
			}
			plan, buildErr := classicmigration.Build(cmd.Context(), source, classicmigration.Options{
				ProjectIDs: projectIDs, SelectionPath: selectionPath, Destination: destination, ArchiveTables: archiveTables,
			})
			if buildErr == nil && apply && plan.Report.Ready && !asJSON && migrationTerminal(cmd.InOrStdin()) && migrationTerminal(cmd.ErrOrStderr()) {
				if !cmd.Flags().Changed("user-skills") {
					if err := huh.NewForm(huh.NewGroup(huh.NewConfirm().Title("Replace shared user Dyad skills?").Value(&userSkills))).WithInput(cmd.InOrStdin()).WithOutput(cmd.ErrOrStderr()).RunWithContext(cmd.Context()); err != nil {
						buildErr = err
					}
				}
				if buildErr == nil && !cmd.Flags().Changed("user-mcp") {
					if err := huh.NewForm(huh.NewGroup(huh.NewConfirm().Title("Switch shared user Dyad MCP registrations?").Value(&userMCP))).WithInput(cmd.InOrStdin()).WithOutput(cmd.ErrOrStderr()).RunWithContext(cmd.Context()); err != nil {
						buildErr = err
					}
				}
			}
			var cutovers []cutoverResult
			if buildErr == nil && plan.Report.Ready {
				cutovers, buildErr = planCutovers(cmd, onboarding, plan.DestinationRoots(), agents, userSkills, userMCP, forceAgentCutover)
			}
			if buildErr == nil && apply && plan.Report.Ready && !asJSON && migrationTerminal(cmd.InOrStdin()) && migrationTerminal(cmd.ErrOrStderr()) {
				if err := writeClassicMigrationReport(cmd.ErrOrStderr(), plan.Report, nil); err != nil {
					_ = source.Close()
					return err
				}
				if err := writeCutoverReport(cmd.ErrOrStderr(), cutovers); err != nil {
					_ = source.Close()
					return err
				}
				confirmed := false
				forceReplaced := false
				for _, item := range cutovers {
					if item.Setup.ForceReplaced {
						forceReplaced = true
						break
					}
				}
				title, description, affirmative, negative := migrationApplyPrompt(forceReplaced)
				confirmField := huh.NewConfirm().Title(title).Affirmative(affirmative).Negative(negative).Value(&confirmed)
				if description != "" {
					confirmField = confirmField.Description(description)
				}
				if err := huh.NewForm(huh.NewGroup(confirmField)).WithInput(cmd.InOrStdin()).WithOutput(cmd.ErrOrStderr()).WithAccessible(os.Getenv("ACCESSIBLE") != "").RunWithContext(cmd.Context()); err != nil {
					_ = source.Close()
					return err
				}
				if !confirmed {
					if err := source.Close(); err != nil {
						return err
					}
					_, err := fmt.Fprintln(out, "Migration cancelled; no files changed.")
					return err
				}
			}
			var applied *classicmigration.ApplyResult
			if buildErr == nil && apply && plan.Report.Ready {
				result, applyErr := classicmigration.Apply(cmd.Context(), plan)
				if applyErr != nil {
					buildErr = applyErr
				} else {
					applied = &result
					if err := applyCutovers(cmd, onboarding, cutovers, agents, userSkills, userMCP); err != nil {
						buildErr = fmt.Errorf("workspace migration was applied, but agent cutover did not finish; review and retry: %w", err)
					}
				}
			}
			closeErr := source.Close()
			if buildErr != nil {
				return errors.Join(buildErr, closeErr)
			}
			if asJSON {
				if err := writeJSON(out, migrationCommandResult{Report: plan.Report, Apply: applied, Cutover: cutovers}); err != nil {
					return err
				}
			} else {
				if err := writeClassicMigrationReport(out, plan.Report, applied); err != nil {
					return err
				}
				if err := writeCutoverReport(out, cutovers); err != nil {
					return err
				}
				if _, err := fmt.Fprintln(out, "\nShared user skills and MCP registrations are changed only when selected; other projects may still use Classic."); err != nil {
					return err
				}
			}
			if closeErr != nil {
				return closeErr
			}
			if apply && !plan.Report.Ready {
				return classicmigration.ErrPlanNotReady
			}
			return nil
		},
	}
	classic.Flags().StringVar(&databasePath, "database", "", "read-only Classic SQLite database path (default: XDG config)")
	classic.Flags().StringVar(&attachmentsPath, "attachments", "", "Classic attachment directory (default: XDG config)")
	classic.Flags().StringVar(&configPath, "config", "", "Classic config.toml path (default: XDG config)")
	classic.Flags().StringArrayVar(&projectArgs, "project", nil, "Classic numeric project ID to include (repeatable; default: current project)")
	classic.Flags().BoolVar(&all, "all", false, "select all Classic projects instead of the current project")
	classic.Flags().StringVar(&destination, "destination", "", "existing Git repository root; multiple projects use PROJ-n repository roots")
	classic.Flags().StringArrayVar(&archiveArgs, "archive-table", nil, "archive an unknown Classic table as NAME=REASON (repeatable)")
	classic.Flags().BoolVar(&apply, "apply", false, "write the migration only when the dry-run report is complete and conflict-free")
	classic.Flags().BoolVar(&asJSON, "json", false, "write a machine-readable report")
	classic.Flags().BoolVar(&userSkills, "user-skills", false, "also replace recognized shared user Dyad skills")
	classic.Flags().BoolVar(&userMCP, "user-mcp", false, "also switch recognized shared user MCP registrations")
	classic.Flags().StringSliceVar(&agents, "agent", nil, "MCP client to switch (repeatable; default: registered Classic and detected project clients)")
	classic.Flags().BoolVar(&forceAgentCutover, "force-agent-cutover", false, "replace modified content inside the marked Dyad section of AGENTS.md and remove modified Classic skills; text outside the markers is kept")
	root.AddCommand(classic)
	return root
}

func writeCutoverReport(out io.Writer, results []cutoverResult) error {
	for _, item := range results {
		if _, err := fmt.Fprintf(out, "\nAgent cutover (%s, %s):\n", item.Setup.Scope, item.Setup.Root); err != nil {
			return err
		}
		for _, action := range item.Setup.Actions {
			if _, err := fmt.Fprintf(out, "  %-12s %s\n", action.Action, action.Path); err != nil {
				return err
			}
		}
		for _, action := range item.MCP.Actions {
			if _, err := fmt.Fprintf(out, "  %-12s %s %s\n", action.Action, action.Client, action.Path); err != nil {
				return err
			}
		}
		for _, note := range item.MCP.Notes {
			if _, err := fmt.Fprintf(out, "  note         %s\n", note); err != nil {
				return err
			}
		}
	}
	return nil
}

// migrationApplyPrompt returns the confirmation copy for applying a Classic
// migration. When the planned cutover force-replaces modified Classic agent
// content, the dialog names what will be discarded instead of generic assent.
func migrationApplyPrompt(forceReplaced bool) (title, description, affirmative, negative string) {
	if forceReplaced {
		return "Replace modified Classic agent files and apply this migration?",
			"Edits inside the marked Dyad section of AGENTS.md and modified Classic skills will be discarded. Text outside the markers is kept. Back up anything you need before applying.",
			"Replace and apply", "Cancel"
	}
	return "Apply this migration and agent cutover?", "", "Apply migration", "Cancel"
}

func migrationTerminal(stream any) bool {
	file, ok := stream.(*os.File)
	return ok && (isatty.IsTerminal(file.Fd()) || isatty.IsCygwinTerminal(file.Fd()))
}

func writeJSON(out io.Writer, value any) error {
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func parseProjectIDs(values []string) ([]int64, error) {
	ids := make([]int64, 0, len(values))
	for _, value := range values {
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil || id <= 0 {
			return nil, fmt.Errorf("project ID %q must be a positive integer", value)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func parseArchiveTables(values []string) (map[string]string, error) {
	result := make(map[string]string, len(values))
	for _, value := range values {
		name, reason, ok := strings.Cut(value, "=")
		name, reason = strings.TrimSpace(name), strings.TrimSpace(reason)
		if !ok || name == "" || reason == "" {
			return nil, fmt.Errorf("archive-table must be NAME=REASON")
		}
		if _, duplicate := result[name]; duplicate {
			return nil, fmt.Errorf("Classic table %q has more than one archive reason", name)
		}
		result[name] = reason
	}
	return result, nil
}

func writeClassicMigrationReport(out io.Writer, report classicmigration.Report, applied *classicmigration.ApplyResult) error {
	readiness := "not ready"
	if report.Ready {
		readiness = "ready"
	}
	if _, err := fmt.Fprintf(out, "Classic migration dry run: %s; %d project(s); complete=%t\n", readiness, report.SourceProjects, report.Complete); err != nil {
		return err
	}
	for _, project := range report.Projects {
		if _, err := fmt.Fprintf(out, "\n%s %q → %s\n  digest %s\n", project.LegacyProjectID, project.Name, project.Target, project.SourceDigest); err != nil {
			return err
		}
		for _, coverage := range project.Coverage {
			if _, err := fmt.Fprintf(out, "  %-32s source=%d migrated=%d archived=%d excluded=%d unsupported=%d balanced=%t\n", coverage.Family, coverage.SourceCount, coverage.MigratedCount, coverage.ArchivedCount, coverage.ExcludedCount, coverage.UnsupportedCount, coverage.Balanced); err != nil {
				return err
			}
		}
		for _, conflict := range project.Conflicts {
			if _, err := fmt.Fprintf(out, "  conflict: %s\n", conflict); err != nil {
				return err
			}
		}
		for _, diagnostic := range project.Diagnostics {
			if _, err := fmt.Fprintf(out, "  %s [%s] %s\n", diagnostic.Severity, diagnostic.Code, diagnostic.Message); err != nil {
				return err
			}
		}
	}
	for _, table := range report.UnknownTables {
		if _, err := fmt.Fprintf(out, "\nunknown table %s: %s (%d rows; %s)\n", table.Name, table.Disposition, table.Count, table.Retrieval); err != nil {
			return err
		}
	}
	for _, coverage := range report.GlobalCoverage {
		if !coverage.Balanced {
			if _, err := fmt.Fprintf(out, "\nglobal coverage incomplete: %s (source=%d unsupported=%d)\n", coverage.Family, coverage.SourceCount, coverage.UnsupportedCount); err != nil {
				return err
			}
		}
	}
	for _, warning := range report.Warnings {
		if _, err := fmt.Fprintf(out, "\nwarning [%s] %s\n  fix: %s\n", warning.Code, warning.Message, warning.Remediation); err != nil {
			return err
		}
	}
	if applied != nil {
		if _, err := fmt.Fprintf(out, "\nApplied %d project(s); %d already matched this source snapshot.\n", len(applied.AppliedProjects), len(applied.AlreadyAppliedProjects)); err != nil {
			return err
		}
	}
	return nil
}
