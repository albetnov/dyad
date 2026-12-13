package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"charm.land/huh/v2"
	"github.com/albetnov/dyad/internal/coordination"
	coordsqlite "github.com/albetnov/dyad/internal/coordination/sqlite"
	"github.com/albetnov/dyad/internal/setup"
	"github.com/albetnov/dyad/internal/workspace"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"
)

func newSetupCommand(service *setup.Service, out io.Writer) *cobra.Command {
	var dryRun, asJSON, yes, initAcknowledge, hooks bool
	var scope string
	var agents []string
	command := &cobra.Command{
		Use: "setup [PATH]", Short: "Prepare a Dyad workspace and configure agent clients",
		Long: "Initialize a workspace and local coordinator, install agent instructions and skills, and configure selected clients for dyad mcp without replacing user content. Project scope is the default; user scope is explicit. Run without flags in a terminal for the interactive form; use --yes for detected-client defaults or --dry-run to preview. First coordinator bootstrap requires confirmation; use --confirm-no-prior-workers in non-interactive use. Use setup mcp --agent ID for one client. Client IDs: omp, opencode, claude, codex, pi, agy (Antigravity), cursor, copilot, zed; agy and zed support user scope only.",
		Args: cobra.MaximumNArgs(1),
	}
	command.PersistentFlags().BoolVarP(&yes, "yes", "y", false, "accept defaults for the selected scope without prompting")
	command.PersistentFlags().BoolVar(&dryRun, "dry-run", false, "preview setup without writing files")
	command.PersistentFlags().BoolVar(&asJSON, "json", false, "write a machine-readable result")
	command.PersistentFlags().StringVar(&scope, "scope", "project", "agent configuration scope: project or user (user instructions apply to Codex)")
	command.PersistentFlags().StringSliceVar(&agents, "agent", nil, "MCP client to configure (repeatable; setup mcp defaults to detected clients)")
	command.PersistentFlags().BoolVar(&initAcknowledge, "confirm-no-prior-workers", false, "confirm no prior worker remains when initializing local coordination non-interactively")
	command.PersistentFlags().BoolVar(&hooks, "hooks", false, "also install Dyad validation hooks for Claude Code/Codex/OpenCode (default off)")
	run := func(mode string) func(*cobra.Command, []string) error {
		return func(cmd *cobra.Command, args []string) error {
			start := "."
			if len(args) > 0 {
				start = args[0]
			}
			if mode == "mcp" {
				return runMCPSetup(cmd, service, out, start, scope, agents, dryRun, asJSON)
			}
			if mode == "hooks" {
				return runHooksSetup(cmd, service, out, start, scope, agents, dryRun, asJSON)
			}
			options := setup.Options{Instructions: mode != "skills", Skills: mode != "instructions", Update: mode == "update", Scope: scope}
			configureMCP := mode == "full" || mode == "update"
			configureHooks := hooks && (mode == "full" || mode == "update")
			interactive := mode == "full" && !yes && !dryRun
			var selectedMCP []string
			var mcpExpected string
			var selectedHookClients []string
			var hooksExpected string
			var err error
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
				scope = chosenScope
				clients, err := service.MCPClients(chosenScope)
				if err != nil {
					return err
				}
				defaults, err := service.DefaultMCPSelection(chosenScope)
				if err != nil {
					return err
				}
				selectedMCP = defaults
				choices := make([]huh.Option[string], 0, len(clients))
				for _, client := range clients {
					label := client.Name
					if !client.Supported {
						label += fmt.Sprintf(" (%s scope unsupported)", chosenScope)
					} else if !client.Detected {
						label += " (not found)"
					}
					option := huh.NewOption(label, client.ID).Selected(client.Supported && client.Detected)
					choices = append(choices, option)
				}
				mcpForm := huh.NewForm(huh.NewGroup(huh.NewMultiSelect[string]().Title("MCP clients to configure").Description("All Classic-supported clients are listed; unsupported scopes are labeled.").Options(choices...).Height(12).Value(&selectedMCP))).WithInput(cmd.InOrStdin()).WithOutput(cmd.ErrOrStderr()).WithAccessible(os.Getenv("ACCESSIBLE") != "")
				if err := mcpForm.RunWithContext(cmd.Context()); err != nil {
					return fmt.Errorf("MCP client selection: %w", err)
				}
				selected := []string{"instructions", "skills"}
				instructionLabel, skillLabel := "Add Dyad guidance to AGENTS.md", "Install Dyad skills under .agents/skills"
				if chosenScope == "user" {
					instructionLabel, skillLabel = "Add Dyad guidance to Codex user AGENTS.md", "Install Dyad skills under ~/.agents/skills"
				}
				form := huh.NewForm(huh.NewGroup(huh.NewMultiSelect[string]().
					Title("Prepare this project for Dyad").
					Description("The Dyad workspace is always initialized. Select agent files to install. Validation hooks are off unless selected.").
					Options(huh.NewOption(instructionLabel, "instructions").Selected(true), huh.NewOption(skillLabel, "skills").Selected(true), huh.NewOption("Install validation hooks for Claude Code/Codex/OpenCode", "hooks").Selected(hooks)).
					Height(9).Value(&selected))).WithInput(cmd.InOrStdin()).WithOutput(cmd.ErrOrStderr()).WithAccessible(os.Getenv("ACCESSIBLE") != "")
				if err := form.RunWithContext(cmd.Context()); err != nil {
					return fmt.Errorf("setup selection: %w", err)
				}
				options.Instructions, options.Skills = false, false
				hooks = false
				for _, item := range selected {
					if item == "instructions" {
						options.Instructions = true
					}
					if item == "skills" {
						options.Skills = true
					}
					if item == "hooks" {
						hooks = true
					}
				}
				configureHooks = hooks
				mcpPreview, err := service.ConfigureMCP(cmd.Context(), start, options.Scope, selectedMCP, "dyad", true, "")
				if err != nil {
					return err
				}
				mcpExpected = mcpPreview.PlanDigest
				if err := writeMCPResult(cmd.ErrOrStderr(), mcpPreview); err != nil {
					return err
				}
				if configureHooks {
					selectedHookClients = hookClientsFrom(selectedMCP)
					hooksPreview, err := service.ConfigureHooks(cmd.Context(), start, options.Scope, selectedHookClients, resolvedDyadBinary(), true, "")
					if err != nil {
						return err
					}
					hooksExpected = hooksPreview.PlanDigest
					if err := writeHookResult(cmd.ErrOrStderr(), hooksPreview); err != nil {
						return err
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
			if configureMCP && !interactive {
				selectedMCP = agents
				if len(selectedMCP) == 0 {
					selectedMCP, err = service.DefaultMCPSelection(scope)
					if err != nil {
						return err
					}
				}
			}
			var mcpPreview setup.MCPResult
			if configureMCP {
				mcpPreview, err = service.ConfigureMCP(cmd.Context(), start, scope, selectedMCP, "dyad", true, mcpExpected)
				if err != nil {
					return err
				}
				mcpExpected = mcpPreview.PlanDigest
			}
			var hooksPreview setup.HookResult
			if configureHooks {
				if !interactive {
					selectedHookClients = hookClientsFrom(selectedMCP)
				}
				hooksPreview, err = service.ConfigureHooks(cmd.Context(), start, scope, selectedHookClients, resolvedDyadBinary(), true, hooksExpected)
				if err != nil {
					return err
				}
				hooksExpected = hooksPreview.PlanDigest
			}
			setupPreview, err := service.Run(cmd.Context(), start, true, options)
			if err != nil {
				return err
			}
			if options.ExpectedPlan == "" {
				options.ExpectedPlan = setupPreview.PlanDigest
			}
			result := setupPreview
			mcpResult := mcpPreview
			hooksResult := hooksPreview
			if !dryRun {
				if configureMCP {
					mcpResult, err = service.ConfigureMCP(cmd.Context(), start, scope, selectedMCP, "dyad", false, mcpExpected)
					if err != nil {
						return err
					}
				}
				if configureHooks {
					hooksResult, err = service.ConfigureHooks(cmd.Context(), start, scope, selectedHookClients, resolvedDyadBinary(), false, hooksExpected)
					if err != nil {
						return err
					}
				}
				result, err = service.Run(cmd.Context(), start, false, options)
				if err != nil {
					if configureMCP && len(mcpResult.Actions) > 0 {
						return fmt.Errorf("MCP entries were applied but workspace setup failed: %w", err)
					}
					if configureHooks && len(hooksResult.Actions) > 0 {
						return fmt.Errorf("hook entries were applied but workspace setup failed: %w", err)
					}
					return err
				}
				if mode == "full" {
					if err := bootstrapSetupCoordinator(cmd, start, gitCLI{}, initAcknowledge, cmd.ErrOrStderr()); err != nil {
						return fmt.Errorf("workspace setup completed but coordinator initialization failed: %w", err)
					}
				}
			}
			if asJSON {
				if !configureMCP && !configureHooks {
					return writeJSON(out, result)
				}
				payload := map[string]any{"root": result.Root, "scope": result.Scope, "dry_run": result.DryRun, "plan_digest": result.PlanDigest, "actions": result.Actions, "conflicts": result.Conflicts}
				if configureMCP {
					payload["mcp"] = mcpResult
				}
				if configureHooks {
					payload["hooks"] = hooksResult
				}
				return writeJSON(out, payload)
			}
			if err := writeSetupResult(out, result); err != nil {
				return err
			}
			if configureMCP {
				if err := writeMCPResult(out, mcpResult); err != nil {
					return err
				}
			}
			if configureHooks {
				return writeHookResult(out, hooksResult)
			}
			return nil
		}
	}
	command.RunE = run("full")
	for _, action := range []struct{ name, short string }{
		{"mcp", "Configure Dyad's MCP server in supported clients"},
		{"hooks", "Install Dyad validation hooks for Claude Code/Codex/OpenCode (opt-in)"},
		{"skills", "Add Dyad skills in the selected scope"},
		{"instructions", "Add Dyad agent instructions in the selected scope"},
		{"update", "Update managed instructions, skills, and MCP entries"},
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

func bootstrapSetupCoordinator(cmd *cobra.Command, start string, git workspace.Git, acknowledge bool, errOut io.Writer) error {
	root, err := gitRoot(cmd.Context(), git, start)
	if err != nil {
		return err
	}
	stateRoot, err := coordination.StateRoot()
	if err != nil {
		return err
	}
	gitDirs, ok := git.(coordination.GitDirectories)
	if !ok {
		return fmt.Errorf("Git adapter does not expose local coordinator identity paths")
	}
	confirm := func() bool {
		return confirmOperator(cmd, acknowledge, errOut, "Confirm that no prior Dyad worker remains in this local repository. Create a new coordination domain?")
	}
	store, _, err := coordsqlite.BootstrapLocal(cmd.Context(), gitDirs, root, stateRoot, confirm)
	if err != nil {
		return err
	}
	return store.Close()
}

func runMCPSetup(cmd *cobra.Command, service *setup.Service, out io.Writer, start, scope string, agents []string, dryRun, asJSON bool) error {
	selected := agents
	if len(selected) == 0 {
		var err error
		selected, err = service.DefaultMCPSelection(scope)
		if err != nil {
			return err
		}
	}
	result, err := service.ConfigureMCP(cmd.Context(), start, scope, selected, "dyad", dryRun, "")
	if err != nil {
		return err
	}
	if asJSON {
		return writeJSON(out, result)
	}
	return writeMCPResult(out, result)
}

// resolvedDyadBinary returns the absolute path of the running dyad binary
// so hook manifests invoke exactly this build, never a PATH-relative name.
func resolvedDyadBinary() string {
	executable, err := os.Executable()
	if err != nil || executable == "" {
		return "dyad"
	}
	absolute, err := filepath.Abs(executable)
	if err != nil {
		return executable
	}
	return absolute
}

// hookClientsFrom intersects a client selection with the phase-1 hook
// clients, in catalog order.
func hookClientsFrom(selected []string) []string {
	chosen := make(map[string]bool, len(selected))
	for _, id := range selected {
		chosen[id] = true
	}
	var clients []string
	for _, id := range []string{"claude", "codex", "opencode"} {
		if chosen[id] {
			clients = append(clients, id)
		}
	}
	return clients
}

func defaultHookClients(service *setup.Service, scope string) ([]string, error) {
	defaults, err := service.DefaultMCPSelection(scope)
	if err != nil {
		return nil, err
	}
	return hookClientsFrom(defaults), nil
}

func runHooksSetup(cmd *cobra.Command, service *setup.Service, out io.Writer, start, scope string, agents []string, dryRun, asJSON bool) error {
	selected := agents
	if len(selected) == 0 {
		var err error
		selected, err = defaultHookClients(service, scope)
		if err != nil {
			return err
		}
	}
	result, err := service.ConfigureHooks(cmd.Context(), start, scope, selected, resolvedDyadBinary(), dryRun, "")
	if err != nil {
		return err
	}
	if asJSON {
		return writeJSON(out, result)
	}
	return writeHookResult(out, result)
}

func writeHookResult(out io.Writer, result setup.HookResult) error {
	label := "Dyad hooks setup"
	if result.DryRun {
		label = "Dyad hooks setup preview"
	}
	if _, err := fmt.Fprintf(out, "%s (scope: %s):\n", label, result.Scope); err != nil {
		return err
	}
	for _, item := range result.Actions {
		if _, err := fmt.Fprintf(out, "  %-13s %-10s %s\n", item.Action, item.Client, item.Path); err != nil {
			return err
		}
	}
	for _, note := range result.Notes {
		if _, err := fmt.Fprintf(out, "  note          %s\n", note); err != nil {
			return err
		}
	}
	return nil
}

func writeMCPResult(out io.Writer, result setup.MCPResult) error {
	label := "Dyad MCP setup"
	if result.DryRun {
		label = "Dyad MCP setup preview"
	}
	if _, err := fmt.Fprintf(out, "%s (scope: %s):\n", label, result.Scope); err != nil {
		return err
	}
	for _, item := range result.Actions {
		if _, err := fmt.Fprintf(out, "  %-13s %-10s %s\n", item.Action, item.Client, item.Path); err != nil {
			return err
		}
	}
	for _, note := range result.Notes {
		if _, err := fmt.Fprintf(out, "  note          %s\n", note); err != nil {
			return err
		}
	}
	return nil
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
	for _, conflict := range result.Conflicts {
		if _, err := fmt.Fprintf(out, "  conflict      %s\n", conflict); err != nil {
			return err
		}
	}
	return nil
}
