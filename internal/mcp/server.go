// Package mcp exposes the new Dyad command services over MCP stdio.
package mcp

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/albetnov/dyad/internal/cli"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
)

type input struct {
	Operation string   `json:"operation" jsonschema:"operation name from the tool description"`
	Arguments []string `json:"arguments,omitempty" jsonschema:"CLI arguments and flags for this operation"`
}

// NewServer creates a workspace-backed server. Each operation uses the same
// command composition and domain services as the CLI, with isolated streams.
func NewServer() *sdk.Server {
	server := sdk.NewServer(&sdk.Implementation{Name: "dyad-workspace", Version: "1"}, &sdk.ServerOptions{
		Instructions: "Dyad workspace documents are authoritative. This server is separate from Classic Dyad MCP and uses canonical UUIDs. Read repository instructions and .dyad/CONTEXT.md; prefer prepare_task and prepare_decision to create new task/decision documents with validated frontmatter, and author document bodies and edits through the filesystem. Where validation hooks are wired (dyad setup --hooks) they validate managed edits automatically; otherwise call validate_workspace after edits and before guarded completion. Use --help on the corresponding dyad command for arguments. Guarded operations require the returned lease; confirmation flags represent explicit operator acknowledgements. Use raise_open_question to file consequential ambiguity quietly during any workflow (routine choices stay in task notes; ask the human directly first when present and the answer is cheap), and describe every filed question in full in your session report — verbatim text, priority, anchor, what it blocks, and options or a recommendation — never only that it was recorded, a count, or its ID. Invite an in-session answer and resolve in the same session when the human decides; if they defer, state explicitly that the question remains open.",
	})
	registerTypedTools(server)
	register(server, "workspace", "Legacy command gateway; prefer typed validate_workspace, resolve_context, and the typed question tools. Other operations: init, search, ready, index status, index rebuild, question raise, question list, question show, question resolve, question check-release, prepare task, prepare decision. Arguments are the corresponding CLI arguments. Init writes unless --dry-run is supplied.", map[string][]string{
		"init": {"init"}, "validate": {"validate"}, "search": {"search"}, "context resolve": {"context", "resolve"}, "ready": {"ready"}, "index status": {"index", "status"}, "index rebuild": {"index", "rebuild"},
		"question raise": {"question", "raise"}, "question list": {"question", "list"}, "question show": {"question", "show"}, "question resolve": {"question", "resolve"}, "question check-release": {"question", "check-release"},
		"prepare task": {"prepare", "task"}, "prepare decision": {"prepare", "decision"},
	})
	register(server, "coordination", "Legacy command gateway; prefer typed claim_task and complete_task. Other operations: coord init, coord status, coord recover, task heartbeat, task accept-revision, task release, task transition, task reopen, task transfer, task recover. Arguments are the corresponding CLI arguments. Init and recovery require explicit confirmation flags when applicable.", map[string][]string{
		"coord init": {"coord", "init"}, "coord status": {"coord", "status"}, "coord recover": {"coord", "recover"}, "task claim": {"task", "claim"}, "task heartbeat": {"task", "heartbeat"}, "task accept-revision": {"task", "accept-revision"}, "task release": {"task", "release"}, "task transition": {"task", "transition"}, "task complete": {"task", "complete"}, "task reopen": {"task", "reopen"}, "task transfer": {"task", "transfer"}, "task recover": {"task", "recover"},
	})
	return server
}

func register(server *sdk.Server, name, description string, operations map[string][]string) {
	sdk.AddTool(server, &sdk.Tool{Name: name, Description: description}, func(ctx context.Context, _ *sdk.CallToolRequest, args input) (*sdk.CallToolResult, any, error) {
		prefix, ok := operations[args.Operation]
		if !ok {
			return &sdk.CallToolResult{IsError: true, Content: []sdk.Content{&sdk.TextContent{Text: "unknown operation"}}}, nil, nil
		}
		var out, errOut bytes.Buffer
		command := cli.NewRootCommand(&out, &errOut)
		// Never let an interactive confirmation consume MCP protocol input.
		command.SetIn(strings.NewReader(""))
		argv := append([]string{}, prefix...)
		argv = append(argv, "--json")
		argv = append(argv, args.Arguments...)
		command.SetArgs(argv)
		err := command.ExecuteContext(ctx)
		message := strings.TrimSpace(out.String())
		if details := strings.TrimSpace(errOut.String()); details != "" {
			message += "\n" + details
		}
		if err != nil && message == "" {
			message = err.Error()
		}
		return &sdk.CallToolResult{IsError: err != nil, Content: []sdk.Content{&sdk.TextContent{Text: strings.TrimSpace(message)}}}, nil, nil
	})
}

// NewCommand serves MCP on standard input and output.
func NewCommand() *cobra.Command {
	return &cobra.Command{Use: "mcp", Short: "Serve the new workspace interface over MCP stdio", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := NewServer().Run(cmd.Context(), &sdk.StdioTransport{}); err != nil {
				return fmt.Errorf("serve MCP: %w", err)
			}
			return nil
		},
	}
}
