package mcp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/albetnov/dyad/internal/agentinstructions"
	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/search"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/version"
	"github.com/albetnov/dyad/internal/workflow"
)

type toolErrorEnvelope struct {
	Code      string         `json:"code"`
	Message   string         `json:"message"`
	Retryable bool           `json:"retryable"`
	Details   map[string]any `json:"details,omitempty"`
}

func addTool[In, Out any](sdk *mcpgo.Server, version string, tool *mcpgo.Tool, handler mcpgo.ToolHandlerFor[In, Out]) {
	if version != "2" {
		mcpgo.AddTool(sdk, tool, handler)
		return
	}
	if description := v2ToolDescription(tool.Name); description != "" {
		tool.Description = description
	}
	readOnly := isReadOnlyTool(tool.Name)
	destructive := isDestructiveTool(tool.Name)
	tool.Annotations = &mcpgo.ToolAnnotations{ReadOnlyHint: readOnly, DestructiveHint: &destructive, IdempotentHint: readOnly || isReplayableWrite(tool.Name), OpenWorldHint: boolPointer(false)}
	if schema, err := jsonschema.For[In](nil); err == nil {
		switch tool.Name {
		case "list_tasks", "list_decisions", "list_questions", "list_releases", "list_attachments", "search":
			if property := schema.Properties["limit"]; property != nil {
				// Zero is the explicit default sentinel used by the handlers.
				property.Minimum = jsonschema.Ptr(float64(0))
				property.Maximum = jsonschema.Ptr(float64(100))
			}
		}
		switch tool.Name {
		case "start_task", "complete_task", "record_decision":
			if property := schema.Properties["request_id"]; property != nil {
				property.MinLength = jsonschema.Ptr(1)
			}
		}
		for _, field := range requiredIdentifierFields(tool.Name) {
			if property := schema.Properties[field]; property != nil {
				property.MinLength = jsonschema.Ptr(1)
			}
		}
		if tool.Name == "update_task_status" {
			if property := schema.Properties["completion_ratio"]; property != nil {
				// Zero means "no partial-completion ratio" and remains valid.
				property.Minimum = jsonschema.Ptr(float64(0))
				property.Maximum = jsonschema.Ptr(0.9)
			}
		}
		if tool.Name == "get_attachment" {
			if property := schema.Properties["offset"]; property != nil {
				property.Minimum = jsonschema.Ptr(float64(0))
			}
			if property := schema.Properties["limit"]; property != nil {
				// Zero selects the tool's media-specific/default read behavior.
				property.Minimum = jsonschema.Ptr(float64(0))
				property.Maximum = jsonschema.Ptr(float64(attachment.MaxReadLimit))
			}
			if property := schema.Properties["read_in_ranges"]; property != nil && property.Items != nil {
				for _, field := range []string{"start_line", "end_line"} {
					if line := property.Items.Properties[field]; line != nil {
						line.Minimum = jsonschema.Ptr(float64(0))
					}
				}
			}
		}
		for field, values := range closedVocabulary(tool.Name) {
			if property := schema.Properties[field]; property != nil {
				property.Enum = values
			}
		}
		if tool.Name == "list_tasks" {
			if statuses := schema.Properties["statuses"]; statuses != nil && statuses.Items != nil {
				statuses.Items.Enum = []any{"unassigned", "in_progress", "awaiting_review", "blocked", "done", "cancelled"}
			}
		}
		tool.InputSchema = schema
	}
	var inputSchema *jsonschema.Resolved
	var rawInputSchema *jsonschema.Schema
	if schema, ok := tool.InputSchema.(*jsonschema.Schema); ok && schema != nil {
		rawInputSchema = schema
		resolved, err := schema.Resolve(nil)
		if err != nil {
			panic(fmt.Sprintf("resolve generated input schema for %s: %v", tool.Name, err))
		}
		inputSchema = resolved
	}
	if schema, err := jsonschema.For[Out](nil); err == nil && schema.Type == "object" {
		// MCP tool output schemas are object schemas. jsonschema.For[any]
		// produces the boolean schema `true`, which older MCP protocol
		// versions cannot represent as a tool output schema.
		tool.OutputSchema = schema
	}
	makeToolError := structuredToolError
	if version == "2" {
		makeToolError = structuredToolErrorV2
	}
	wrapped := func(ctx context.Context, req *mcpgo.CallToolRequest) (*mcpgo.CallToolResult, error) {
		var input In
		arguments := json.RawMessage(`{}`)
		if req.Params.Arguments != nil {
			arguments = req.Params.Arguments
		}
		if inputSchema != nil {
			var value any
			if err := json.Unmarshal(arguments, &value); err != nil {
				return makeToolError(fmt.Errorf("%w: malformed arguments", core.ErrInvalidInput)), nil
			}
			if err := inputSchema.Validate(value); err != nil {
				return makeToolError(fmt.Errorf("%w: %s", core.ErrInvalidInput, inputValidationMessage(rawInputSchema, value))), nil
			}
		}
		if err := json.Unmarshal(arguments, &input); err != nil {
			return makeToolError(fmt.Errorf("%w: malformed arguments", core.ErrInvalidInput)), nil
		}
		result, output, err := handler(ctx, req, input)
		if err != nil {
			return makeToolError(err), nil
		}
		if result == nil {
			result = &mcpgo.CallToolResult{}
		}
		if any(output) == nil && result.Content != nil {
			return result, nil
		}
		encoded, err := json.Marshal(output)
		if err != nil {
			return makeToolError(err), nil
		}
		result.StructuredContent = json.RawMessage(encoded)
		if result.Content == nil {
			result.Content = []mcpgo.Content{&mcpgo.TextContent{Text: string(encoded)}}
		}
		return result, nil
	}
	sdk.AddTool(tool, wrapped)
}

func requiredIdentifierFields(name string) []string {
	switch name {
	case "get_task", "complete_task", "get_task_execution_bundle", "start_task", "update_task", "update_task_status", "delete_task":
		return []string{"task_id"}
	case "get_decision", "update_decision_status":
		return []string{"decision_id"}
	case "supersede_decision":
		return []string{"decision_id", "superseded_by"}
	case "get_question", "resolve_open_question":
		return []string{"question_id"}
	case "get_release", "cut_release":
		return []string{"release_id"}
	case "get_attachment", "download_attachment", "update_attachment", "delete_attachment":
		return []string{"attachment_id"}
	case "supersede_attachment":
		return []string{"attachment_id", "superseded_by"}
	}
	return nil
}

// v2ToolDescription keeps the compact v1 catalog byte-for-byte stable while
// giving each v2 operation the selection and lifecycle context an agent needs.
func v2ToolDescription(name string) string {
	return map[string]string{
		"get_project":               "Read project identity and its Markdown cover. Use for the current project or pass project_id to select another; use update_project to change the cover. Returns identity, root, and cover; no records change.",
		"update_project":            "Replace the current project's Markdown cover; use when project-level context changes, not for task notes. This writes the supplied description, and an empty string clears it. Returns the updated project.",
		"create_task":               "Create a task in the current project. Use for independently meaningful work; set start=true to also claim it and receive execution context. Creating without start does not claim it. Returns the task and, when started, its context; start=true requires request_id. V2 replaces create_tasks; call once per task.",
		"list_tasks":                "Read up to 10 task summaries by default (max 100) with status, release, claim, or criteria filters. Non-done tasks come before done tasks, newest first within each group; use statuses for active work or status=done for completed work. Use get_task for one record or get_task_execution_bundle for working context. Returns a cursor.",
		"get_task":                  "Read one task by task_id in the current project or project_id. Use for a known task's full record; use get_task_execution_bundle when you need related context. Returns the task; no records change. V2 replaces get_records with named read tools.",
		"complete_task":             "Record a task as complete after its acceptance criteria are reported satisfied. Requires a summary and stable request_id; this records reported state and does not verify code. Returns the completed task. For remaining work, use update_task_status instead. V2 replaces complete_tasks; call once per task.",
		"get_task_execution_bundle": "Read prompt-ready context for a task, including its parent, children, relevant questions, attachments, and explicit decision references with effective decisions. Use before implementation when context is needed; use get_task for only the task record. Returns JSON by default or Markdown when format=markdown; no records change.",
		"start_task":                "Claim an existing task and return its execution context, including the task bundle, in the same call. Use to begin work; claims are self-reported coordination metadata and never lock files or authorize updates. A competing claimant requires takeover=true. Requires request_id; retries refresh context without repeating the claim. V2 replaces claim_task.",
		"update_task":               "Update task metadata while leaving lifecycle status and claim metadata alone. Omitted fields stay unchanged; empty strings or arrays clear supported optional fields. Use update_task_status for progress or completion. Returns the updated task. V2 replaces update_tasks; call once per task.",
		"update_task_status":        "Move a task through its lifecycle and optionally record a progress summary or partial completion ratio. Claims do not authorize or block this write. Use complete_task for terminal completion with acceptance criteria; returns the updated task.",
		"delete_task":               "Permanently delete a leaf task. Use only when the record should be removed; tasks with children must first be reparented or deleted. Returns the deletion result; this cannot be undone through MCP. V2 replaces delete_tasks; call once per task.",
		"record_decision":           "Create a consequential architectural decision as proposed or accepted. Use for durable architectural constraints, not routine implementation choices. Requires request_id; to replace a decision in this call, set supersedes_id with accepted status, or create an accepted replacement and link it with supersede_decision. Returns the decision. V2 replaces raise_decision_request.",
		"list_decisions":            "Read up to 10 decision summaries by default (max 100), ordered accepted, proposed, rejected, then superseded; newest first within each status. Use status=accepted for current guidance or status=proposed for review; use get_decision for one full record. Returns a cursor.",
		"get_decision":              "Read one decision by decision_id in the current project or project_id. Use to inspect its context, options, consequences, and supersession state. Returns the decision; no records change.",
		"update_decision_status":    "Accept or reject a proposed decision. Use after reviewing its context and consequences; accepted decisions cannot be edited or rejected and must be replaced through supersession. Returns the updated decision.",
		"supersede_decision":        "Supersede an accepted decision with another accepted decision. Use when architectural guidance changes; create or identify the accepted replacement first. Returns the superseded record; the replacement remains separately readable.",
		"raise_open_question":       "Record a meaningful unresolved question anchored to a task, release, or relative path scopes. Use when uncertainty blocks a sound choice; do not use for routine planning. Returns the new open question.",
		"list_questions":            "Read up to 10 question summaries by default (max 100), ordered open then resolved; open questions sort critical to low priority, newest first within priority. Summaries include priority. Use status=open to find unresolved questions or filter by release; use get_question for one full record. Returns a cursor.",
		"get_question":              "Read one question by question_id in the current project or project_id. Use to inspect its context and anchors before deciding or resolving it. Returns the question; no records change.",
		"resolve_open_question":     "Resolve an open question by recording and linking an accepted decision. Use when the answer is a consequential architectural choice; if no decision is warranted, leave the question open and record progress on its task when applicable. Returns both linked records.",
		"search":                    "Search full text in the current project or pass project_id to select another. The first 16 distinct terms match as prefixes with OR; use a few distinctive words and refine broad results. Returns paginated compact matches, with optional hydrated records; use named reads when search is unnecessary.",
		"attach_file":               "Copy a local file into central attachment storage and link it to a task or project; text is indexed and visual files need a caption for search. Use for a new file, not a revision; revise with download_attachment then update_attachment. Returns attachment metadata.",
		"list_attachments":          "Read up to 10 current attachment summaries by default (max 100), optionally filtered by task. Set include_superseded=true only to inspect revision history; use get_attachment to read content. Returns a cursor.",
		"get_attachment":            "Read an attachment's content, byte page, or selected text ranges by attachment_id. Use for inspection; use download_attachment when you need a local editable copy. include_sections adds Markdown headings for range selection. Returns content and metadata; no records change.",
		"download_attachment":       "Materialize one attachment revision as a temporary local file for editing. Use before update_attachment; the returned file is removed when the server exits. Returns its path and metadata; no ledger record changes.",
		"update_attachment":         "Store the edited file as a new revision and supersede the selected attachment. Use after download_attachment; the filename and media type stay those of the attachment. Returns new revision metadata.",
		"supersede_attachment":      "Link an existing older attachment revision to an existing newer one without writing bytes. Both must belong to this project, and the successor must be newer; use update_attachment to create a revision with new bytes. Returns the successor attachment.",
		"delete_attachment":         "Permanently remove an attachment revision and its stored bytes. For text revision chains this removes the whole chain; for non-text revisions it relinks the remaining chain. Use only when removal is intended; IDs stop resolving. Returns removed IDs and any new current revision.",
		"declare_release":           "Create a planned release milestone with optional passive Git metadata. Use before assigning tasks or questions to the milestone; this does not cut a release. Returns the planned release.",
		"list_releases":             "Read up to 10 release summaries by default (max 100), with planned releases first. Filter status=planned or status=cut; use get_release for blockers and full metadata. Returns a cursor.",
		"get_release":               "Read one release and its critical-question blockers by release_id in the current project or project_id. Use before cutting to inspect the guard. Returns release metadata and blockers; no records change.",
		"cut_release":               "Transition a planned release to cut and capture the supplied passive Git metadata. Open critical questions on the release or its tasks block the cut unless force=true, which records the override. Returns cut state and blockers.",
	}[name]
}

// inputValidationMessage identifies a failing top-level field without exposing
// user-supplied values from the schema validator's diagnostic text.
func inputValidationMessage(schema *jsonschema.Schema, value any) string {
	object, ok := value.(map[string]any)
	if !ok || schema == nil {
		return "arguments must be an object matching the input schema"
	}
	for _, field := range schema.Required {
		if _, exists := object[field]; !exists {
			return fmt.Sprintf("missing required argument %q", field)
		}
	}
	fields := make([]string, 0, len(object))
	for field := range object {
		fields = append(fields, field)
	}
	sort.Strings(fields)
	for _, field := range fields {
		property := schema.Properties[field]
		if property == nil {
			if schema.AdditionalProperties != nil {
				if additional, err := schema.AdditionalProperties.Resolve(nil); err == nil && additional.Validate(object[field]) != nil {
					return fmt.Sprintf("unknown or invalid argument %q; check the input schema", field)
				}
			}
			continue
		}
		resolved, err := property.Resolve(nil)
		if err == nil && resolved.Validate(object[field]) != nil {
			if len(property.Enum) > 0 {
				return fmt.Sprintf("invalid argument %q; allowed values: %v", field, property.Enum)
			}
			if property.MinItems != nil && property.MaxItems != nil {
				return fmt.Sprintf("invalid argument %q; supply an array of %d to %d items matching the input schema", field, *property.MinItems, *property.MaxItems)
			}
			return fmt.Sprintf("invalid argument %q; check its type and constraints in the input schema", field)
		}
	}
	return "arguments do not match the input schema; check field types and constraints"
}

func structuredToolError(err error) *mcpgo.CallToolResult {
	return structuredToolErrorWithMessage(err, safeToolErrorMessage(err))
}

func structuredToolErrorV2(err error) *mcpgo.CallToolResult {
	message := safeToolErrorMessage(err)
	if code, _ := errorCode(err); code != "internal" {
		if recovery := toolErrorRecovery(code); recovery != "" {
			message += " Next: " + recovery
		}
	}
	return structuredToolErrorWithMessage(err, message)
}

func toolErrorRecovery(code string) string {
	switch code {
	case "not_found":
		return "verify the identifier and project_id, then use the matching get or list tool to confirm the record"
	case "invalid_input":
		return "correct the named argument to match the advertised input schema and prerequisites; do not retry unchanged input"
	case "invalid_transition":
		return "inspect the record's current state and choose a supported lifecycle transition"
	case "conflict":
		return "for a task already claimed by another agent, review the claim and use takeover=true only when taking over; otherwise re-read the affected record and satisfy its current prerequisites before retrying"
	case "unmet_criteria":
		return "update the acceptance criteria that are verified, or record remaining work with update_task_status"
	case "invalid_cursor":
		return "restart the list or search call without a cursor, then continue with its returned next_cursor"
	}
	return ""
}

func structuredToolErrorWithMessage(err error, message string) *mcpgo.CallToolResult {
	code, retryable := errorCode(err)
	var details map[string]any
	var transition *task.TransitionError
	if errors.As(err, &transition) {
		allowed := make([]string, 0, 5)
		for _, candidate := range []task.Status{task.StatusUnassigned, task.StatusInProgress, task.StatusAwaitingReview, task.StatusBlocked, task.StatusDone, task.StatusCancelled} {
			if task.CanTransition(transition.Current, candidate) {
				allowed = append(allowed, string(candidate))
			}
		}
		details = map[string]any{"current_state": string(transition.Current), "allowed_states": allowed}
	}
	var unmet *task.UnmetCriterionError
	if errors.As(err, &unmet) {
		details = map[string]any{"unmet_criteria": unmet.Criterion}
	}
	envelope := toolErrorEnvelope{Code: code, Message: message, Retryable: retryable, Details: details}
	encoded, _ := json.Marshal(envelope)
	return &mcpgo.CallToolResult{Content: []mcpgo.Content{&mcpgo.TextContent{Text: string(encoded)}}, StructuredContent: envelope, IsError: true}
}

func safeToolErrorMessage(err error) string {
	if code, _ := errorCode(err); code == "internal" {
		slog.Error("MCP tool failed", "error", err)
		return "internal operation failed"
	}
	return err.Error()
}

func closedVocabulary(name string) map[string][]any {
	switch name {
	case "list_tasks":
		return map[string][]any{"status": {"unassigned", "in_progress", "awaiting_review", "blocked", "done", "cancelled"}, "owner": {"unclaimed", "claimed", "mine", "stale"}, "criteria": {"unmet", "met", "partial"}, "detail": {"summary", "full"}}
	case "list_decisions":
		return map[string][]any{"status": {"proposed", "accepted", "rejected", "superseded"}, "detail": {"summary", "full"}}
	case "list_questions":
		return map[string][]any{"status": {"open", "resolved"}, "detail": {"summary", "full"}}
	case "list_releases":
		return map[string][]any{"status": {"planned", "cut"}, "detail": {"summary", "full"}}
	case "list_attachments":
		return map[string][]any{"detail": {"summary", "full"}}
	case "search":
		return map[string][]any{"kind": {"task", "decision", "question", "attachment"}}
	case "get_task_execution_bundle":
		return map[string][]any{"format": {"json", "markdown"}}
	case "record_decision":
		return map[string][]any{"status": {"proposed", "accepted"}}
	case "update_task_status":
		return map[string][]any{"status": {"unassigned", "in_progress", "awaiting_review", "blocked", "done", "cancelled"}}
	case "update_decision_status":
		return map[string][]any{"status": {"accepted", "rejected"}}
	case "raise_open_question":
		return map[string][]any{"priority": {"low", "medium", "high", "critical"}}
	}
	return nil
}

func boolPointer(value bool) *bool { return &value }
func isReadOnlyTool(name string) bool {
	switch name {
	case "get_project", "get_task", "get_task_execution_bundle", "get_decision", "get_question", "get_release", "get_attachment", "list_tasks", "list_decisions", "list_questions", "list_releases", "list_attachments", "search":
		return true
	}
	return false
}
func isDestructiveTool(name string) bool {
	switch name {
	case "delete_task", "delete_tasks", "delete_attachment", "supersede_attachment", "supersede_decision", "cut_release":
		return true
	}
	return false
}
func isReplayableWrite(name string) bool {
	switch name {
	case "start_task", "complete_task", "record_decision":
		return true
	}
	return false
}

const serverInstructions = `Dyad is a local project task ledger.
Claim metadata is self-reported and advisory. It never blocks an update.
Use task IDs such as TSK-1. Use create_task, update_task, update_task_status,
and delete_task for one task, or create_tasks, update_tasks, and delete_tasks
for batches with per-item results. Use get_task_execution_bundle for prompt-ready
task context including parent, children, explicit decision references, relevant open questions, and attachments; decisions remain project-wide records. Use raise_decision_request,
list_decisions, get_decision, update_decision_status, and supersede_decision
for architectural decision records. Use raise_open_question, list_questions,
get_question, and resolve_open_question for contextual open questions.
Use search for cross-project full-text search. Use get_project and update_project
for the project's Markdown cover, and attach_file with no task_id for
project-owned files. Attach files to tasks by passing task_id.
To change an attachment, call download_attachment, edit the returned file with
your own tools, then call update_attachment with that path.
Use declare_release to plan a milestone, cut_release to cut it after its critical
open questions are resolved, and get_release to inspect blockers. Assign tasks
and questions to releases with task/question release fields.`

const serverInstructionsV2 = agentinstructions.V2

// Server is Dyad's MCP adapter.
type Server struct {
	apiVersion  string
	workflows   *workflow.Service
	projectID   core.ProjectID
	projects    *project.Service
	tasks       *task.Service
	decisions   *decision.Service
	questions   *question.Service
	releases    *release.Service
	attachments *attachment.Service
	search      *search.Service
	sessionID   string
	sdk         *mcpgo.Server

	// downloadsDir holds materialized attachments. It is created on the first
	// download and removed when the server stops.
	downloadsMu  sync.Mutex
	downloadsDir string
}

// SetWorkflowService installs transactional v2 compound writes.
func (s *Server) SetWorkflowService(service *workflow.Service) { s.workflows = service }

// New constructs the MCP server, registers its tools, and advertises the
// attachments already stored for the project as resources.
func New(ctx context.Context, projectID core.ProjectID, projects *project.Service, tasks *task.Service, decisions *decision.Service, questions *question.Service, releases *release.Service, attachments *attachment.Service, searching *search.Service, logger *slog.Logger) *Server {
	return NewVersioned(ctx, "1", projectID, projects, tasks, decisions, questions, releases, attachments, searching, logger)
}

// NewVersioned constructs an MCP server with exactly one versioned tool catalog.
func NewVersioned(ctx context.Context, apiVersion string, projectID core.ProjectID, projects *project.Service, tasks *task.Service, decisions *decision.Service, questions *question.Service, releases *release.Service, attachments *attachment.Service, searching *search.Service, logger *slog.Logger) *Server {
	if apiVersion != "1" && apiVersion != "2" {
		panic("unsupported MCP API version")
	}
	s := &Server{
		apiVersion:  apiVersion,
		projectID:   projectID,
		projects:    projects,
		tasks:       tasks,
		decisions:   decisions,
		questions:   questions,
		releases:    releases,
		attachments: attachments,
		search:      searching,
		sessionID:   newSessionID(),
	}

	instructions := serverInstructions
	if apiVersion == "2" {
		instructions = serverInstructionsV2
	}
	s.sdk = mcpgo.NewServer(
		&mcpgo.Implementation{
			Name:    "dyad",
			Version: version.Current().Version,
		},
		&mcpgo.ServerOptions{
			Instructions: fmt.Sprintf("Dyad MCP contract v%s.\n%s", apiVersion, instructions),
			Logger:       logger,
		},
	)

	if apiVersion == "1" {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "get_project", Description: "Return the current project's identity and Markdown cover description."}, s.getProject)
	} else {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "get_project", Description: "Return project identity and Markdown cover; project_id defaults to the current project."}, s.getProjectV2)
	}

	addTool(s.sdk, s.apiVersion, &mcpgo.Tool{
		Name:        "update_project",
		Description: "Replace the current project's Markdown cover description. An empty description clears it.",
	}, s.updateProject)

	if apiVersion == "1" {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "create_task", Description: "Create an unassigned task in the current project."}, s.createTask)
	} else {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "create_task", Description: "Create a task; optionally start it and return its execution context. V2 no longer provides create_tasks; call this once per task."}, s.createTaskV2)
	}

	if apiVersion == "1" {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "create_tasks", Description: "Create tasks with per-item partial success."}, s.createTasks)
	}

	if apiVersion == "1" {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "list_tasks", Description: "List tasks in the current project with optional filters."}, s.listTasks)
	} else {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "list_tasks", Description: "List a page of current-project tasks with optional filters."}, s.listTasksV2)
	}
	if apiVersion == "2" {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "get_task", Description: "Return one task by ID from the current project or a specified project. V2 no longer provides get_records; use named read tools for individual records."}, s.getTask)
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "complete_task", Description: "Record a task as complete after all acceptance criteria are reported satisfied. Requires a summary and request_id; this does not verify the work. V2 no longer provides complete_tasks; call this once per task."}, s.completeTask)
	}

	if apiVersion == "1" {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "get_task_execution_bundle", Description: "Return a prompt-ready task execution bundle."}, s.getTaskExecutionBundle)
	} else {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "get_task_execution_bundle", Description: "Return structured task execution context. Set format=markdown for a Markdown rendering."}, s.getTaskExecutionBundleV2)
	}

	if apiVersion == "1" {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "claim_task", Description: "Record advisory claim metadata. A competing claimant requires takeover=true."}, s.claimTask)
	} else {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "start_task", Description: "Claim an existing task and return its execution context, including the task bundle. Use the returned context directly. Claims are advisory and do not lock files. Requires a request_id; a competing claimant requires takeover=true. Retries do not repeat the claim and refresh context so decision references resolve to current guidance."}, s.startTask)
	}

	if apiVersion == "1" {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "update_task", Description: "Update a task's title, description, or parent. Status and claim metadata are unchanged; use update_task_status for lifecycle transitions."}, s.updateTask)
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "update_tasks", Description: "Update metadata for multiple tasks. Returns one result per input item and allows partial success."}, s.updateTasks)
	} else {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "update_task", Description: "Update task metadata. Omitted fields stay unchanged; empty strings or arrays clear optional fields. V2 no longer provides update_tasks; call this once per task."}, s.updateTaskV2)
	}

	addTool(s.sdk, s.apiVersion, &mcpgo.Tool{
		Name:        "update_task_status",
		Description: "Update a task's status. Claim metadata is not an authorization gate.",
	}, s.updateTaskStatus)

	deleteDescription := "Delete a task that has no child tasks. Reparent or delete children first."
	if apiVersion == "2" {
		deleteDescription += " V2 no longer provides delete_tasks; call this once per task."
	}
	addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "delete_task", Description: deleteDescription}, s.deleteTask)

	if apiVersion == "1" {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{
			Name:        "delete_tasks",
			Description: "Delete multiple leaf tasks in input order. Returns one result per input item and allows partial success.",
		}, s.deleteTasks)
	}

	if apiVersion == "1" {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "raise_decision_request", Description: "Create a proposed architectural decision record."}, s.raiseDecisionRequest)
	} else {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "record_decision", Description: "Record a consequential architectural decision as proposed or accepted; requires a stable request_id. To replace an accepted decision, supply supersedes_id with accepted status."}, s.recordDecision)
	}

	if apiVersion == "1" {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "list_decisions", Description: "List decision records in the current project, optionally filtered by lifecycle status."}, s.listDecisions)
	} else {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "list_decisions", Description: "List paged decision summaries; use detail=full for complete records."}, s.listDecisionsV2)
	}

	if apiVersion == "1" {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "get_decision", Description: "Return one decision record by identifier."}, s.getDecision)
	} else {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "get_decision", Description: "Return one decision record by identifier and project."}, s.getDecisionV2)
	}

	addTool(s.sdk, s.apiVersion, &mcpgo.Tool{
		Name:        "update_decision_status",
		Description: "Accept or reject a proposed decision. Accepted decisions can only be superseded.",
	}, s.updateDecisionStatus)

	addTool(s.sdk, s.apiVersion, &mcpgo.Tool{
		Name:        "supersede_decision",
		Description: "Mark an accepted decision as superseded by another accepted decision.",
	}, s.supersedeDecision)

	addTool(s.sdk, s.apiVersion, &mcpgo.Tool{
		Name:        "raise_open_question",
		Description: "Create an open question anchored to a task or path scopes with priority and context.",
	}, s.raiseOpenQuestion)

	if apiVersion == "1" {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "list_questions", Description: "List open questions in the current project, optionally filtered by status."}, s.listQuestions)
	} else {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "list_questions", Description: "List paged question summaries; use detail=full for complete records."}, s.listQuestionsV2)
	}

	if apiVersion == "1" {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "get_question", Description: "Return one open question by identifier."}, s.getQuestion)
	} else {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "get_question", Description: "Return one question by identifier and project."}, s.getQuestionV2)
	}

	addTool(s.sdk, s.apiVersion, &mcpgo.Tool{
		Name:        "resolve_open_question",
		Description: "Resolve an open question into an accepted architectural decision and link both records.",
	}, s.resolveOpenQuestion)

	if apiVersion == "1" {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "search", Description: "Search records across registered projects."}, s.searchRecords)
	} else {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "search", Description: "Search the current project or a specified project. Terms are matched as prefixes with OR, up to 16 distinct terms; use a few distinctive words and refine broad results. Returns compact paginated matches with optional hydration."}, s.searchRecordsV2)
	}

	addTool(s.sdk, s.apiVersion, &mcpgo.Tool{
		Name:        "attach_file",
		Description: "Add a new attachment: copy a file into Dyad's central attachment store, link it to a task or the project, and index its text or caption. To revise an existing attachment, call download_attachment and then update_attachment.",
	}, s.attachFile)

	if apiVersion == "1" {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "list_attachments", Description: "List attachments in the current project, optionally limited to one task."}, s.listAttachments)
	} else {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "list_attachments", Description: "List paged attachment metadata; use detail=full for complete records."}, s.listAttachmentsV2)
	}

	if apiVersion == "1" {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "get_attachment", Description: "Read attachment content or ranges."}, s.getAttachment)
	} else {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "get_attachment", Description: "Read attachment content or ranges. Set include_sections to include the Markdown table of contents with range reads."}, s.getAttachmentV2)
	}

	addTool(s.sdk, s.apiVersion, &mcpgo.Tool{
		Name:        "download_attachment",
		Description: "Write one attachment revision to a local file and return its path. Edit the file with your own tools, then pass that path to update_attachment. The file is removed when the server exits.",
	}, s.downloadAttachment)

	addTool(s.sdk, s.apiVersion, &mcpgo.Tool{
		Name:        "update_attachment",
		Description: "Store a new revision of an attachment and supersede the previous one. The file keeps its attachment filename and media type. Text revisions are stored as a delta when that is smaller than a full copy.",
	}, s.updateAttachment)

	addTool(s.sdk, s.apiVersion, &mcpgo.Tool{
		Name:        "supersede_attachment",
		Description: "Mark an attachment as replaced by a newer revision without storing new bytes.",
	}, s.supersedeAttachment)

	addTool(s.sdk, s.apiVersion, &mcpgo.Tool{
		Name:        "delete_attachment",
		Description: "Permanently delete an attachment. A text attachment is stored as delta revisions, so deleting it removes the whole revision chain; a non-text attachment deletes only the given revision and relinks the chain. The bytes are removed and the ID stops resolving.",
	}, s.deleteAttachment)

	addTool(s.sdk, s.apiVersion, &mcpgo.Tool{
		Name:        "declare_release",
		Description: "Declare a planned release milestone with passive Git metadata. Tasks and questions can then be assigned to it.",
	}, s.declareRelease)

	if apiVersion == "1" {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "list_releases", Description: "List release milestones in the current project, optionally filtered by status."}, s.listReleases)
	} else {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "list_releases", Description: "List paged release summaries; use detail=full for complete records."}, s.listReleasesV2)
	}

	if apiVersion == "1" {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "get_release", Description: "Return one release milestone with its passive Git metadata and open critical question blockers."}, s.getRelease)
	} else {
		addTool(s.sdk, s.apiVersion, &mcpgo.Tool{Name: "get_release", Description: "Return one release milestone and blockers from the selected project."}, s.getReleaseV2)
	}

	addTool(s.sdk, s.apiVersion, &mcpgo.Tool{
		Name:        "cut_release",
		Description: "Cut a planned release. Open critical questions tagged to the release or its tasks block the cut unless force is set.",
	}, s.cutRelease)

	s.sdk.AddResourceTemplate(&mcpgo.ResourceTemplate{
		Name:        "attachment",
		Title:       "Dyad attachment",
		URITemplate: "dyad://attachment/{id}",
		Description: "Content of one stored attachment. Text media returns text; binary media returns base64.",
	}, s.readAttachmentResource)

	if ctx == nil {
		ctx = context.Background()
	}
	listed, err := attachments.List(ctx, attachment.ListInput{ProjectID: projectID})
	if err != nil && logger != nil {
		logger.Warn("list attachments for MCP resources", "error", err)
	}
	for _, item := range listed {
		s.registerAttachmentResource(item)
	}

	return s
}

// registerAttachmentResource advertises one stored file in resources/list. It
// is called at boot and whenever this server stores a new file; the URI
// template covers files added by other processes.
func (s *Server) registerAttachmentResource(item attachment.Attachment) {
	s.sdk.AddResource(&mcpgo.Resource{
		URI:         item.URI(),
		Name:        item.ID.String(),
		Title:       item.Filename,
		Description: attachmentResourceDescription(item),
		MIMEType:    item.MediaType,
		Size:        item.Size,
	}, s.readAttachmentResource)
}

// unregisterAttachmentResource drops a superseded revision from resources/list.
// Its URI still resolves through the template.
func (s *Server) unregisterAttachmentResource(id core.AttachmentID) {
	s.sdk.RemoveResources(attachment.Attachment{ID: id}.URI())
}

// readAttachmentResource serves the dyad://attachment/{id} URI published in
// bundles, CLI output, and exports.
func (s *Server) readAttachmentResource(ctx context.Context, req *mcpgo.ReadResourceRequest) (*mcpgo.ReadResourceResult, error) {
	uri := req.Params.URI
	id, err := attachment.ParseReference(uri)
	if err != nil {
		return nil, mcpgo.ResourceNotFoundError(uri)
	}

	content, err := s.attachments.Read(ctx, attachment.ReadInput{ID: id, Limit: attachment.MaxReadLimit})
	if err != nil {
		if errors.Is(err, core.ErrNotFound) {
			return nil, mcpgo.ResourceNotFoundError(uri)
		}
		return nil, fmt.Errorf("read attachment %s: %w", id, err)
	}
	if content.Truncated {
		return nil, fmt.Errorf("attachment %s exceeds %d bytes; read it with get_attachment", id, attachment.MaxReadLimit)
	}

	contents := &mcpgo.ResourceContents{URI: content.Attachment.URI(), MIMEType: content.Attachment.MediaType}
	if attachment.IsTextMedia(content.Attachment.MediaType) {
		contents.Text = string(content.Data)
	} else {
		contents.Blob = content.Data
	}
	return &mcpgo.ReadResourceResult{Contents: []*mcpgo.ResourceContents{contents}}, nil
}

func attachmentResourceDescription(item attachment.Attachment) string {
	if item.Caption != "" {
		return item.Caption
	}
	return fmt.Sprintf("%s attachment %s", item.ID, item.Filename)
}

// SDK exposes the underlying MCP server for clients, tests, and transports.
func (s *Server) SDK() *mcpgo.Server {
	return s.sdk
}

// Run serves MCP over the supplied transport.
func (s *Server) Run(ctx context.Context, transport mcpgo.Transport) error {
	defer s.cleanupDownloads()
	return s.sdk.Run(ctx, transport)
}

// downloadDir returns the session's materialization directory, creating it on
// first use.
func (s *Server) downloadDir() (string, error) {
	s.downloadsMu.Lock()
	defer s.downloadsMu.Unlock()
	if s.downloadsDir != "" {
		return s.downloadsDir, nil
	}
	dir, err := os.MkdirTemp("", "dyad-attachments-*")
	if err != nil {
		return "", fmt.Errorf("create download directory: %w", err)
	}
	s.downloadsDir = dir
	return dir, nil
}

func (s *Server) cleanupDownloads() {
	s.downloadsMu.Lock()
	defer s.downloadsMu.Unlock()
	if s.downloadsDir == "" {
		return
	}
	_ = os.RemoveAll(s.downloadsDir)
	s.downloadsDir = ""
}

func (s *Server) sessionIDFor(req *mcpgo.CallToolRequest) string {
	if req != nil && req.Session != nil {
		if id := req.Session.ID(); id != "" {
			return id
		}
	}
	return s.sessionID
}

func newSessionID() string {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err == nil {
		return "sess_" + hex.EncodeToString(bytes[:])
	}
	return fmt.Sprintf("sess_%d", time.Now().UTC().UnixNano())
}
