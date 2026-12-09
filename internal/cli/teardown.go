package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"charm.land/huh/v2"
	"github.com/albetnov/dyad/internal/setup"
	"github.com/spf13/cobra"
)

func newTeardownCommand(service *setup.Service, out io.Writer) *cobra.Command {
	var dryRun, asJSON, yes, removeAll bool
	var scope string
	command := &cobra.Command{
		Use: "teardown [PATH]", Short: "Remove a Dyad workspace and its worktree index",
		Long: "Preview and remove this project's .dyad/ documents and its disposable per-worktree index. Removing .dyad/ destroys authoritative tasks, decisions, releases, migrations, and any local attachments it contains. The local coordinator, claims, shared registry, and Git identity markers are retained because linked worktrees can share them. Use --dry-run for a write-free preview; use --yes to authorize noninteractive removal. --remove-all explicitly selects optional agent configuration cleanup; --scope user selects shared user scope, which can affect every project and is reported in the preview.",
		Args: cobra.MaximumNArgs(1),
	}
	command.Flags().BoolVar(&dryRun, "dry-run", false, "preview teardown without deleting files")
	command.Flags().BoolVar(&asJSON, "json", false, "write a machine-readable result")
	command.Flags().BoolVarP(&yes, "yes", "y", false, "authorize teardown without an interactive confirmation")
	command.Flags().BoolVar(&removeAll, "remove-all", false, "also select optional Dyad agent configuration cleanup")
	command.Flags().StringVar(&scope, "scope", "project", "configuration scope: project or user (user settings are shared across projects)")
	command.RunE = func(cmd *cobra.Command, args []string) error {
		start := "."
		if len(args) > 0 {
			start = args[0]
		}
		interactive := !dryRun && !yes
		if interactive {
			if asJSON || !setupTerminal(cmd.InOrStdin()) || !setupTerminal(cmd.ErrOrStderr()) {
				return fmt.Errorf("interactive teardown requires a terminal; use --yes to authorize or --dry-run to preview")
			}
			selectedScope := scope
			form := huh.NewForm(huh.NewGroup(huh.NewSelect[string]().Title("Configuration scope for optional cleanup").Description("User scope affects every project using these shared settings.").Options(huh.NewOption("Project", "project"), huh.NewOption("User (shared)", "user")).Value(&selectedScope))).WithInput(cmd.InOrStdin()).WithOutput(cmd.ErrOrStderr()).WithAccessible(os.Getenv("ACCESSIBLE") != "")
			if err := form.RunWithContext(cmd.Context()); err != nil {
				return handleTeardownPromptError(err)
			}
			scope = selectedScope
			selectedAll := removeAll
			selectForm := huh.NewForm(huh.NewGroup(huh.NewConfirm().Title("Select optional removal of Dyad instructions, skills, and MCP registrations?").Description("Edited or unrecognized files must be preserved; shared user settings can affect other projects.").Affirmative("Select").Negative("Skip").Value(&selectedAll))).WithInput(cmd.InOrStdin()).WithOutput(cmd.ErrOrStderr()).WithAccessible(os.Getenv("ACCESSIBLE") != "")
			if err := selectForm.RunWithContext(cmd.Context()); err != nil {
				return handleTeardownPromptError(err)
			}
			removeAll = selectedAll
		}
		preview, err := service.Teardown(cmd.Context(), start, true, setup.TeardownOptions{RemoveAll: removeAll, Scope: scope})
		if err != nil {
			return err
		}
		if !asJSON {
			if err := writeTeardownResult(cmd.ErrOrStderr(), preview); err != nil {
				return err
			}
		}
		if dryRun {
			if asJSON {
				return json.NewEncoder(out).Encode(preview)
			}
			return writeTeardownResult(out, preview)
		}
		if interactive && len(preview.Conflicts) > 0 {
			return fmt.Errorf("teardown preview contains conflicts and cannot be applied: %s", strings.Join(preview.Conflicts, "; "))
		}
		if interactive {
			confirmed := false
			confirm := huh.NewForm(huh.NewGroup(huh.NewConfirm().Title("Permanently delete the listed Dyad data?").Description("This destroys the authoritative .dyad/ workspace documents and local attachments.").Affirmative("Delete").Negative("Cancel").Value(&confirmed))).WithInput(cmd.InOrStdin()).WithOutput(cmd.ErrOrStderr()).WithAccessible(os.Getenv("ACCESSIBLE") != "")
			if err := confirm.RunWithContext(cmd.Context()); err != nil {
				return handleTeardownPromptError(err)
			}
			if !confirmed {
				return nil
			}
		}
		result, err := service.Teardown(cmd.Context(), start, false, setup.TeardownOptions{RemoveAll: removeAll, Scope: scope, ExpectedPlan: preview.PlanDigest})
		if err != nil {
			return err
		}
		if asJSON {
			return json.NewEncoder(out).Encode(result)
		}
		return writeTeardownResult(out, result)
	}
	return command
}

func handleTeardownPromptError(err error) error {
	if errors.Is(err, huh.ErrUserAborted) {
		return nil
	}
	return err
}

func writeTeardownResult(out io.Writer, result setup.TeardownResult) error {
	if out == nil {
		out = io.Discard
	}
	if result.DryRun {
		if _, err := fmt.Fprintf(out, "Dyad teardown preview for %s\n", result.Root); err != nil {
			return err
		}
	} else if _, err := fmt.Fprintf(out, "Dyad teardown applied for %s\n", result.Root); err != nil {
		return err
	}
	for _, action := range result.Actions {
		if _, err := fmt.Fprintf(out, "  %s: %s\n", action.Path, action.Action); err != nil {
			return err
		}
	}
	for _, conflict := range result.Conflicts {
		if _, err := fmt.Fprintf(out, "  Conflict: %s\n", conflict); err != nil {
			return err
		}
	}
	for _, note := range result.Notes {
		if _, err := fmt.Fprintf(out, "  Note: %s\n", note); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(out, "  Plan: %s\n", result.PlanDigest)
	return err
}
