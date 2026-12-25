package mcp

import (
	"encoding/json"
	"testing"
)

func TestTypedToolsAcceptTaskPath(t *testing.T) {
	root := initWorkspace(t)
	session, ctx := connectServer(t, nil)
	requireToolOK(t, callTool(t, session, ctx, "workspace", input{Operation: "init", Arguments: []string{root}}))

	result := callTool(t, session, ctx, "prepare_task", prepareTaskInput{Path: root, Title: "Path ref probe", Criteria: []string{"Probe done."}})
	requireToolOK(t, result)
	encoded, _ := json.Marshal(result.StructuredContent)
	var prepared struct {
		Task struct {
			ID   string `json:"id"`
			Path string `json:"path"`
		} `json:"task"`
	}
	if err := json.Unmarshal(encoded, &prepared); err != nil || prepared.Task.Path == "" {
		t.Fatalf("prepare result: %s: %v", encoded, err)
	}

	requireToolOK(t, callTool(t, session, ctx, "coordination", input{Operation: "coord init", Arguments: []string{root, "--confirm-no-prior-workers"}}))

	// @-prefixed path form.
	result = callTool(t, session, ctx, "claim_task", claimInput{Path: root, TaskID: "@" + prepared.Task.Path})
	requireToolOK(t, result)
	encoded, _ = json.Marshal(result.StructuredContent)
	var lease struct {
		LeaseID string `json:"lease_id"`
		TaskID  string `json:"task_id"`
	}
	if err := json.Unmarshal(encoded, &lease); err != nil || lease.LeaseID == "" || lease.TaskID != prepared.Task.ID {
		t.Fatalf("claim by path: %s: %v", encoded, err)
	}

	// Bare path heartbeat/release.
	result = callTool(t, session, ctx, "heartbeat_task", heartbeatInput{Path: root, TaskID: prepared.Task.Path, LeaseID: lease.LeaseID})
	requireToolOK(t, result)
	result = callTool(t, session, ctx, "release_task", releaseInput{Path: root, TaskID: prepared.Task.Path, LeaseID: lease.LeaseID})
	requireToolOK(t, result)

	// resolve_context accepts a path and reports the canonical UUID.
	result = callTool(t, session, ctx, "resolve_context", contextInput{Path: root, TaskID: prepared.Task.Path})
	requireToolOK(t, result)

	// Invalid references still fail clearly.
	if got := callTool(t, session, ctx, "claim_task", claimInput{Path: root, TaskID: "not-a-uuid"}); !got.IsError {
		t.Fatal("claim with invalid reference should fail")
	}
	if got := callTool(t, session, ctx, "claim_task", claimInput{Path: root, TaskID: ".dyad/tasks/missing.md"}); !got.IsError {
		t.Fatal("claim with missing path should fail")
	}
}
