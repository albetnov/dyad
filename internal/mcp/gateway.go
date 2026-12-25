package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/albetnov/dyad/internal/cli"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// input is the legacy gateway argument shape: a named CLI operation plus its
// raw arguments. Typed tools remain the preferred surface; the gateways keep
// every remaining CLI operation reachable with a structured result.
type input struct {
	Operation string   `json:"operation" jsonschema:"operation name from the tool description"`
	Arguments []string `json:"arguments,omitempty" jsonschema:"CLI arguments and flags for this operation"`
}

// gatewayResult is the structured envelope every gateway operation returns,
// so legacy operations are as machine-readable as the typed tools. Output
// carries the operation's decoded JSON result; the field is schema-free
// (any) because each operation's shape differs, and the CLI output is
// validated as JSON before decoding.
type gatewayResult struct {
	Operation string `json:"operation"`
	Output    any    `json:"output,omitempty"`
	Text      string `json:"text,omitempty"`
	Error     string `json:"error,omitempty"`
}

func registerGatewayTools(server *sdk.Server) {
	registerGateway(server, "workspace", "Legacy command gateway with structured results; prefer the typed tools (validate_workspace, resolve_context, search_tasks, list_ready_tasks, index_status, prepare_task, prepare_decision, and the typed question tools). Operations: init, search, ready, index status, index rebuild, question raise, question list, question show, question resolve, question check-release, prepare task, prepare decision. Arguments are the corresponding CLI arguments. Init writes unless --dry-run is supplied.", map[string][]string{
		"init": {"init"}, "validate": {"validate"}, "search": {"search"}, "context resolve": {"context", "resolve"}, "ready": {"ready"}, "index status": {"index", "status"}, "index rebuild": {"index", "rebuild"},
		"question raise": {"question", "raise"}, "question list": {"question", "list"}, "question show": {"question", "show"}, "question resolve": {"question", "resolve"}, "question check-release": {"question", "check-release"},
		"prepare task": {"prepare", "task"}, "prepare decision": {"prepare", "decision"},
	})
	registerGateway(server, "coordination", "Legacy command gateway with structured results; prefer the typed tools (claim_task, complete_task, heartbeat_task, release_task, transition_task). Operations: coord init, coord status, coord recover, task claim, task heartbeat, task accept-revision, task release, task transition, task complete, task reopen, task transfer, task recover. Arguments are the corresponding CLI arguments. Init and recovery require explicit confirmation flags when applicable.", map[string][]string{
		"coord init": {"coord", "init"}, "coord status": {"coord", "status"}, "coord recover": {"coord", "recover"}, "task claim": {"task", "claim"}, "task heartbeat": {"task", "heartbeat"}, "task accept-revision": {"task", "accept-revision"}, "task release": {"task", "release"}, "task transition": {"task", "transition"}, "task complete": {"task", "complete"}, "task reopen": {"task", "reopen"}, "task transfer": {"task", "transfer"}, "task recover": {"task", "recover"},
	})
}

func registerGateway(server *sdk.Server, name, description string, operations map[string][]string) {
	sdk.AddTool(server, &sdk.Tool{Name: name, Description: description}, func(ctx context.Context, _ *sdk.CallToolRequest, args input) (*sdk.CallToolResult, gatewayResult, error) {
		prefix, ok := operations[args.Operation]
		if !ok {
			return &sdk.CallToolResult{IsError: true}, gatewayResult{Operation: args.Operation, Error: "unknown operation"}, nil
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
			if message != "" {
				message += "\n"
			}
			message += details
		}
		result := gatewayResult{Operation: args.Operation}
		if message != "" && json.Valid([]byte(message)) {
			var decoded any
			if jsonErr := json.Unmarshal([]byte(message), &decoded); jsonErr == nil {
				result.Output = decoded
			} else {
				result.Text = message
			}
		} else {
			result.Text = message
		}
		if err != nil {
			result.Error = fmt.Sprintf("%v", err)
			return &sdk.CallToolResult{IsError: true}, result, nil
		}
		return nil, result, nil
	})
}
