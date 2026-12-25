package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/albetnov/dyad/skills"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Prompt names mirror the $dyad semantic commands clients can invoke.
const (
	promptPlan    = "dyad plan"
	promptExecute = "dyad execute"
	promptDecide  = "dyad decide"
)

type promptSpec struct {
	name        string
	description string
	playbook    string
	arguments   []*sdk.PromptArgument
}

func promptSpecs() []promptSpec {
	return []promptSpec{
		{
			name:        promptPlan,
			description: "Turn requirements into actionable Dyad tasks, decisions, and questions.",
			playbook:    "dyad/references/plan.md",
			arguments: []*sdk.PromptArgument{
				{Name: "requirements", Description: "Requirements, or an existing Markdown plan to convert", Required: true},
			},
		},
		{
			name:        promptExecute,
			description: "Implement a change under a claimed Dyad task: find-or-create, claim, edit, verify, validate, complete.",
			playbook:    "dyad/references/execute.md",
			arguments: []*sdk.PromptArgument{
				{Name: "change", Description: "The code or doc change to implement", Required: true},
				{Name: "task_id", Description: "Existing covering task (UUIDv7 or .dyad/tasks/<slug>.md path); omit to find-or-create"},
			},
		},
		{
			name:        promptDecide,
			description: "Evaluate or record a consequential engineering decision.",
			playbook:    "dyad/references/decide.md",
			arguments: []*sdk.PromptArgument{
				{Name: "question", Description: "The decision question to evaluate", Required: true},
			},
		},
	}
}

func registerPrompts(server *sdk.Server) {
	for _, spec := range promptSpecs() {
		spec := spec
		server.AddPrompt(&sdk.Prompt{
			Name:        spec.name,
			Description: spec.description,
			Arguments:   spec.arguments,
		}, func(_ context.Context, req *sdk.GetPromptRequest) (*sdk.GetPromptResult, error) {
			return getWorkflowPrompt(spec, req)
		})
	}
}

func getWorkflowPrompt(spec promptSpec, req *sdk.GetPromptRequest) (*sdk.GetPromptResult, error) {
	args := req.Params.Arguments
	for _, argument := range spec.arguments {
		if argument.Required && strings.TrimSpace(args[argument.Name]) == "" {
			return nil, fmt.Errorf("prompt %q requires argument %q", spec.name, argument.Name)
		}
	}
	raw, err := skills.Files.ReadFile(spec.playbook)
	if err != nil {
		return nil, fmt.Errorf("read playbook %s: %w", spec.playbook, err)
	}
	var b strings.Builder
	b.WriteString("Follow this Dyad workflow playbook for this request. It is the canonical text shipped with the dyad skill; where it names CLI commands, the typed MCP tools on this server are the preferred equivalents when connected.\n\n")
	b.Write(raw)
	b.WriteString("\n\n## Request\n")
	switch spec.name {
	case promptPlan:
		fmt.Fprintf(&b, "Turn these requirements into Dyad specifications: %s\n", args["requirements"])
	case promptExecute:
		fmt.Fprintf(&b, "Implement this change under its Dyad task: %s\n", args["change"])
		if taskID := strings.TrimSpace(args["task_id"]); taskID != "" {
			// Accept a UUIDv7 or a .dyad/tasks/<slug>.md path; validate the
			// form here (resolution to UUID happens in the typed tools).
			if err := checkID(taskID, "task_id"); err != nil {
				candidate := strings.TrimPrefix(taskID, "@")
				if !strings.HasSuffix(candidate, ".md") {
					return nil, err
				}
			}
			fmt.Fprintf(&b, "Covering task: %s\n", taskID)
		} else {
			b.WriteString("No covering task named: find-or-create and claim one before editing.\n")
		}
	case promptDecide:
		fmt.Fprintf(&b, "Evaluate or record this decision: %s\n", args["question"])
	}
	return &sdk.GetPromptResult{
		Description: spec.description,
		Messages: []*sdk.PromptMessage{{
			Role:    "user",
			Content: &sdk.TextContent{Text: b.String()},
		}},
	}, nil
}
