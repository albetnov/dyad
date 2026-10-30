package mcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"time"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
)

const serverInstructions = `Dyad is a local project task ledger.
Claim metadata is self-reported and advisory. It never blocks an update.
Use task IDs such as TSK-1. Use create_task, update_task, update_task_status,
and delete_task for one task, or create_tasks, update_tasks, and delete_tasks
for batches with per-item results. Use get_task_execution_bundle for prompt-ready
task context including parent and child tasks.`

// Server is Dyad's MCP adapter.
type Server struct {
	projectID core.ProjectID
	tasks     *task.Service
	sessionID string
	sdk       *mcpgo.Server
}

// New constructs the MCP server and registers its tools.
func New(projectID core.ProjectID, tasks *task.Service, logger *slog.Logger) *Server {
	s := &Server{
		projectID: projectID,
		tasks:     tasks,
		sessionID: newSessionID(),
	}

	s.sdk = mcpgo.NewServer(
		&mcpgo.Implementation{
			Name:    "dyad",
			Version: "0.1.0",
		},
		&mcpgo.ServerOptions{
			Instructions: serverInstructions,
			Logger:       logger,
		},
	)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "create_task",
		Description: "Create an unassigned task in the current Dyad project. Optionally attach it to a parent task.",
	}, s.createTask)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "create_tasks",
		Description: "Create multiple tasks in the current Dyad project. Returns one result per input item and allows partial success.",
	}, s.createTasks)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "list_tasks",
		Description: "List tasks in the current Dyad project. Optionally filter by status.",
	}, s.listTasks)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "get_task_execution_bundle",
		Description: "Return a prompt-ready execution bundle for a task, including metadata, path scopes, acceptance criteria, claim data, parent, and direct children.",
	}, s.getTaskExecutionBundle)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "claim_task",
		Description: "Record self-reported claim metadata for a task. Duplicate claims are allowed and never block updates.",
	}, s.claimTask)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "update_task",
		Description: "Update a task's title, description, or parent. Status and claim metadata are unchanged; use update_task_status for lifecycle transitions.",
	}, s.updateTask)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "update_tasks",
		Description: "Update metadata for multiple tasks. Returns one result per input item and allows partial success.",
	}, s.updateTasks)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "update_task_status",
		Description: "Update a task's status. Claim metadata is not an authorization gate.",
	}, s.updateTaskStatus)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "delete_task",
		Description: "Delete a task that has no child tasks. Reparent or delete children first.",
	}, s.deleteTask)

	mcpgo.AddTool(s.sdk, &mcpgo.Tool{
		Name:        "delete_tasks",
		Description: "Delete multiple leaf tasks in input order. Returns one result per input item and allows partial success.",
	}, s.deleteTasks)

	return s
}

// SDK exposes the underlying MCP server for clients, tests, and transports.
func (s *Server) SDK() *mcpgo.Server {
	return s.sdk
}

// Run serves MCP over the supplied transport.
func (s *Server) Run(ctx context.Context, transport mcpgo.Transport) error {
	return s.sdk.Run(ctx, transport)
}

func (s *Server) sessionIDFor(req *mcpgo.CallToolRequest) string {
	if req != nil && req.Session != nil {
		if id := req.Session.ID(); id != "" {
			return id
		}
	}
	return s.sessionID
}

func newSessionID() string {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err == nil {
		return "sess_" + hex.EncodeToString(bytes[:])
	}
	return fmt.Sprintf("sess_%d", time.Now().UTC().UnixNano())
}
