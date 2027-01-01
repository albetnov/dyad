package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func initWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if output, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %s: %v", output, err)
	}
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(t.TempDir(), "state"))
	return root
}

func connectServer(t *testing.T, opts *sdk.ClientOptions) (*sdk.ClientSession, context.Context) {
	t.Helper()
	return connectServerVersion(t, opts, nil)
}

func connectServerVersion(t *testing.T, opts *sdk.ClientOptions, sessionOpts *sdk.ClientSessionOptions) (*sdk.ClientSession, context.Context) {
	t.Helper()
	ctx := context.Background()
	serverTransport, clientTransport := sdk.NewInMemoryTransports()
	serverSession, err := NewServer().Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })
	session, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, opts).Connect(ctx, clientTransport, sessionOpts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session, ctx
}

func callTool(t *testing.T, session *sdk.ClientSession, ctx context.Context, name string, args any) *sdk.CallToolResult {
	t.Helper()
	result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func requireToolOK(t *testing.T, result *sdk.CallToolResult) {
	t.Helper()
	if result.IsError {
		t.Fatalf("tool error: %+v", result.Content)
	}
}

func TestTypedLifecycleTools(t *testing.T) {
	root := initWorkspace(t)
	session, ctx := connectServer(t, nil)
	listing, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range listing.Tools {
		if tool.Name == "workspace" || tool.Name == "coordination" {
			if tool.InputSchema == nil || tool.OutputSchema == nil {
				t.Fatalf("gateway %s must carry input and output schemas", tool.Name)
			}
		}
	}
	for _, name := range []string{"search_tasks", "list_ready_tasks", "heartbeat_task", "release_task", "transition_task", "index_status", "cancel_task", "verify_task_criterion", "update_task_scopes", "reopen_task", "accept_revision_task", "accept_decision", "reject_decision", "supersede_decision", "cut_release", "archive_tasks", "unarchive_task"} {
		found := false
		for _, tool := range listing.Tools {
			if tool.Name == name {
				found = true
				if tool.InputSchema == nil || tool.OutputSchema == nil {
					t.Fatalf("typed tool %s missing schema", name)
				}
			}
		}
		if !found {
			t.Fatalf("missing typed tool %s", name)
		}
	}

	requireToolOK(t, callTool(t, session, ctx, "workspace", input{Operation: "init", Arguments: []string{root}}))
	result := callTool(t, session, ctx, "prepare_task", prepareTaskInput{Path: root, Title: "Lifecycle probe", Criteria: []string{"Probe done."}})
	requireToolOK(t, result)
	encoded, _ := json.Marshal(result.StructuredContent)
	var prepared struct {
		Task struct {
			ID string `json:"id"`
		} `json:"task"`
	}
	if err := json.Unmarshal(encoded, &prepared); err != nil || prepared.Task.ID == "" {
		t.Fatalf("prepare result: %s: %v", encoded, err)
	}
	taskID := prepared.Task.ID

	result = callTool(t, session, ctx, "search_tasks", searchTasksInput{Path: root, Query: "Lifecycle probe"})
	requireToolOK(t, result)
	if !strings.Contains(fmt.Sprint(result.StructuredContent), "Lifecycle probe") {
		t.Fatalf("search_tasks missing hit: %+v", result.StructuredContent)
	}
	if got := callTool(t, session, ctx, "search_tasks", searchTasksInput{Path: root}); !got.IsError {
		t.Fatal("search_tasks without query should fail")
	}

	// list_ready_tasks goes through the coordination handle, so bootstrap first.
	requireToolOK(t, callTool(t, session, ctx, "coordination", input{Operation: "coord init", Arguments: []string{root, "--confirm-no-prior-workers"}}))
	result = callTool(t, session, ctx, "list_ready_tasks", workspaceInput{Path: root})
	requireToolOK(t, result)
	if !strings.Contains(fmt.Sprint(result.StructuredContent), taskID) {
		t.Fatalf("list_ready_tasks missing task: %+v", result.StructuredContent)
	}

	result = callTool(t, session, ctx, "index_status", workspaceInput{Path: root})
	requireToolOK(t, result)

	result = callTool(t, session, ctx, "validate_workspace", workspaceInput{Path: root})
	requireToolOK(t, result)
	encoded, _ = json.Marshal(result.StructuredContent)
	var report struct {
		IndexGeneration int64 `json:"index_generation"`
		IndexFresh      bool  `json:"index_fresh"`
	}
	if err := json.Unmarshal(encoded, &report); err != nil || report.IndexGeneration <= 0 || !report.IndexFresh {
		t.Fatalf("validate_workspace index fields: %s: %v", encoded, err)
	}

	result = callTool(t, session, ctx, "claim_task", claimInput{Path: root, TaskID: taskID})
	requireToolOK(t, result)
	encoded, _ = json.Marshal(result.StructuredContent)
	var lease struct {
		LeaseID string `json:"lease_id"`
	}
	if err := json.Unmarshal(encoded, &lease); err != nil || lease.LeaseID == "" {
		t.Fatalf("claim lease: %s: %v", encoded, err)
	}

	result = callTool(t, session, ctx, "heartbeat_task", heartbeatInput{Path: root, TaskID: taskID, LeaseID: lease.LeaseID})
	requireToolOK(t, result)
	if got := callTool(t, session, ctx, "heartbeat_task", heartbeatInput{Path: root, TaskID: "not-a-uuid"}); !got.IsError {
		t.Fatal("heartbeat with invalid UUID should fail")
	}
	if got := callTool(t, session, ctx, "heartbeat_task", heartbeatInput{Path: root, TaskID: taskID, LeaseID: "not-a-uuid"}); !got.IsError {
		t.Fatal("heartbeat with invalid lease UUID should fail")
	}

	// accept-revision passthrough: flip a criterion in the claimed file, then
	// heartbeat with accept_revision must succeed (without it, it conflicts).
	taskPath := filepath.Join(root, ".dyad", "tasks", "lifecycle-probe.md")
	current, err := os.ReadFile(taskPath)
	if err != nil {
		t.Fatal(err)
	}
	edited := []byte(strings.Replace(string(current), "satisfied: false", "satisfied: true", 1))
	if err := os.WriteFile(taskPath, edited, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := callTool(t, session, ctx, "heartbeat_task", heartbeatInput{Path: root, TaskID: taskID, LeaseID: lease.LeaseID}); !got.IsError {
		t.Fatal("heartbeat after unreviewed revision should conflict")
	}
	requireToolOK(t, callTool(t, session, ctx, "heartbeat_task", heartbeatInput{Path: root, TaskID: taskID, LeaseID: lease.LeaseID, AcceptRevision: true}))

	result = callTool(t, session, ctx, "transition_task", transitionInput{Path: root, TaskID: taskID, LeaseID: lease.LeaseID, Status: "awaiting_review"})
	requireToolOK(t, result)
	result = callTool(t, session, ctx, "release_task", releaseInput{Path: root, TaskID: taskID, LeaseID: lease.LeaseID})
	requireToolOK(t, result)
	if got := callTool(t, session, ctx, "release_task", releaseInput{Path: root, TaskID: "0190a219-7c00-7000-8000-000000000099"}); !got.IsError {
		t.Fatal("release of unknown task should fail")
	}
}

func TestMetadataLifecycleTools(t *testing.T) {
	root := initWorkspace(t)
	session, ctx := connectServer(t, nil)
	requireToolOK(t, callTool(t, session, ctx, "workspace", input{Operation: "init", Arguments: []string{root}}))
	requireToolOK(t, callTool(t, session, ctx, "coordination", input{Operation: "coord init", Arguments: []string{root, "--confirm-no-prior-workers"}}))
	decode := func(result *sdk.CallToolResult, target any) {
		t.Helper()
		encoded, err := json.Marshal(result.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(encoded, target); err != nil {
			t.Fatalf("decode %s: %v", encoded, err)
		}
	}

	result := callTool(t, session, ctx, "prepare_task", prepareTaskInput{Path: root, Title: "Metadata tools", Criteria: []string{"Evidence recorded."}})
	requireToolOK(t, result)
	var prepared struct {
		Task struct {
			ID string `json:"id"`
		} `json:"task"`
	}
	decode(result, &prepared)
	taskID := prepared.Task.ID
	requireToolOK(t, callTool(t, session, ctx, "claim_task", claimInput{Path: root, TaskID: taskID}))
	result = callTool(t, session, ctx, "update_task_scopes", updateTaskScopesInput{Path: root, TaskID: taskID, PathScopes: []string{"./integration_test/balance_split_flow_test.dart"}})
	requireToolOK(t, result)
	var scoped struct {
		Digest     string   `json:"digest"`
		PathScopes []string `json:"path_scopes"`
	}
	decode(result, &scoped)
	if scoped.Digest == "" || len(scoped.PathScopes) != 1 || scoped.PathScopes[0] != "integration_test/balance_split_flow_test.dart" {
		t.Fatalf("update_task_scopes result = %+v", scoped)
	}
	if got := callTool(t, session, ctx, "update_task_scopes", updateTaskScopesInput{Path: root, TaskID: taskID, PathScopes: []string{"../escape"}}); !got.IsError {
		t.Fatal("update_task_scopes accepted an escaping scope")
	}
	result = callTool(t, session, ctx, "verify_task_criterion", verifyCriterionInput{Path: root, TaskID: taskID, Criterion: "Evidence recorded."})
	requireToolOK(t, result)
	var verified struct {
		Satisfied bool   `json:"satisfied"`
		Digest    string `json:"digest"`
	}
	decode(result, &verified)
	if !verified.Satisfied || verified.Digest == "" {
		t.Fatalf("verify result = %+v", verified)
	}
	result = callTool(t, session, ctx, "complete_task", completeInput{Path: root, TaskID: taskID})
	requireToolOK(t, result)
	var completed struct {
		Digest string `json:"digest"`
	}
	decode(result, &completed)
	requireToolOK(t, callTool(t, session, ctx, "reopen_task", reopenTaskInput{Path: root, TaskID: taskID, Digest: completed.Digest}))
	result = callTool(t, session, ctx, "cancel_task", cancelTaskInput{Path: root, TaskID: taskID})
	requireToolOK(t, result)
	if got := callTool(t, session, ctx, "cancel_task", cancelTaskInput{Path: root, TaskID: taskID}); !got.IsError {
		t.Fatal("cancelling an already cancelled task should fail")
	}

	result = callTool(t, session, ctx, "prepare_decision", prepareDecisionInput{Path: root, Title: "First choice", Decision: "Ship it."})
	requireToolOK(t, result)
	var first struct {
		Decision struct {
			ID string `json:"id"`
		} `json:"decision"`
	}
	decode(result, &first)
	result = callTool(t, session, ctx, "accept_decision", decisionInput{Path: root, DecisionID: first.Decision.ID})
	requireToolOK(t, result)
	var accepted struct {
		Status    string `json:"status"`
		DecidedAt string `json:"decided_at"`
	}
	decode(result, &accepted)
	if accepted.Status != "accepted" || accepted.DecidedAt == "" {
		t.Fatalf("accept_decision result = %+v", accepted)
	}
	result = callTool(t, session, ctx, "prepare_decision", prepareDecisionInput{Path: root, Title: "Second choice", Decision: "Ship it differently."})
	requireToolOK(t, result)
	var second struct {
		Decision struct {
			ID string `json:"id"`
		} `json:"decision"`
	}
	decode(result, &second)
	if got := callTool(t, session, ctx, "supersede_decision", supersedeDecisionInput{Path: root, DecisionID: first.Decision.ID, SuccessorID: second.Decision.ID}); !got.IsError {
		t.Fatal("superseding an accepted decision with a proposed successor should fail")
	}
	result = callTool(t, session, ctx, "supersede_decision", supersedeDecisionInput{Path: root, DecisionID: first.Decision.ID, SuccessorID: second.Decision.ID, Accepted: true})
	requireToolOK(t, result)
	var superseded struct {
		Previous struct {
			Status         string `json:"status"`
			SupersededByID string `json:"superseded_by_id"`
		} `json:"previous"`
		Successor struct {
			Status       string `json:"status"`
			SupersedesID string `json:"supersedes_id"`
		} `json:"successor"`
	}
	decode(result, &superseded)
	if superseded.Previous.Status != "superseded" || superseded.Previous.SupersededByID != second.Decision.ID ||
		superseded.Successor.Status != "accepted" || superseded.Successor.SupersedesID != first.Decision.ID {
		t.Fatalf("supersede result = %+v", superseded)
	}

	const releaseID = "0190a219-7c00-7000-8000-0000000000e1"
	releases := filepath.Join(root, ".dyad", "releases")
	if err := os.MkdirAll(releases, 0o755); err != nil {
		t.Fatal(err)
	}
	release := "---\nschema: dyad/release@1\nid: " + releaseID + "\nname: Preview\nversion_tag: v1.0.0-preview.1\nstatus: planned\ntask_ids: []\nquestion_ids: []\nforced: false\ncut_at: null\ngit_commit: \"\"\ngit_tag: \"\"\ngit_remote_url: \"\"\ncreated_at: \"2026-12-06T00:00:00Z\"\nupdated_at: \"2026-12-06T00:00:00Z\"\n---\n"
	if err := os.WriteFile(filepath.Join(releases, "preview.md"), []byte(release), 0o644); err != nil {
		t.Fatal(err)
	}
	requireToolOK(t, callTool(t, session, ctx, "raise_open_question", raiseQuestionInput{Path: root, Question: "Ship without warning?", Context: "Blocks the cut.", Priority: "critical", ReleaseID: releaseID}))
	if got := callTool(t, session, ctx, "cut_release", cutReleaseInput{Path: root, ReleaseID: releaseID}); !got.IsError {
		t.Fatal("cut_release should fail while a critical blocker is open")
	}
	requireToolOK(t, callTool(t, session, ctx, "check_release_questions", checkReleaseInput{Path: root, ReleaseID: releaseID, Force: true}))
	result = callTool(t, session, ctx, "cut_release", cutReleaseInput{Path: root, ReleaseID: releaseID, GitCommit: "abc123", GitTag: "v1.0.0-preview.1"})
	requireToolOK(t, result)
	var cut struct {
		Status    string `json:"status"`
		CutAt     string `json:"cut_at"`
		GitCommit string `json:"git_commit"`
	}
	decode(result, &cut)
	if cut.Status != "cut" || cut.CutAt == "" || cut.GitCommit != "abc123" {
		t.Fatalf("cut_release result = %+v", cut)
	}
	if got := callTool(t, session, ctx, "archive_tasks", archiveTasksInput{Path: root, AllTerminal: true, Apply: true}); !got.IsError {
		t.Fatal("archive_tasks with apply but without confirm should fail")
	}
	requireToolOK(t, callTool(t, session, ctx, "validate_workspace", workspaceInput{Path: root}))
}
func TestWorkflowPrompts(t *testing.T) {
	root := initWorkspace(t)
	session, ctx := connectServer(t, nil)
	requireToolOK(t, callTool(t, session, ctx, "workspace", input{Operation: "init", Arguments: []string{root}}))

	listing, err := session.ListPrompts(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{promptPlan: false, promptExecute: false, promptDecide: false}
	for _, prompt := range listing.Prompts {
		if _, ok := want[prompt.Name]; ok {
			want[prompt.Name] = true
		}
	}
	for name, found := range want {
		if !found {
			t.Fatalf("missing prompt %q", name)
		}
	}

	for _, tc := range []struct {
		name    string
		args    map[string]string
		needle  string
		request string
	}{
		{promptPlan, map[string]string{"requirements": "Ship the preview"}, "dyad plan", "Ship the preview"},
		{promptExecute, map[string]string{"change": "Fix the crash"}, "execute loop", "Fix the crash"},
		{promptDecide, map[string]string{"question": "SQLite or file?"}, "dyad decide", "SQLite or file?"},
	} {
		result, err := session.GetPrompt(ctx, &sdk.GetPromptParams{Name: tc.name, Arguments: tc.args})
		if err != nil {
			t.Fatalf("get prompt %s: %v", tc.name, err)
		}
		if len(result.Messages) == 0 {
			t.Fatalf("prompt %s returned no messages", tc.name)
		}
		text, ok := result.Messages[0].Content.(*sdk.TextContent)
		if !ok {
			t.Fatalf("prompt %s content type %T", tc.name, result.Messages[0].Content)
		}
		if !strings.Contains(text.Text, tc.needle) || !strings.Contains(text.Text, tc.request) {
			t.Fatalf("prompt %s missing expected text\n---\n%s", tc.name, text.Text)
		}
	}

	if _, err := session.GetPrompt(ctx, &sdk.GetPromptParams{Name: promptExecute, Arguments: map[string]string{}}); err == nil {
		t.Fatal("execute prompt without required change argument should fail")
	}
	if _, err := session.GetPrompt(ctx, &sdk.GetPromptParams{Name: promptExecute, Arguments: map[string]string{"change": "Fix it", "task_id": "not-a-uuid"}}); err == nil {
		t.Fatal("execute prompt with invalid task_id should fail")
	}
	if _, err := session.GetPrompt(ctx, &sdk.GetPromptParams{Name: "dyad missing"}); err == nil {
		t.Fatal("unknown prompt should fail")
	}
}

func TestResourcesAndSubscribe(t *testing.T) {
	root := initWorkspace(t)
	restore := setResourceRoot(func() string { return root })
	t.Cleanup(restore)

	updated := make(chan string, 8)
	// Legacy protocol: resources/subscribe is a plain request/response and
	// updates arrive as notifications/resources/updated. The new protocol
	// routes Subscribe through a long-lived subscriptions/listen stream.
	session, ctx := connectServerVersion(t, &sdk.ClientOptions{
		ResourceUpdatedHandler: func(_ context.Context, req *sdk.ResourceUpdatedNotificationRequest) {
			select {
			case updated <- req.Params.URI:
			default:
			}
		},
	}, &sdk.ClientSessionOptions{ProtocolVersion: "2025-06-18"})
	requireToolOK(t, callTool(t, session, ctx, "workspace", input{Operation: "init", Arguments: []string{root}}))
	// dyad://ready reads through the coordination handle; bootstrap first.
	requireToolOK(t, callTool(t, session, ctx, "coordination", input{Operation: "coord init", Arguments: []string{root, "--confirm-no-prior-workers"}}))

	resources, err := session.ListResources(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantResources := map[string]bool{resourceWorkspace: false, resourceReady: false, resourceQuestions: false}
	for _, resource := range resources.Resources {
		if _, ok := wantResources[resource.URI]; ok {
			wantResources[resource.URI] = true
		}
	}
	for uri, found := range wantResources {
		if !found {
			t.Fatalf("missing resource %s", uri)
		}
	}
	templates, err := session.ListResourceTemplates(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	foundTemplate := false
	for _, template := range templates.ResourceTemplates {
		if template.URITemplate == resourceTaskPrefix+"{id}" {
			foundTemplate = true
		}
	}
	if !foundTemplate {
		t.Fatalf("missing task resource template: %+v", templates.ResourceTemplates)
	}

	for _, uri := range []string{resourceWorkspace, resourceReady, resourceQuestions} {
		result, err := session.ReadResource(ctx, &sdk.ReadResourceParams{URI: uri})
		if err != nil {
			t.Fatalf("read %s: %v", uri, err)
		}
		if len(result.Contents) == 0 || result.Contents[0].Text == "" {
			t.Fatalf("empty content for %s", uri)
		}
	}

	result := callTool(t, session, ctx, "prepare_task", prepareTaskInput{Path: root, Title: "Resource probe", Criteria: []string{"Probe done."}})
	requireToolOK(t, result)
	encoded, _ := json.Marshal(result.StructuredContent)
	var prepared struct {
		Task struct {
			ID string `json:"id"`
		} `json:"task"`
	}
	if err := json.Unmarshal(encoded, &prepared); err != nil || prepared.Task.ID == "" {
		t.Fatalf("prepare result: %s: %v", encoded, err)
	}
	taskURI := resourceTaskPrefix + prepared.Task.ID
	read, err := session.ReadResource(ctx, &sdk.ReadResourceParams{URI: taskURI})
	if err != nil {
		t.Fatalf("read task resource: %v", err)
	}
	if len(read.Contents) == 0 || !strings.Contains(read.Contents[0].Text, prepared.Task.ID) {
		t.Fatalf("task resource content: %+v", read.Contents)
	}
	if _, err := session.ReadResource(ctx, &sdk.ReadResourceParams{URI: resourceTaskPrefix + "not-a-uuid"}); err == nil {
		t.Fatal("task resource with invalid ID should fail")
	}

	if err := session.Subscribe(ctx, &sdk.SubscribeParams{URI: taskURI}); err != nil {
		t.Fatalf("subscribe task: %v", err)
	}
	if err := session.Subscribe(ctx, &sdk.SubscribeParams{URI: "dyad://missing"}); err == nil {
		t.Fatal("subscribe unknown URI should fail")
	}
	// Let the watcher seed digests before editing.
	time.Sleep(600 * time.Millisecond)
	taskPath := filepath.Join(root, ".dyad", "tasks", "resource-probe.md")
	current, err := os.ReadFile(taskPath)
	if err != nil {
		t.Fatal(err)
	}
	edited := []byte(strings.Replace(string(current), "satisfied: false", "satisfied: true", 1))
	if err := os.WriteFile(taskPath, edited, 0o644); err != nil {
		t.Fatal(err)
	}
	waitCtx, cancelWait := context.WithTimeout(ctx, 30*time.Second)
	defer cancelWait()
	for {
		select {
		case uri := <-updated:
			if uri == taskURI {
				goto notified
			}
		case <-waitCtx.Done():
			t.Fatalf("timed out waiting for resource update notification: %v", waitCtx.Err())
		}
	}
notified:
	if err := session.Unsubscribe(ctx, &sdk.UnsubscribeParams{URI: taskURI}); err != nil {
		t.Fatalf("unsubscribe: %v", err)
	}
}

// Regression test for the load-bearing audit gap: subscribing to
// dyad://questions/open must fire on a body-only append to a question file.
// The watcher used to digest the served CLI projection (parsed fields only),
// so body bytes never moved the digest and no notification ever fired.
func TestQuestionsResourceNotifiesOnBodyAppend(t *testing.T) {
	root := initWorkspace(t)
	restore := setResourceRoot(func() string { return root })
	t.Cleanup(restore)

	updated := make(chan string, 8)
	session, ctx := connectServerVersion(t, &sdk.ClientOptions{
		ResourceUpdatedHandler: func(_ context.Context, req *sdk.ResourceUpdatedNotificationRequest) {
			select {
			case updated <- req.Params.URI:
			default:
			}
		},
	}, &sdk.ClientSessionOptions{ProtocolVersion: "2025-06-18"})
	// Legacy protocol sessions still serve the typed tools used for setup.
	requireToolOK(t, callTool(t, session, ctx, "workspace", input{Operation: "init", Arguments: []string{root}}))
	requireToolOK(t, callTool(t, session, ctx, "raise_open_question", raiseQuestionInput{
		Path: root, Question: "Watcher probe question?", Context: "Body append must notify.",
	}))

	if err := session.Subscribe(ctx, &sdk.SubscribeParams{URI: resourceQuestions}); err != nil {
		t.Fatalf("subscribe questions: %v", err)
	}
	// Let the watcher seed the baseline digest before editing.
	time.Sleep(700 * time.Millisecond)

	questionPath := filepath.Join(root, ".dyad", "questions", "watcher-probe-question.md")
	f, err := os.OpenFile(questionPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\nAppended body-only probe line.\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	waitCtx, cancelWait := context.WithTimeout(ctx, 30*time.Second)
	defer cancelWait()
	for {
		select {
		case uri := <-updated:
			if uri == resourceQuestions {
				goto notified
			}
		case <-waitCtx.Done():
			t.Fatalf("timed out waiting for questions body-append notification: %v", waitCtx.Err())
		}
	}
notified:
	if err := session.Unsubscribe(ctx, &sdk.UnsubscribeParams{URI: resourceQuestions}); err != nil {
		t.Fatalf("unsubscribe questions: %v", err)
	}
}
