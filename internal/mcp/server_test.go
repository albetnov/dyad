package mcp

import (
	"context"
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
	server := New(context.Background(), core.ProjectID(1), projectService, service, decisionService, questionService, releaseService, attachmentService, searchService, nil)
	server.SetWorkflowService(workflow.New(sqlite.NewWorkflowRunner(db.Gorm, testClock())))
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
	server, service := newTestServer(t)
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
			t.Fatalf("legacy tool %q is registered", name)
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
	server, _ := newTestServer(t)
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
	server, service := newTestServer(t)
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
	server, service := newTestServer(t)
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
	server, _ := newTestServer(t)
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
	server, _ := newTestServer(t)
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
	server, service := newTestServer(t)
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
	server, service := newTestServer(t)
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

func TestV2ReopenCreatesAndStartsCorrectiveChild(t *testing.T) {
	server, service := newTestServer(t)
	session := connectTestClient(t, server)
	parent, err := service.Add(context.Background(), task.AddInput{
		ProjectID:          1,
		Title:              "Ship feature",
		AcceptanceCriteria: []task.AcceptanceCriterion{{Text: "Works end to end", Satisfied: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Claim(context.Background(), task.ClaimInput{TaskID: parent.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Add(context.Background(), task.AddInput{ProjectID: 1, ParentID: &parent.ID, Title: "Original implementation"}); err != nil {
		t.Fatal(err)
	}
	completed := callTool[taskView](t, session, "complete_task", map[string]any{
		"task_id": parent.Number.String(), "request_id": "parent-complete", "summary": "Feature works end to end",
	})
	if completed.Status != "done" {
		t.Fatalf("parent completion = %+v", completed)
	}
	rejected, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{
		Name:      "update_task_status",
		Arguments: map[string]any{"task_id": parent.Number.String(), "status": "in_progress"},
	})
	if err != nil || !rejected.IsError {
		t.Fatalf("update_task_status reopened done task: %+v, %v", rejected, err)
	}
	envelope, ok := rejected.StructuredContent.(map[string]any)
	message, messageOK := envelope["message"].(string)
	if !ok || envelope["code"] != "invalid_transition" || !messageOK || !strings.Contains(message, "reopen_task") {
		t.Fatalf("done transition error lacks reopen guidance: %#v", rejected.StructuredContent)
	}

	args := map[string]any{
		"task_id": parent.Number.String(), "request_id": "parent-reopen", "reason": "Regression found in the retry path",
		"new_acceptance_criteria": []map[string]any{{"text": "Retry path keeps the established session"}},
		"start":                   true,
	}
	reopened := callTool[reopenTaskOutput](t, session, "reopen_task", args)
	replayed := callTool[reopenTaskOutput](t, session, "reopen_task", args)
	if !reopened.CreatedChild || reopened.Task.Status != "unassigned" || reopened.ActionableTask.ParentID != parent.Number.String() {
		t.Fatalf("reopen result = %+v", reopened)
	}
	if reopened.ActionableTask.ID != replayed.ActionableTask.ID || reopened.ActionableTask.UpdatedAt != replayed.ActionableTask.UpdatedAt {
		t.Fatalf("reopen replay changed result: %+v / %+v", reopened, replayed)
	}
	if reopened.ActionableTask.Status != "in_progress" || reopened.ExecutionContext == nil || reopened.ExecutionContext.Task.ID != reopened.ActionableTask.ID {
		t.Fatalf("started corrective child = %+v", reopened)
	}
	if len(reopened.Task.AcceptanceCriteria) != 2 || reopened.Task.AcceptanceCriteria[0].Satisfied || reopened.Task.AcceptanceCriteria[1].Satisfied {
		t.Fatalf("reopened criteria = %+v, want all unverified", reopened.Task.AcceptanceCriteria)
	}
	child := callTool[taskView](t, session, "get_task", map[string]any{"task_id": reopened.ActionableTask.ID})
	if !strings.Contains(child.Description, "Regression found in the retry path") || !strings.Contains(child.Description, "Feature works end to end") {
		t.Fatalf("corrective child description = %q", child.Description)
	}

	leaf, err := service.Add(context.Background(), task.AddInput{
		ProjectID:          1,
		Title:              "Verify one outcome",
		AcceptanceCriteria: []task.AcceptanceCriterion{{Text: "Verified", Satisfied: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Claim(context.Background(), task.ClaimInput{TaskID: leaf.ID}); err != nil {
		t.Fatal(err)
	}
	callTool[taskView](t, session, "complete_task", map[string]any{
		"task_id": leaf.Number.String(), "request_id": "leaf-complete", "summary": "Verified once",
	})
	leafReopen := callTool[reopenTaskOutput](t, session, "reopen_task", map[string]any{
		"task_id": leaf.Number.String(), "request_id": "leaf-reopen", "reason": "The result needs another check",
	})
	if leafReopen.CreatedChild || leafReopen.Task.ID != leaf.Number.String() || leafReopen.ActionableTask.ID != leaf.Number.String() || leafReopen.Task.Status != "unassigned" || leafReopen.Task.AcceptanceCriteria[0].Satisfied {
		t.Fatalf("leaf reopen = %+v", leafReopen)
	}
}

func TestCatalogsMatchCompatibilityFixtures(t *testing.T) {
	assertCatalogFixture(t)
}

func assertCatalogFixture(t *testing.T) {
	t.Helper()
	server, _ := newTestServer(t)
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
	fixturePath := filepath.Join("testdata", "tool_catalog.json")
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
		t.Fatalf("read current catalog fixture: %v", err)
	}
	if string(actual)+"\n" != string(expected) {
		t.Fatalf("catalog changed; update the fixture only for an intentional contract change")
	}
}

func TestV2MetadataUpdateUsesEmptyValuesForClearing(t *testing.T) {
	server, _ := newTestServer(t)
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
	server, service := newTestServer(t)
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
	server, _ := newTestServer(t)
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
	server, tasks := newTestServer(t)
	longText := strings.Repeat("Detailed implementation context and verification note. ", 40)
	criteria := []task.AcceptanceCriterion{{Text: longText + " criterion A"}, {Text: longText + " criterion B"}}
	item, err := tasks.Add(context.Background(), task.AddInput{ProjectID: 1, Title: "payload comparison", Description: longText, AcceptanceCriteria: criteria})
	if err != nil {
		t.Fatal(err)
	}
	session := connectTestClient(t, server)
	list, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "list_tasks", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "get_task_execution_bundle", Arguments: map[string]any{"task_id": item.Number.String()}})
	if err != nil {
		t.Fatal(err)
	}
	markdown, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "get_task_execution_bundle", Arguments: map[string]any{"task_id": item.Number.String(), "format": "markdown"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(toolText(t, markdown), "payload comparison") || markdown.StructuredContent != nil {
		t.Fatalf("explicit Markdown response = %+v", markdown)
	}
	if text := toolText(t, list); !json.Valid([]byte(text)) {
		t.Fatalf("structured output text fallback is not JSON: %q", text)
	}
	if bundle.StructuredContent == nil {
		t.Fatal("missing structured bundle content")
	}
}

func TestV2AttachmentRangesOmitSectionsByDefault(t *testing.T) {
	server, _ := newTestServer(t)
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

func TestAttachmentMutationsAreScopedToCurrentProject(t *testing.T) {
	server, _ := newTestServer(t)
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
	server, _ := newTestServer(t)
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
	server, service := newTestServer(t)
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
	server, _ := newTestServer(t)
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
