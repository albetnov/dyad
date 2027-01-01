// Package mcp exposes the new Dyad command services over MCP stdio.
package mcp

import (
	"fmt"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
)

const serverInstructions = "Dyad workspace documents are authoritative. This server is separate from Classic Dyad MCP and uses canonical UUIDs. When this server is connected, use its typed tools for every Dyad operation instead of running the dyad CLI through bash — prepare_task and prepare_decision create new task/decision documents with validated frontmatter, validate_workspace checks the workspace (and reports index freshness), resolve_context, search_tasks, and list_ready_tasks find work, and claim_task, heartbeat_task, transition_task, verify_task_criterion, update_task_scopes, accept_revision_task, release_task, cancel_task, complete_task, reopen_task, accept_decision, reject_decision, supersede_decision, and cut_release run the lifecycle. Author document bodies, titles, and progress edits through the filesystem. Lifecycle and scope metadata is tool-owned: never hand-edit status, updated_at, event timestamps, criterion satisfied flags, supersession/resolution links, release cut metadata, or path_scopes after claim. Include every planned edit path in prepare_task's path_scopes (prefer directory/glob scopes, including planned tests); if scope changes mid-task use update_task_scopes instead of editing frontmatter. Where validation hooks are wired (dyad setup --hooks) they validate managed edits automatically; otherwise call validate_workspace after edits and before guarded completion. Guarded operations require the returned lease (or resolve this worktree's stored lease); confirmation flags represent explicit operator acknowledgements. Use raise_open_question to file consequential ambiguity quietly during any workflow (routine choices stay in task notes; ask the human directly first when present and the answer is cheap), and describe every filed question in full in your session report — verbatim text, priority, anchor, what it blocks, and options or a recommendation — never only that it was recorded, a count, or its ID. Invite an in-session answer and resolve in the same session when the human decides; if they defer, state explicitly that the question remains open."

// NewServer creates a workspace-backed server. Each operation uses the same
// command composition and domain services as the CLI, with isolated streams.
func NewServer() *sdk.Server {
	// The store must exist before construction: the SDK advertises
	// subscriptions only when handlers are passed in ServerOptions.
	store := newResourceStore(nil)
	server := sdk.NewServer(&sdk.Implementation{Name: "dyad-workspace", Version: "1"}, &sdk.ServerOptions{
		Instructions:       serverInstructions,
		SubscribeHandler:   subscribeHandler(store),
		UnsubscribeHandler: unsubscribeHandler(store),
	})
	store.bindServer(server)
	registerTypedTools(server)
	registerGatewayTools(server)
	registerPrompts(server)
	registerResources(server, store)
	return server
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
