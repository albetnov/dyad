package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
)

// This test exercises the v2 catalog and representative workflows through the
// same in-memory MCP client interface available to an agent. It does not model
// or claim to observe an LLM choosing tools.
func TestV2AgentAuditScenarios(t *testing.T) {
	server, _ := newTestServerVersion(t, "2")
	session := connectTestClient(t, server)
	workflowCalls := 0

	catalog, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	catalogJSON, err := json.Marshal(catalog.Tools)
	if err != nil {
		t.Fatalf("marshal tool catalog: %v", err)
	}
	toolByName := make(map[string]*mcpgo.Tool, len(catalog.Tools))
	for _, tool := range catalog.Tools {
		toolByName[tool.Name] = tool
	}
	for _, name := range []string{"list_tasks", "start_task", "list_decisions", "get_decision", "raise_open_question", "complete_task", "record_decision", "supersede_decision", "search"} {
		if toolByName[name] == nil {
			t.Fatalf("agent catalog is missing %q", name)
		}
	}
	if !strings.Contains(toolByName["start_task"].Description, "same call") || !strings.Contains(toolByName["start_task"].Description, "takeover=true") {
		t.Fatalf("start_task description omits returned context or takeover rule: %q", toolByName["start_task"].Description)
	}
	if !strings.Contains(toolByName["search"].Description, "prefixes with OR") || !strings.Contains(toolByName["search"].Description, "refine broad results") {
		t.Fatalf("search description omits query guidance: %q", toolByName["search"].Description)
	}

	// 1. Discover an existing task, then start it in one call that returns its
	// execution context, so the agent need not immediately fetch a second bundle.
	created := auditCall[createTaskV2Output](t, session, &workflowCalls, "create_task", map[string]any{
		"title": "Audit-agent discovery task", "description": "audit discovery marker",
	})
	discovered := auditCall[listTasksV2Output](t, session, &workflowCalls, "list_tasks", map[string]any{
		"statuses": []string{"unassigned"}, "limit": 10,
	})
	if !containsTaskSummary(discovered.Tasks, created.Task.ID) {
		t.Fatalf("list_tasks omitted created task %s: %+v", created.Task.ID, discovered.Tasks)
	}
	started := auditCall[executionBundleV2View](t, session, &workflowCalls, "start_task", map[string]any{
		"task_id": created.Task.ID, "agent_id": "audit-agent", "request_id": "audit-start-1",
	})
	if started.Task.Status != "in_progress" || started.Task.ClaimedBy != "audit-agent" {
		t.Fatalf("start_task result = %+v", started.Task)
	}
	if err := assertResponseUnderLimit(t, started, 24_000); err != nil {
		t.Fatal(err)
	}

	// 2. A competing claimant gets a structured conflict and can explicitly
	// recover with takeover=true.
	claimTask := auditCall[createTaskV2Output](t, session, &workflowCalls, "create_task", map[string]any{"title": "Audit-agent competing claim"})
	auditCall[executionBundleV2View](t, session, &workflowCalls, "start_task", map[string]any{
		"task_id": claimTask.Task.ID, "agent_id": "agent-a", "request_id": "audit-claim-a",
	})
	competing, err := auditRawCall(session, &workflowCalls, "start_task", map[string]any{
		"task_id": claimTask.Task.ID, "agent_id": "agent-b", "request_id": "audit-claim-b",
	})
	if err != nil || !competing.IsError {
		t.Fatalf("competing start = %+v, %v; want tool error", competing, err)
	}
	if got := toolErrorEnvelopeMap(competing); got["code"] != "conflict" {
		t.Fatalf("competing start error = %#v; want conflict", got)
	}
	takenOver := auditCall[executionBundleV2View](t, session, &workflowCalls, "start_task", map[string]any{
		"task_id": claimTask.Task.ID, "agent_id": "agent-b", "takeover": true, "request_id": "audit-claim-b-takeover",
	})
	if takenOver.Task.ClaimedBy != "agent-b" {
		t.Fatalf("takeover claimant = %q, want agent-b", takenOver.Task.ClaimedBy)
	}

	// 3. Retrieve the effective accepted decision list compactly, then hydrate
	// the selected record for the context needed to act on it.
	accepted := auditCall[decisionView](t, session, &workflowCalls, "record_decision", map[string]any{
		"request_id": "audit-decision-1", "title": "Audit retention rule", "decision": "Keep audit rows for one year.",
		"status": "accepted", "path_scopes": []string{"internal/audit/**"},
	})
	decisionPage := auditCall[listDomainV2Output](t, session, &workflowCalls, "list_decisions", map[string]any{
		"status": "accepted", "limit": 10,
	})
	if !containsDecisionSummary(decisionPage.Records, accepted.ID) {
		t.Fatalf("accepted decision missing from list: %+v", decisionPage.Records)
	}
	decisionDetail := auditCall[decisionView](t, session, &workflowCalls, "get_decision", map[string]any{"decision_id": accepted.ID})
	if decisionDetail.Decision != "Keep audit rows for one year." || len(decisionDetail.PathScopes) != 1 {
		t.Fatalf("decision detail lacks actionable context: %+v", decisionDetail)
	}

	// 4. An unresolved question is visible from the task bundle without
	// requiring a separate list/get round trip.
	question := auditCall[questionView](t, session, &workflowCalls, "raise_open_question", map[string]any{
		"question": "Should audit rows retain actor identifiers?", "context": "The retention rule leaves this unspecified.",
		"task_id": created.Task.ID, "priority": "high", "path_scopes": []string{"internal/audit/**"},
	})
	questionContext := auditCall[executionBundleV2View](t, session, &workflowCalls, "get_task_execution_bundle", map[string]any{"task_id": created.Task.ID})
	if question.Status != "open" || !containsQuestion(questionContext.Questions, question.ID) {
		t.Fatalf("open question not preserved in bundle: question=%+v bundle=%+v", question, questionContext.Questions)
	}

	// 5. Completion with unmet criteria is an actionable rejected operation;
	// state stays in progress and the same task can be completed after reporting
	// the verified criterion.
	incomplete := auditCall[createTaskV2Output](t, session, &workflowCalls, "create_task", map[string]any{
		"title": "Audit-agent completion", "acceptance_criteria": []map[string]any{{"text": "retention behavior verified"}},
	})
	auditCall[executionBundleV2View](t, session, &workflowCalls, "start_task", map[string]any{
		"task_id": incomplete.Task.ID, "request_id": "audit-completion-start",
	})
	failedCompletion, err := auditRawCall(session, &workflowCalls, "complete_task", map[string]any{
		"task_id": incomplete.Task.ID, "summary": "done", "request_id": "audit-completion",
	})
	if err != nil || !failedCompletion.IsError {
		t.Fatalf("incomplete completion = %+v, %v; want tool error", failedCompletion, err)
	}
	if got := toolErrorEnvelopeMap(failedCompletion); got["code"] != "unmet_criteria" || got["retryable"] != false {
		t.Fatalf("incomplete completion error = %#v", got)
	}
	stillActive := auditCall[taskView](t, session, &workflowCalls, "get_task", map[string]any{"task_id": incomplete.Task.ID})
	if stillActive.Status != "in_progress" {
		t.Fatalf("task after rejected completion = %q", stillActive.Status)
	}
	completed := auditCall[taskView](t, session, &workflowCalls, "complete_task", map[string]any{
		"task_id": incomplete.Task.ID, "summary": "retention behavior verified", "request_id": "audit-completion",
		"acceptance_criteria": []map[string]any{{"text": "retention behavior verified", "satisfied": true}},
	})
	if completed.Status != "done" {
		t.Fatalf("recovered completion status = %q", completed.Status)
	}

	// 6. Replacing an accepted ADR records the new one and links the old one as
	// superseded. Accepted records are not edited in place.
	replacement := auditCall[decisionView](t, session, &workflowCalls, "record_decision", map[string]any{
		"request_id": "audit-decision-replacement", "title": "Updated audit retention rule",
		"decision": "Keep audit rows for two years.", "status": "accepted", "supersedes_id": accepted.ID,
	})
	oldDecision := auditCall[decisionView](t, session, &workflowCalls, "get_decision", map[string]any{"decision_id": accepted.ID})
	if replacement.Status != "accepted" || oldDecision.Status != "superseded" || oldDecision.SupersededByID != replacement.ID {
		t.Fatalf("supersession chain = old %+v, new %+v", oldDecision, replacement)
	}

	// 7. A mistaken identifier returns a typed not-found error. The agent can
	// recover by listing records and using the discovered project-local ID.
	missing, err := auditRawCall(session, &workflowCalls, "get_task", map[string]any{"task_id": "TSK-9999"})
	if err != nil || !missing.IsError || toolErrorEnvelopeMap(missing)["code"] != "not_found" {
		t.Fatalf("unknown task result = %+v, %v", missing, err)
	}
	knownTasks := auditCall[listTasksV2Output](t, session, &workflowCalls, "list_tasks", map[string]any{
		"statuses": []string{"done"}, "limit": 10,
	})
	if !containsTaskSummary(knownTasks.Tasks, incomplete.Task.ID) {
		t.Fatalf("recovery list omitted completed task: %+v", knownTasks.Tasks)
	}
	recovered := auditCall[taskView](t, session, &workflowCalls, "get_task", map[string]any{"task_id": incomplete.Task.ID})
	if recovered.Status != "done" {
		t.Fatalf("recovered task status = %q", recovered.Status)
	}

	// 8. Broad OR terms produce ambiguous matches; distinctive terms narrow the
	// result. Queries beyond the implementation's 16 distinct-term limit use
	// only their first 16 terms, so moving the useful term forward recovers.
	auditCall[createTaskV2Output](t, session, &workflowCalls, "create_task", map[string]any{
		"title": "Credential token rotation", "description": "one time token replacement",
	})
	auditCall[createTaskV2Output](t, session, &workflowCalls, "create_task", map[string]any{
		"title": "Credential endpoint routing", "description": "route requests to credential servers",
	})
	broad := auditCall[searchV2Output](t, session, &workflowCalls, "search", map[string]any{"query": "credential", "kind": "task", "limit": 10})
	if len(broad.Results) < 2 {
		t.Fatalf("ambiguous search should return both credential tasks: %+v", broad.Results)
	}
	narrow := auditCall[searchV2Output](t, session, &workflowCalls, "search", map[string]any{"query": "rotation", "kind": "task", "limit": 10})
	if len(narrow.Results) != 1 || narrow.Results[0].Title != "Credential token rotation" {
		t.Fatalf("distinctive query did not refine results: %+v", narrow.Results)
	}
	tooManyTerms := strings.Join([]string{"unused01", "unused02", "unused03", "unused04", "unused05", "unused06", "unused07", "unused08", "unused09", "unused10", "unused11", "unused12", "unused13", "unused14", "unused15", "unused16", "rotation"}, " ")
	truncated := auditCall[searchV2Output](t, session, &workflowCalls, "search", map[string]any{"query": tooManyTerms, "kind": "task", "limit": 10})
	if len(truncated.Results) != 0 {
		t.Fatalf("17-term query unexpectedly matched on ignored trailing term: %+v", truncated.Results)
	}
	trimmed := auditCall[searchV2Output](t, session, &workflowCalls, "search", map[string]any{"query": "rotation unused01", "kind": "task", "limit": 10})
	if len(trimmed.Results) != 1 || trimmed.Results[0].Title != "Credential token rotation" {
		t.Fatalf("reduced query did not recover the match: %+v", trimmed.Results)
	}
	if err := assertResponseUnderLimit(t, truncated, 12_000); err != nil {
		t.Fatal(err)
	}

	if workflowCalls < 20 {
		t.Fatalf("workflow call accounting unexpectedly low: %d", workflowCalls)
	}
	t.Logf("v2 agent audit: tools=%d catalog_json_bytes=%d workflow_calls=%d start_response_bytes=%d ambiguous_results=%d reduced_results=%d excessive_terms=17 excessive_results=%d", len(catalog.Tools), len(catalogJSON), workflowCalls, mustJSONSize(t, started), len(broad.Results), len(narrow.Results), len(truncated.Results))
}

func auditRawCall(session *mcpgo.ClientSession, calls *int, name string, args map[string]any) (*mcpgo.CallToolResult, error) {
	(*calls)++
	return session.CallTool(context.Background(), &mcpgo.CallToolParams{Name: name, Arguments: args})
}

func auditCall[T any](t *testing.T, session *mcpgo.ClientSession, calls *int, name string, args map[string]any) T {
	t.Helper()
	result, err := auditRawCall(session, calls, name, args)
	if err != nil {
		t.Fatalf("CallTool(%s): %v", name, err)
	}
	if result.IsError {
		t.Fatalf("CallTool(%s) error result: %s", name, toolText(t, result))
	}
	data, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatalf("marshal %s response: %v", name, err)
	}
	var output T
	if err := json.Unmarshal(data, &output); err != nil {
		t.Fatalf("decode %s response %s: %v", name, data, err)
	}
	return output
}

func toolErrorEnvelopeMap(result *mcpgo.CallToolResult) map[string]any {
	if envelope, ok := result.StructuredContent.(map[string]any); ok {
		return envelope
	}
	return nil
}

func assertResponseUnderLimit(t *testing.T, value any, limit int) error {
	t.Helper()
	size := mustJSONSize(t, value)
	if size > limit {
		return fmt.Errorf("response encoded to %d bytes, over test guard %d", size, limit)
	}
	return nil
}

func mustJSONSize(t *testing.T, value any) int {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal size sample: %v", err)
	}
	return len(data)
}

func containsTaskSummary(tasks []taskSummaryView, id string) bool {
	for _, item := range tasks {
		if item.ID == id {
			return true
		}
	}
	return false
}

func containsDecisionSummary(records []domainRecordSummary, id string) bool {
	for _, item := range records {
		if item.ID == id {
			return true
		}
	}
	return false
}

func containsQuestion(questions []questionView, id string) bool {
	for _, item := range questions {
		if item.ID == id {
			return true
		}
	}
	return false
}
