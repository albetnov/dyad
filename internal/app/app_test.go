package app

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/albetnov/dyad/internal/project"
)

type taskJSON struct {
	ID               string `json:"id"`
	ProjectID        string `json:"project_id"`
	ParentID         string `json:"parent_id"`
	Title            string `json:"title"`
	Description      string `json:"description"`
	Status           string `json:"status"`
	ClaimedBy        string `json:"claimed_by"`
	ClaimedByHarness string `json:"claimed_by_harness"`
	ClaimedByModel   string `json:"claimed_by_model"`
	ClaimedBySession string `json:"claimed_by_session"`
	ClaimedAt        string `json:"claimed_at"`
	LastSummary      string `json:"last_summary"`
}

func TestRunRegisterEndToEnd(t *testing.T) {
	configRoot := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configRoot)

	repoRoot := t.TempDir()
	if err := os.Mkdir(filepath.Join(repoRoot, ".git"), 0o755); err != nil {
		t.Fatalf("create .git directory: %v", err)
	}
	t.Chdir(repoRoot)

	var out, errOut bytes.Buffer
	application, err := New(&out, &errOut)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if err := application.Run(context.Background(), []string{"register"}); err != nil {
		t.Fatalf("Run() error = %v, stderr = %q", err, errOut.String())
	}

	normalized, err := project.NormalizePath(repoRoot)
	if err != nil {
		t.Fatalf("NormalizePath() error = %v", err)
	}
	if !strings.Contains(out.String(), normalized) {
		t.Fatalf("stdout = %q, want root path %q", out.String(), normalized)
	}

	dbPath := filepath.Join(configRoot, "dyad", "dyad.db")
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("database file not created: %v", err)
	}

	out.Reset()
	if err := application.Run(context.Background(), []string{"register", "--json"}); err != nil {
		t.Fatalf("second Run() error = %v", err)
	}
	if !strings.Contains(out.String(), `"id":"PROJ-1"`) {
		t.Fatalf("second stdout = %q, want PROJ-1", out.String())
	}
}

func TestRunTaskLifecycleEndToEnd(t *testing.T) {
	configRoot := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configRoot)

	repoRoot := t.TempDir()
	if err := os.Mkdir(filepath.Join(repoRoot, ".git"), 0o755); err != nil {
		t.Fatalf("create .git directory: %v", err)
	}
	t.Chdir(repoRoot)

	var out, errOut bytes.Buffer
	application, err := New(&out, &errOut)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	run := func(args ...string) string {
		t.Helper()
		out.Reset()
		errOut.Reset()
		if err := application.Run(context.Background(), args); err != nil {
			t.Fatalf("Run(%v) error = %v, stderr = %q", args, err, errOut.String())
		}
		return out.String()
	}

	run("register")

	addOut := run("task", "add", "Implement ledger", "--description", "Details", "--json")
	var created taskJSON
	if err := json.Unmarshal([]byte(addOut), &created); err != nil {
		t.Fatalf("decode add output %q: %v", addOut, err)
	}
	if created.ID != "TSK-1" || created.Status != "unassigned" || created.Title != "Implement ledger" {
		t.Fatalf("created task = %+v", created)
	}

	listOut := run("task", "list", "--json")
	var listed []taskJSON
	if err := json.Unmarshal([]byte(listOut), &listed); err != nil {
		t.Fatalf("decode list output %q: %v", listOut, err)
	}
	if len(listed) != 1 || listed[0].ID != created.ID {
		t.Fatalf("listed tasks = %+v", listed)
	}

	claimOut := run("task", "claim", created.ID, "--agent", "agent-a", "--harness", "OpenCode", "--model", "deepseek-v4.1-flash", "--session", "sess-1", "--json")
	var claimed taskJSON
	if err := json.Unmarshal([]byte(claimOut), &claimed); err != nil {
		t.Fatalf("decode claim output %q: %v", claimOut, err)
	}
	if claimed.Status != "in_progress" || claimed.ClaimedBy != "agent-a" {
		t.Fatalf("claimed task = %+v", claimed)
	}
	if claimed.ClaimedByHarness != "OpenCode" || claimed.ClaimedByModel != "deepseek-v4.1-flash" || claimed.ClaimedBySession != "sess-1" || claimed.ClaimedAt == "" {
		t.Fatalf("claim metadata = %+v", claimed)
	}

	updateOut := run("task", "update", created.ID, "--status", "awaiting_review", "--summary", "ready", "--json")
	var updated taskJSON
	if err := json.Unmarshal([]byte(updateOut), &updated); err != nil {
		t.Fatalf("decode update output %q: %v", updateOut, err)
	}
	if updated.Status != "awaiting_review" || updated.LastSummary != "ready" {
		t.Fatalf("updated task = %+v", updated)
	}

	filteredOut := run("task", "list", "--status", "awaiting_review", "--json")
	var filtered []taskJSON
	if err := json.Unmarshal([]byte(filteredOut), &filtered); err != nil {
		t.Fatalf("decode filtered list %q: %v", filteredOut, err)
	}
	if len(filtered) != 1 || filtered[0].ID != created.ID {
		t.Fatalf("filtered tasks = %+v", filtered)
	}

	editOut := run("task", "edit", created.ID, "--title", "Renamed ledger", "--description", "Updated details", "--json")
	var editedInfo taskJSON
	if err := json.Unmarshal([]byte(editOut), &editedInfo); err != nil {
		t.Fatalf("decode edit output %q: %v", editOut, err)
	}
	if editedInfo.Title != "Renamed ledger" || editedInfo.Description != "Updated details" {
		t.Fatalf("edited task = %+v", editedInfo)
	}
	if editedInfo.Status != "awaiting_review" || editedInfo.LastSummary != "ready" {
		t.Fatalf("edit changed lifecycle data = %+v", editedInfo)
	}

	deleteOut := run("task", "delete", created.ID, "--json")
	var deleted struct {
		ID      string `json:"id"`
		Deleted bool   `json:"deleted"`
	}
	if err := json.Unmarshal([]byte(deleteOut), &deleted); err != nil {
		t.Fatalf("decode delete output %q: %v", deleteOut, err)
	}
	if deleted.ID != created.ID || !deleted.Deleted {
		t.Fatalf("deleted task = %+v", deleted)
	}

	listOut = run("task", "list", "--json")
	listed = nil
	if err := json.Unmarshal([]byte(listOut), &listed); err != nil {
		t.Fatalf("decode final list output %q: %v", listOut, err)
	}
	if len(listed) != 0 {
		t.Fatalf("tasks after delete = %+v, want empty", listed)
	}
}

func TestRunBulkTaskCommands(t *testing.T) {
	configRoot := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configRoot)

	repoRoot := t.TempDir()
	if err := os.Mkdir(filepath.Join(repoRoot, ".git"), 0o755); err != nil {
		t.Fatalf("create .git directory: %v", err)
	}
	t.Chdir(repoRoot)

	var out, errOut bytes.Buffer
	application, err := New(&out, &errOut)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	run := func(args ...string) string {
		t.Helper()
		out.Reset()
		errOut.Reset()
		if err := application.Run(context.Background(), args); err != nil {
			t.Fatalf("Run(%v) error = %v, stderr = %q", args, err, errOut.String())
		}
		return out.String()
	}

	type bulkJSON struct {
		Index   int      `json:"index"`
		ID      string   `json:"id"`
		Task    taskJSON `json:"task"`
		Deleted bool     `json:"deleted"`
		Error   string   `json:"error"`
	}

	run("register")

	addOut := run("task", "add", "First", "Second", "--description", "Bulk", "--json")
	var created []bulkJSON
	if err := json.Unmarshal([]byte(addOut), &created); err != nil {
		t.Fatalf("decode bulk add output %q: %v", addOut, err)
	}
	if len(created) != 2 || created[0].ID != "TSK-1" || created[1].ID != "TSK-2" {
		t.Fatalf("bulk created = %+v", created)
	}

	editOut := run("task", "edit", "TSK-1", "TSK-2", "--title", "Renamed", "--json")
	var edited []bulkJSON
	if err := json.Unmarshal([]byte(editOut), &edited); err != nil {
		t.Fatalf("decode bulk edit output %q: %v", editOut, err)
	}
	if len(edited) != 2 || edited[0].Task.Title != "Renamed" || edited[1].Task.Title != "Renamed" {
		t.Fatalf("bulk edited = %+v", edited)
	}

	deleteOut := run("task", "delete", "TSK-1", "TSK-2", "--json")
	var deleted []bulkJSON
	if err := json.Unmarshal([]byte(deleteOut), &deleted); err != nil {
		t.Fatalf("decode bulk delete output %q: %v", deleteOut, err)
	}
	if len(deleted) != 2 || !deleted[0].Deleted || !deleted[1].Deleted {
		t.Fatalf("bulk deleted = %+v", deleted)
	}
}

func TestTaskCommandsAllowCrossProjectAccess(t *testing.T) {
	configRoot := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configRoot)

	repoA := t.TempDir()
	repoB := t.TempDir()
	for _, root := range []string{repoA, repoB} {
		if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
			t.Fatalf("create .git directory: %v", err)
		}
	}

	var out, errOut bytes.Buffer
	application, err := New(&out, &errOut)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	runIn := func(root string, args ...string) string {
		t.Helper()
		t.Chdir(root)
		out.Reset()
		errOut.Reset()
		if err := application.Run(context.Background(), args); err != nil {
			t.Fatalf("Run(%v) error = %v, stderr = %q", args, err, errOut.String())
		}
		return out.String()
	}

	runIn(repoA, "register")
	runIn(repoB, "register")
	runIn(repoA, "task", "add", "Belongs to A")

	claimOut := runIn(repoB, "task", "claim", "TSK-1", "--agent", "agent-b", "--json")
	var claimed taskJSON
	if err := json.Unmarshal([]byte(claimOut), &claimed); err != nil {
		t.Fatalf("decode claim output %q: %v", claimOut, err)
	}
	if claimed.Status != "in_progress" || claimed.ClaimedBy != "agent-b" {
		t.Fatalf("cross-project claim = %+v", claimed)
	}

	updateOut := runIn(repoB, "task", "update", "TSK-1", "--status", "awaiting_review", "--json")
	var updated taskJSON
	if err := json.Unmarshal([]byte(updateOut), &updated); err != nil {
		t.Fatalf("decode update output %q: %v", updateOut, err)
	}
	if updated.Status != "awaiting_review" {
		t.Fatalf("cross-project update = %+v", updated)
	}

	editOut := runIn(repoB, "task", "edit", "TSK-1", "--title", "Edited from B", "--clear-parent", "--json")
	var edited taskJSON
	if err := json.Unmarshal([]byte(editOut), &edited); err != nil {
		t.Fatalf("decode edit output %q: %v", editOut, err)
	}
	if edited.Title != "Edited from B" {
		t.Fatalf("cross-project edit = %+v", edited)
	}

	deleteOut := runIn(repoB, "task", "delete", "TSK-1", "--json")
	var deleted struct {
		ID      string `json:"id"`
		Deleted bool   `json:"deleted"`
	}
	if err := json.Unmarshal([]byte(deleteOut), &deleted); err != nil {
		t.Fatalf("decode delete output %q: %v", deleteOut, err)
	}
	if !deleted.Deleted {
		t.Fatalf("cross-project delete = %+v", deleted)
	}
}

func TestRunMCPWiring(t *testing.T) {
	configRoot := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configRoot)

	repoRoot := t.TempDir()
	if err := os.Mkdir(filepath.Join(repoRoot, ".git"), 0o755); err != nil {
		t.Fatalf("create .git directory: %v", err)
	}
	t.Chdir(repoRoot)

	var out, errOut bytes.Buffer
	application, err := New(&out, &errOut)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := application.Run(context.Background(), []string{"register"}); err != nil {
		t.Fatalf("register error = %v", err)
	}
	if err := application.Run(context.Background(), []string{"task", "add", "MCP task"}); err != nil {
		t.Fatalf("add task error = %v", err)
	}

	serverTransport, clientTransport := mcpgo.NewInMemoryTransports()
	runErr := make(chan error, 1)
	go func() {
		runErr <- application.runMCPTransport(context.Background(), serverTransport)
	}()

	client := mcpgo.NewClient(&mcpgo.Implementation{
		Name:    "test-harness",
		Version: "1.0",
	}, nil)
	session, err := client.Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatalf("connect MCP client: %v", err)
	}

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools() error = %v", err)
	}
	names := make(map[string]bool)
	for _, tool := range tools.Tools {
		names[tool.Name] = true
	}
	for _, name := range []string{
		"create_task", "create_tasks",
		"list_tasks",
		"claim_task",
		"update_task", "update_tasks",
		"update_task_status",
		"delete_task", "delete_tasks",
	} {
		if !names[name] {
			t.Fatalf("tool %q not registered", name)
		}
	}

	claim, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name: "claim_task",
		Arguments: map[string]any{
			"task_id":  "TSK-1",
			"agent_id": "agent-a",
		},
	})
	if err != nil {
		t.Fatalf("claim_task() error = %v", err)
	}
	if claim.IsError {
		t.Fatalf("claim_task() tool error = %v", claim.Content)
	}

	update, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name: "update_task_status",
		Arguments: map[string]any{
			"task_id": "TSK-1",
			"status":  "awaiting_review",
			"summary": "wired",
		},
	})
	if err != nil {
		t.Fatalf("update_task_status() error = %v", err)
	}
	if update.IsError {
		t.Fatalf("update_task_status() tool error = %v", update.Content)
	}

	create, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name: "create_task",
		Arguments: map[string]any{
			"title":       "MCP-created",
			"description": "Created through app wiring",
		},
	})
	if err != nil {
		t.Fatalf("create_task() error = %v", err)
	}
	if create.IsError {
		t.Fatalf("create_task() tool error = %v", create.Content)
	}

	edit, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name: "update_task",
		Arguments: map[string]any{
			"task_id": "TSK-2",
			"title":   "MCP-renamed",
		},
	})
	if err != nil {
		t.Fatalf("update_task() error = %v", err)
	}
	if edit.IsError {
		t.Fatalf("update_task() tool error = %v", edit.Content)
	}

	remove, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name:      "delete_task",
		Arguments: map[string]any{"task_id": "TSK-2"},
	})
	if err != nil {
		t.Fatalf("delete_task() error = %v", err)
	}
	if remove.IsError {
		t.Fatalf("delete_task() tool error = %v", remove.Content)
	}

	if err := session.Close(); err != nil {
		t.Fatalf("close MCP session: %v", err)
	}
	select {
	case err := <-runErr:
		if err != nil {
			t.Fatalf("runMCPTransport() error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("MCP server did not stop after client disconnect")
	}
}

func TestHelpDoesNotCreateDatabase(t *testing.T) {
	configRoot := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configRoot)

	var out, errOut bytes.Buffer
	application, err := New(&out, &errOut)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if err := application.Run(context.Background(), []string{"--help"}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	dbPath := filepath.Join(configRoot, "dyad", "dyad.db")
	if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
		t.Fatalf("database file exists after --help: %v", err)
	}
}
