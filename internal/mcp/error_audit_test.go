package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/core"
	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestV2ErrorCodesAndRetryabilityAreStable(t *testing.T) {
	tests := []struct {
		name      string
		err       error
		code      string
		retryable bool
		recovery  string
	}{
		{name: "not found", err: fmt.Errorf("load task: %w", core.ErrNotFound), code: "not_found", recovery: "verify the identifier and project_id"},
		{name: "conflict", err: fmt.Errorf("claim task: %w", core.ErrConflict), code: "conflict", recovery: "review the claim"},
		{name: "invalid transition", err: fmt.Errorf("update task: %w", core.ErrInvalidTransition), code: "invalid_transition", recovery: "inspect the record's current state"},
		{name: "invalid input", err: fmt.Errorf("parse request: %w", core.ErrInvalidInput), code: "invalid_input", recovery: "correct the named argument"},
		{name: "unmet criteria", err: fmt.Errorf("complete task: %w", core.ErrUnmetCriteria), code: "unmet_criteria", recovery: "update the acceptance criteria"},
		{name: "invalid cursor", err: fmt.Errorf("page tasks: %w", errInvalidCursor), code: "invalid_cursor", recovery: "restart the list or search call"},
		{name: "internal", err: errors.New("sqlite: locked"), code: "internal", retryable: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result := structuredToolErrorV2(tc.err)
			if !result.IsError {
				t.Fatal("structured tool error is not marked as an error")
			}
			envelope, ok := result.StructuredContent.(toolErrorEnvelope)
			if !ok {
				t.Fatalf("structured content has type %T, want toolErrorEnvelope", result.StructuredContent)
			}
			if envelope.Code != tc.code || envelope.Retryable != tc.retryable {
				t.Fatalf("error metadata = (%q, %t), want (%q, %t)", envelope.Code, envelope.Retryable, tc.code, tc.retryable)
			}
			if envelope.Message == "" {
				t.Fatal("error message is empty")
			}
			if tc.recovery != "" && (!strings.Contains(envelope.Message, " Next: ") || !strings.Contains(envelope.Message, tc.recovery)) {
				t.Fatalf("v2 error has no actionable recovery: %q", envelope.Message)
			}
			if tc.code == "internal" && strings.Contains(envelope.Message, "Next:") {
				t.Fatalf("internal failure received potentially misleading recovery guidance: %q", envelope.Message)
			}
			if len(result.Content) != 1 {
				t.Fatalf("error content count = %d, want 1", len(result.Content))
			}
			content, ok := result.Content[0].(*mcpgo.TextContent)
			if !ok {
				t.Fatalf("error content has type %T, want text content", result.Content[0])
			}
			var textEnvelope toolErrorEnvelope
			if err := json.Unmarshal([]byte(content.Text), &textEnvelope); err != nil {
				t.Fatalf("decode text error envelope: %v", err)
			}
			if textEnvelope.Code != envelope.Code || textEnvelope.Message != envelope.Message || textEnvelope.Retryable != envelope.Retryable {
				t.Fatalf("text and structured errors differ: text=%+v structured=%+v", textEnvelope, envelope)
			}
			if tc.code == "internal" && envelope.Message != "internal operation failed" {
				t.Fatalf("internal error leaked details: %q", envelope.Message)
			}
		})
	}
}

func TestLegacyStructuredErrorsDoNotReceiveV2RecoveryText(t *testing.T) {
	result := structuredToolError(fmt.Errorf("%w: search query is required", core.ErrInvalidInput))
	envelope, ok := result.StructuredContent.(toolErrorEnvelope)
	if !ok {
		t.Fatalf("structured content has type %T, want toolErrorEnvelope", result.StructuredContent)
	}
	if envelope.Code != "invalid_input" || !strings.Contains(envelope.Message, "search query is required") {
		t.Fatalf("legacy error = %+v", envelope)
	}
	if strings.Contains(envelope.Message, "Next:") {
		t.Fatalf("legacy error contains v2 recovery text: %q", envelope.Message)
	}
}

func TestV2ToolCallAddsRecoveryToSchemaError(t *testing.T) {
	server, _ := newTestServerVersion(t, "2")
	session := connectTestClient(t, server)
	result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name:      "list_tasks",
		Arguments: map[string]any{"limit": 101},
	})
	if err != nil {
		t.Fatalf("list_tasks with invalid limit: %v", err)
	}
	if !result.IsError {
		t.Fatalf("list_tasks accepted invalid limit: %+v", result)
	}
	envelope, ok := result.StructuredContent.(map[string]any)
	if !ok {
		t.Fatalf("structured content has type %T, want map[string]any", result.StructuredContent)
	}
	if envelope["code"] != "invalid_input" {
		t.Fatalf("schema error code = %v, want invalid_input", envelope["code"])
	}
	message, _ := envelope["message"].(string)
	if !strings.Contains(message, "Next: correct the named argument") {
		t.Fatalf("schema error has no v2 recovery guidance: %q", message)
	}
}
