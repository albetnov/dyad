package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestWorkspaceProtocol(t *testing.T) {
	root := t.TempDir()
	if output, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %s: %v", output, err)
	}
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(t.TempDir(), "state"))
	ctx := context.Background()
	serverTransport, clientTransport := sdk.NewInMemoryTransports()
	serverSession, err := NewServer().Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })
	client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	call := func(name, operation string, arguments ...string) *sdk.CallToolResult {
		t.Helper()
		result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: name, Arguments: input{Operation: operation, Arguments: arguments}})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	if got := call("workspace", "init", root); got.IsError {
		t.Fatalf("init: %+v", got)
	}
	got := call("workspace", "validate", root)
	if got.IsError {
		t.Fatalf("validate: %+v", got)
	}
	text, ok := got.Content[0].(*sdk.TextContent)
	if !ok {
		t.Fatalf("unexpected content: %#v", got.Content)
	}
	var envelope struct {
		Output struct {
			Valid bool `json:"valid"`
		} `json:"output"`
	}
	if err := json.Unmarshal([]byte(text.Text), &envelope); err != nil || !envelope.Output.Valid {
		t.Fatalf("report: %q, %v", text.Text, err)
	}
	if got := call("workspace", "migrate", root); !got.IsError {
		t.Fatalf("unexpected operation accepted: %+v", got)
	}
	if got := call("coordination", "task complete", "missing", "--path", root, "--lease", "missing"); !got.IsError {
		t.Fatalf("completion should fail: %+v", got)
	}
	// Bootstrap must not consume a protocol message as an interactive answer.
	got = call("coordination", "coord init", root)
	if !got.IsError {
		t.Fatalf("bootstrap without confirmation succeeded: %+v", got)
	}
	if text, ok := got.Content[0].(*sdk.TextContent); !ok || !strings.Contains(text.Text, "confirm") {
		t.Fatalf("missing confirmation guidance: %+v", got)
	}
}

func TestTypedTaskWorkflow(t *testing.T) {
	root := t.TempDir()
	if output, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %s: %v", output, err)
	}
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(t.TempDir(), "state"))
	ctx := context.Background()
	serverTransport, clientTransport := sdk.NewInMemoryTransports()
	serverSession, err := NewServer().Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })
	session, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	listing, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantTools := map[string]bool{"validate_workspace": false, "resolve_context": false, "claim_task": false, "complete_task": false, "prepare_task": false, "prepare_decision": false, "workspace": false, "coordination": false}
	for _, tool := range listing.Tools {
		if _, ok := wantTools[tool.Name]; ok {
			wantTools[tool.Name] = true
			if tool.InputSchema == nil || (tool.Name != "workspace" && tool.Name != "coordination" && tool.OutputSchema == nil) {
				t.Fatalf("missing typed schema for %s", tool.Name)
			}
		}
	}
	for name, found := range wantTools {
		if !found {
			t.Fatalf("missing tool %s", name)
		}
	}
	call := func(name string, args any) *sdk.CallToolResult {
		t.Helper()
		result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	requireOK := func(result *sdk.CallToolResult) {
		t.Helper()
		if result.IsError {
			t.Fatalf("tool error: %+v", result.Content)
		}
	}
	result := call("workspace", input{Operation: "init", Arguments: []string{root}})
	requireOK(result)
	result = call("prepare_task", prepareTaskInput{Path: root, Title: "Ship the preview", Criteria: []string{"Preview ships."}, PathScopes: []string{"internal/cli/**"}})
	requireOK(result)
	if !strings.Contains(fmt.Sprint(result.StructuredContent), ".dyad/tasks/ship-the-preview.md") {
		t.Fatalf("prepare_task missing prepared task: %+v", result)
	}
	if got := call("prepare_task", prepareTaskInput{Path: root, Title: "No criteria"}); !got.IsError {
		t.Fatal("prepare_task without criteria should fail")
	}
	result = call("prepare_decision", prepareDecisionInput{Path: root, Title: "Use SQLite", Context: "Cache index.", Decision: "Use SQLite.", Consequences: "Single file."})
	requireOK(result)
	if !strings.Contains(fmt.Sprint(result.StructuredContent), "proposed") {
		t.Fatalf("prepare_decision should record a proposed decision: %+v", result)
	}
	result = call("workspace", input{Operation: "prepare task", Arguments: []string{"--path", root, "--title=Legacy gateway task", "--criteria=Via gateway."}})
	requireOK(result)
	requireOK(call("coordination", input{Operation: "coord init", Arguments: []string{root, "--confirm-no-prior-workers"}}))
	const taskID = "0190a219-7c00-7000-8000-000000000081"
	filename := filepath.Join(root, ".dyad", "tasks", "task.md")
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		t.Fatal(err)
	}
	contents := fmt.Sprintf("---\nschema: dyad/task@1\nid: %s\ntitle: Test task\nstatus: unassigned\nparent_id: null\ndepends_on: []\ndecision_refs: []\nrelease_id: null\npath_scopes: []\nacceptance_criteria:\n  - text: Verified outcome\n    satisfied: false\ncreated_at: \"2026-12-06T00:00:00Z\"\nupdated_at: \"2026-12-06T00:00:00Z\"\n---\n", taskID)
	if err := os.WriteFile(filename, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
	result = call("validate_workspace", workspaceInput{Path: root})
	requireOK(result)
	if result.StructuredContent == nil {
		t.Fatal("validation missing structured output")
	}
	if err := os.WriteFile(filename, []byte(strings.Replace(contents, "satisfied: false", "satisfied: invalid", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	invalid := call("validate_workspace", workspaceInput{Path: root})
	text, ok := invalid.Content[0].(*sdk.TextContent)
	if !invalid.IsError || !ok || !strings.Contains(text.Text, "acceptance_criteria") {
		t.Fatalf("invalid task should produce diagnostics: %+v", invalid)
	}
	if err := os.WriteFile(filename, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
	result = call("resolve_context", contextInput{Path: root, TaskID: taskID})
	requireOK(result)
	if !strings.Contains(fmt.Sprint(result.StructuredContent), ".dyad/tasks/task.md") {
		t.Fatalf("missing task in context: %+v", result)
	}
	result = call("claim_task", claimInput{Path: root, TaskID: taskID})
	requireOK(result)
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var lease struct {
		LeaseID string `json:"lease_id"`
	}
	if err := json.Unmarshal(encoded, &lease); err != nil || lease.LeaseID == "" {
		t.Fatalf("invalid lease: %s: %v", encoded, err)
	}
	if got := call("claim_task", claimInput{Path: root, TaskID: taskID}); !got.IsError {
		t.Fatal("second claim should fail")
	}
	if got := call("complete_task", completeInput{Path: root, TaskID: taskID, LeaseID: lease.LeaseID}); !got.IsError {
		t.Fatal("incomplete criterion should fail")
	}
	current, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	current = []byte(strings.Replace(string(current), "satisfied: false", "satisfied: true", 1))
	if err := os.WriteFile(filename, current, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := call("complete_task", completeInput{Path: root, TaskID: taskID, LeaseID: lease.LeaseID}); !got.IsError {
		t.Fatal("changed revision should fail")
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(current))
	requireOK(call("coordination", input{Operation: "task accept-revision", Arguments: []string{taskID, "--path", root, "--lease", lease.LeaseID, "--digest", digest}}))
	result = call("complete_task", completeInput{Path: root, TaskID: taskID, LeaseID: lease.LeaseID})
	requireOK(result)
	if !strings.Contains(fmt.Sprint(result.StructuredContent), "done") {
		t.Fatalf("missing completion output: %+v", result)
	}
	current, err = os.ReadFile(filename)
	if err != nil || !strings.Contains(string(current), `status: "done"`) {
		t.Fatalf("task status: %s: %v", current, err)
	}
	if got := call("resolve_context", contextInput{Path: root, TaskID: "--help"}); !got.IsError {
		t.Fatal("flag-like task ID should fail")
	}
	if got := call("complete_task", map[string]any{"task_id": taskID}); !got.IsError {
		t.Fatal("missing lease must fail schema validation")
	}
}

func TestTypedQuestionWorkflow(t *testing.T) {
	root := t.TempDir()
	if output, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %s: %v", output, err)
	}
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(t.TempDir(), "state"))
	ctx := context.Background()
	serverTransport, clientTransport := sdk.NewInMemoryTransports()
	serverSession, err := NewServer().Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })
	session, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	listing, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantTools := map[string]bool{"raise_open_question": false, "list_open_questions": false, "get_open_question": false, "resolve_open_question": false, "check_release_questions": false}
	for _, tool := range listing.Tools {
		if _, ok := wantTools[tool.Name]; ok {
			wantTools[tool.Name] = true
			if tool.InputSchema == nil || tool.OutputSchema == nil {
				t.Fatalf("missing typed schema for %s", tool.Name)
			}
		}
	}
	for name, found := range wantTools {
		if !found {
			t.Fatalf("missing tool %s", name)
		}
	}
	call := func(name string, args any) *sdk.CallToolResult {
		t.Helper()
		result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	requireOK := func(result *sdk.CallToolResult) {
		t.Helper()
		if result.IsError {
			t.Fatalf("tool error: %+v", result.Content)
		}
	}
	requireOK(call("workspace", input{Operation: "init", Arguments: []string{root}}))

	result := call("raise_open_question", raiseQuestionInput{
		Path: root, Question: "Which storage engine should the cache use?",
		Context: "Blocks index implementation.", Priority: "high",
	})
	requireOK(result)
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), "Which storage engine should the cache use?") {
		t.Fatalf("raise result missing full question text: %s", encoded)
	}
	var raised struct {
		Question struct {
			ID string `json:"id"`
		} `json:"question"`
	}
	if err := json.Unmarshal(encoded, &raised); err != nil || raised.Question.ID == "" {
		t.Fatalf("raise result decode: %v %s", err, encoded)
	}
	duplicate := call("raise_open_question", raiseQuestionInput{
		Path: root, Question: "Which storage engine should the cache use?", Context: "Duplicate.",
	})
	text, ok := duplicate.Content[0].(*sdk.TextContent)
	if !duplicate.IsError || !ok || !strings.Contains(text.Text, "Which storage engine should the cache use?") {
		t.Fatalf("duplicate should fail naming the existing question: %+v", duplicate)
	}
	result = call("list_open_questions", listQuestionsInput{Path: root, Status: "open"})
	requireOK(result)
	if !strings.Contains(fmt.Sprint(result.StructuredContent), "Which storage engine should the cache use?") {
		t.Fatalf("list missing full question text: %+v", result.StructuredContent)
	}
	result = call("resolve_open_question", resolveQuestionInput{
		Path: root, QuestionID: raised.Question.ID, Decision: "Use SQLite for the cache index.",
	})
	requireOK(result)
	encoded, err = json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), "proposed") || !strings.Contains(string(encoded), "Use SQLite") {
		t.Fatalf("resolve result missing decision: %s", encoded)
	}
	result = call("get_open_question", getQuestionInput{Path: root, QuestionID: raised.Question.ID})
	requireOK(result)
	if !strings.Contains(fmt.Sprint(result.StructuredContent), "resolved") {
		t.Fatalf("get after resolve should show resolved: %+v", result.StructuredContent)
	}
	requireOK(call("validate_workspace", workspaceInput{Path: root}))
}
