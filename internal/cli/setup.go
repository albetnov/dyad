package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"charm.land/huh/v2"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/setup"
)

// SetupOptions selects what the setup wizard does without prompting.
type SetupOptions struct {
	// Action selects one additive setup action. Empty runs the full wizard.
	Action string
	// Yes accepts the defaults without prompting.
	Yes bool
	// JSON prints a machine-readable report.
	JSON bool
	// NoMCP skips agent MCP configuration.
	NoMCP bool
	// NoAgentsMD skips the AGENTS.md section.
	NoAgentsMD bool
	// NoSkills skips agent skill installation.
	NoSkills bool
	// Skills limits installation to the named skills. An empty list installs
	// every skill; NoSkills skips the step entirely.
	Skills []string
	// Scope forces an MCP scope instead of asking.
	Scope string
}

// SetupFunc runs the setup wizard.
type SetupFunc func(context.Context, SetupOptions) error

// SetupDeps carries the setup service and streams.
type SetupDeps struct {
	Service *setup.Service
	In      io.Reader
	Out     io.Writer
	Err     io.Writer
}

func newSetupCommand(deps Deps) *cobra.Command {
	var options SetupOptions

	cmd := &cobra.Command{
		Use:   "setup",
		Short: "Register this repository and wire Dyad into agent CLIs",
		Long: "Register this repository and wire Dyad into agent CLIs.\n\n" +
			"The wizard registers the repository, configures each detected agent CLI to " +
			"launch Dyad's MCP server, installs the dyad-planning and dyad-migration skills, and appends a " +
			"Dyad section to AGENTS.md. Use `dyad setup mcp`, `dyad setup skills`, or " +
			"`dyad setup agents-md` to run one step without restarting the wizard. " +
			"Every step is idempotent and existing configuration is merged, never replaced.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if options.Scope != "" {
				if _, err := setup.ParseScope(options.Scope); err != nil {
					return err
				}
			}
			if cmd.Flags().Changed("skills") {
				names, err := setup.ParseSkillNames(options.Skills)
				if err != nil {
					return err
				}
				options.Skills = names
			}
			if deps.Setup == nil {
				return errors.New("setup command is not configured")
			}
			return deps.Setup(cmd.Context(), options)
		},
	}

	cmd.Flags().BoolVarP(&options.Yes, "yes", "y", false, "accept defaults without prompting")
	cmd.Flags().BoolVar(&options.JSON, "json", false, "print machine-readable JSON")
	cmd.Flags().BoolVar(&options.NoMCP, "no-mcp", false, "skip agent MCP configuration")
	cmd.Flags().BoolVar(&options.NoAgentsMD, "no-agents-md", false, "skip AGENTS.md configuration")
	cmd.Flags().BoolVar(&options.NoSkills, "no-skills", false, "skip agent skill installation")
	cmd.Flags().StringSliceVar(&options.Skills, "skills", nil, "skills to install: dyad-planning, dyad-migration (default all)")
	cmd.Flags().StringVar(&options.Scope, "scope", "", "MCP config scope: user or project")
	cmd.MarkFlagsMutuallyExclusive("no-skills", "skills")
	cmd.AddCommand(newSetupActionCommand(deps, "mcp"))
	cmd.AddCommand(newSetupActionCommand(deps, "skills"))
	cmd.AddCommand(newSetupActionCommand(deps, "agents-md"))
	cmd.AddCommand(newSetupActionCommand(deps, "update"))

	return cmd
}

func newSetupActionCommand(deps Deps, action string) *cobra.Command {
	options := SetupOptions{Action: action}
	short := map[string]string{
		"mcp":       "Configure Dyad's MCP server in agent CLIs",
		"skills":    "Install Dyad skills for agent CLIs",
		"agents-md": "Append the Dyad section to AGENTS.md",
		"update":    "Update installed Dyad skills, MCP config, and instructions",
	}[action]

	cmd := &cobra.Command{
		Use:   action,
		Short: short,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if options.Scope != "" {
				if _, err := setup.ParseScope(options.Scope); err != nil {
					return err
				}
			}
			if cmd.Flags().Changed("skills") {
				names, err := setup.ParseSkillNames(options.Skills)
				if err != nil {
					return err
				}
				options.Skills = names
			}
			if deps.Setup == nil {
				return errors.New("setup command is not configured")
			}
			return deps.Setup(cmd.Context(), options)
		},
	}
	cmd.Flags().BoolVarP(&options.Yes, "yes", "y", false, "accept defaults without prompting")
	cmd.Flags().BoolVar(&options.JSON, "json", false, "print machine-readable JSON")
	if action == "mcp" || action == "skills" || action == "update" {
		cmd.Flags().StringVar(&options.Scope, "scope", "", "configuration scope: user or project")
	}
	if action == "skills" {
		cmd.Flags().StringSliceVar(&options.Skills, "skills", nil, "skills to install: dyad-planning, dyad-migration (default all)")
	}
	return cmd
}

// RunSetup runs the wizard. Interactive steps require a terminal; with --yes the
// configured defaults are applied without prompting.
func RunSetup(ctx context.Context, deps SetupDeps, options SetupOptions) error {
	if deps.In == nil {
		deps.In = os.Stdin
	}
	if deps.Out == nil {
		deps.Out = os.Stdout
	}
	if deps.Err == nil {
		deps.Err = os.Stderr
	}
	if deps.Service == nil {
		return fmt.Errorf("%w: setup service is not configured", core.ErrInvalidInput)
	}
	service := deps.Service
	fullWizard := options.Action == ""
	update := options.Action == "update"
	runMCP := fullWizard || update || options.Action == "mcp"
	runSkills := fullWizard || update || options.Action == "skills"
	runAgentsMD := fullWizard || update || options.Action == "agents-md"
	if !fullWizard && !runMCP && !runSkills && !runAgentsMD {
		return fmt.Errorf("%w: unknown setup action %q", core.ErrInvalidInput, options.Action)
	}

	scope := service.Config().MCPScope
	if options.Scope != "" {
		forced, err := setup.ParseScope(options.Scope)
		if err != nil {
			return err
		}
		scope = forced
	}

	interactive := !options.Yes && !update
	if interactive && (!isTerminalStream(deps.In) || !isTerminalStream(deps.Err)) {
		return fmt.Errorf("%w: dyad setup requires a terminal; rerun with --yes", core.ErrInvalidInput)
	}

	// Progress lines and prompts stay off stdout when the report is JSON.
	human := deps.Out
	if options.JSON {
		human = deps.Err
	}

	report := setupOutput{
		Scope:    string(scope),
		Agents:   []setupAgentOutput{},
		Skills:   []setupAgentOutput{},
		AgentsMD: setupInstructionsOutput{},
		Notes:    []string{},
	}

	if fullWizard {
		status, err := service.Status(ctx)
		if err != nil {
			return err
		}
		if status.Registered {
			report.Project = newSetupProjectOutput(status.Project)
			fmt.Fprintf(human, "• project %s already registered\n", status.Project.Name)
		} else {
			accept := true
			if interactive {
				accept, err = confirmForm(ctx, deps, "Register this repository with Dyad?", "Register", "Skip", true)
				if stop, cancelErr := finishOnAbort(deps, err); stop || cancelErr != nil {
					return cancelErr
				}
			}
			if accept {
				record, registerErr := service.Register(ctx)
				if registerErr != nil {
					return registerErr
				}
				report.Project = newSetupProjectOutput(record)
				fmt.Fprintf(human, "✔ project %s registered: %s\n", record.Name, textTarget(record.RootPath))
			} else {
				fmt.Fprintln(human, "• project registration skipped")
			}
		}
	}

	needsAgentScope := runMCP || runSkills
	if needsAgentScope && !options.NoMCP {
		if interactive && options.Scope == "" && !update {
			selected := string(scope)
			choices := []huh.Option[string]{
				huh.NewOption("User (all projects)", string(setup.ScopeUser)),
				huh.NewOption("Project (this repository only)", string(setup.ScopeProject)),
			}
			title := "Write MCP configuration for:"
			if options.Action == "skills" {
				title = "Install agent skills for:"
			}
			if err := selectForm(ctx, deps, title, choices, &selected); err != nil {
				if stop, cancelErr := finishOnAbort(deps, err); stop || cancelErr != nil {
					return cancelErr
				}
			}
			parsed, parseErr := setup.ParseScope(selected)
			if parseErr != nil {
				return parseErr
			}
			scope = parsed
		}
		fmt.Fprintf(human, "scope: %s\n", scope)
		report.Scope = string(scope)
	} else if needsAgentScope {
		report.Scope = string(scope)
	}

	var ids []setup.AgentID
	var results []setup.Result
	if needsAgentScope && !options.NoMCP {
		candidates := service.Candidates(scope)
		offered := supportedCandidates(candidates)
		ids = service.DefaultSelection(scope)

		if interactive && len(offered) > 0 && !update {
			title := "Agents to configure"
			if options.Action == "skills" {
				title = "Agents to install skills for"
			}
			var chosen []string
			if err := multiSelectForm(ctx, deps, title, agentDescription, agentOptions(offered), &chosen); err != nil {
				if stop, cancelErr := finishOnAbort(deps, err); stop || cancelErr != nil {
					return cancelErr
				}
			}
			ids = agentIDs(chosen)
		}

		if len(offered) == 0 {
			report.Notes = append(report.Notes, "no supported agent CLIs detected")
		} else if len(ids) == 0 {
			if options.Action == "skills" {
				report.Notes = append(report.Notes, "no agents selected for Dyad skills")
			} else {
				report.Notes = append(report.Notes, "no agents selected for MCP configuration")
			}
		}
		if runMCP {
			if names := unsupportedNames(candidates); len(names) > 0 {
				report.Notes = append(report.Notes, fmt.Sprintf("project scope: %s only support user-level MCP configuration", strings.Join(names, ", ")))
			}
			if len(ids) > 0 {
				if update {
					results = service.UpdateMCP(ctx, scope, ids)
				} else {
					results = service.ConfigureMCP(ctx, scope, ids)
				}
			}
			for _, result := range results {
				fmt.Fprintln(human, resultLine(result))
			}
		}
	} else if options.NoMCP && fullWizard {
		report.Notes = append(report.Notes, "agent MCP configuration disabled")
	}

	var skillResults []setup.Result
	switch {
	case !runSkills:
		// This focused invocation intentionally leaves skills untouched.
	case options.NoSkills || (!service.Config().Skills && !update):
		report.Notes = append(report.Notes, "agent skill installation disabled")
	case options.NoMCP && fullWizard:
		report.Notes = append(report.Notes, "agent skill installation skipped with --no-mcp")
	case len(ids) == 0:
		report.Notes = append(report.Notes, "no agents selected for Dyad skills")
	default:
		selected := options.Skills
		if len(selected) == 0 {
			selected = setup.SkillNames()
			if interactive {
				if err := multiSelectForm(ctx, deps, "Skills to install", "", skillOptions(), &selected); err != nil {
					if stop, cancelErr := finishOnAbort(deps, err); stop || cancelErr != nil {
						return cancelErr
					}
				}
			}
		}
		if len(selected) == 0 {
			report.Notes = append(report.Notes, "no agent skills selected")
			break
		}
		skillResults = service.ConfigureSkills(ctx, scope, ids, selected)
	}
	for _, result := range skillResults {
		fmt.Fprintln(human, resultLine(result))
	}

	instructions := setup.Result{Kind: setup.KindInstructions, Name: "AGENTS.md"}
	if runAgentsMD {
		instructionsStatus, err := service.InstructionsStatus(ctx)
		if err != nil {
			return err
		}
		instructions.Target = instructionsStatus.Path
		switch {
		case options.NoAgentsMD || !service.Config().AgentsMD:
			instructions.Action = setup.ActionSkipped
			instructions.Note = "disabled"
		case instructionsStatus.Present && update:
			instructions, err = service.UpdateInstructions(ctx)
			if err != nil {
				return err
			}
		case instructionsStatus.Present:
			instructions.Action = setup.ActionAlready
		case update:
			instructions.Action = setup.ActionSkipped
			instructions.Note = "no managed Dyad section found"
		default:
			appendSection := true
			if interactive {
				appendSection, err = confirmForm(ctx, deps, "Append a Dyad section to AGENTS.md?", "Append", "Skip", true)
				if stop, cancelErr := finishOnAbort(deps, err); stop || cancelErr != nil {
					return cancelErr
				}
			}
			if appendSection {
				instructions, err = service.AddInstructions(ctx)
				if err != nil {
					return err
				}
			} else {
				instructions.Action = setup.ActionSkipped
				instructions.Note = "skipped"
			}
		}
		fmt.Fprintln(human, resultLine(instructions))
	}

	for _, result := range results {
		report.Agents = append(report.Agents, setupAgentOutput{
			ID:     string(result.Agent),
			Name:   result.Name,
			Action: string(result.Action),
			Target: result.Target,
			Note:   result.Note,
			Error:  errText(result.Err),
		})
	}
	for _, result := range skillResults {
		report.Skills = append(report.Skills, setupAgentOutput{
			ID:     string(result.Agent),
			Name:   result.Name,
			Action: string(result.Action),
			Target: result.Target,
			Note:   result.Note,
			Error:  errText(result.Err),
		})
	}
	if runAgentsMD {
		report.AgentsMD = setupInstructionsOutput{
			Action: string(instructions.Action),
			Path:   instructions.Target,
			Error:  errText(instructions.Err),
		}
	}

	for _, note := range report.Notes {
		fmt.Fprintf(human, "• %s\n", note)
	}

	if options.JSON {
		return writeJSON(deps.Out, report)
	}

	failures := make([]error, 0, len(results)+len(skillResults)+1)
	for _, result := range results {
		if result.Err != nil {
			failures = append(failures, result.Err)
		}
	}
	for _, result := range skillResults {
		if result.Err != nil {
			failures = append(failures, result.Err)
		}
	}
	if runAgentsMD && instructions.Err != nil {
		failures = append(failures, instructions.Err)
	}
	if len(failures) == 0 {
		fmt.Fprintln(human, "Setup complete.")
	}
	return errors.Join(failures...)
}

// finishOnAbort reports a user abort after printing the cancellation notice.
func finishOnAbort(deps SetupDeps, err error) (bool, error) {
	if errors.Is(err, huh.ErrUserAborted) {
		fmt.Fprintln(deps.Err, "Setup cancelled.")
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return false, nil
}

// isTerminalStream reports whether a stream is an interactive terminal.
func isTerminalStream(stream any) bool {
	file, ok := stream.(*os.File)
	if !ok {
		return false
	}
	fd := file.Fd()
	return isatty.IsTerminal(fd) || isatty.IsCygwinTerminal(fd)
}

// newForm builds a single-step form wired to the wizard streams.
func newForm(deps SetupDeps, fields ...huh.Field) *huh.Form {
	return huh.NewForm(huh.NewGroup(fields...)).
		WithInput(deps.In).
		WithOutput(deps.Err).
		WithShowHelp(true).
		WithAccessible(os.Getenv("ACCESSIBLE") != "")
}

func confirmForm(ctx context.Context, deps SetupDeps, title, affirmative, negative string, defaultValue bool) (bool, error) {
	value := defaultValue
	field := huh.NewConfirm().
		Title(title).
		Affirmative(affirmative).
		Negative(negative).
		Value(&value)
	if err := newForm(deps, field).RunWithContext(ctx); err != nil {
		return false, err
	}
	return value, nil
}

func selectForm(ctx context.Context, deps SetupDeps, title string, options []huh.Option[string], value *string) error {
	field := huh.NewSelect[string]().
		Title(title).
		Options(options...).
		Value(value)
	return newForm(deps, field).RunWithContext(ctx)
}

func multiSelectForm(ctx context.Context, deps SetupDeps, title, description string, options []huh.Option[string], values *[]string) error {
	// huh subtracts the header height from the field height, so without an
	// explicit height the list collapses and hides every option. A description
	// wraps to a second row on narrow terminals, which costs one more row.
	height := len(options) + 2
	if description != "" {
		height++
	}
	field := huh.NewMultiSelect[string]().
		Title(title).
		Description(description).
		Options(options...).
		Height(height).
		Value(values)
	return newForm(deps, field).RunWithContext(ctx)
}

// agentDescription states what the agent multi-select decides and how the
// detection labels read, because a (not found) row is still selectable.
const agentDescription = "Detected agents are preselected; a CLI marked (not found) is configured anyway."

// skillOptions renders the skill choices with every skill selected by default.
func skillOptions() []huh.Option[string] {
	skills := setup.Skills()
	options := make([]huh.Option[string], 0, len(skills))
	for _, skill := range skills {
		options = append(options, huh.NewOption(skill.Name+" — "+skill.Summary, skill.Name).Selected(true))
	}
	return options
}

// agentOptions renders the multi-select choices and their defaults.
func agentOptions(candidates []setup.Candidate) []huh.Option[string] {
	options := make([]huh.Option[string], 0, len(candidates))
	for _, candidate := range candidates {
		label := candidate.Name
		if candidate.Detected {
			label += " (installed)"
		} else {
			label += " (not found)"
		}
		options = append(options, huh.NewOption(label, string(candidate.ID)).Selected(candidate.Selected))
	}
	return options
}

// supportedCandidates keeps every agent the scope can configure.
func supportedCandidates(candidates []setup.Candidate) []setup.Candidate {
	offered := make([]setup.Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.Supported {
			offered = append(offered, candidate)
		}
	}
	return offered
}

// unsupportedNames lists detected agents the project scope cannot configure.
func unsupportedNames(candidates []setup.Candidate) []string {
	names := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		if !candidate.Supported && candidate.Detected {
			names = append(names, candidate.Name)
		}
	}
	return names
}

// agentIDs converts selected values back into identifiers.
func agentIDs(values []string) []setup.AgentID {
	ids := make([]setup.AgentID, 0, len(values))
	for _, value := range values {
		ids = append(ids, setup.AgentID(value))
	}
	return ids
}

// resultLine renders one setup result for the terminal.
func resultLine(result setup.Result) string {
	instructions := result.Kind == setup.KindInstructions

	var symbol, verb string
	switch result.Action {
	case setup.ActionConfigured:
		symbol, verb = "✔", "configured"
		if instructions {
			verb = "updated"
		}
	case setup.ActionAlready:
		symbol, verb = "•", "already configured"
		if instructions {
			verb = "already has a Dyad section"
		}
	case setup.ActionSkipped:
		symbol, verb = "•", "skipped"
	case setup.ActionFailed:
		symbol, verb = "✘", "failed"
	default:
		symbol, verb = "•", string(result.Action)
	}

	detail := textTarget(result.Target)
	switch result.Action {
	case setup.ActionSkipped:
		if result.Note != "" {
			detail = result.Note
		}
	case setup.ActionFailed:
		if result.Err != nil {
			detail = result.Err.Error()
		}
	}

	line := fmt.Sprintf("%s %s %s", symbol, result.Name, verb)
	if detail != "" {
		line += ": " + detail
	}
	if result.Note != "" && result.Action != setup.ActionSkipped {
		line += " (" + result.Note + ")"
	}
	return line
}

// textTarget shortens a home-relative path for terminal output.
func textTarget(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	prefix := home + string(filepath.Separator)
	if !strings.HasPrefix(path, prefix) {
		return path
	}
	return "~/" + filepath.ToSlash(strings.TrimPrefix(path, prefix))
}

// errText renders an error for the report.
func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

type setupOutput struct {
	Project  *setupProjectOutput     `json:"project"`
	Scope    string                  `json:"scope"`
	Agents   []setupAgentOutput      `json:"agents"`
	Skills   []setupAgentOutput      `json:"skills"`
	AgentsMD setupInstructionsOutput `json:"agents_md"`
	Notes    []string                `json:"notes"`
}

type setupProjectOutput struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	RootPath string `json:"root_path"`
}

type setupAgentOutput struct {
	ID     string `json:"id,omitempty"`
	Name   string `json:"name"`
	Action string `json:"action"`
	Target string `json:"target"`
	Note   string `json:"note,omitempty"`
	Error  string `json:"error,omitempty"`
}

type setupInstructionsOutput struct {
	Action string `json:"action"`
	Path   string `json:"path"`
	Error  string `json:"error,omitempty"`
}

func newSetupProjectOutput(record project.Project) *setupProjectOutput {
	return &setupProjectOutput{
		ID:       record.ID.String(),
		Name:     record.Name,
		RootPath: record.RootPath,
	}
}
