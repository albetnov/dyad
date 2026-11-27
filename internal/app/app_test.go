package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/project"
)

type questionJSON struct {
	ID                   string   `json:"id"`
	ProjectID            string   `json:"project_id"`
	TaskID               string   `json:"task_id"`
	PathScopes           []string `json:"path_scopes"`
	Question             string   `json:"question"`
	Context              string   `json:"context"`
	Priority             string   `json:"priority"`
	Status               string   `json:"status"`
	ResolutionDecisionID string   `json:"resolution_decision_id"`
	ResolvedAt           string   `json:"resolved_at"`
}

type decisionJSON struct {
	ID                string   `json:"id"`
	ProjectID         string   `json:"project_id"`
	Title             string   `json:"title"`
	Context           string   `json:"context"`
	OptionsConsidered []string `json:"options_considered"`
	Decision          string   `json:"decision"`
	Consequences      string   `json:"consequences"`
	PathScopes        []string `json:"path_scopes"`
	Status            string   `json:"status"`
	SupersedesID      string   `json:"supersedes_id"`
	SupersededByID    string   `json:"superseded_by_id"`
	DecidedAt         string   `json:"decided_at"`
}

type taskJSON struct {
	ID                 string   `json:"id"`
	ProjectID          string   `json:"project_id"`
	ParentID           string   `json:"parent_id"`
	Title              string   `json:"title"`
	Description        string   `json:"description"`
	PathScopes         []string `json:"path_scopes"`
	AcceptanceCriteria []struct {
		Text      string `json:"text"`
		Satisfied bool   `json:"satisfied"`
	} `json:"acceptance_criteria"`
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

	addOut := run("task", "add", "Implement ledger", "--description", "Details",
		"--path-scope", "src/**", "--acceptance", "Tests pass", "--json")
	var created taskJSON
	if err := json.Unmarshal([]byte(addOut), &created); err != nil {
		t.Fatalf("decode add output %q: %v", addOut, err)
	}
	if created.ID != "TSK-1" || created.Status != "unassigned" || created.Title != "Implement ledger" {
		t.Fatalf("created task = %+v", created)
	}
	if len(created.PathScopes) != 1 || created.PathScopes[0] != "src/**" {
		t.Fatalf("created path scopes = %v", created.PathScopes)
	}
	if len(created.AcceptanceCriteria) != 1 || created.AcceptanceCriteria[0].Text != "Tests pass" {
		t.Fatalf("created acceptance criteria = %+v", created.AcceptanceCriteria)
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

	editOut := run("task", "edit", created.ID, "--title", "Renamed ledger", "--description", "Updated details",
		"--path-scope", "docs/**", "--acceptance", "Docs updated", "--json")
	var editedInfo taskJSON
	if err := json.Unmarshal([]byte(editOut), &editedInfo); err != nil {
		t.Fatalf("decode edit output %q: %v", editOut, err)
	}
	if editedInfo.Title != "Renamed ledger" || editedInfo.Description != "Updated details" {
		t.Fatalf("edited task = %+v", editedInfo)
	}
	if len(editedInfo.PathScopes) != 1 || editedInfo.PathScopes[0] != "docs/**" {
		t.Fatalf("edited path scopes = %v", editedInfo.PathScopes)
	}
	if len(editedInfo.AcceptanceCriteria) != 1 || editedInfo.AcceptanceCriteria[0].Text != "Docs updated" {
		t.Fatalf("edited acceptance criteria = %+v", editedInfo.AcceptanceCriteria)
	}
	if editedInfo.Status != "awaiting_review" || editedInfo.LastSummary != "ready" {
		t.Fatalf("edit changed lifecycle data = %+v", editedInfo)
	}

	bundleOut := run("task", "bundle", created.ID, "--json")
	var bundle struct {
		Task     taskJSON   `json:"task"`
		Parent   *taskJSON  `json:"parent"`
		Children []taskJSON `json:"children"`
		Markdown string     `json:"markdown"`
	}
	if err := json.Unmarshal([]byte(bundleOut), &bundle); err != nil {
		t.Fatalf("decode bundle output %q: %v", bundleOut, err)
	}
	if bundle.Task.ID != created.ID || len(bundle.Task.PathScopes) != 1 || bundle.Task.PathScopes[0] != "docs/**" {
		t.Fatalf("bundle task = %+v", bundle.Task)
	}
	if bundle.Parent != nil || len(bundle.Children) != 0 {
		t.Fatalf("bundle hierarchy = parent %+v children %+v", bundle.Parent, bundle.Children)
	}
	if !strings.Contains(bundle.Markdown, "docs/**") || !strings.Contains(bundle.Markdown, "Renamed ledger") {
		t.Fatalf("bundle markdown = %q", bundle.Markdown)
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

func TestTaskNumbersResolveWithinTheProject(t *testing.T) {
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
	runIn(repoB, "task", "add", "Belongs to B")

	// Every project numbers its own records from one, so TSK-1 in B is B's
	// task and never touches A's ledger.
	claimOut := runIn(repoB, "task", "claim", "TSK-1", "--agent", "agent-b", "--json")
	var claimed taskJSON
	if err := json.Unmarshal([]byte(claimOut), &claimed); err != nil {
		t.Fatalf("decode claim output %q: %v", claimOut, err)
	}
	if claimed.ID != "TSK-1" || claimed.Title != "Belongs to B" || claimed.Status != "in_progress" {
		t.Fatalf("claim in B = %+v", claimed)
	}

	var projectA []taskJSON
	if err := json.Unmarshal([]byte(runIn(repoA, "task", "list", "--json")), &projectA); err != nil {
		t.Fatalf("decode A tasks: %v", err)
	}
	if len(projectA) != 1 || projectA[0].ID != "TSK-1" || projectA[0].Title != "Belongs to A" {
		t.Fatalf("project A tasks = %+v", projectA)
	}
	if projectA[0].Status != "unassigned" || projectA[0].ClaimedBy != "" {
		t.Fatalf("claim in B leaked into A = %+v", projectA[0])
	}

	var projectB []taskJSON
	if err := json.Unmarshal([]byte(runIn(repoB, "task", "list", "--json")), &projectB); err != nil {
		t.Fatalf("decode B tasks: %v", err)
	}
	if len(projectB) != 1 || projectB[0].ID != "TSK-1" || projectB[0].ClaimedBy != "agent-b" {
		t.Fatalf("project B tasks = %+v", projectB)
	}

	// A number that no project record owns resolves to nothing.
	t.Chdir(repoB)
	out.Reset()
	errOut.Reset()
	if err := application.Run(context.Background(), []string{"task", "claim", "TSK-9", "--json"}); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("claim TSK-9 error = %v, want ErrNotFound", err)
	}
}

func TestRunDecisionLifecycleEndToEnd(t *testing.T) {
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
	addOut := run("decision", "add", "--title", "Use SQLite", "--decision", "Use embedded SQLite",
		"--path-scope", "internal/store/**", "--json")
	var created decisionJSON
	if err := json.Unmarshal([]byte(addOut), &created); err != nil {
		t.Fatalf("decode add output %q: %v", addOut, err)
	}
	if created.ID != "DEC-1" || created.Status != "proposed" {
		t.Fatalf("created decision = %+v", created)
	}

	acceptOut := run("decision", "accept", created.ID, "--json")
	var accepted decisionJSON
	if err := json.Unmarshal([]byte(acceptOut), &accepted); err != nil {
		t.Fatalf("decode accept output %q: %v", acceptOut, err)
	}
	if accepted.Status != "accepted" {
		t.Fatalf("accepted decision = %+v", accepted)
	}

	replacementOut := run("decision", "add", "--title", "Use WAL", "--decision", "Enable WAL", "--json")
	var replacement decisionJSON
	if err := json.Unmarshal([]byte(replacementOut), &replacement); err != nil {
		t.Fatalf("decode replacement output %q: %v", replacementOut, err)
	}
	run("decision", "accept", replacement.ID)
	supersededOut := run("decision", "supersede", created.ID, "--by", replacement.ID, "--json")
	var superseded decisionJSON
	if err := json.Unmarshal([]byte(supersededOut), &superseded); err != nil {
		t.Fatalf("decode supersede output %q: %v", supersededOut, err)
	}
	if superseded.Status != "superseded" || superseded.SupersededByID != replacement.ID {
		t.Fatalf("superseded decision = %+v", superseded)
	}

	listOut := run("decision", "list", "--status", "accepted", "--json")
	var listed []decisionJSON
	if err := json.Unmarshal([]byte(listOut), &listed); err != nil {
		t.Fatalf("decode list output %q: %v", listOut, err)
	}
	if len(listed) != 1 || listed[0].ID != replacement.ID {
		t.Fatalf("accepted decisions = %+v", listed)
	}
}

func TestRunQuestionLifecycleEndToEnd(t *testing.T) {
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
	run("task", "add", "Auth work")
	addOut := run("question", "add", "--question", "Should tokens rotate?", "--context", "Security review",
		"--task", "TSK-1", "--path-scope", "src/auth/**", "--priority", "high", "--json")
	var created questionJSON
	if err := json.Unmarshal([]byte(addOut), &created); err != nil {
		t.Fatalf("decode question add output %q: %v", addOut, err)
	}
	if created.ID != "Q-1" || created.Status != "open" || created.Priority != "high" || created.TaskID != "TSK-1" {
		t.Fatalf("created question = %+v", created)
	}

	openOut := run("question", "list", "--status", "open", "--json")
	var open []questionJSON
	if err := json.Unmarshal([]byte(openOut), &open); err != nil {
		t.Fatalf("decode question list output %q: %v", openOut, err)
	}
	if len(open) != 1 || open[0].ID != created.ID {
		t.Fatalf("open questions = %+v", open)
	}

	resolveOut := run("question", "resolve", created.ID, "--decision", "Rotate refresh tokens",
		"--consequences", "Requires token storage", "--json")
	var resolution struct {
		Question questionJSON `json:"question"`
		Decision decisionJSON `json:"decision"`
	}
	if err := json.Unmarshal([]byte(resolveOut), &resolution); err != nil {
		t.Fatalf("decode question resolve output %q: %v", resolveOut, err)
	}
	if resolution.Question.Status != "resolved" || resolution.Question.ResolutionDecisionID != resolution.Decision.ID {
		t.Fatalf("resolution = %+v", resolution)
	}
	if resolution.Decision.Status != "accepted" {
		t.Fatalf("promoted decision = %+v", resolution.Decision)
	}

	decisionOut := run("decision", "list", "--status", "accepted", "--json")
	var decisions []decisionJSON
	if err := json.Unmarshal([]byte(decisionOut), &decisions); err != nil {
		t.Fatalf("decode decision list output %q: %v", decisionOut, err)
	}
	if len(decisions) != 1 || decisions[0].ID != resolution.Decision.ID {
		t.Fatalf("accepted decisions = %+v", decisions)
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
		"create_task", "complete_task",
		"list_tasks",
		"get_task_execution_bundle",
		"start_task",
		"update_task",
		"update_task_status",
		"delete_task",
		"record_decision", "list_decisions", "get_decision",
		"update_decision_status", "supersede_decision",
		"raise_open_question", "list_questions", "get_question", "resolve_open_question",
	} {
		if !names[name] {
			t.Fatalf("tool %q not registered", name)
		}
	}

	claim, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name: "start_task",
		Arguments: map[string]any{
			"task_id":    "TSK-1",
			"agent_id":   "agent-a",
			"request_id": "start-mcp-task",
		},
	})
	if err != nil {
		t.Fatalf("start_task() error = %v", err)
	}
	if claim.IsError {
		t.Fatalf("start_task() tool error = %v", claim.Content)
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

	bundle, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name:      "get_task_execution_bundle",
		Arguments: map[string]any{"task_id": "TSK-1"},
	})
	if err != nil {
		t.Fatalf("get_task_execution_bundle() error = %v", err)
	}
	if bundle.IsError {
		t.Fatalf("get_task_execution_bundle() tool error = %v", bundle.Content)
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

func TestUninstallRemovesBinaryAndConfig(t *testing.T) {
	configRoot := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configRoot)

	configDir := filepath.Join(configRoot, "dyad")
	if err := os.MkdirAll(filepath.Join(configDir, "attachments"), 0o700); err != nil {
		t.Fatalf("create config directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "dyad.db"), []byte("database"), 0o600); err != nil {
		t.Fatalf("write database: %v", err)
	}

	binary := filepath.Join(t.TempDir(), "dyad")
	if err := os.WriteFile(binary, []byte("binary"), 0o700); err != nil {
		t.Fatalf("write binary: %v", err)
	}

	var out, errOut bytes.Buffer
	application, err := New(&out, &errOut)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	application.in = strings.NewReader("y\ny\n")
	application.executable = func() (string, error) { return binary, nil }

	if err := application.Run(context.Background(), []string{"--uninstall"}); err != nil {
		t.Fatalf("Run() error = %v, stderr = %q", err, errOut.String())
	}
	if !strings.Contains(out.String(), "Dyad uninstalled.") {
		t.Fatalf("stdout = %q", out.String())
	}
	if _, err := os.Stat(configDir); !os.IsNotExist(err) {
		t.Fatalf("config directory still exists: %v", err)
	}
	if _, err := os.Stat(binary); !os.IsNotExist(err) {
		t.Fatalf("binary still exists: %v", err)
	}
}

func TestUninstallRetainsConfigWhenDeclined(t *testing.T) {
	configRoot := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configRoot)

	configDir := filepath.Join(configRoot, "dyad")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		t.Fatalf("create config directory: %v", err)
	}
	database := filepath.Join(configDir, "dyad.db")
	if err := os.WriteFile(database, []byte("database"), 0o600); err != nil {
		t.Fatalf("write database: %v", err)
	}

	binary := filepath.Join(t.TempDir(), "dyad")
	if err := os.WriteFile(binary, []byte("binary"), 0o700); err != nil {
		t.Fatalf("write binary: %v", err)
	}

	var out, errOut bytes.Buffer
	application, err := New(&out, &errOut)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	application.in = strings.NewReader("y\nn\n")
	application.executable = func() (string, error) { return binary, nil }

	if err := application.Run(context.Background(), []string{"--uninstall"}); err != nil {
		t.Fatalf("Run() error = %v, stderr = %q", err, errOut.String())
	}
	if !strings.Contains(out.String(), "config retained") {
		t.Fatalf("stdout = %q", out.String())
	}
	if _, err := os.Stat(database); err != nil {
		t.Fatalf("database was removed: %v", err)
	}
	if _, err := os.Stat(binary); !os.IsNotExist(err) {
		t.Fatalf("binary still exists: %v", err)
	}
}

type attachmentJSON struct {
	ID        string `json:"id"`
	TaskID    string `json:"task_id"`
	URI       string `json:"uri"`
	Filename  string `json:"filename"`
	Caption   string `json:"caption"`
	MediaType string `json:"media_type"`
}

type searchResultJSON struct {
	Kind        string `json:"kind"`
	ID          string `json:"id"`
	ProjectID   string `json:"project_id"`
	ProjectName string `json:"project_name"`
	Title       string `json:"title"`
}

type bundleJSON struct {
	Attachments []attachmentJSON `json:"attachments"`
	Markdown    string           `json:"markdown"`
}

func TestRunAttachmentAndSearchEndToEnd(t *testing.T) {
	configRoot := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configRoot)

	firstRoot := t.TempDir()
	secondRoot := t.TempDir()
	for _, root := range []string{firstRoot, secondRoot} {
		if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
			t.Fatalf("create .git directory: %v", err)
		}
	}

	var out, errOut bytes.Buffer
	application, err := New(&out, &errOut)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	run := func(args ...string) string {
		t.Helper()
		out.Reset()
		if err := application.Run(context.Background(), args); err != nil {
			t.Fatalf("Run(%v) error = %v, stderr = %q", args, err, errOut.String())
		}
		return out.String()
	}

	t.Chdir(firstRoot)
	run("register", "--json")
	run("task", "add", "OAuth gateway", "--description", "Rotate refresh tokens", "--json")

	spec := filepath.Join(t.TempDir(), "spec.md")
	if err := os.WriteFile(spec, []byte("# OAuth discovery\nRefresh tokens rotate."), 0o600); err != nil {
		t.Fatalf("write attachment: %v", err)
	}
	attachmentOut := run("attachment", "add", "TSK-1", spec, "--caption", "Auth specification", "--json")
	var attached attachmentJSON
	if err := json.Unmarshal([]byte(attachmentOut), &attached); err != nil {
		t.Fatalf("decode attachment JSON %q: %v", attachmentOut, err)
	}
	if attached.ID != "ATT-1" || attached.URI != "dyad://attachment/ATT-1" || attached.TaskID != "TSK-1" {
		t.Fatalf("attachment = %+v", attached)
	}
	if _, err := os.Stat(attached.URI); err == nil {
		t.Fatal("URI should be an identifier, not a file path")
	}

	var listed []attachmentJSON
	if err := json.Unmarshal([]byte(run("attachment", "list", "--json")), &listed); err != nil {
		t.Fatalf("decode attachment list: %v", err)
	}
	if len(listed) != 1 || listed[0].ID != "ATT-1" {
		t.Fatalf("attachment list = %+v", listed)
	}

	var bundled bundleJSON
	if err := json.Unmarshal([]byte(run("task", "bundle", "TSK-1", "--json")), &bundled); err != nil {
		t.Fatalf("decode bundle JSON: %v", err)
	}
	if len(bundled.Attachments) != 1 || !strings.Contains(bundled.Markdown, "dyad://attachment/ATT-1") {
		t.Fatalf("bundle = %+v", bundled)
	}

	var found []searchResultJSON
	if err := json.Unmarshal([]byte(run("search", "discovery", "--json")), &found); err != nil {
		t.Fatalf("decode search JSON: %v", err)
	}
	if len(found) != 1 || found[0].Kind != "attachment" || found[0].ID != "ATT-1" || found[0].ProjectName == "" {
		t.Fatalf("search = %+v", found)
	}

	t.Chdir(secondRoot)
	run("register", "--json")
	run("task", "add", "OAuth billing", "--json")

	var across []searchResultJSON
	if err := json.Unmarshal([]byte(run("search", "oauth", "--json")), &across); err != nil {
		t.Fatalf("decode cross-project search JSON: %v", err)
	}
	projects := map[string]bool{}
	for _, result := range across {
		if result.Kind == "task" {
			projects[result.ProjectID] = true
		}
	}
	if !projects["PROJ-1"] || !projects["PROJ-2"] {
		t.Fatalf("cross-project results = %+v", across)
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

func TestTUIColorEnabled(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{name: "default colour", env: map[string]string{}, want: true},
		{name: "no color env", env: map[string]string{"NO_COLOR": "1"}, want: false},
		{name: "explicit always beats no color", env: map[string]string{"NO_COLOR": "1", "DYAD_COLOR": "always"}, want: true},
		{name: "explicit never", env: map[string]string{"DYAD_COLOR": "never"}, want: false},
		{name: "case and spacing", env: map[string]string{"NO_COLOR": "1", "DYAD_COLOR": " Always "}, want: true},
		{name: "unknown falls back to no color", env: map[string]string{"NO_COLOR": "1", "DYAD_COLOR": "maybe"}, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			getenv := func(key string) string { return test.env[key] }
			if got := tuiColorEnabled(getenv); got != test.want {
				t.Fatalf("tuiColorEnabled() = %v, want %v", got, test.want)
			}
		})
	}
}
