package cli

import (
	"fmt"
	"io"
	"os"

	"charm.land/huh/v2"
	"github.com/albetnov/dyad/internal/setup"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"
)

func newSetupCommand(service *setup.Service, out io.Writer) *cobra.Command {
	var dryRun, asJSON, yes bool
	var scope string
	command := &cobra.Command{
		Use: "setup [PATH]", Short: "Prepare a Dyad workspace and universal project agent guidance",
		Long: "Initialize a workspace and install agent instructions and skills without replacing user content. Project scope is the default; user scope installs universal skills and Codex user instructions. Run without flags in a terminal for an interactive form; use --yes for defaults or --dry-run to preview. Coordinator initialization remains separate.",
		Args: cobra.MaximumNArgs(1),
	}
	command.PersistentFlags().BoolVarP(&yes, "yes", "y", false, "accept defaults for the selected scope without prompting")
	command.PersistentFlags().BoolVar(&dryRun, "dry-run", false, "preview setup without writing project files")
	command.PersistentFlags().BoolVar(&asJSON, "json", false, "write a machine-readable result")
	command.PersistentFlags().StringVar(&scope, "scope", "project", "agent configuration scope: project or user (user instructions apply to Codex)")
	run := func(mode string) func(*cobra.Command, []string) error {
		return func(cmd *cobra.Command, args []string) error {
			start := "."
			if len(args) > 0 {
				start = args[0]
			}
			options := setup.Options{Instructions: mode != "skills", Skills: mode != "instructions", Update: mode == "update", Scope: scope}
			interactive := mode == "full" && !yes && !dryRun
			if interactive {
				if asJSON || !setupTerminal(cmd.InOrStdin()) || !setupTerminal(cmd.ErrOrStderr()) {
					return fmt.Errorf("interactive setup requires a terminal; use --yes or --dry-run")
				}
				chosenScope := scope
				scopeForm := huh.NewForm(huh.NewGroup(huh.NewSelect[string]().Title("Where should Dyad configure agents?").
					Options(huh.NewOption("Project (AGENTS.md and .agents/skills)", "project"), huh.NewOption("User (Codex instructions and ~/.agents/skills)", "user")).Value(&chosenScope))).
					WithInput(cmd.InOrStdin()).WithOutput(cmd.ErrOrStderr()).WithAccessible(os.Getenv("ACCESSIBLE") != "")
				if err := scopeForm.RunWithContext(cmd.Context()); err != nil {
					return fmt.Errorf("setup scope: %w", err)
				}
				options.Scope = chosenScope
				selected := []string{"instructions", "skills"}
				instructionLabel, skillLabel := "Add Dyad guidance to AGENTS.md", "Install Dyad skills under .agents/skills"
				if chosenScope == "user" {
					instructionLabel, skillLabel = "Add Dyad guidance to Codex user AGENTS.md", "Install Dyad skills under ~/.agents/skills"
				}
				form := huh.NewForm(huh.NewGroup(huh.NewMultiSelect[string]().
					Title("Prepare this project for Dyad").
					Description("The Dyad workspace is always initialized. Select agent files to install.").
					Options(huh.NewOption(instructionLabel, "instructions").Selected(true), huh.NewOption(skillLabel, "skills").Selected(true)).
					Height(7).Value(&selected))).WithInput(cmd.InOrStdin()).WithOutput(cmd.ErrOrStderr()).WithAccessible(os.Getenv("ACCESSIBLE") != "")
				if err := form.RunWithContext(cmd.Context()); err != nil {
					return fmt.Errorf("setup selection: %w", err)
				}
				options.Instructions, options.Skills = false, false
				for _, item := range selected {
					if item == "instructions" {
						options.Instructions = true
					}
					if item == "skills" {
						options.Skills = true
					}
				}
				preview, err := service.Run(cmd.Context(), start, true, options)
				if err != nil {
					return err
				}
				if err := writeSetupResult(cmd.ErrOrStderr(), preview); err != nil {
					return err
				}
				confirmed := false
				confirm := huh.NewForm(huh.NewGroup(huh.NewConfirm().Title("Apply these changes?").Affirmative("Apply").Negative("Cancel").Value(&confirmed))).WithInput(cmd.InOrStdin()).WithOutput(cmd.ErrOrStderr()).WithAccessible(os.Getenv("ACCESSIBLE") != "")
				if err := confirm.RunWithContext(cmd.Context()); err != nil {
					return fmt.Errorf("setup confirmation: %w", err)
				}
				if !confirmed {
					_, err := fmt.Fprintln(out, "Setup cancelled; no files changed.")
					return err
				}
				options.ExpectedPlan = preview.PlanDigest
			}
			result, err := service.Run(cmd.Context(), start, dryRun, options)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(out, result)
			}
			return writeSetupResult(out, result)
		}
	}
	command.RunE = run("full")
	for _, action := range []struct{ name, short string }{
		{"skills", "Add Dyad skills in the selected scope"},
		{"instructions", "Add Dyad agent instructions in the selected scope"},
		{"update", "Update unchanged Dyad-managed instructions and skills"},
	} {
		child := &cobra.Command{Use: action.name + " [PATH]", Short: action.short, Args: cobra.MaximumNArgs(1)}
		if action.name == "instructions" {
			child.Aliases = []string{"agents-md"}
		}
		child.RunE = run(action.name)
		command.AddCommand(child)
	}
	return command
}

func setupTerminal(stream any) bool {
	file, ok := stream.(*os.File)
	return ok && (isatty.IsTerminal(file.Fd()) || isatty.IsCygwinTerminal(file.Fd()))
}

func writeSetupResult(out io.Writer, result setup.Result) error {
	label := "Dyad project setup"
	if result.DryRun {
		label = "Dyad setup preview"
	}
	if _, err := fmt.Fprintf(out, "%s at %s (agent scope: %s):\n", label, result.Root, result.Scope); err != nil {
		return err
	}
	for _, item := range result.Actions {
		if _, err := fmt.Fprintf(out, "  %-13s %s\n", item.Action, item.Path); err != nil {
			return err
		}
	}
	return nil
}
