package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
	"gorm.io/gorm/logger"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/search"
	"github.com/albetnov/dyad/internal/store/sqlite"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/workflow"
)

var testNow = time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)

func testClock() core.Clock {
	return core.ClockFunc(func() time.Time { return testNow })
}

func newTestServer(t *testing.T) (*Server, *task.Service) {
	return newTestServerVersion(t, "1")
}

func newTestServerVersion(t *testing.T, apiVersion string) (*Server, *task.Service) {
	t.Helper()

	db, err := sqlite.Open(context.Background(), sqlite.Options{
		Path:   filepath.Join(t.TempDir(), "dyad.db"),
		Clock:  testClock(),
		Logger: logger.Discard,
	})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close database: %v", err)
		}
	})

	projectRepo := sqlite.NewProjectRepository(db.Gorm)
	for _, root := range []string{"/tmp/dyad-test-one", "/tmp/dyad-test-two"} {
		if _, err := projectRepo.Upsert(context.Background(), project.Project{Name: filepath.Base(root), RootPath: root}); err != nil {
			t.Fatalf("register test project: %v", err)
		}
	}

	decisionService := decision.NewService(sqlite.NewDecisionRepository(db.Gorm), testClock())
	releaseRepo := sqlite.NewReleaseRepository(db.Gorm)
	service := task.NewService(sqlite.NewTaskRepository(db.Gorm), decisionService, releaseRepo, testClock())
	questionService := question.NewService(sqlite.NewQuestionRepository(db.Gorm), service, releaseRepo, decisionService, testClock())
	releaseService := release.NewService(releaseRepo, questionService, testClock())
	attachmentService := attachment.NewService(
		sqlite.NewAttachmentRepository(db.Gorm),
		service,
		testClock(),
		filepath.Join(t.TempDir(), "attachments"),
	)
	searchService := search.NewService(sqlite.NewSearchRepository(db.Gorm))
	projectService := project.NewService(projectRepo)
	server := NewVersioned(context.Background(), apiVersion, core.ProjectID(1), projectService, service, decisionService, questionService, releaseService, attachmentService, searchService, nil)
	if apiVersion == "2" {
		server.SetWorkflowService(workflow.New(sqlite.NewWorkflowRunner(db.Gorm, testClock())))
	}
	return server, service
}

func connectTestClient(t *testing.T, server *Server) *mcpgo.ClientSession {
	t.Helper()

	client := mcpgo.NewClient(&mcpgo.Implementation{
		Name:    "test-harness",
		Version: "1.0",
	}, nil)

	serverTransport, clientTransport := mcpgo.NewInMemoryTransports()
	serverSession, err := server.SDK().Connect(context.Background(), serverTransport, nil)
	if err != nil {
		t.Fatalf("connect server: %v", err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })

	clientSession, err := client.Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatalf("connect client: %v", err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })

	return clientSession
}

func callTool[T any](t *testing.T, session *mcpgo.ClientSession, name string, arguments map[string]any) T {
	t.Helper()

	result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name:      name,
		Arguments: arguments,
	})
	if err != nil {
		t.Fatalf("CallTool(%s) error = %v", name, err)
	}
	if result.IsError {
		t.Fatalf("CallTool(%s) tool error = %s", name, toolText(t, result))
	}

	data, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structured content: %v", err)
	}

	var output T
	if err := json.Unmarshal(data, &output); err != nil {
		t.Fatalf("unmarshal structured content %s: %v", data, err)
	}
	return output
}

func toolText(t *testing.T, result *mcpgo.CallToolResult) string {
	t.Helper()

	for _, content := range result.Content {
		if text, ok := content.(*mcpgo.TextContent); ok {
			return text.Text
		}
	}
	return ""
}

func TestServerListsTools(t *testing.T) {
	server, _ := newTestServer(t)
	session := connectTestClient(t, server)

	result, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools() error = %v", err)
	}

	names := make(map[string]bool)
	for _, tool := range result.Tools {
		names[tool.Name] = true
	}
	for _, name := range []string{
		"create_task", "create_tasks",
		"list_tasks",
		"get_task_execution_bundle",
		"claim_task",
		"update_task", "update_tasks",
		"update_task_status",
		"delete_task", "delete_tasks",
		"raise_decision_request", "list_decisions", "get_decision",
		"update_decision_status", "supersede_decision",
		"raise_open_question", "list_questions", "get_question", "resolve_open_question",
		"search", "attach_file", "list_attachments", "get_attachment",
		"get_project", "update_project",
		"declare_release", "list_releases", "get_release", "cut_release",
	} {
		if !names[name] {
			t.Fatalf("tool %q not registered; got %+v", name, names)
		}
	}
}

func TestV2CatalogAndCompletionContract(t *testing.T) {
	server, service := newTestServerVersion(t, "2")
	session := connectTestClient(t, server)
	listing, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	tools := map[string]*mcpgo.Tool{}
	for _, tool := range listing.Tools {
		names[tool.Name] = true
		tools[tool.Name] = tool
	}
	for _, name := range []string{"start_task", "record_decision", "get_task", "complete_task"} {
		if !names[name] {
			t.Fatalf("v2 tool %q not registered", name)
		}
	}
	for _, name := range []string{"create_tasks", "update_tasks", "delete_tasks", "complete_tasks", "get_records"} {
		if names[name] {
			t.Fatalf("removed v2 tool %q is still registered", name)
		}
	}
	for _, name := range []string{"claim_task", "raise_decision_request"} {
		if names[name] {
			t.Fatalf("v1 tool %q leaked into v2 catalog", name)
		}
	}
	if tools["get_task"].Annotations == nil || !tools["get_task"].Annotations.ReadOnlyHint {
		t.Fatal("get_task missing read-only annotation")
	}
	if tools["start_task"].Annotations == nil || !tools["start_task"].Annotations.IdempotentHint {
		t.Fatal("start_task missing idempotency annotation")
	}
	if !strings.Contains(tools["start_task"].Description, "including the task bundle") {
		t.Fatalf("start_task description does not explain its execution context: %q", tools["start_task"].Description)
	}
	if got := inputEnum(tools["list_decisions"], "status"); len(got) != 4 || got[0] != "proposed" {
		t.Fatalf("v2 decision status enum = %v", got)
	}
	if got := inputArrayItemEnum(tools["list_tasks"], "statuses"); len(got) != 6 || got[0] != "unassigned" {
		t.Fatalf("v2 task statuses enum = %v", got)
	}
	invalid, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "list_decisions", Arguments: map[string]any{"status": "unknown"}})
	if err != nil {
		t.Fatal(err)
	}
	if !invalid.IsError {
		t.Fatal("invalid enum value was accepted")
	}
	if envelope, ok := invalid.StructuredContent.(map[string]any); !ok || envelope["code"] != "invalid_input" {
		t.Fatalf("invalid enum error = %#v", invalid.StructuredContent)
	}
	if message := toolText(t, invalid); !strings.Contains(message, "status") || !strings.Contains(message, "accepted") || strings.Contains(message, "unknown") {
		t.Fatalf("enum diagnostic should identify the field and allowed values without echoing the input: %s", message)
	}
	missing, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "start_task", Arguments: map[string]any{"request_id": "missing-id"}})
	if err != nil || !missing.IsError || !strings.Contains(toolText(t, missing), "task_id") {
		t.Fatalf("missing argument diagnostic: err=%v result=%+v", err, missing)
	}
	created, err := service.Add(context.Background(), task.AddInput{ProjectID: 1, Title: "completion", AcceptanceCriteria: []task.AcceptanceCriterion{{Text: "verified"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Claim(context.Background(), task.ClaimInput{TaskID: created.ID}); err != nil {
		t.Fatal(err)
	}
	result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "complete_task", Arguments: map[string]any{"task_id": created.Number.String(), "summary": "done", "request_id": "complete-1"}})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError {
		t.Fatal("complete_task accepted unmet criteria")
	}
	envelope, ok := result.StructuredContent.(map[string]any)
	if !ok || envelope["code"] != "unmet_criteria" || envelope["retryable"] != false {
		t.Fatalf("structured error = %#v", result.StructuredContent)
	}
	completed, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "complete_task", Arguments: map[string]any{
		"task_id": created.Number.String(), "summary": "done", "request_id": "complete-1",
		"acceptance_criteria": []map[string]any{{"text": "verified", "satisfied": true}},
	}})
	if err != nil || completed.IsError {
		t.Fatalf("complete_task with lowercase criterion fields failed: err=%v result=%+v", err, completed)
	}
	updated := callTool[taskView](t, session, "get_task", map[string]any{"task_id": created.Number.String()})
	if len(updated.AcceptanceCriteria) != 1 || !updated.AcceptanceCriteria[0].Satisfied || updated.AcceptanceCriteria[0].Text != "verified" {
		t.Fatalf("completion criteria = %+v", updated.AcceptanceCriteria)
	}
	unknownField, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "start_task", Arguments: map[string]any{
		"task_id": created.Number.String(), "request_id": "bad-start", "project_id": "PROJ-2",
	}})
	if err != nil || !unknownField.IsError {
		t.Fatalf("start_task accepted unknown project_id: err=%v result=%+v", err, unknownField)
	}
	if envelope, ok := unknownField.StructuredContent.(map[string]any); !ok || envelope["code"] != "invalid_input" {
		t.Fatalf("unknown field error = %#v", unknownField.StructuredContent)
	}
}

func TestV2CompoundCreateAndAcceptedDecision(t *testing.T) {
	server, _ := newTestServerVersion(t, "2")
	session := connectTestClient(t, server)
	created := callTool[createTaskV2Output](t, session, "create_task", map[string]any{"title": "start in one call", "start": true, "request_id": "create-1"})
	if created.Task.ID == "" || created.ExecutionContext == nil || created.Task.Status != string(task.StatusInProgress) {
		t.Fatalf("create and start output = %+v", created)
	}
	retried := callTool[createTaskV2Output](t, session, "create_task", map[string]any{"title": "start in one call", "start": true, "request_id": "create-1"})
	if retried.Task.ID != created.Task.ID {
		t.Fatalf("retry task = %s, want %s", retried.Task.ID, created.Task.ID)
	}
	conflict, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "create_task", Arguments: map[string]any{"title": "different payload", "start": true, "request_id": "create-1"}})
	if err != nil {
		t.Fatal(err)
	}
	if !conflict.IsError {
		t.Fatal("conflicting request_id reuse was accepted")
	}
	decision := callTool[decisionView](t, session, "record_decision", map[string]any{"title": "Accepted ADR", "decision": "Use v2", "status": "accepted", "request_id": "decision-1"})
	if decision.Status != "accepted" {
		t.Fatalf("decision status = %q", decision.Status)
	}
}

func TestV2ListTasksMultipleStatusesAndCursor(t *testing.T) {
	server, service := newTestServerVersion(t, "2")
	session := connectTestClient(t, server)
	unassigned, err := service.Add(context.Background(), task.AddInput{ProjectID: 1, Title: "unassigned"})
	if err != nil {
		t.Fatal(err)
	}
	inProgress, err := service.Add(context.Background(), task.AddInput{ProjectID: 1, Title: "in progress"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Claim(context.Background(), task.ClaimInput{TaskID: inProgress.ID}); err != nil {
		t.Fatal(err)
	}
	first := callTool[listTasksV2Output](t, session, "list_tasks", map[string]any{
		"statuses": []string{"unassigned", "in_progress"}, "limit": 1,
	})
	if len(first.Tasks) != 1 || first.Tasks[0].ID != inProgress.Number.String() || first.NextCursor == "" {
		t.Fatalf("first multi-status page = %+v", first)
	}
	second := callTool[listTasksV2Output](t, session, "list_tasks", map[string]any{
		"statuses": []string{"in_progress", "unassigned"}, "limit": 1, "cursor": first.NextCursor,
	})
	if len(second.Tasks) != 1 || second.Tasks[0].ID != unassigned.Number.String() || second.Tasks[0].Status != string(task.StatusUnassigned) {
		t.Fatalf("second multi-status page = %+v", second)
	}
	conflict, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "list_tasks", Arguments: map[string]any{
		"status": "unassigned", "statuses": []string{"in_progress"},
	}})
	if err != nil || !conflict.IsError {
		t.Fatalf("list_tasks accepted both status filters: err=%v result=%+v", err, conflict)
	}
	if envelope, ok := conflict.StructuredContent.(map[string]any); !ok || envelope["code"] != "invalid_input" {
		t.Fatalf("conflicting status error = %#v", conflict.StructuredContent)
	}
}

func TestV2ListTasksPrioritizesNonDoneTasks(t *testing.T) {
	server, service := newTestServerVersion(t, "2")
	session := connectTestClient(t, server)
	activeOlder, err := service.Add(context.Background(), task.AddInput{ProjectID: 1, Title: "older active"})
	if err != nil {
		t.Fatal(err)
	}
	activeNewer, err := service.Add(context.Background(), task.AddInput{ProjectID: 1, Title: "newer active"})
	if err != nil {
		t.Fatal(err)
	}
	completedOlder, err := service.Add(context.Background(), task.AddInput{ProjectID: 1, Title: "older done"})
	if err != nil {
		t.Fatal(err)
	}
	completedNewer, err := service.Add(context.Background(), task.AddInput{ProjectID: 1, Title: "newer done"})
	if err != nil {
		t.Fatal(err)
	}
	for _, completed := range []task.Task{completedOlder, completedNewer} {
		if _, err := service.Claim(context.Background(), task.ClaimInput{TaskID: completed.ID}); err != nil {
			t.Fatal(err)
		}
		if _, err := service.UpdateStatus(context.Background(), task.UpdateStatusInput{TaskID: completed.ID, Status: task.StatusDone}); err != nil {
			t.Fatal(err)
		}
	}

	page := callTool[listTasksV2Output](t, session, "list_tasks", map[string]any{"limit": 1})
	if len(page.Tasks) != 1 || page.Tasks[0].ID != activeNewer.Number.String() || page.NextCursor == "" {
		t.Fatalf("first task page = %+v, want newest active task", page)
	}
	second := callTool[listTasksV2Output](t, session, "list_tasks", map[string]any{"limit": 1, "cursor": page.NextCursor})
	if len(second.Tasks) != 1 || second.Tasks[0].ID != activeOlder.Number.String() || second.Tasks[0].Status == string(task.StatusDone) {
		t.Fatalf("second task page = %+v, want older active task before done tasks", second)
	}
	third := callTool[listTasksV2Output](t, session, "list_tasks", map[string]any{"limit": 1, "cursor": second.NextCursor})
	if len(third.Tasks) != 1 || third.Tasks[0].ID != completedNewer.Number.String() || third.Tasks[0].Status != string(task.StatusDone) {
		t.Fatalf("third task page = %+v, want newest done task", third)
	}
	fourth := callTool[listTasksV2Output](t, session, "list_tasks", map[string]any{"limit": 1, "cursor": third.NextCursor})
	if len(fourth.Tasks) != 1 || fourth.Tasks[0].ID != completedOlder.Number.String() || fourth.Tasks[0].Status != string(task.StatusDone) {
		t.Fatalf("fourth task page = %+v, want older done task", fourth)
	}
	if fourth.NextCursor != "" {
		t.Fatalf("last task page has unexpected cursor %q", fourth.NextCursor)
	}
}

func TestV2ListQuestionsPrioritizesPriorityThenRecency(t *testing.T) {
	server, _ := newTestServerVersion(t, "2")
	session := connectTestClient(t, server)
	createQuestion := func(prompt, priority string) questionView {
		t.Helper()
		return callTool[questionView](t, session, "raise_open_question", map[string]any{"question": prompt, "priority": priority})
	}
	resolved := createQuestion("resolved critical", "critical")
	callTool[resolveOpenQuestionOutput](t, session, "resolve_open_question", map[string]any{"question_id": resolved.ID, "decision": "Resolved for ordering test"})
	createQuestion("older low", "low")
	createQuestion("older critical", "critical")
	createQuestion("newer critical", "critical")
	createQuestion("high", "high")

	listed := callTool[listDomainV2Output](t, session, "list_questions", map[string]any{})
	wantTitles := []string{"newer critical", "older critical", "high", "older low", "resolved critical"}
	wantPriorities := []string{"critical", "critical", "high", "low", "critical"}
	wantStatuses := []string{"open", "open", "open", "open", "resolved"}
	if len(listed.Records) != len(wantTitles) {
		t.Fatalf("question summaries = %+v, want %d records", listed.Records, len(wantTitles))
	}
	for index, record := range listed.Records {
		if record.Title != wantTitles[index] || record.Priority != wantPriorities[index] || record.Status != wantStatuses[index] {
			t.Fatalf("question summary %d = %+v, want title %q priority %q status %q", index, record, wantTitles[index], wantPriorities[index], wantStatuses[index])
		}
	}
}

func TestV2ListDecisionsPrioritizesStatusThenRecency(t *testing.T) {
	server, _ := newTestServerVersion(t, "2")
	session := connectTestClient(t, server)
	createDecision := func(title, status, requestID string) {
		t.Helper()
		callTool[decisionView](t, session, "record_decision", map[string]any{"title": title, "decision": title, "status": status, "request_id": requestID})
	}
	createDecision("older accepted", "accepted", "accepted-old")
	createDecision("newer accepted", "accepted", "accepted-new")
	createDecision("older proposed", "proposed", "proposed-old")
	createDecision("newer proposed", "proposed", "proposed-new")

	listed := callTool[listDomainV2Output](t, session, "list_decisions", map[string]any{})
	wantTitles := []string{"newer accepted", "older accepted", "newer proposed", "older proposed"}
	wantStatuses := []string{"accepted", "accepted", "proposed", "proposed"}
	if len(listed.Records) != len(wantTitles) {
		t.Fatalf("decision summaries = %+v, want %d records", listed.Records, len(wantTitles))
	}
	for index, record := range listed.Records {
		if record.Title != wantTitles[index] || record.Status != wantStatuses[index] {
			t.Fatalf("decision summary %d = %+v, want title %q status %q", index, record, wantTitles[index], wantStatuses[index])
		}
	}
}

func TestV2ListTasksDefaultsToTenResults(t *testing.T) {
	server, service := newTestServerVersion(t, "2")
	session := connectTestClient(t, server)
	for i := 0; i < defaultListPageLimit+1; i++ {
		if _, err := service.Add(context.Background(), task.AddInput{ProjectID: 1, Title: fmt.Sprintf("task %d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	page := callTool[listTasksV2Output](t, session, "list_tasks", map[string]any{})
	if len(page.Tasks) != defaultListPageLimit || page.NextCursor == "" {
		t.Fatalf("default task page has %d tasks and cursor %q, want %d tasks and a cursor", len(page.Tasks), page.NextCursor, defaultListPageLimit)
	}
}

func TestV2CompleteTaskSuccessAndReplay(t *testing.T) {
	server, service := newTestServerVersion(t, "2")
	session := connectTestClient(t, server)
	ready, err := service.Add(context.Background(), task.AddInput{ProjectID: 1, Title: "ready"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Claim(context.Background(), task.ClaimInput{TaskID: ready.ID}); err != nil {
		t.Fatal(err)
	}
	arguments := map[string]any{"task_id": ready.Number.String(), "request_id": "complete-ready", "summary": "finished"}
	completed := callTool[taskView](t, session, "complete_task", arguments)
	if completed.Status != string(task.StatusDone) {
		t.Fatalf("completed task = %+v", completed)
	}
	replayed := callTool[taskView](t, session, "complete_task", arguments)
	if replayed.ID != completed.ID || replayed.UpdatedAt != completed.UpdatedAt {
		t.Fatalf("completion replay changed its result: %+v / %+v", completed, replayed)
	}
}

func TestV1ListDecisionSchemaRemainsUntouched(t *testing.T) {
	server, _ := newTestServerVersion(t, "1")
	session := connectTestClient(t, server)
	listing, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	foundDecisions, foundUpdate := false, false
	for _, tool := range listing.Tools {
		if tool.Name == "list_decisions" {
			foundDecisions = true
			if got := inputEnum(tool, "status"); len(got) != 0 {
				t.Fatalf("v1 status schema changed: %v", got)
			}
		}
		if tool.Name == "update_task" {
			foundUpdate = inputHasProperty(tool, "clear_parent")
		}
	}
	if !foundDecisions || !foundUpdate {
		t.Fatalf("v1 schemas missing legacy fields: decisions=%t update=%t", foundDecisions, foundUpdate)
	}
}

func TestCatalogsMatchCompatibilityFixtures(t *testing.T) {
	for _, version := range []string{"1", "2"} {
		t.Run("v"+version, func(t *testing.T) { assertCatalogFixture(t, version) })
	}
}

func assertCatalogFixture(t *testing.T, version string) {
	t.Helper()
	server, _ := newTestServerVersion(t, version)
	session := connectTestClient(t, server)
	listing, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	type catalogEntry struct {
		Name         string          `json:"name"`
		InputSchema  json.RawMessage `json:"input_schema"`
		OutputSchema json.RawMessage `json:"output_schema,omitempty"`
	}
	catalog := make([]catalogEntry, 0, len(listing.Tools))
	for _, tool := range listing.Tools {
		input, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatalf("marshal %s input schema: %v", tool.Name, err)
		}
		entry := catalogEntry{Name: tool.Name, InputSchema: input}
		if tool.OutputSchema != nil {
			entry.OutputSchema, err = json.Marshal(tool.OutputSchema)
			if err != nil {
				t.Fatalf("marshal %s output schema: %v", tool.Name, err)
			}
		}
		catalog = append(catalog, entry)
	}
	sort.Slice(catalog, func(i, j int) bool { return catalog[i].Name < catalog[j].Name })
	actual, err := json.MarshalIndent(catalog, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	fixturePath := filepath.Join("testdata", "v"+version+"_tool_catalog.json")
	if os.Getenv("UPDATE_MCP_CATALOG_FIXTURES") == "1" {
		if err := os.MkdirAll(filepath.Dir(fixturePath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fixturePath, append(actual, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	expected, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("read v%s catalog fixture: %v", version, err)
	}
	if string(actual)+"\n" != string(expected) {
		t.Fatalf("v%s catalog changed; update the compatibility fixture only for an intentional contract change", version)
	}
}

func TestV2MetadataUpdateUsesEmptyValuesForClearing(t *testing.T) {
	server, _ := newTestServerVersion(t, "2")
	session := connectTestClient(t, server)
	created := callTool[createTaskV2Output](t, session, "create_task", map[string]any{"title": "clearable", "path_scopes": []string{"internal/**"}, "acceptance_criteria": []any{map[string]any{"text": "criterion"}}})
	updated := callTool[taskView](t, session, "update_task", map[string]any{"task_id": created.Task.ID, "path_scopes": []string{}, "acceptance_criteria": []any{}})
	if len(updated.PathScopes) != 0 || len(updated.AcceptanceCriteria) != 0 {
		t.Fatalf("empty values did not clear metadata: %+v", updated)
	}
	updated = callTool[taskView](t, session, "update_task", map[string]any{"task_id": created.Task.ID, "title": "updated"})
	if updated.Title != "updated" {
		t.Fatalf("v2 update_task result = %+v", updated)
	}
	listing, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range listing.Tools {
		if tool.Name == "update_task" && inputHasProperty(tool, "clear_parent") {
			t.Fatal("v2 schema exposes a second clearing representation")
		}
	}
}

func inputEnum(tool *mcpgo.Tool, field string) []any {
	data, err := json.Marshal(tool.InputSchema)
	if err != nil {
		return nil
	}
	var schema struct {
		Properties map[string]struct {
			Enum []any `json:"enum"`
		} `json:"properties"`
	}
	if json.Unmarshal(data, &schema) != nil {
		return nil
	}
	return schema.Properties[field].Enum
}

func inputArrayItemEnum(tool *mcpgo.Tool, field string) []any {
	data, err := json.Marshal(tool.InputSchema)
	if err != nil {
		return nil
	}
	var schema struct {
		Properties map[string]struct {
			Items struct {
				Enum []any `json:"enum"`
			} `json:"items"`
		} `json:"properties"`
	}
	if json.Unmarshal(data, &schema) != nil {
		return nil
	}
	return schema.Properties[field].Items.Enum
}

func inputArrayBounds(tool *mcpgo.Tool, field string) (minimum, maximum int) {
	data, err := json.Marshal(tool.InputSchema)
	if err != nil {
		return 0, 0
	}
	var schema struct {
		Properties map[string]struct {
			MinItems int `json:"minItems"`
			MaxItems int `json:"maxItems"`
		} `json:"properties"`
	}
	if json.Unmarshal(data, &schema) != nil {
		return 0, 0
	}
	return schema.Properties[field].MinItems, schema.Properties[field].MaxItems
}

func inputHasProperty(tool *mcpgo.Tool, field string) bool {
	data, err := json.Marshal(tool.InputSchema)
	if err != nil {
		return false
	}
	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	return json.Unmarshal(data, &schema) == nil && schema.Properties[field] != nil
}

func TestV2TaskPaginationAndProjectQualifiedBatchRead(t *testing.T) {
	server, service := newTestServerVersion(t, "2")
	session := connectTestClient(t, server)
	for _, title := range []string{"first", "second"} {
		if _, err := service.Add(context.Background(), task.AddInput{ProjectID: 1, Title: title}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := service.Add(context.Background(), task.AddInput{ProjectID: 2, Title: "other project"}); err != nil {
		t.Fatal(err)
	}
	first := callTool[listTasksV2Output](t, session, "list_tasks", map[string]any{"limit": 1})
	if len(first.Tasks) != 1 || first.NextCursor == "" {
		t.Fatalf("first page = %+v", first)
	}
	second := callTool[listTasksV2Output](t, session, "list_tasks", map[string]any{"limit": 1, "cursor": first.NextCursor})
	if len(second.Tasks) != 1 || second.NextCursor != "" {
		t.Fatalf("second page = %+v", second)
	}
	bad, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "list_tasks", Arguments: map[string]any{"status": "done", "limit": 1, "cursor": first.NextCursor}})
	if err != nil {
		t.Fatal(err)
	}
	if !bad.IsError {
		t.Fatal("cursor reused with different filters")
	}
	read := callTool[taskView](t, session, "get_task", map[string]any{"task_id": "TSK-1", "project_id": "PROJ-2"})
	if read.ProjectID != "PROJ-2" || read.Title != "other project" {
		t.Fatalf("cross-project task read = %+v", read)
	}
	projectTwo := callTool[projectView](t, session, "get_project", map[string]any{"project_id": "PROJ-2"})
	if projectTwo.ID != "PROJ-2" {
		t.Fatalf("cross-project profile = %+v", projectTwo)
	}
	decisionTwo, err := server.decisions.Create(context.Background(), decision.CreateInput{ProjectID: 2, Title: "project two decision", Decision: "second"})
	if err != nil {
		t.Fatal(err)
	}
	readDecision := callTool[decisionView](t, session, "get_decision", map[string]any{"decision_id": "DEC-1", "project_id": "PROJ-2"})
	if readDecision.ID != decisionTwo.ID.String() || readDecision.ProjectID != "PROJ-2" {
		t.Fatalf("cross-project decision = %+v", readDecision)
	}
}

func TestV2DomainListsPaginateAndHydrate(t *testing.T) {
	server, _ := newTestServerVersion(t, "2")
	session := connectTestClient(t, server)
	for i, name := range []string{"one", "two"} {
		callTool[releaseView](t, session, "declare_release", map[string]any{"name": name, "version_tag": fmt.Sprintf("v%d.0.0", i+1)})
	}
	first := callTool[listDomainV2Output](t, session, "list_releases", map[string]any{"limit": 1})
	if len(first.Records) != 1 || first.NextCursor == "" || first.Records[0].ProjectID != "PROJ-1" {
		t.Fatalf("release first page = %+v", first)
	}
	full := callTool[listDomainV2Output](t, session, "list_releases", map[string]any{"limit": 1, "cursor": first.NextCursor, "detail": "full"})
	if len(full.Records) != 1 || full.Full == nil || full.NextCursor != "" {
		t.Fatalf("release full second page = %+v", full)
	}
	invalid, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "list_releases", Arguments: map[string]any{"status": "cut", "limit": 1, "cursor": first.NextCursor}})
	if err != nil {
		t.Fatal(err)
	}
	if !invalid.IsError {
		t.Fatal("cursor reused with different filter")
	}
}

func TestV2CompactTaskAndBundlePayloads(t *testing.T) {
	v1, tasks1 := newTestServerVersion(t, "1")
	v2, tasks2 := newTestServerVersion(t, "2")
	longText := strings.Repeat("Detailed implementation context and verification note. ", 40)
	criteria := []task.AcceptanceCriterion{{Text: longText + " criterion A"}, {Text: longText + " criterion B"}}
	item1, err := tasks1.Add(context.Background(), task.AddInput{ProjectID: 1, Title: "payload comparison", Description: longText, AcceptanceCriteria: criteria})
	if err != nil {
		t.Fatal(err)
	}
	item2, err := tasks2.Add(context.Background(), task.AddInput{ProjectID: 1, Title: "payload comparison", Description: longText, AcceptanceCriteria: criteria})
	if err != nil {
		t.Fatal(err)
	}
	session1, session2 := connectTestClient(t, v1), connectTestClient(t, v2)
	for version, session := range map[string]*mcpgo.ClientSession{"v1": session1, "v2": session2} {
		catalog, err := session.ListTools(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(catalog.Tools)
		if err != nil {
			t.Fatal(err)
		}
		descriptions := 0
		for _, tool := range catalog.Tools {
			descriptions += len(tool.Description)
		}
		t.Logf("%s catalog: %d tools, %d description bytes, %d JSON bytes", version, len(catalog.Tools), descriptions, len(encoded))
	}
	v1List, err := session1.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "list_tasks", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	v2List, err := session2.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "list_tasks", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	v1Bundle, err := session1.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "get_task_execution_bundle", Arguments: map[string]any{"task_id": item1.Number.String()}})
	if err != nil {
		t.Fatal(err)
	}
	v2Bundle, err := session2.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "get_task_execution_bundle", Arguments: map[string]any{"task_id": item2.Number.String()}})
	if err != nil {
		t.Fatal(err)
	}
	markdown, err := session2.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "get_task_execution_bundle", Arguments: map[string]any{"task_id": item2.Number.String(), "format": "markdown"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(toolText(t, markdown), "payload comparison") || markdown.StructuredContent != nil {
		t.Fatalf("explicit Markdown response = %+v", markdown)
	}
	for label, pair := range map[string][2]any{"list": {v1List.StructuredContent, v2List.StructuredContent}, "bundle": {v1Bundle.StructuredContent, v2Bundle.StructuredContent}} {
		before, _ := json.Marshal(pair[0])
		after, _ := json.Marshal(pair[1])
		t.Logf("%s structured payload: v1=%d bytes v2=%d bytes", label, len(before), len(after))
		if len(after)*100 > len(before)*60 {
			t.Errorf("v2 %s payload is %d bytes vs v1 %d bytes; want at least 40%% smaller", label, len(after), len(before))
		}
	}
	if text := toolText(t, v2List); !json.Valid([]byte(text)) {
		t.Fatalf("structured output text fallback is not JSON: %q", text)
	}
	if v1Bundle.StructuredContent == nil || v2Bundle.StructuredContent == nil {
		t.Fatal("missing structured bundle content")
	}
}

func TestV2AttachmentRangesOmitSectionsByDefault(t *testing.T) {
	server, _ := newTestServerVersion(t, "2")
	session := connectTestClient(t, server)
	path := filepath.Join(t.TempDir(), "spec.md")
	if err := os.WriteFile(path, []byte("# Overview\nintro\n## Details\nbody\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	attached := callTool[attachmentView](t, session, "attach_file", map[string]any{"path": path})
	args := map[string]any{"attachment_id": attached.ID, "read_in_ranges": []any{map[string]any{"section": "overview"}}}
	withoutTOC := callTool[getAttachmentOutput](t, session, "get_attachment", args)
	if len(withoutTOC.Sections) != 0 || len(withoutTOC.Ranges) != 1 {
		t.Fatalf("range without table of contents = %+v", withoutTOC)
	}
	args["include_sections"] = true
	withTOC := callTool[getAttachmentOutput](t, session, "get_attachment", args)
	if len(withTOC.Sections) == 0 {
		t.Fatalf("explicit table of contents missing: %+v", withTOC)
	}
}

func TestTaskToolsLifecycle(t *testing.T) {
	server, service := newTestServer(t)
	created, err := service.Add(context.Background(), task.AddInput{
		ProjectID:   1,
		Title:       "Implement MCP",
		Description: "stdio tools",
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	if _, err := service.Add(context.Background(), task.AddInput{
		ProjectID: 2,
		Title:     "Other project",
	}); err != nil {
		t.Fatalf("Add(other project) error = %v", err)
	}

	session := connectTestClient(t, server)

	listed := callTool[listTasksOutput](t, session, "list_tasks", map[string]any{})
	if len(listed.Tasks) != 1 || listed.Tasks[0].ID != created.ID.String() {
		t.Fatalf("list_tasks = %+v", listed)
	}

	claimed := callTool[taskView](t, session, "claim_task", map[string]any{
		"task_id":  created.ID.String(),
		"agent_id": "agent-a",
		"model":    "model-x",
	})
	if claimed.Status != string(task.StatusInProgress) {
		t.Fatalf("claim status = %q", claimed.Status)
	}
	if claimed.ClaimedBy != "agent-a" {
		t.Fatalf("claimed_by = %q, want agent-a", claimed.ClaimedBy)
	}
	if claimed.ClaimedByModel != "model-x" {
		t.Fatalf("claimed_by_model = %q, want model-x", claimed.ClaimedByModel)
	}
	if claimed.ClaimedByHarness != "test-harness 1.0" {
		t.Fatalf("claimed_by_harness = %q, want test-harness 1.0", claimed.ClaimedByHarness)
	}
	if claimed.ClaimedBySession == "" {
		t.Fatal("claimed_by_session is empty")
	}
	if claimed.ClaimedAt == "" {
		t.Fatal("claimed_at is empty")
	}

	reclaimed := callTool[taskView](t, session, "claim_task", map[string]any{
		"task_id":  created.ID.String(),
		"agent_id": "agent-b",
		"takeover": true,
	})
	if reclaimed.ClaimedBy != "agent-b" {
		t.Fatalf("re-claim claimed_by = %q, want agent-b", reclaimed.ClaimedBy)
	}
	if reclaimed.Status != string(task.StatusInProgress) {
		t.Fatalf("re-claim status = %q, want in_progress", reclaimed.Status)
	}

	updated := callTool[taskView](t, session, "update_task_status", map[string]any{
		"task_id": created.ID.String(),
		"status":  string(task.StatusAwaitingReview),
		"summary": "final pass",
	})
	if updated.Status != string(task.StatusAwaitingReview) {
		t.Fatalf("update status = %q, want awaiting_review", updated.Status)
	}
	if updated.LastSummary != "final pass" {
		t.Fatalf("last_summary = %q, want final pass", updated.LastSummary)
	}

	filtered := callTool[listTasksOutput](t, session, "list_tasks", map[string]any{
		"status": string(task.StatusAwaitingReview),
	})
	if len(filtered.Tasks) != 1 || filtered.Tasks[0].ID != created.ID.String() {
		t.Fatalf("filtered list_tasks = %+v", filtered)
	}
}

func TestTaskManagementTools(t *testing.T) {
	server, _ := newTestServer(t)
	session := connectTestClient(t, server)

	parent := callTool[taskView](t, session, "create_task", map[string]any{
		"title":       "Parent",
		"description": "Parent details",
	})
	if parent.ID == "" || parent.Status != string(task.StatusUnassigned) {
		t.Fatalf("create_task parent = %+v", parent)
	}

	child := callTool[taskView](t, session, "create_task", map[string]any{
		"title":     "Child",
		"parent_id": parent.ID,
	})
	if child.ParentID != parent.ID {
		t.Fatalf("child parent_id = %q, want %q", child.ParentID, parent.ID)
	}

	edited := callTool[taskView](t, session, "update_task", map[string]any{
		"task_id":     parent.ID,
		"title":       "Renamed parent",
		"description": "Updated details",
	})
	if edited.Title != "Renamed parent" || edited.Description != "Updated details" {
		t.Fatalf("update_task = %+v", edited)
	}
	if edited.Status != string(task.StatusUnassigned) {
		t.Fatalf("update_task status = %q, want unassigned", edited.Status)
	}

	cleared := callTool[taskView](t, session, "update_task", map[string]any{
		"task_id":   child.ID,
		"parent_id": "",
	})
	if cleared.ParentID != "" {
		t.Fatalf("cleared parent_id = %q, want empty", cleared.ParentID)
	}

	reattached := callTool[taskView](t, session, "update_task", map[string]any{
		"task_id":   child.ID,
		"parent_id": parent.ID,
	})
	if reattached.ParentID != parent.ID {
		t.Fatalf("reattached parent_id = %q, want %q", reattached.ParentID, parent.ID)
	}

	conflict, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name:      "delete_task",
		Arguments: map[string]any{"task_id": parent.ID},
	})
	if err != nil {
		t.Fatalf("CallTool(delete_task parent) protocol error = %v", err)
	}
	if !conflict.IsError {
		t.Fatal("delete_task parent IsError = false, want true")
	}
	if !strings.Contains(toolText(t, conflict), "conflict") {
		t.Fatalf("delete_task parent error = %q, want conflict", toolText(t, conflict))
	}

	deletedChild := callTool[deleteTaskOutput](t, session, "delete_task", map[string]any{
		"task_id": child.ID,
	})
	if deletedChild.ID != child.ID || !deletedChild.Deleted {
		t.Fatalf("delete_task child = %+v", deletedChild)
	}

	deletedParent := callTool[deleteTaskOutput](t, session, "delete_task", map[string]any{
		"task_id": parent.ID,
	})
	if deletedParent.ID != parent.ID || !deletedParent.Deleted {
		t.Fatalf("delete_task parent = %+v", deletedParent)
	}

	listed := callTool[listTasksOutput](t, session, "list_tasks", map[string]any{})
	if len(listed.Tasks) != 0 {
		t.Fatalf("list after delete = %+v, want empty", listed.Tasks)
	}

	missing, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name:      "delete_task",
		Arguments: map[string]any{"task_id": parent.ID},
	})
	if err != nil {
		t.Fatalf("CallTool(delete missing) protocol error = %v", err)
	}
	if !missing.IsError {
		t.Fatal("delete missing task IsError = false, want true")
	}
	if !strings.Contains(toolText(t, missing), "not found") {
		t.Fatalf("delete missing task error = %q, want not found", toolText(t, missing))
	}
}

func TestStructuredTaskContextTools(t *testing.T) {
	server, _ := newTestServer(t)
	session := connectTestClient(t, server)

	created := callTool[taskView](t, session, "create_task", map[string]any{
		"title":       "Structured context",
		"path_scopes": []string{"src/**", "tests/*.go"},
		"acceptance_criteria": []map[string]any{
			{"text": "Tests pass"},
			{"text": "Docs updated", "satisfied": true},
		},
	})
	if len(created.PathScopes) != 2 || created.PathScopes[0] != "src/**" || created.PathScopes[1] != "tests/*.go" {
		t.Fatalf("create path_scopes = %v", created.PathScopes)
	}
	if len(created.AcceptanceCriteria) != 2 ||
		created.AcceptanceCriteria[0].Text != "Tests pass" ||
		created.AcceptanceCriteria[0].Satisfied ||
		!created.AcceptanceCriteria[1].Satisfied {
		t.Fatalf("create acceptance_criteria = %+v", created.AcceptanceCriteria)
	}

	updated := callTool[taskView](t, session, "update_task", map[string]any{
		"task_id":     created.ID,
		"path_scopes": []string{"docs/**"},
		"acceptance_criteria": []map[string]any{
			{"text": "New criterion", "satisfied": true},
		},
	})
	if len(updated.PathScopes) != 1 || updated.PathScopes[0] != "docs/**" {
		t.Fatalf("update path_scopes = %v", updated.PathScopes)
	}
	if len(updated.AcceptanceCriteria) != 1 ||
		updated.AcceptanceCriteria[0].Text != "New criterion" ||
		!updated.AcceptanceCriteria[0].Satisfied {
		t.Fatalf("update acceptance_criteria = %+v", updated.AcceptanceCriteria)
	}

	cleared := callTool[taskView](t, session, "update_task", map[string]any{
		"task_id":                   created.ID,
		"clear_path_scopes":         true,
		"clear_acceptance_criteria": true,
	})
	if len(cleared.PathScopes) != 0 || len(cleared.AcceptanceCriteria) != 0 {
		t.Fatalf("cleared structured context = %+v", cleared)
	}

	result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name: "update_task",
		Arguments: map[string]any{
			"task_id":     created.ID,
			"path_scopes": []string{"/absolute"},
		},
	})
	if err != nil {
		t.Fatalf("CallTool() protocol error = %v", err)
	}
	if !result.IsError {
		t.Fatal("update_task invalid path scope IsError = false, want true")
	}
	if !strings.Contains(toolText(t, result), "invalid input") {
		t.Fatalf("tool error = %q, want invalid input", toolText(t, result))
	}
}

func TestTaskUpdateStatusPartialTracking(t *testing.T) {
	server, service := newTestServer(t)
	created, err := service.Add(context.Background(), task.AddInput{
		ProjectID: 1,
		Title:     "Partial delivery",
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	if _, err := service.Claim(context.Background(), task.ClaimInput{
		TaskID: created.ID,
		Agent:  task.AgentInfo{Label: "agent-a"},
	}); err != nil {
		t.Fatalf("Claim() error = %v", err)
	}

	session := connectTestClient(t, server)

	reason := callTool[decisionView](t, session, "raise_decision_request", map[string]any{
		"title":    "Defer search",
		"decision": "Ship without FTS",
	})
	callTool[decisionView](t, session, "update_decision_status", map[string]any{
		"decision_id": reason.ID,
		"status":      "accepted",
	})

	updated := callTool[taskView](t, session, "update_task_status", map[string]any{
		"task_id":                    created.ID.String(),
		"status":                     "awaiting_review",
		"summary":                    "shipped 60%",
		"completion_ratio":           0.6,
		"partial_reason_decision_id": reason.ID,
	})
	if updated.CompletionRatio == nil || *updated.CompletionRatio != 0.6 {
		t.Fatalf("completion_ratio = %v, want 0.6", updated.CompletionRatio)
	}
	if updated.PartialReasonDecisionID != reason.ID {
		t.Fatalf("partial_reason_decision_id = %q, want %q", updated.PartialReasonDecisionID, reason.ID)
	}

	result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name: "update_task_status",
		Arguments: map[string]any{
			"task_id":          created.ID.String(),
			"status":           "blocked",
			"completion_ratio": 0.5,
		},
	})
	if err != nil {
		t.Fatalf("CallTool(missing reason) protocol error = %v", err)
	}
	if !result.IsError {
		t.Fatal("update_task_status without reason IsError = false, want true")
	}
	if !strings.Contains(toolText(t, result), "requires a remaining-work summary") {
		t.Fatalf("tool error = %q, want partial reason message", toolText(t, result))
	}

	withoutDecision := callTool[taskView](t, session, "update_task_status", map[string]any{
		"task_id": created.ID.String(), "status": "in_progress", "completion_ratio": 0.5,
		"summary": "Search integration remains",
	})
	if withoutDecision.CompletionRatio == nil || *withoutDecision.CompletionRatio != 0.5 || withoutDecision.PartialReasonDecisionID != "" || withoutDecision.LastSummary != "Search integration remains" {
		t.Fatalf("partial update without decision = %+v", withoutDecision)
	}

	done := callTool[taskView](t, session, "update_task_status", map[string]any{
		"task_id": created.ID.String(),
		"status":  "done",
	})
	if done.CompletionRatio != nil || done.PartialReasonDecisionID != "" {
		t.Fatalf("terminal tracking = (%v, %q), want cleared", done.CompletionRatio, done.PartialReasonDecisionID)
	}
}

func TestTaskExecutionBundleTool(t *testing.T) {
	server, service := newTestServer(t)
	parent, err := service.Add(context.Background(), task.AddInput{
		ProjectID: 1,
		Title:     "Parent",
	})
	if err != nil {
		t.Fatalf("Add(parent) error = %v", err)
	}
	child, err := service.Add(context.Background(), task.AddInput{
		ProjectID:          1,
		ParentID:           &parent.ID,
		Title:              "Child",
		Description:        "Child details",
		PathScopes:         []string{"src/**"},
		AcceptanceCriteria: []task.AcceptanceCriterion{{Text: "Tests pass"}},
	})
	if err != nil {
		t.Fatalf("Add(child) error = %v", err)
	}
	if _, err := service.Claim(context.Background(), task.ClaimInput{
		TaskID: child.ID,
		Agent:  task.AgentInfo{Label: "agent-a", Harness: "OpenCode"},
	}); err != nil {
		t.Fatalf("Claim() error = %v", err)
	}

	session := connectTestClient(t, server)

	matching := callTool[decisionView](t, session, "raise_decision_request", map[string]any{
		"title":       "Matching decision",
		"decision":    "Use matching",
		"path_scopes": []string{"src/**"},
	})
	callTool[decisionView](t, session, "update_decision_status", map[string]any{
		"decision_id": matching.ID,
		"status":      "accepted",
	})

	unrelated := callTool[decisionView](t, session, "raise_decision_request", map[string]any{
		"title":       "Unrelated decision",
		"decision":    "Docs only",
		"path_scopes": []string{"docs/**"},
	})
	callTool[decisionView](t, session, "update_decision_status", map[string]any{
		"decision_id": unrelated.ID,
		"status":      "accepted",
	})

	projectWide := callTool[decisionView](t, session, "raise_decision_request", map[string]any{
		"title":    "Project-wide decision",
		"decision": "Always apply",
	})
	callTool[decisionView](t, session, "update_decision_status", map[string]any{
		"decision_id": projectWide.ID,
		"status":      "accepted",
	})

	callTool[questionView](t, session, "raise_open_question", map[string]any{
		"question": "Matching question?",
		"task_id":  child.ID.String(),
		"priority": "high",
	})
	callTool[questionView](t, session, "raise_open_question", map[string]any{
		"question":    "Unrelated question?",
		"path_scopes": []string{"docs/**"},
	})
	callTool[questionView](t, session, "raise_open_question", map[string]any{
		"question": "Project-wide question?",
	})
	callTool[questionView](t, session, "raise_open_question", map[string]any{
		"question":    "Scoped question?",
		"path_scopes": []string{"src/*/db.go"},
	})

	result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name:      "get_task_execution_bundle",
		Arguments: map[string]any{"task_id": child.ID.String()},
	})
	if err != nil {
		t.Fatalf("CallTool() protocol error = %v", err)
	}
	if result.IsError {
		t.Fatalf("get_task_execution_bundle tool error = %s", toolText(t, result))
	}

	data, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structured content: %v", err)
	}
	var bundle executionBundleView
	if err := json.Unmarshal(data, &bundle); err != nil {
		t.Fatalf("unmarshal structured content %s: %v", data, err)
	}
	if bundle.Task.ID != child.ID.String() {
		t.Fatalf("bundle task = %+v", bundle.Task)
	}
	if bundle.Parent == nil || bundle.Parent.ID != parent.ID.String() {
		t.Fatalf("bundle parent = %+v", bundle.Parent)
	}
	if len(bundle.Children) != 0 {
		t.Fatalf("bundle children = %+v, want empty", bundle.Children)
	}
	if len(bundle.Task.PathScopes) != 1 || bundle.Task.PathScopes[0] != "src/**" {
		t.Fatalf("bundle path scopes = %v", bundle.Task.PathScopes)
	}
	if len(bundle.Task.AcceptanceCriteria) != 1 || bundle.Task.AcceptanceCriteria[0].Text != "Tests pass" {
		t.Fatalf("bundle acceptance criteria = %+v", bundle.Task.AcceptanceCriteria)
	}
	if bundle.Task.ClaimedBy != "agent-a" {
		t.Fatalf("bundle claimed_by = %q", bundle.Task.ClaimedBy)
	}
	if len(bundle.Decisions) != 0 {
		t.Fatalf("bundle decisions = %+v, want no project decisions", bundle.Decisions)
	}
	if len(bundle.Questions) != 3 || bundle.Questions[0].ID != "Q-1" || bundle.Questions[1].ID != "Q-3" || bundle.Questions[2].ID != "Q-4" {
		t.Fatalf("bundle questions = %+v, want task-anchored, project-wide, and matching scoped questions", bundle.Questions)
	}
	text := toolText(t, result)
	for _, want := range []string{"## Open questions", "Matching question?", "Project-wide question?", "(high)"} {
		if !strings.Contains(text, want) {
			t.Fatalf("bundle markdown = %q, missing %q", text, want)
		}
	}
	for _, unwanted := range []string{"Matching decision", "Unrelated decision", "Docs only"} {
		if strings.Contains(text, unwanted) {
			t.Fatalf("bundle markdown = %q, unexpected %q", text, unwanted)
		}
	}
	if !strings.Contains(text, "# "+child.ID.String()) ||
		!strings.Contains(text, "src/**") ||
		!strings.Contains(text, "[self-reported]") {
		t.Fatalf("bundle markdown = %q", text)
	}

	missing, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name:      "get_task_execution_bundle",
		Arguments: map[string]any{"task_id": "TSK-99"},
	})
	if err != nil {
		t.Fatalf("CallTool(missing) protocol error = %v", err)
	}
	if !missing.IsError {
		t.Fatal("get_task_execution_bundle missing IsError = false, want true")
	}
	if !strings.Contains(toolText(t, missing), "not found") {
		t.Fatalf("missing bundle error = %q, want not found", toolText(t, missing))
	}
}

func TestDecisionTools(t *testing.T) {
	server, _ := newTestServer(t)
	session := connectTestClient(t, server)

	created := callTool[decisionView](t, session, "raise_decision_request", map[string]any{
		"title":              "Use SQLite",
		"context":            "Local-first storage",
		"options_considered": []string{"Postgres", "DuckDB"},
		"decision":           "Use embedded SQLite",
		"consequences":       "No database server",
		"path_scopes":        []string{"internal/store/**"},
	})
	if created.ID != "DEC-1" || created.Status != string(decision.StatusProposed) {
		t.Fatalf("created = %+v", created)
	}
	if len(created.OptionsConsidered) != 2 || len(created.PathScopes) != 1 {
		t.Fatalf("created context = %+v", created)
	}

	accepted := callTool[decisionView](t, session, "update_decision_status", map[string]any{
		"decision_id": created.ID,
		"status":      "accepted",
	})
	if accepted.Status != string(decision.StatusAccepted) || accepted.DecidedAt == "" {
		t.Fatalf("accepted = %+v", accepted)
	}

	replacement := callTool[decisionView](t, session, "raise_decision_request", map[string]any{
		"title":       "Use SQLite WAL",
		"decision":    "Enable WAL",
		"path_scopes": []string{"internal/store/**"},
	})
	replacement = callTool[decisionView](t, session, "update_decision_status", map[string]any{
		"decision_id": replacement.ID,
		"status":      "accepted",
	})

	superseded := callTool[decisionView](t, session, "supersede_decision", map[string]any{
		"decision_id":   created.ID,
		"superseded_by": replacement.ID,
	})
	if superseded.Status != string(decision.StatusSuperseded) || superseded.SupersededByID != replacement.ID {
		t.Fatalf("superseded = %+v", superseded)
	}

	reloaded := callTool[decisionView](t, session, "get_decision", map[string]any{
		"decision_id": replacement.ID,
	})
	if reloaded.SupersedesID != created.ID {
		t.Fatalf("replacement supersedes = %q, want %q", reloaded.SupersedesID, created.ID)
	}

	listed := callTool[listDecisionsOutput](t, session, "list_decisions", map[string]any{
		"status": "accepted",
	})
	if len(listed.Decisions) != 1 || listed.Decisions[0].ID != replacement.ID {
		t.Fatalf("accepted decisions = %+v", listed.Decisions)
	}
}

func TestDecisionToolsRejectInvalidInput(t *testing.T) {
	server, _ := newTestServer(t)
	session := connectTestClient(t, server)

	result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name: "raise_decision_request",
		Arguments: map[string]any{
			"title":       "Invalid scope",
			"decision":    "Decision",
			"path_scopes": []string{"/absolute"},
		},
	})
	if err != nil {
		t.Fatalf("CallTool() protocol error = %v", err)
	}
	if !result.IsError {
		t.Fatal("raise_decision_request IsError = false, want true")
	}
	if !strings.Contains(toolText(t, result), "invalid input") {
		t.Fatalf("tool error = %q, want invalid input", toolText(t, result))
	}

	created := callTool[decisionView](t, session, "raise_decision_request", map[string]any{
		"title":    "Proposed",
		"decision": "Decision",
	})
	result, err = session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name: "update_decision_status",
		Arguments: map[string]any{
			"decision_id": created.ID,
			"status":      "superseded",
		},
	})
	if err != nil {
		t.Fatalf("CallTool() protocol error = %v", err)
	}
	if !result.IsError {
		t.Fatal("update_decision_status superseded IsError = false, want true")
	}
	if !strings.Contains(toolText(t, result), "supersede_decision") {
		t.Fatalf("tool error = %q, want supersede guidance", toolText(t, result))
	}
}

func TestQuestionTools(t *testing.T) {
	server, service := newTestServer(t)
	task, err := service.Add(context.Background(), task.AddInput{
		ProjectID: 1,
		Title:     "Auth work",
	})
	if err != nil {
		t.Fatalf("Add(task) error = %v", err)
	}
	session := connectTestClient(t, server)

	created := callTool[questionView](t, session, "raise_open_question", map[string]any{
		"question":    "Should tokens rotate?",
		"context":     "Security review",
		"task_id":     task.ID.String(),
		"path_scopes": []string{"src/auth/**"},
		"priority":    "HIGH",
	})
	if created.ID != "Q-1" || created.Status != "open" || created.Priority != "high" {
		t.Fatalf("created question = %+v", created)
	}
	if created.TaskID != task.ID.String() || len(created.PathScopes) != 1 {
		t.Fatalf("question anchors = %+v", created)
	}

	listed := callTool[listQuestionsOutput](t, session, "list_questions", map[string]any{"status": "open"})
	if len(listed.Questions) != 1 || listed.Questions[0].ID != created.ID {
		t.Fatalf("open questions = %+v", listed.Questions)
	}

	found := callTool[questionView](t, session, "get_question", map[string]any{"question_id": created.ID})
	if found.Question != "Should tokens rotate?" {
		t.Fatalf("get_question = %+v", found)
	}

	resolved := callTool[resolveOpenQuestionOutput](t, session, "resolve_open_question", map[string]any{
		"question_id":  created.ID,
		"decision":     "Rotate refresh tokens",
		"consequences": "Requires token storage",
	})
	if resolved.Question.Status != "resolved" || resolved.Question.ResolutionDecisionID != resolved.Decision.ID {
		t.Fatalf("resolution = %+v", resolved)
	}
	if resolved.Decision.Status != "accepted" || resolved.Decision.Title != "Should tokens rotate?" {
		t.Fatalf("promoted decision = %+v", resolved.Decision)
	}

	open := callTool[listQuestionsOutput](t, session, "list_questions", map[string]any{"status": "open"})
	if len(open.Questions) != 0 {
		t.Fatalf("open questions after resolve = %+v", open.Questions)
	}
	resolvedList := callTool[listQuestionsOutput](t, session, "list_questions", map[string]any{"status": "resolved"})
	if len(resolvedList.Questions) != 1 || resolvedList.Questions[0].ID != created.ID {
		t.Fatalf("resolved questions = %+v", resolvedList.Questions)
	}

	again, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name: "resolve_open_question",
		Arguments: map[string]any{
			"question_id": created.ID,
			"decision":    "Again",
		},
	})
	if err != nil {
		t.Fatalf("CallTool() protocol error = %v", err)
	}
	if !again.IsError {
		t.Fatal("second resolve IsError = false, want true")
	}
}

func TestQuestionToolsRejectInvalidPriority(t *testing.T) {
	server, _ := newTestServer(t)
	session := connectTestClient(t, server)

	result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name: "raise_open_question",
		Arguments: map[string]any{
			"question": "Question",
			"priority": "urgent",
		},
	})
	if err != nil {
		t.Fatalf("CallTool() protocol error = %v", err)
	}
	if !result.IsError {
		t.Fatal("raise_open_question IsError = false, want true")
	}
	if !strings.Contains(toolText(t, result), "invalid input") {
		t.Fatalf("tool error = %q, want invalid input", toolText(t, result))
	}
}

func TestBulkTaskTools(t *testing.T) {
	server, _ := newTestServer(t)
	session := connectTestClient(t, server)

	created := callTool[bulkTasksOutput](t, session, "create_tasks", map[string]any{
		"tasks": []map[string]any{
			{
				"title":       "Bulk one",
				"path_scopes": []string{"src/**"},
				"acceptance_criteria": []map[string]any{
					{"text": "Tests pass"},
				},
			},
			{"title": "Bulk two", "description": "second"},
		},
	})
	if len(created.Results) != 2 {
		t.Fatalf("create_tasks results = %+v", created.Results)
	}
	if created.Results[0].Task == nil || created.Results[1].Task == nil {
		t.Fatalf("create_tasks tasks = %+v", created.Results)
	}
	if created.Results[0].ID != "TSK-1" || created.Results[1].ID != "TSK-2" {
		t.Fatalf("create_tasks ids = %+v", created.Results)
	}
	if len(created.Results[0].Task.PathScopes) != 1 || created.Results[0].Task.PathScopes[0] != "src/**" {
		t.Fatalf("create_tasks path scopes = %+v", created.Results[0].Task)
	}
	if len(created.Results[0].Task.AcceptanceCriteria) != 1 {
		t.Fatalf("create_tasks acceptance criteria = %+v", created.Results[0].Task)
	}

	updated := callTool[bulkTasksOutput](t, session, "update_tasks", map[string]any{
		"updates": []map[string]any{
			{
				"task_id":     "TSK-1",
				"title":       "Renamed one",
				"path_scopes": []string{"docs/**"},
				"acceptance_criteria": []map[string]any{
					{"text": "Bulk criterion", "satisfied": true},
				},
			},
			{"task_id": "TSK-2", "description": "updated second"},
		},
	})
	if len(updated.Results) != 2 || updated.Results[0].Task == nil || updated.Results[1].Task == nil {
		t.Fatalf("update_tasks results = %+v", updated.Results)
	}
	if updated.Results[0].Task.Title != "Renamed one" {
		t.Fatalf("first update = %+v", updated.Results[0].Task)
	}
	if len(updated.Results[0].Task.PathScopes) != 1 || updated.Results[0].Task.PathScopes[0] != "docs/**" {
		t.Fatalf("first update path scopes = %+v", updated.Results[0].Task)
	}
	if len(updated.Results[0].Task.AcceptanceCriteria) != 1 || !updated.Results[0].Task.AcceptanceCriteria[0].Satisfied {
		t.Fatalf("first update acceptance criteria = %+v", updated.Results[0].Task)
	}
	if updated.Results[1].Task.Description != "updated second" {
		t.Fatalf("second update = %+v", updated.Results[1].Task)
	}

	parent := callTool[taskView](t, session, "create_task", map[string]any{"title": "Parent"})
	child := callTool[taskView](t, session, "create_task", map[string]any{
		"title":     "Child",
		"parent_id": parent.ID,
	})

	deleted := callTool[bulkTasksOutput](t, session, "delete_tasks", map[string]any{
		"task_ids": []string{parent.ID, child.ID},
	})
	if len(deleted.Results) != 2 {
		t.Fatalf("delete_tasks results = %+v", deleted.Results)
	}
	if deleted.Results[0].Error == "" || !strings.Contains(deleted.Results[0].Error, "conflict") {
		t.Fatalf("parent delete result = %+v, want conflict", deleted.Results[0])
	}
	if !deleted.Results[1].Deleted || deleted.Results[1].Error != "" {
		t.Fatalf("child delete result = %+v, want success", deleted.Results[1])
	}

	deletedParent := callTool[bulkTasksOutput](t, session, "delete_tasks", map[string]any{
		"task_ids": []string{parent.ID},
	})
	if len(deletedParent.Results) != 1 || !deletedParent.Results[0].Deleted {
		t.Fatalf("parent delete after child = %+v", deletedParent.Results)
	}
}

func TestBulkTaskToolsRequireInput(t *testing.T) {
	server, _ := newTestServer(t)
	session := connectTestClient(t, server)

	result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name:      "create_tasks",
		Arguments: map[string]any{"tasks": []map[string]any{}},
	})
	if err != nil {
		t.Fatalf("CallTool() protocol error = %v", err)
	}
	if !result.IsError {
		t.Fatal("create_tasks IsError = false, want true")
	}
	if !strings.Contains(toolText(t, result), "invalid input") {
		t.Fatalf("tool error = %q, want invalid input", toolText(t, result))
	}
}

func TestUpdateTaskRejectsConflictingParentFields(t *testing.T) {
	server, _ := newTestServer(t)
	session := connectTestClient(t, server)

	created := callTool[taskView](t, session, "create_task", map[string]any{"title": "Task"})

	result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name: "update_task",
		Arguments: map[string]any{
			"task_id":      created.ID,
			"parent_id":    "TSK-99",
			"clear_parent": true,
		},
	})
	if err != nil {
		t.Fatalf("CallTool() protocol error = %v", err)
	}
	if !result.IsError {
		t.Fatal("update_task IsError = false, want true")
	}
	if !strings.Contains(toolText(t, result), "invalid input") {
		t.Fatalf("tool error = %q, want invalid input", toolText(t, result))
	}
}

func TestUpdateFromDifferentClientAllowed(t *testing.T) {
	server, service := newTestServer(t)
	created, err := service.Add(context.Background(), task.AddInput{ProjectID: 1, Title: "Final pass"})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	clientA := connectTestClient(t, server)
	clientB := connectTestClient(t, server)

	claimed := callTool[taskView](t, clientA, "claim_task", map[string]any{
		"task_id":  created.ID.String(),
		"agent_id": "agent-a",
	})
	if claimed.ClaimedBy != "agent-a" {
		t.Fatalf("claimed_by = %q, want agent-a", claimed.ClaimedBy)
	}

	updated := callTool[taskView](t, clientB, "update_task_status", map[string]any{
		"task_id": created.ID.String(),
		"status":  string(task.StatusAwaitingReview),
		"summary": "finished by another client",
	})
	if updated.Status != string(task.StatusAwaitingReview) {
		t.Fatalf("status = %q, want awaiting_review", updated.Status)
	}
	if updated.ClaimedBy != "agent-a" {
		t.Fatalf("claimed_by = %q, want agent-a preserved", updated.ClaimedBy)
	}
}

func TestClaimTerminalTaskReturnsToolError(t *testing.T) {
	server, service := newTestServer(t)
	created, err := service.Add(context.Background(), task.AddInput{ProjectID: 1, Title: "Done"})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	if _, err := service.Claim(context.Background(), task.ClaimInput{
		TaskID: created.ID,
		Agent:  task.AgentInfo{Label: "agent-a"},
	}); err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	if _, err := service.UpdateStatus(context.Background(), task.UpdateStatusInput{
		TaskID: created.ID,
		Status: task.StatusDone,
	}); err != nil {
		t.Fatalf("UpdateStatus() error = %v", err)
	}

	session := connectTestClient(t, server)
	result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name: "claim_task",
		Arguments: map[string]any{
			"task_id":  created.ID.String(),
			"agent_id": "agent-b",
		},
	})
	if err != nil {
		t.Fatalf("CallTool() protocol error = %v", err)
	}
	if !result.IsError {
		t.Fatal("claim_task IsError = false, want true")
	}
	if !strings.Contains(toolText(t, result), "conflict") {
		t.Fatalf("tool error = %q, want conflict", toolText(t, result))
	}
}

func TestInvalidStatusReturnsToolError(t *testing.T) {
	server, _ := newTestServer(t)
	session := connectTestClient(t, server)

	result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name:      "list_tasks",
		Arguments: map[string]any{"status": "finished"},
	})
	if err != nil {
		t.Fatalf("CallTool() protocol error = %v", err)
	}
	if !result.IsError {
		t.Fatal("list_tasks IsError = false, want true")
	}
	if !strings.Contains(toolText(t, result), "invalid input") {
		t.Fatalf("tool error = %q, want invalid input", toolText(t, result))
	}
}

func TestListTasksFacets(t *testing.T) {
	server, _ := newTestServer(t)
	session := connectTestClient(t, server)

	declared := callTool[releaseView](t, session, "declare_release", map[string]any{
		"name":        "v1",
		"version_tag": "v1.0.0",
	})

	met := callTool[taskView](t, session, "create_task", map[string]any{
		"title":               "Met",
		"acceptance_criteria": []map[string]any{{"text": "done", "satisfied": true}},
	})
	open := callTool[taskView](t, session, "create_task", map[string]any{"title": "Open"})
	released := callTool[taskView](t, session, "create_task", map[string]any{
		"title":      "Released",
		"release_id": declared.ID,
	})
	callTool[taskView](t, session, "claim_task", map[string]any{
		"task_id":  met.ID,
		"agent_id": "agent-a",
	})

	cases := []struct {
		name      string
		arguments map[string]any
		want      []string
	}{
		{name: "unclaimed", arguments: map[string]any{"owner": "unclaimed"}, want: []string{open.ID, released.ID}},
		{name: "claimed", arguments: map[string]any{"owner": "claimed"}, want: []string{met.ID}},
		{name: "mine", arguments: map[string]any{"owner": "mine", "agent_id": "agent-a"}, want: []string{met.ID}},
		{name: "mine with another agent", arguments: map[string]any{"owner": "mine", "agent_id": "agent-b"}, want: nil},
		{name: "criteria met", arguments: map[string]any{"criteria": "met"}, want: []string{met.ID}},
		{name: "criteria unmet", arguments: map[string]any{"criteria": "unmet"}, want: nil},
		{name: "criteria partial", arguments: map[string]any{"criteria": "partial"}, want: nil},
		{name: "unreleased", arguments: map[string]any{"release_id": "unreleased"}, want: []string{met.ID, open.ID}},
		{name: "release", arguments: map[string]any{"release_id": declared.ID}, want: []string{released.ID}},
		{name: "combined", arguments: map[string]any{"release_id": "unreleased", "owner": "unclaimed"}, want: []string{open.ID}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			listed := callTool[listTasksOutput](t, session, "list_tasks", tc.arguments)
			got := make([]string, 0, len(listed.Tasks))
			for _, view := range listed.Tasks {
				got = append(got, view.ID)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("list_tasks = %v, want %v", got, tc.want)
			}
			for index := range got {
				if got[index] != tc.want[index] {
					t.Fatalf("list_tasks = %v, want %v", got, tc.want)
				}
			}
		})
	}

	// A claim without agent_id records the MCP client name, so owner=mine with
	// no agent_id resolves to the same identity claim_task used.
	callTool[taskView](t, session, "claim_task", map[string]any{"task_id": released.ID})
	mine := callTool[listTasksOutput](t, session, "list_tasks", map[string]any{"owner": "mine"})
	if len(mine.Tasks) != 1 || mine.Tasks[0].ID != released.ID {
		t.Fatalf("list_tasks(owner=mine, default client) = %+v", mine.Tasks)
	}
}

func TestInvalidListTaskFacetsReturnToolError(t *testing.T) {
	server, _ := newTestServer(t)
	session := connectTestClient(t, server)

	for name, arguments := range map[string]map[string]any{
		"owner":    {"owner": "anyone"},
		"criteria": {"criteria": "all"},
	} {
		t.Run(name, func(t *testing.T) {
			result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
				Name:      "list_tasks",
				Arguments: arguments,
			})
			if err != nil {
				t.Fatalf("CallTool() protocol error = %v", err)
			}
			if !result.IsError {
				t.Fatal("list_tasks IsError = false, want true")
			}
			if !strings.Contains(toolText(t, result), "invalid input") {
				t.Fatalf("tool error = %q, want invalid input", toolText(t, result))
			}
		})
	}
}

func TestSearchAndAttachmentTools(t *testing.T) {
	server, service := newTestServer(t)
	created, err := service.Add(context.Background(), task.AddInput{
		ProjectID:   1,
		Title:       "Auth work",
		Description: "Rotate refresh tokens",
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	source := filepath.Join(t.TempDir(), "spec.md")
	if err := os.WriteFile(source, []byte("# OAuth discovery\nRefresh tokens rotate."), 0o600); err != nil {
		t.Fatalf("write attachment source: %v", err)
	}

	session := connectTestClient(t, server)

	attached := callTool[attachmentView](t, session, "attach_file", map[string]any{
		"task_id": created.ID.String(),
		"path":    source,
		"caption": "Auth specification",
	})
	if attached.ID == "" || attached.TaskID != created.ID.String() || attached.URI == "" {
		t.Fatalf("attach_file = %+v", attached)
	}

	listed := callTool[listAttachmentsOutput](t, session, "list_attachments", map[string]any{
		"task_id": created.ID.String(),
	})
	if len(listed.Attachments) != 1 || listed.Attachments[0].ID != attached.ID {
		t.Fatalf("list_attachments = %+v", listed)
	}

	bundleView := callTool[executionBundleView](t, session, "get_task_execution_bundle", map[string]any{
		"task_id": created.ID.String(),
	})
	if len(bundleView.Attachments) != 1 || bundleView.Attachments[0].URI != attached.URI {
		t.Fatalf("bundle attachments = %+v", bundleView.Attachments)
	}
	if !strings.Contains(bundleView.Markdown, "## Attachments") || !strings.Contains(bundleView.Markdown, attached.URI) {
		t.Fatalf("bundle markdown = %q", bundleView.Markdown)
	}

	found := callTool[searchOutput](t, session, "search", map[string]any{
		"query": "discovery",
	})
	if len(found.Results) != 1 || found.Results[0].Kind != string(search.KindAttachment) {
		t.Fatalf("search = %+v", found)
	}
	if found.Results[0].ProjectName == "" || found.Results[0].ID != attached.ID {
		t.Fatalf("search result = %+v", found.Results[0])
	}

	tasksOnly := callTool[searchOutput](t, session, "search", map[string]any{
		"query": "rotate",
		"kind":  string(search.KindTask),
		"limit": 5,
	})
	if len(tasksOnly.Results) != 1 || tasksOnly.Results[0].ID != created.ID.String() {
		t.Fatalf("search tasks = %+v", tasksOnly)
	}
	if tasksOnly.Results[0].Status != string(task.StatusUnassigned) {
		t.Fatalf("search task status = %q", tasksOnly.Results[0].Status)
	}
}

func TestAttachmentContentSurfaces(t *testing.T) {
	server, service := newTestServer(t)
	created, err := service.Add(context.Background(), task.AddInput{ProjectID: 1, Title: "Spec work"})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	dir := t.TempDir()
	text := "# OAuth discovery\nRefresh tokens rotate.\n"
	specPath := filepath.Join(dir, "spec.md")
	if err := os.WriteFile(specPath, []byte(text), 0o600); err != nil {
		t.Fatalf("write spec: %v", err)
	}
	imagePath := filepath.Join(dir, "mock.png")
	imageBytes := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}
	if err := os.WriteFile(imagePath, imageBytes, 0o600); err != nil {
		t.Fatalf("write image: %v", err)
	}
	pdfPath := filepath.Join(dir, "schema.pdf")
	pdfBytes := []byte("%PDF-1.7\n")
	if err := os.WriteFile(pdfPath, pdfBytes, 0o600); err != nil {
		t.Fatalf("write pdf: %v", err)
	}

	session := connectTestClient(t, server)
	taskID := created.ID.String()
	spec := callTool[attachmentView](t, session, "attach_file", map[string]any{"task_id": taskID, "path": specPath})
	image := callTool[attachmentView](t, session, "attach_file", map[string]any{"task_id": taskID, "path": imagePath})
	pdf := callTool[attachmentView](t, session, "attach_file", map[string]any{"task_id": taskID, "path": pdfPath})

	t.Run("lists markdown sections by default", func(t *testing.T) {
		full := callTool[getAttachmentOutput](t, session, "get_attachment", map[string]any{"attachment_id": spec.URI})
		if full.Encoding != "utf8" || full.Mode != "sections" || full.Content != "" || full.Truncated || full.Size != int64(len(text)) {
			t.Fatalf("get_attachment = %+v", full)
		}
		if full.URI != spec.URI || full.TaskID != taskID {
			t.Fatalf("get_attachment metadata = %+v", full)
		}
		if len(full.Sections) != 1 {
			t.Fatalf("sections = %+v", full.Sections)
		}
		section := full.Sections[0]
		if section.ID != "oauth-discovery" || section.Title != "OAuth discovery" ||
			section.Level != 1 || section.StartLine != 1 || section.EndLine != 2 {
			t.Fatalf("section = %+v", section)
		}
	})

	t.Run("reads markdown sections and line ranges", func(t *testing.T) {
		ranged := callTool[getAttachmentOutput](t, session, "get_attachment", map[string]any{
			"attachment_id": spec.ID,
			"read_in_ranges": []map[string]any{
				{"section": "oauth-discovery"},
				{"start_line": 2, "end_line": 2},
			},
		})
		if ranged.Encoding != "utf8" || ranged.Mode != "ranges" || len(ranged.Ranges) != 2 || ranged.Returned != len(text)+len("Refresh tokens rotate.\n") {
			t.Fatalf("ranged = %+v", ranged)
		}
		if ranged.Ranges[0].Section != "oauth-discovery" || ranged.Ranges[0].Content != text {
			t.Fatalf("section range = %+v", ranged.Ranges[0])
		}
		if ranged.Ranges[1].Content != "Refresh tokens rotate.\n" {
			t.Fatalf("line range = %+v", ranged.Ranges[1])
		}
		if len(ranged.Sections) != 1 {
			t.Fatalf("ranged sections = %+v", ranged.Sections)
		}
	})

	t.Run("explicit paging returns markdown content", func(t *testing.T) {
		full := callTool[getAttachmentOutput](t, session, "get_attachment", map[string]any{
			"attachment_id": spec.ID,
			"offset":        0,
			"limit":         len(text),
		})
		if full.Mode != "content" || full.Content != text || full.Truncated {
			t.Fatalf("get_attachment = %+v", full)
		}
	})

	t.Run("pages text by offset", func(t *testing.T) {
		var assembled strings.Builder
		offset := int64(0)
		for range 64 {
			page := callTool[getAttachmentOutput](t, session, "get_attachment", map[string]any{
				"attachment_id": spec.ID,
				"offset":        offset,
				"limit":         11,
			})
			assembled.WriteString(page.Content)
			if !page.Truncated {
				if page.Next != nil {
					t.Fatalf("next_offset on final page = %d", *page.Next)
				}
				break
			}
			if page.Next == nil || *page.Next <= offset {
				t.Fatalf("page = %+v", page)
			}
			offset = *page.Next
		}
		if assembled.String() != text {
			t.Fatalf("assembled = %q, want %q", assembled.String(), text)
		}
	})

	t.Run("serves the dyad URI as a resource", func(t *testing.T) {
		res, err := session.ReadResource(context.Background(), &mcpgo.ReadResourceParams{URI: spec.URI})
		if err != nil {
			t.Fatalf("ReadResource() error = %v", err)
		}
		if len(res.Contents) != 1 || res.Contents[0].Text != text || res.Contents[0].MIMEType != "text/markdown" {
			t.Fatalf("resource = %+v", res.Contents[0])
		}

		listed, err := session.ListResources(context.Background(), nil)
		if err != nil {
			t.Fatalf("ListResources() error = %v", err)
		}
		uris := make(map[string]bool)
		for _, resource := range listed.Resources {
			uris[resource.URI] = true
		}
		for _, want := range []string{spec.URI, image.URI, pdf.URI} {
			if !uris[want] {
				t.Fatalf("resource %s not listed; got %v", want, uris)
			}
		}
	})

	t.Run("returns image content", func(t *testing.T) {
		result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
			Name:      "get_attachment",
			Arguments: map[string]any{"attachment_id": image.ID},
		})
		if err != nil {
			t.Fatalf("CallTool() error = %v", err)
		}
		if result.IsError || len(result.Content) != 1 {
			t.Fatalf("result = %+v", result)
		}
		content, ok := result.Content[0].(*mcpgo.ImageContent)
		if !ok {
			t.Fatalf("content = %T, want image", result.Content[0])
		}
		if !bytes.Equal(content.Data, imageBytes) || content.MIMEType != "image/png" {
			t.Fatalf("image = %+v", content)
		}
		data, err := json.Marshal(result.StructuredContent)
		if err != nil {
			t.Fatalf("marshal structured content: %v", err)
		}
		var output getAttachmentOutput
		if err := json.Unmarshal(data, &output); err != nil {
			t.Fatalf("unmarshal structured content: %v", err)
		}
		if output.Encoding != "image" || output.MediaType != "image/png" {
			t.Fatalf("output = %+v", output)
		}
	})

	t.Run("returns binary as base64", func(t *testing.T) {
		found := callTool[getAttachmentOutput](t, session, "get_attachment", map[string]any{"attachment_id": pdf.ID})
		if found.Encoding != "base64" || found.Data != base64.StdEncoding.EncodeToString(pdfBytes) {
			t.Fatalf("output = %+v", found)
		}
		if found.Content != "" {
			t.Fatalf("text content = %q, want empty", found.Content)
		}
	})

	t.Run("rejects ranges on binary media", func(t *testing.T) {
		result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
			Name: "get_attachment",
			Arguments: map[string]any{
				"attachment_id": pdf.ID,
				"read_in_ranges": []map[string]any{
					{"start_line": 1, "end_line": 1},
				},
			},
		})
		if err != nil {
			t.Fatalf("CallTool() error = %v", err)
		}
		if !result.IsError || !strings.Contains(toolText(t, result), "not text") {
			t.Fatalf("result = %+v, text = %q", result, toolText(t, result))
		}
	})

	t.Run("reports unknown attachments as tool errors", func(t *testing.T) {
		result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
			Name:      "get_attachment",
			Arguments: map[string]any{"attachment_id": "ATT-999"},
		})
		if err != nil {
			t.Fatalf("CallTool() error = %v", err)
		}
		if !result.IsError || !strings.Contains(toolText(t, result), "not found") {
			t.Fatalf("result = %+v, text = %q", result, toolText(t, result))
		}
	})
}

func TestReleaseToolsGuardCriticalQuestions(t *testing.T) {
	server, _ := newTestServer(t)
	session := connectTestClient(t, server)

	declared := callTool[releaseView](t, session, "declare_release", map[string]any{
		"name":           "First release",
		"version_tag":    "v1.0.0-beta",
		"git_commit":     "abc123",
		"git_tag":        "v1.0.0-beta",
		"git_remote_url": "https://example.com/team/repo.git",
	})
	if declared.Status != "planned" || declared.ID == "" {
		t.Fatalf("declared = %+v", declared)
	}
	if declared.GitCommit != "abc123" || declared.GitTag != "v1.0.0-beta" {
		t.Fatalf("declared Git metadata = %+v", declared)
	}

	task := callTool[taskView](t, session, "create_task", map[string]any{
		"title":      "Ship release",
		"release_id": declared.ID,
	})
	if task.ReleaseID != declared.ID {
		t.Fatalf("task release_id = %q, want %q", task.ReleaseID, declared.ID)
	}

	question := callTool[questionView](t, session, "raise_open_question", map[string]any{
		"question":   "Ship with the known auth gap?",
		"release_id": declared.ID,
		"priority":   "critical",
	})
	if question.ReleaseID != declared.ID {
		t.Fatalf("question release_id = %q, want %q", question.ReleaseID, declared.ID)
	}

	shown := callTool[releaseView](t, session, "get_release", map[string]any{"release_id": declared.ID})
	if len(shown.Blockers) != 1 || shown.Blockers[0].QuestionID != question.ID {
		t.Fatalf("blockers = %+v, want question %s", shown.Blockers, question.ID)
	}

	result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name:      "cut_release",
		Arguments: map[string]any{"release_id": declared.ID},
	})
	if err != nil {
		t.Fatalf("CallTool(cut_release) protocol error = %v", err)
	}
	if !result.IsError || !strings.Contains(toolText(t, result), "conflict") {
		t.Fatalf("cut_release error = %q, want conflict", toolText(t, result))
	}

	cut := callTool[releaseView](t, session, "cut_release", map[string]any{
		"release_id": declared.ID,
		"force":      true,
		"git_commit": "new-sha",
	})
	if cut.Status != "cut" || !cut.Forced {
		t.Fatalf("cut = %+v", cut)
	}
	if cut.GitCommit != "new-sha" || cut.CutAt == "" {
		t.Fatalf("cut Git metadata = %+v", cut)
	}
	if len(cut.Blockers) != 1 || cut.Blockers[0].QuestionID != question.ID {
		t.Fatalf("cut blockers = %+v", cut.Blockers)
	}

	listed := callTool[listReleasesOutput](t, session, "list_releases", map[string]any{"status": "cut"})
	if len(listed.Releases) != 1 || listed.Releases[0].ID != declared.ID {
		t.Fatalf("list_releases = %+v", listed.Releases)
	}

	tasks := callTool[listTasksOutput](t, session, "list_tasks", map[string]any{"release_id": declared.ID})
	if len(tasks.Tasks) != 1 || tasks.Tasks[0].ID != task.ID {
		t.Fatalf("list_tasks release filter = %+v", tasks.Tasks)
	}

	questions := callTool[listQuestionsOutput](t, session, "list_questions", map[string]any{"release_id": declared.ID})
	if len(questions.Questions) != 1 || questions.Questions[0].ID != question.ID {
		t.Fatalf("list_questions release filter = %+v", questions.Questions)
	}
}

func TestProjectProfileTools(t *testing.T) {
	server, _ := newTestServer(t)
	session := connectTestClient(t, server)

	empty := callTool[projectView](t, session, "get_project", map[string]any{})
	if empty.ID != "PROJ-1" || empty.Name == "" {
		t.Fatalf("get_project = %+v", empty)
	}
	if empty.Description != "" {
		t.Fatalf("initial description = %q", empty.Description)
	}

	updated := callTool[projectView](t, session, "update_project", map[string]any{
		"description": "## Cover\n\nLocal-first ledger.",
	})
	if updated.Description != "## Cover\n\nLocal-first ledger." {
		t.Fatalf("update_project = %+v", updated)
	}

	source := filepath.Join(t.TempDir(), "cover.md")
	if err := os.WriteFile(source, []byte("# Cover"), 0o600); err != nil {
		t.Fatalf("write cover: %v", err)
	}
	attached := callTool[attachmentView](t, session, "attach_file", map[string]any{
		"path":    source,
		"caption": "Project cover",
	})
	if attached.TaskID != "" {
		t.Fatalf("project attachment task = %q, want empty", attached.TaskID)
	}

	listed := callTool[listAttachmentsOutput](t, session, "list_attachments", map[string]any{})
	if len(listed.Attachments) != 1 || listed.Attachments[0].TaskID != "" {
		t.Fatalf("list_attachments = %+v", listed)
	}

	cleared := callTool[projectView](t, session, "update_project", map[string]any{"description": ""})
	if cleared.Description != "" {
		t.Fatalf("cleared description = %q", cleared.Description)
	}
}

func TestAttachmentRevisionTools(t *testing.T) {
	server, service := newTestServer(t)
	created, err := service.Add(context.Background(), task.AddInput{ProjectID: 1, Title: "Spec work"})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	taskID := created.ID.String()

	dir := t.TempDir()
	base := strings.Repeat("stable line for the delta codec\n", 40)
	write := func(name, content string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		return path
	}
	v1 := base
	v2 := strings.Replace(base, "stable line", "revised line", 1)
	v3 := strings.Replace(v2, "stable line", "third line", 1)

	session := connectTestClient(t, server)

	first := callTool[attachmentView](t, session, "attach_file", map[string]any{
		"task_id": taskID,
		"path":    write("spec.md", v1),
	})
	second := callTool[attachmentView](t, session, "update_attachment", map[string]any{
		"attachment_id": first.URI,
		"path":          write("spec-v2.md", v2),
		"caption":       "second revision",
	})
	if second.ID == first.ID || second.SupersededBy != "" || second.Caption != "second revision" {
		t.Fatalf("update_attachment = %+v", second)
	}

	previous := callTool[listAttachmentsOutput](t, session, "list_attachments", map[string]any{
		"task_id":            taskID,
		"include_superseded": true,
	})
	if len(previous.Attachments) != 2 {
		t.Fatalf("include_superseded = %+v", previous)
	}
	superseded := ""
	for _, item := range previous.Attachments {
		if item.ID == first.ID {
			superseded = item.SupersededBy
		}
	}
	if superseded != second.ID {
		t.Fatalf("previous successor = %q, want %q", superseded, second.ID)
	}

	current := callTool[listAttachmentsOutput](t, session, "list_attachments", map[string]any{"task_id": taskID})
	if len(current.Attachments) != 1 || current.Attachments[0].ID != second.ID {
		t.Fatalf("current attachments = %+v", current)
	}

	bundle := callTool[executionBundleView](t, session, "get_task_execution_bundle", map[string]any{"task_id": taskID})
	if len(bundle.Attachments) != 1 || bundle.Attachments[0].ID != second.ID {
		t.Fatalf("bundle attachments = %+v", bundle.Attachments)
	}
	if strings.Contains(bundle.Markdown, first.URI) || !strings.Contains(bundle.Markdown, second.URI) {
		t.Fatalf("bundle markdown = %q", bundle.Markdown)
	}

	oldContent := callTool[getAttachmentOutput](t, session, "get_attachment", map[string]any{"attachment_id": first.ID})
	if oldContent.Content != v1 {
		t.Fatalf("old revision content = %q", oldContent.Content)
	}
	newContent := callTool[getAttachmentOutput](t, session, "get_attachment", map[string]any{"attachment_id": second.URI})
	if newContent.Content != v2 || !newContent.Truncated && newContent.Content == "" {
		t.Fatalf("new revision content = %+v", newContent)
	}

	third := callTool[attachmentView](t, session, "attach_file", map[string]any{
		"task_id": taskID,
		"path":    write("spec-v3.md", v3),
	})
	linked := callTool[attachmentView](t, session, "supersede_attachment", map[string]any{
		"attachment_id": second.ID,
		"superseded_by": third.ID,
	})
	if linked.ID != third.ID {
		t.Fatalf("supersede_attachment = %+v", linked)
	}

	final := callTool[listAttachmentsOutput](t, session, "list_attachments", map[string]any{"task_id": taskID})
	if len(final.Attachments) != 1 || final.Attachments[0].ID != third.ID {
		t.Fatalf("final attachments = %+v", final)
	}

	result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name:      "update_attachment",
		Arguments: map[string]any{"attachment_id": "ATT-999", "path": write("nope.md", "x")},
	})
	if err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}
	if !result.IsError {
		t.Fatalf("update_attachment(missing) = %+v", result)
	}
}

func TestAttachmentMutationsAreScopedToCurrentProject(t *testing.T) {
	server, _ := newTestServerVersion(t, "2")
	session := connectTestClient(t, server)
	ctx := context.Background()
	write := func(name, content string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		return path
	}
	add := func(projectID core.ProjectID, name, content string) attachment.Attachment {
		t.Helper()
		item, err := server.attachments.Add(ctx, attachment.AddInput{
			ProjectID: projectID, SourcePath: write(name, content), Caption: "project-owned test file",
		})
		if err != nil {
			t.Fatalf("add attachment to %s: %v", projectID, err)
		}
		return item
	}
	assertToolError := func(name string, arguments map[string]any) {
		t.Helper()
		result, err := session.CallTool(ctx, &mcpgo.CallToolParams{Name: name, Arguments: arguments})
		if err != nil {
			t.Fatalf("CallTool(%s) error = %v", name, err)
		}
		if !result.IsError {
			t.Fatalf("CallTool(%s) unexpectedly succeeded: %+v", name, result.StructuredContent)
		}
		if got := toolText(t, result); !strings.Contains(got, "not found") {
			t.Fatalf("CallTool(%s) error = %q, want not found", name, got)
		}
	}

	foreign := add(2, "foreign.txt", "foreign original")
	assertToolError("update_attachment", map[string]any{
		"attachment_id": foreign.ID.String(),
		"path":          write("foreign-new.txt", "should not be applied"),
	})
	assertToolError("delete_attachment", map[string]any{"attachment_id": foreign.ID.String()})

	foreignOlder := add(2, "foreign-old.txt", strings.Repeat("old content line\n", 30))
	foreignNewer, err := server.attachments.Update(ctx, attachment.UpdateInput{
		ID: foreignOlder.ID, SourcePath: write("foreign-new.txt", strings.Repeat("new content line\n", 30)),
	})
	if err != nil {
		t.Fatalf("create foreign successor: %v", err)
	}
	assertToolError("supersede_attachment", map[string]any{
		"attachment_id": foreignOlder.ID.String(),
		"superseded_by": foreignNewer.ID.String(),
	})

	local := add(1, "local.txt", "local current file")
	assertToolError("supersede_attachment", map[string]any{
		"attachment_id": local.ID.String(),
		"superseded_by": foreignNewer.ID.String(),
	})

	foreignCurrent, err := server.attachments.Get(ctx, foreign.ID)
	if err != nil || foreignCurrent.SupersededByID != nil {
		t.Fatalf("foreign attachment after rejected writes = %+v, err = %v", foreignCurrent, err)
	}
	if _, err := server.attachments.Get(ctx, foreignOlder.ID); err != nil {
		t.Fatalf("foreign attachment after rejected supersede: %v", err)
	}
	if _, err := server.attachments.Get(ctx, local.ID); err != nil {
		t.Fatalf("local attachment after rejected supersede: %v", err)
	}
}

func TestListAttachmentsV2SummaryIncludesDiscoveryMetadata(t *testing.T) {
	server, _ := newTestServerVersion(t, "2")
	session := connectTestClient(t, server)
	path := filepath.Join(t.TempDir(), "diagram.svg")
	content := "<svg>diagram</svg>"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write attachment: %v", err)
	}
	created := callTool[attachmentView](t, session, "attach_file", map[string]any{
		"path": path, "caption": "System diagram",
	})

	summary := callTool[listAttachmentsV2Output](t, session, "list_attachments", map[string]any{})
	if len(summary.Records) != 1 {
		t.Fatalf("summary records = %+v", summary.Records)
	}
	record := summary.Records[0]
	if record.ID != created.ID || record.Title != "diagram.svg" || record.Caption != "System diagram" || record.MediaType != "image/svg+xml" || record.Size != int64(len(content)) {
		t.Fatalf("attachment summary = %+v", record)
	}
	if summary.Full != nil {
		t.Fatalf("summary unexpectedly returned full records: %+v", summary.Full)
	}

	full := callTool[listAttachmentsV2Output](t, session, "list_attachments", map[string]any{"detail": "full"})
	fullRecords, ok := full.Full.([]any)
	if !ok || len(fullRecords) != 1 {
		t.Fatalf("full records = %#v", full.Full)
	}
}

func TestAttachmentDownloadTool(t *testing.T) {
	server, service := newTestServer(t)
	t.Cleanup(server.cleanupDownloads)

	created, err := service.Add(context.Background(), task.AddInput{ProjectID: 1, Title: "Spec work"})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	taskID := created.ID.String()

	dir := t.TempDir()
	v1 := strings.Repeat("stable line for the delta codec\n", 40)
	v2 := strings.Replace(v1, "stable line", "revised line", 1)
	write := func(name, content string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		return path
	}

	session := connectTestClient(t, server)
	first := callTool[attachmentView](t, session, "attach_file", map[string]any{
		"task_id": taskID,
		"path":    write("spec.md", v1),
	})

	download := callTool[downloadAttachmentOutput](t, session, "download_attachment", map[string]any{
		"attachment_id": first.URI,
	})
	if download.AttachmentID != first.ID || download.Filename != "spec.md" || download.MediaType != "text/markdown" {
		t.Fatalf("download_attachment = %+v", download)
	}
	if download.Size != int64(len(v1)) || !strings.Contains(download.Path, "ATT-") {
		t.Fatalf("download_attachment = %+v", download)
	}
	if data, err := os.ReadFile(download.Path); err != nil || string(data) != v1 {
		t.Fatalf("downloaded file = %d bytes, err = %v", len(data), err)
	}

	// A harness edit tool writes a scratch file, often without an extension.
	edited := write("scratch", v2)
	second := callTool[attachmentView](t, session, "update_attachment", map[string]any{
		"attachment_id": first.ID,
		"path":          edited,
		"caption":       "edited",
	})
	if second.ID == first.ID || second.SupersededBy != "" {
		t.Fatalf("update_attachment = %+v", second)
	}
	if second.Filename != "spec.md" || second.MediaType != "text/markdown" || second.Caption != "edited" {
		t.Fatalf("update_attachment identity = %+v", second)
	}

	current := callTool[getAttachmentOutput](t, session, "get_attachment", map[string]any{"attachment_id": second.ID})
	if current.Content != v2 {
		t.Fatalf("revision content = %q", current.Content)
	}

	// Each revision materializes under its own name; a superseded one stays
	// downloadable for inspection.
	revision := callTool[downloadAttachmentOutput](t, session, "download_attachment", map[string]any{
		"attachment_id": second.ID,
	})
	if revision.Path == download.Path {
		t.Fatalf("revision download reused %q", revision.Path)
	}
	if data, err := os.ReadFile(revision.Path); err != nil || string(data) != v2 {
		t.Fatalf("revision download = %d bytes, err = %v", len(data), err)
	}
	revisionID, err := attachment.ParseReference(second.ID)
	if err != nil {
		t.Fatalf("parse revision id: %v", err)
	}
	stored, err := server.attachments.Get(context.Background(), revisionID)
	if err != nil {
		t.Fatalf("load revision: %v", err)
	}
	cached, err := os.ReadFile(stored.Path + ".final")
	if err != nil {
		t.Fatalf("download did not write final cache: %v", err)
	}
	if string(cached) != v2 {
		t.Fatalf("final cache after download = %q, want %q", cached, v2)
	}

	historical := callTool[downloadAttachmentOutput](t, session, "download_attachment", map[string]any{
		"attachment_id": first.ID,
	})
	if data, err := os.ReadFile(historical.Path); err != nil || string(data) != v1 {
		t.Fatalf("historical download = %d bytes, err = %v", len(data), err)
	}

	result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name:      "download_attachment",
		Arguments: map[string]any{"attachment_id": "ATT-999"},
	})
	if err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}
	if !result.IsError {
		t.Fatalf("download_attachment(missing) = %+v", result)
	}
}

func TestAttachmentDeleteTool(t *testing.T) {
	server, service := newTestServer(t)
	created, err := service.Add(context.Background(), task.AddInput{ProjectID: 1, Title: "Files"})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	taskID := created.ID.String()

	dir := t.TempDir()
	write := func(name, content string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		return path
	}

	session := connectTestClient(t, server)

	// A text attachment keeps deltas, so any delete removes the whole chain.
	base := strings.Repeat("stable line for the delta codec\n", 40)
	first := callTool[attachmentView](t, session, "attach_file", map[string]any{
		"task_id": taskID,
		"path":    write("spec.md", base),
	})
	second := callTool[attachmentView](t, session, "update_attachment", map[string]any{
		"attachment_id": first.ID,
		"path":          write("spec-v2.md", strings.Replace(base, "stable line", "revised line", 1)),
	})
	third := callTool[attachmentView](t, session, "update_attachment", map[string]any{
		"attachment_id": second.ID,
		"path":          write("spec-v3.md", strings.Replace(base, "stable line", "third line", 1)),
	})

	chain := callTool[deleteAttachmentOutput](t, session, "delete_attachment", map[string]any{
		"attachment_id": second.ID,
	})
	if len(chain.Deleted) != 3 || chain.Current != "" {
		t.Fatalf("delete_attachment(text) = %+v", chain)
	}
	if chain.Deleted[0] != first.ID || chain.Deleted[2] != third.ID {
		t.Fatalf("deleted chain = %v", chain.Deleted)
	}
	for _, id := range chain.Deleted {
		result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
			Name:      "get_attachment",
			Arguments: map[string]any{"attachment_id": id},
		})
		if err != nil {
			t.Fatalf("CallTool() error = %v", err)
		}
		if !result.IsError {
			t.Fatalf("get_attachment(%s) after delete = %+v", id, result)
		}
	}

	// A non-text attachment stores full copies, so one revision is removable.
	document := callTool[attachmentView](t, session, "attach_file", map[string]any{
		"task_id": taskID,
		"path":    write("doc.pdf", "%PDF-1.7 first"),
	})
	revision := callTool[attachmentView](t, session, "update_attachment", map[string]any{
		"attachment_id": document.ID,
		"path":          write("doc-v2.pdf", "%PDF-1.7 second"),
	})
	single := callTool[deleteAttachmentOutput](t, session, "delete_attachment", map[string]any{
		"attachment_id": document.ID,
	})
	if len(single.Deleted) != 1 || single.Deleted[0] != document.ID || single.Current != revision.ID {
		t.Fatalf("delete_attachment(binary) = %+v", single)
	}
	if current := callTool[getAttachmentOutput](t, session, "get_attachment", map[string]any{"attachment_id": revision.ID}); current.ID != revision.ID {
		t.Fatalf("remaining revision = %+v", current)
	}

	result, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name:      "delete_attachment",
		Arguments: map[string]any{"attachment_id": "ATT-999"},
	})
	if err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}
	if !result.IsError {
		t.Fatalf("delete_attachment(missing) = %+v", result)
	}
}

func TestStartTaskRequiresExplicitTakeover(t *testing.T) {
	server, service := newTestServerVersion(t, "2")
	ctx := context.Background()
	created, err := service.Add(ctx, task.AddInput{ProjectID: 1, Title: "shared"})
	if err != nil {
		t.Fatal(err)
	}
	session := connectTestClient(t, server)
	callTool[executionBundleV2View](t, session, "start_task", map[string]any{"task_id": created.Number.String(), "agent_id": "agent-a", "request_id": "start-a"})
	args := map[string]any{"task_id": created.Number.String(), "agent_id": "agent-b", "request_id": "start-b"}
	result, err := session.CallTool(ctx, &mcpgo.CallToolParams{Name: "start_task", Arguments: args})
	if err != nil || !result.IsError {
		t.Fatalf("competing start = %+v, %v", result, err)
	}
	envelope, ok := result.StructuredContent.(map[string]any)
	if !ok || envelope["code"] != "conflict" {
		t.Fatalf("conflict = %#v", result.StructuredContent)
	}
	current, err := service.Get(ctx, created.ID)
	if err != nil || current.ClaimedBy == nil || *current.ClaimedBy != "agent-a" {
		t.Fatalf("claim = %+v, %v", current, err)
	}
	args["takeover"] = true
	taken := callTool[executionBundleV2View](t, session, "start_task", args)
	if taken.Task.ClaimedBy != "agent-b" {
		t.Fatalf("takeover = %+v", taken.Task)
	}
	replay := callTool[executionBundleV2View](t, session, "start_task", args)
	if replay.Task.ClaimedBy != "agent-b" {
		t.Fatalf("replay = %+v", replay.Task)
	}
}

func TestExplicitTaskDecisionsResolveSupersession(t *testing.T) {
	server, _ := newTestServerVersion(t, "2")
	session := connectTestClient(t, server)
	created := callTool[createTaskV2Output](t, session, "create_task", map[string]any{"title": "Auth"})
	decision1 := callTool[decisionView](t, session, "record_decision", map[string]any{"request_id": "decision-1", "title": "Original", "decision": "Original rule", "status": "accepted"})
	extra := callTool[decisionView](t, session, "record_decision", map[string]any{"request_id": "extra", "title": "Architecture", "decision": "Separate rule", "status": "accepted"})
	withoutRefs := callTool[executionBundleV2View](t, session, "get_task_execution_bundle", map[string]any{"task_id": created.Task.ID})
	if len(withoutRefs.RelatedDecisions) != 0 {
		t.Fatalf("unreferenced decisions injected: %+v", withoutRefs.RelatedDecisions)
	}
	proposed := callTool[decisionView](t, session, "record_decision", map[string]any{"request_id": "proposed", "title": "Proposal", "decision": "Maybe"})
	failed, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "update_task", Arguments: map[string]any{"task_id": created.Task.ID, "decision_ids": []string{proposed.ID}}})
	if err != nil || !failed.IsError {
		t.Fatalf("proposed reference = %+v, %v", failed, err)
	}
	updated := callTool[taskView](t, session, "update_task", map[string]any{"task_id": created.Task.ID, "decision_ids": []string{decision1.ID, extra.ID}})
	if len(updated.DecisionIDs) != 2 || updated.DecisionIDs[0] != decision1.ID || updated.DecisionIDs[1] != extra.ID {
		t.Fatalf("task references = %+v", updated.DecisionIDs)
	}
	startArgs := map[string]any{"task_id": created.Task.ID, "request_id": "start-decisions"}
	first := callTool[executionBundleV2View](t, session, "start_task", startArgs)
	if len(first.RelatedDecisions) != 2 || first.RelatedDecisions[0].Effective.ID != decision1.ID || first.RelatedDecisions[1].Effective.ID != extra.ID {
		t.Fatalf("start bundle = %+v", first.RelatedDecisions)
	}
	decision2 := callTool[decisionView](t, session, "record_decision", map[string]any{"request_id": "decision-2", "title": "Replacement", "decision": "Updated rule", "status": "accepted", "supersedes_id": decision1.ID})
	decision3 := callTool[decisionView](t, session, "record_decision", map[string]any{"request_id": "decision-3", "title": "Final", "decision": "Final rule", "status": "accepted", "supersedes_id": decision2.ID})
	callTool[taskView](t, session, "update_task", map[string]any{"task_id": created.Task.ID, "decision_ids": []string{decision1.ID, extra.ID}})
	for _, name := range []string{"start_task", "get_task_execution_bundle"} {
		args := map[string]any{"task_id": created.Task.ID}
		if name == "start_task" {
			args = startArgs
		}
		got := callTool[executionBundleV2View](t, session, name, args)
		if len(got.RelatedDecisions) != 2 || got.RelatedDecisions[0].ReferencedID != decision1.ID || got.RelatedDecisions[0].Effective.ID != decision3.ID || got.RelatedDecisions[1].Effective.ID != extra.ID {
			t.Fatalf("%s references = %+v", name, got.RelatedDecisions)
		}
	}
	cleared := callTool[taskView](t, session, "update_task", map[string]any{"task_id": created.Task.ID, "decision_ids": []string{}})
	if len(cleared.DecisionIDs) != 0 {
		t.Fatalf("cleared references = %+v", cleared.DecisionIDs)
	}
	bundle := callTool[executionBundleV2View](t, session, "get_task_execution_bundle", map[string]any{"task_id": created.Task.ID})
	if len(bundle.RelatedDecisions) != 0 {
		t.Fatalf("unexpected references = %+v", bundle.RelatedDecisions)
	}
}
