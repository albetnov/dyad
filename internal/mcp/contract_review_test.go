package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestV2ContractReviewCatalogAndDescriptions(t *testing.T) {
	server, _ := newTestServerVersion(t, "2")
	session := connectTestClient(t, server)
	listing, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"attach_file", "complete_task", "create_task", "cut_release", "declare_release", "delete_attachment", "delete_task",
		"download_attachment", "get_attachment", "get_decision", "get_project", "get_question", "get_release", "get_task", "get_task_execution_bundle",
		"list_attachments", "list_decisions", "list_questions", "list_releases", "list_tasks", "raise_open_question", "record_decision", "resolve_open_question", "search",
		"start_task", "supersede_attachment", "supersede_decision", "update_attachment", "update_decision_status", "update_project", "update_task", "update_task_status",
	}
	got := make([]string, 0, len(listing.Tools))
	byName := make(map[string]*mcpgo.Tool, len(listing.Tools))
	for _, tool := range listing.Tools {
		got = append(got, tool.Name)
		byName[tool.Name] = tool
		if strings.TrimSpace(tool.Description) == "" {
			t.Errorf("v2 tool %q has no description", tool.Name)
			continue
		}
		if len(tool.Description) > 500 {
			t.Errorf("v2 tool %q description is %d bytes; keep selection guidance concise", tool.Name, len(tool.Description))
		}
		if !strings.Contains(strings.ToLower(tool.Description), "return") {
			t.Errorf("v2 tool %q description does not explain its result: %q", tool.Name, tool.Description)
		}
	}
	if len(got) != len(want) {
		t.Fatalf("v2 tool count = %d, want %d; names: %v", len(got), len(want), got)
	}
	for _, name := range want {
		if byName[name] == nil {
			t.Errorf("v2 tool %q is missing", name)
		}
	}

	for name, fragment := range map[string]string{
		"start_task":                "claims are self-reported coordination metadata",
		"complete_task":             "does not verify code",
		"record_decision":           "not routine implementation choices",
		"supersede_decision":        "accepted replacement first",
		"raise_open_question":       "do not use for routine planning",
		"cut_release":               "force=true",
		"attach_file":               "not a revision",
		"download_attachment":       "removed when the server exits",
		"get_task_execution_bundle": "effective decisions",
	} {
		if description := byName[name].Description; !strings.Contains(description, fragment) {
			t.Errorf("%s description lacks lifecycle guidance %q: %q", name, fragment, description)
		}
	}
}

func TestV2SchemaConstraintsMatchDocumentedRanges(t *testing.T) {
	server, _ := newTestServerVersion(t, "2")
	session := connectTestClient(t, server)
	listing, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	byName := make(map[string]*mcpgo.Tool, len(listing.Tools))
	for _, tool := range listing.Tools {
		byName[tool.Name] = tool
	}
	for _, name := range []string{"list_tasks", "list_decisions", "list_questions", "list_releases", "list_attachments", "search"} {
		if min, max := inputNumberBounds(byName[name], "limit"); min != 0 || max != 100 {
			t.Errorf("%s.limit bounds = %v..%v, want 0..100 (zero selects the default)", name, min, max)
		}
	}
	if min, max := inputNumberBounds(byName["update_task_status"], "completion_ratio"); min != 0 || max != 0.9 {
		t.Errorf("update_task_status.completion_ratio bounds = %v..%v, want 0..0.9 (zero means omitted)", min, max)
	}
	if min, max := inputNumberBounds(byName["get_attachment"], "limit"); min != 0 || max != 8*1024*1024 {
		t.Errorf("get_attachment.limit bounds = %v..%v, want 0..8388608 (zero selects default/media behavior)", min, max)
	}
	if min, _ := inputNumberBounds(byName["get_attachment"], "offset"); min != 0 {
		t.Errorf("get_attachment.offset minimum = %v, want 0", min)
	}
	for _, pair := range []struct{ name, field string }{
		{"start_task", "request_id"}, {"complete_task", "request_id"}, {"record_decision", "request_id"},
		{"get_task", "task_id"}, {"get_decision", "decision_id"}, {"supersede_decision", "superseded_by"},
		{"get_question", "question_id"}, {"get_release", "release_id"}, {"get_attachment", "attachment_id"},
	} {
		if min := inputStringMinLength(byName[pair.name], pair.field); min != 1 {
			t.Errorf("%s.%s minLength = %d, want 1", pair.name, pair.field, min)
		}
	}

	zero, err := session.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "list_tasks", Arguments: map[string]any{"limit": 0}})
	if err != nil {
		t.Fatal(err)
	}
	if zero.IsError {
		t.Fatalf("limit=0 is the documented default sentinel: %+v", zero)
	}
}

func TestV1DescriptionsRemainOnLegacyContract(t *testing.T) {
	server, _ := newTestServerVersion(t, "1")
	session := connectTestClient(t, server)
	listing, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range listing.Tools {
		if tool.Name == "update_project" && tool.Description != "Replace the current project's Markdown cover description. An empty description clears it." {
			t.Fatalf("v1 update_project description changed: %q", tool.Description)
		}
	}
}

func TestV2ErrorsAddRecoveryGuidanceWithoutChangingCodes(t *testing.T) {
	server2, _ := newTestServerVersion(t, "2")
	v2 := connectTestClient(t, server2)
	missing, err := v2.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "get_task", Arguments: map[string]any{"task_id": "TSK-999"}})
	if err != nil {
		t.Fatal(err)
	}
	envelope, ok := missing.StructuredContent.(map[string]any)
	if !missing.IsError || !ok || envelope["code"] != "not_found" {
		t.Fatalf("v2 missing-record error = %+v", missing)
	}
	message, _ := envelope["message"].(string)
	if !strings.Contains(message, "Next:") || !strings.Contains(message, "project_id") || !strings.Contains(message, "get or list") {
		t.Fatalf("v2 not-found recovery guidance = %q", message)
	}

	server1, _ := newTestServerVersion(t, "1")
	v1 := connectTestClient(t, server1)
	legacy, err := v1.CallTool(context.Background(), &mcpgo.CallToolParams{Name: "get_task_execution_bundle", Arguments: map[string]any{"task_id": "TSK-999"}})
	if err != nil {
		t.Fatal(err)
	}
	legacyMessage := toolText(t, legacy)
	if !legacy.IsError || strings.Contains(legacyMessage, "Next:") {
		t.Fatalf("v1 error contract changed: %+v", legacy)
	}
}

func inputNumberBounds(tool *mcpgo.Tool, field string) (minimum, maximum float64) {
	data, err := json.Marshal(tool.InputSchema)
	if err != nil {
		return 0, 0
	}
	var schema struct {
		Properties map[string]struct {
			Minimum float64 `json:"minimum"`
			Maximum float64 `json:"maximum"`
		} `json:"properties"`
	}
	if json.Unmarshal(data, &schema) != nil {
		return 0, 0
	}
	return schema.Properties[field].Minimum, schema.Properties[field].Maximum
}

func inputStringMinLength(tool *mcpgo.Tool, field string) int {
	data, err := json.Marshal(tool.InputSchema)
	if err != nil {
		return 0
	}
	var schema struct {
		Properties map[string]struct {
			MinLength int `json:"minLength"`
		} `json:"properties"`
	}
	if json.Unmarshal(data, &schema) != nil {
		return 0
	}
	return schema.Properties[field].MinLength
}
