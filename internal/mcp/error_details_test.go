package mcp

import (
	"context"
	"fmt"
	"testing"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestStructuredErrorsUseTypedTaskDetails(t *testing.T) {
	result := structuredToolError(fmt.Errorf("complete: %w", &task.UnmetCriterionError{Criterion: "verify: login"}))
	unmet := result.StructuredContent.(toolErrorEnvelope)
	if unmet.Details["unmet_criteria"] != "verify: login" {
		t.Fatalf("criterion details = %#v", unmet.Details)
	}
	result = structuredToolError(fmt.Errorf("update: %w", &task.TransitionError{Current: task.StatusDone, Target: task.StatusInProgress}))
	transition := result.StructuredContent.(toolErrorEnvelope)
	if transition.Details["current_state"] != "done" {
		t.Fatalf("transition details = %#v", transition.Details)
	}
	result = structuredToolError(fmt.Errorf("%w: done -> in_progress", core.ErrInvalidTransition))
	if details := result.StructuredContent.(toolErrorEnvelope).Details; details != nil {
		t.Fatalf("untyped transition acquired task details: %#v", details)
	}
}

func TestV2CompoundWritesRequireWorkflowService(t *testing.T) {
	server, _ := newTestServer(t)
	server.SetWorkflowService(nil)
	session := connectTestClient(t, server)
	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"create_task", map[string]any{"title": "do not create", "start": true, "request_id": "create"}},
		{"start_task", map[string]any{"task_id": "TSK-1", "request_id": "start"}},
		{"complete_task", map[string]any{"task_id": "TSK-1", "summary": "done", "request_id": "complete"}},
		{"reopen_task", map[string]any{"task_id": "TSK-1", "reason": "reopen", "request_id": "reopen"}},
		{"record_decision", map[string]any{"title": "do not create", "decision": "rule", "request_id": "decision"}},
	} {
		result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{Name: tc.name, Arguments: tc.args})
		if err != nil || !result.IsError {
			t.Fatalf("%s without workflow service = %+v, %v", tc.name, result, err)
		}
		if envelope, ok := result.StructuredContent.(map[string]any); !ok || envelope["code"] != "internal" {
			t.Fatalf("%s error = %#v", tc.name, result.StructuredContent)
		}
	}
	listed := callTool[listTasksV2Output](t, session, "list_tasks", map[string]any{})
	if len(listed.Tasks) != 0 {
		t.Fatalf("failed compound write created tasks: %+v", listed.Tasks)
	}
}

func TestInternalRecordHydrationProjectErrorsAreStructured(t *testing.T) {
	server, _ := newTestServer(t)
	_, result, err := server.getRecords(context.Background(), nil, getRecordsInput{Records: []recordReference{{Kind: "task", ID: "TSK-1", ProjectID: "bad"}}})
	if err != nil {
		t.Fatalf("internal record hydration error = %v", err)
	}
	if len(result.Results) != 1 || result.Results[0].Code != "invalid_input" || result.Results[0].Retryable == nil || *result.Results[0].Retryable {
		t.Fatalf("hydration project error = %+v", result.Results)
	}
}

func TestV2SchemaRejectsInvalidBounds(t *testing.T) {
	server, _ := newTestServer(t)
	session := connectTestClient(t, server)
	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"start_task", map[string]any{"task_id": "TSK-1", "request_id": ""}},
		{"search", map[string]any{"query": "task", "limit": 101}},
	} {
		result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{Name: tc.name, Arguments: tc.args})
		if err != nil || !result.IsError {
			t.Fatalf("%s accepted invalid arguments: %+v, %v", tc.name, result, err)
		}
		if envelope, ok := result.StructuredContent.(map[string]any); !ok || envelope["code"] != "invalid_input" {
			t.Fatalf("%s error = %#v", tc.name, result.StructuredContent)
		}
	}
}
