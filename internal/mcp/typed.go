package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/albetnov/dyad/internal/cli"
	"github.com/albetnov/dyad/internal/contextresolve"
	"github.com/albetnov/dyad/internal/coordination"
	"github.com/albetnov/dyad/internal/workspace"
	"github.com/google/uuid"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type workspaceInput struct {
	Path string `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
}

type contextInput struct {
	Path        string   `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
	TaskID      string   `json:"task_id,omitempty" jsonschema:"canonical task UUID; omit to resolve paths without an assignment"`
	TargetPaths []string `json:"target_paths,omitempty" jsonschema:"workspace-relative paths to include in the reading plan"`
	Limit       int      `json:"limit,omitempty" jsonschema:"maximum references; defaults to 80 and is capped at 500"`
}

type claimInput struct {
	Path      string `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
	TaskID    string `json:"task_id" jsonschema:"canonical task UUID"`
	SessionID string `json:"session_id,omitempty" jsonschema:"local session identifier; generated if omitted"`
}

type completeInput struct {
	Path    string `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
	TaskID  string `json:"task_id" jsonschema:"canonical task UUID"`
	LeaseID string `json:"lease_id" jsonschema:"current lease token returned by claim_task"`
}

type completion struct {
	TaskID string `json:"task_id"`
	Status string `json:"status"`
	Digest string `json:"digest"`
	Done   bool   `json:"done"`
}

func registerTypedTools(server *sdk.Server) {
	sdk.AddTool(server, &sdk.Tool{Name: "validate_workspace", Description: "Validate the current workspace documents and relationships; invalid workspaces return diagnostics as a tool error."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in workspaceInput) (*sdk.CallToolResult, workspace.Report, error) {
			args := []string{"validate", "--json"}
			if in.Path != "" {
				args = append(args, "--", in.Path)
			}
			return runTyped[workspace.Report](ctx, args)
		})
	sdk.AddTool(server, &sdk.Tool{Name: "resolve_context", Description: "Return a bounded reading plan for a task and/or paths; read the referenced files with filesystem tools."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in contextInput) (*sdk.CallToolResult, contextresolve.Plan, error) {
			args := []string{"context", "resolve", "--json"}
			if in.Path != "" {
				args = append(args, "--path="+in.Path)
			}
			for _, path := range in.TargetPaths {
				args = append(args, "--for-path="+path)
			}
			if in.Limit < 0 {
				return nil, contextresolve.Plan{}, fmt.Errorf("limit must not be negative")
			}
			if in.Limit > 0 {
				args = append(args, "--limit="+strconv.Itoa(in.Limit))
			}
			if in.TaskID != "" {
				if err := checkID(in.TaskID, "task_id"); err != nil {
					return nil, contextresolve.Plan{}, err
				}
				args = append(args, "--", in.TaskID)
			}
			return runTyped[contextresolve.Plan](ctx, args)
		})
	sdk.AddTool(server, &sdk.Tool{Name: "claim_task", Description: "Claim a ready task in this local coordination domain and return its lease token. Coordinator must already be initialized."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in claimInput) (*sdk.CallToolResult, coordination.Lease, error) {
			if err := checkID(in.TaskID, "task_id"); err != nil {
				return nil, coordination.Lease{}, err
			}
			args := []string{"task", "claim", "--json"}
			if in.Path != "" {
				args = append(args, "--path="+in.Path)
			}
			if in.SessionID != "" {
				args = append(args, "--session="+in.SessionID)
			}
			args = append(args, "--", in.TaskID)
			return runTyped[coordination.Lease](ctx, args)
		})
	sdk.AddTool(server, &sdk.Tool{Name: "complete_task", Description: "Complete a claimed task after workspace validation, revision, dependency and acceptance-criteria checks. A current lease token is required."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in completeInput) (*sdk.CallToolResult, completion, error) {
			if err := checkID(in.TaskID, "task_id"); err != nil {
				return nil, completion{}, err
			}
			if strings.TrimSpace(in.LeaseID) == "" {
				return nil, completion{}, fmt.Errorf("lease_id is required")
			}
			args := []string{"task", "complete", "--json", "--lease=" + in.LeaseID}
			if in.Path != "" {
				args = append(args, "--path="+in.Path)
			}
			args = append(args, "--", in.TaskID)
			return runTyped[completion](ctx, args)
		})
}

func checkID(value, field string) error {
	id, err := uuid.Parse(value)
	if err != nil || id.String() != value || id.Version() != 7 {
		return fmt.Errorf("%s must be a canonical UUIDv7", field)
	}
	return nil
}

// runTyped uses the CLI composition so MCP and CLI share all service and
// coordination behavior. Argument values are never interpreted by a shell.
func runTyped[T any](ctx context.Context, args []string) (*sdk.CallToolResult, T, error) {
	var value T
	var out, errOut bytes.Buffer
	command := cli.NewRootCommand(&out, &errOut)
	command.SetIn(strings.NewReader(""))
	command.SetArgs(args)
	if err := command.ExecuteContext(ctx); err != nil {
		message := strings.TrimSpace(out.String())
		if message == "" {
			message = strings.TrimSpace(errOut.String())
		}
		if message == "" {
			message = err.Error()
		}
		return nil, value, fmt.Errorf("%s", message)
	}
	if err := json.Unmarshal(out.Bytes(), &value); err != nil {
		return nil, value, fmt.Errorf("decode operation result: %w", err)
	}
	return nil, value, nil
}
