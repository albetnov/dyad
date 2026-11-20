package mcp

import (
	"context"
	"testing"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
)

// This exercises the v2 contract as an agent sees it: find work, start it,
// surface and resolve uncertainty, recover from a rejected completion, and
// search the resulting ledger with a continuation cursor.
func TestV2AgentWorkflowSearchQuestionLifecycleAndRecovery(t *testing.T) {
	server, _ := newTestServerVersion(t, "2")
	session := connectTestClient(t, server)

	created := callTool[createTaskV2Output](t, session, "create_task", map[string]any{
		"title":       "Refresh token rotation",
		"description": "nimbus lifecycle for refresh token renewal",
		"acceptance_criteria": []map[string]any{
			{"text": "rotation behavior is verified", "satisfied": false},
		},
	})
	if created.Task.ID == "" || created.Task.Status != "unassigned" {
		t.Fatalf("created task = %+v", created.Task)
	}

	// Discovery results contain the identifier needed for the lifecycle call.
	discovered := callTool[listTasksV2Output](t, session, "list_tasks", map[string]any{
		"statuses": []string{"unassigned"}, "limit": 10,
	})
	if len(discovered.Tasks) != 1 || discovered.Tasks[0].ID != created.Task.ID {
		t.Fatalf("discovered tasks = %+v", discovered.Tasks)
	}
	started := callTool[executionBundleV2View](t, session, "start_task", map[string]any{
		"task_id": created.Task.ID, "agent_id": "agent-one", "request_id": "agent-flow-start",
	})
	if started.Task.Status != "in_progress" || started.Task.ClaimedBy != "agent-one" {
		t.Fatalf("start result = %+v", started.Task)
	}

	question := callTool[questionView](t, session, "raise_open_question", map[string]any{
		"question":    "Can nimbus refresh tokens rotate without invalidating active sessions?",
		"context":     "The compatibility behavior is unclear.",
		"task_id":     created.Task.ID,
		"path_scopes": []string{"auth/**"},
		"priority":    "high",
	})
	if question.Status != "open" || question.TaskID != created.Task.ID || len(question.PathScopes) != 1 {
		t.Fatalf("raised question = %+v", question)
	}
	bundle := callTool[executionBundleV2View](t, session, "get_task_execution_bundle", map[string]any{"task_id": created.Task.ID})
	if len(bundle.Questions) != 1 || bundle.Questions[0].ID != question.ID {
		t.Fatalf("task context did not surface the open question: %+v", bundle.Questions)
	}

	// An incomplete completion is a recoverable tool error and must leave the
	// task in progress so the agent can retry with its verified criterion.
	failed, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name: "complete_task",
		Arguments: map[string]any{
			"task_id": created.Task.ID, "request_id": "agent-flow-complete",
			"summary": "rotation verified",
		},
	})
	if err != nil || !failed.IsError {
		t.Fatalf("incomplete completion = %+v, %v; want tool error", failed, err)
	}
	if envelope, ok := failed.StructuredContent.(map[string]any); !ok || envelope["code"] != "unmet_criteria" || envelope["retryable"] != false {
		t.Fatalf("incomplete completion error = %#v", failed.StructuredContent)
	}
	stillActive := callTool[taskView](t, session, "get_task", map[string]any{"task_id": created.Task.ID})
	if stillActive.Status != "in_progress" {
		t.Fatalf("task after rejected completion = %q, want in_progress", stillActive.Status)
	}
	completionArgs := map[string]any{
		"task_id": created.Task.ID, "request_id": "agent-flow-complete",
		"summary":             "rotation behavior verified",
		"acceptance_criteria": []map[string]any{{"text": "rotation behavior is verified", "satisfied": true}},
	}
	completed := callTool[taskView](t, session, "complete_task", completionArgs)
	replayed := callTool[taskView](t, session, "complete_task", completionArgs)
	if completed.Status != "done" || replayed.Status != "done" || completed.UpdatedAt != replayed.UpdatedAt {
		t.Fatalf("completion/replay = %+v / %+v", completed, replayed)
	}

	resolved := callTool[resolveOpenQuestionOutput](t, session, "resolve_open_question", map[string]any{
		"question_id":  question.ID,
		"decision":     "Rotate refresh tokens while preserving active sessions through a bounded overlap window.",
		"consequences": "Clients must accept the prior token briefly during rotation.",
	})
	if resolved.Question.Status != "resolved" || resolved.Question.ResolutionDecisionID != resolved.Decision.ID || resolved.Decision.Status != "accepted" {
		t.Fatalf("question resolution = %+v", resolved)
	}

	// Multiple matching record types exercise cursor paging. A bad cursor/filter
	// combination should fail cleanly, after which the original cursor remains
	// usable for recovery.
	for _, title := range []string{"nimbus retry notes", "nimbus recovery path"} {
		callTool[createTaskV2Output](t, session, "create_task", map[string]any{"title": title, "description": "nimbus workflow"})
	}
	first := callTool[searchV2Output](t, session, "search", map[string]any{
		"query": "nimbus", "limit": 1, "include_records": true,
	})
	if len(first.Results) != 1 || first.NextCursor == "" || len(first.Records) != 1 || first.Records[0].Error != "" {
		t.Fatalf("first search page = %+v", first)
	}
	badCursor, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name: "search", Arguments: map[string]any{"query": "unrelated", "limit": 1, "cursor": first.NextCursor},
	})
	if err != nil || !badCursor.IsError {
		t.Fatalf("search cursor with changed query = %+v, %v; want tool error", badCursor, err)
	}
	seen := map[string]bool{first.Results[0].ID: true}
	cursor := first.NextCursor
	for cursor != "" {
		page := callTool[searchV2Output](t, session, "search", map[string]any{"query": "nimbus", "limit": 1, "cursor": cursor})
		if len(page.Results) != 1 {
			t.Fatalf("search page = %+v", page)
		}
		seen[page.Results[0].ID] = true
		cursor = page.NextCursor
	}
	if len(seen) < 4 || !seen[question.ID] || !seen[created.Task.ID] {
		t.Fatalf("paged search omitted workflow records: seen=%v question=%s task=%s", seen, question.ID, created.Task.ID)
	}
}
