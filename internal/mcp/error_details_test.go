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
	server, _ := newTestServerVersion(t, "2")
	server.SetWorkflowService(nil)
	session := connectTestClient(t, server)
	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"create_task", map[string]any{"title": "do not create", "start": true, "request_id": "create"}},
		{"start_task", map[string]any{"task_id": "TSK-1", "request_id": "start"}},
		{"complete_task", map[string]any{"task_id": "TSK-1", "summary": "done", "request_id": "complete"}},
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
	batch := callTool[createTasksV2Output](t, session, "create_tasks", map[string]any{"tasks": []any{map[string]any{"title": "do not create", "start": true, "request_id": "batch"}}})
	if len(batch.Results) != 1 || batch.Results[0].Code != "internal" || batch.Results[0].Error != "internal operation failed" {
		t.Fatalf("batch exposed internal error: %+v", batch.Results)
	}
}

func TestV2BatchReadProjectErrorsAreStructured(t *testing.T) {
	server, _ := newTestServerVersion(t, "2")
	session := connectTestClient(t, server)
	result := callTool[getRecordsOutput](t, session, "get_records", map[string]any{"records": []any{map[string]any{"kind": "task", "id": "TSK-1", "project_id": "bad"}}})
	if len(result.Results) != 1 || result.Results[0].Code != "invalid_input" || result.Results[0].Retryable == nil || *result.Results[0].Retryable {
		t.Fatalf("batch read error = %+v", result.Results)
	}
}

func TestV2SchemaRejectsInvalidBounds(t *testing.T) {
	server, _ := newTestServerVersion(t, "2")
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
