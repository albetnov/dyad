package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/albetnov/dyad/internal/cli"
	"github.com/albetnov/dyad/internal/contextresolve"
	"github.com/albetnov/dyad/internal/coordination"
	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/index"
	"github.com/albetnov/dyad/internal/workspace"
	"github.com/google/uuid"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type workspaceInput struct {
	Path string `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
}

type contextInput struct {
	Path        string   `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
	TaskID      string   `json:"task_id,omitempty" jsonschema:"canonical task UUIDv7 or a .dyad/tasks/<slug>.md path (optionally @-prefixed); omit to resolve paths without an assignment"`
	TargetPaths []string `json:"target_paths,omitempty" jsonschema:"workspace-relative paths to include in the reading plan"`
	Limit       int      `json:"limit,omitempty" jsonschema:"maximum references; defaults to 80 and is capped at 500"`
}

type claimInput struct {
	Path      string `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
	TaskID    string `json:"task_id" jsonschema:"canonical task UUIDv7 or a .dyad/tasks/<slug>.md path (optionally @-prefixed)"`
	SessionID string `json:"session_id,omitempty" jsonschema:"local session identifier; generated if omitted"`
}

type completeInput struct {
	Path           string `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
	TaskID         string `json:"task_id" jsonschema:"canonical task UUIDv7 or a .dyad/tasks/<slug>.md path (optionally @-prefixed)"`
	LeaseID        string `json:"lease_id,omitempty" jsonschema:"current lease token; omit to resolve this worktree's stored lease"`
	AcceptRevision bool   `json:"accept_revision,omitempty" jsonschema:"rebind to the current task revision instead of failing on digest mismatch (for example after flipping acceptance criteria)"`
}

type prepareTaskInput struct {
	Path         string   `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
	Title        string   `json:"title" jsonschema:"task title"`
	Body         string   `json:"body,omitempty" jsonschema:"optional Markdown body; generated Objective skeleton when omitted"`
	Criteria     []string `json:"criteria" jsonschema:"measurable acceptance criteria; at least one required, each starts unsatisfied"`
	ParentID     string   `json:"parent_id,omitempty" jsonschema:"parent task UUIDv7"`
	DependsOn    []string `json:"depends_on,omitempty" jsonschema:"dependency task UUIDv7s"`
	DecisionRefs []string `json:"decision_refs,omitempty" jsonschema:"linked decision UUIDv7s"`
	ReleaseID    string   `json:"release_id,omitempty" jsonschema:"release UUIDv7 this task belongs to"`
	PathScopes   []string `json:"path_scopes,omitempty" jsonschema:"workspace-relative path scopes or globs"`
}

type prepareDecisionInput struct {
	Path         string   `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
	Title        string   `json:"title" jsonschema:"decision title"`
	Context      string   `json:"context,omitempty" jsonschema:"context or problem the decision addresses"`
	Options      []string `json:"options_considered,omitempty" jsonschema:"options considered"`
	Decision     string   `json:"decision,omitempty" jsonschema:"chosen decision text; omit while undecided"`
	Consequences string   `json:"consequences,omitempty" jsonschema:"expected consequences"`
	PathScopes   []string `json:"path_scopes,omitempty" jsonschema:"workspace-relative path scopes or globs"`
	Body         string   `json:"body,omitempty" jsonschema:"optional Markdown body; generated Context/Decision/Consequences sections when omitted"`
	Accepted     bool     `json:"accepted,omitempty" jsonschema:"set only when a human explicitly agreed to this decision; otherwise recorded as proposed"`
}

type raiseQuestionInput struct {
	Path       string   `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
	Question   string   `json:"question" jsonschema:"verbatim open question text"`
	Context    string   `json:"context" jsonschema:"why this blocks or matters"`
	Priority   string   `json:"priority,omitempty" jsonschema:"critical, high, medium (default), or low"`
	TaskID     string   `json:"task_id,omitempty" jsonschema:"anchoring task (UUIDv7 or .dyad/tasks/<slug>.md path)"`
	ReleaseID  string   `json:"release_id,omitempty" jsonschema:"anchoring release UUIDv7"`
	PathScopes []string `json:"path_scopes,omitempty" jsonschema:"workspace-relative path scopes"`
}

type listQuestionsInput struct {
	Path      string `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
	Status    string `json:"status,omitempty" jsonschema:"open, resolved, or omit for all"`
	TaskID    string `json:"task_id,omitempty" jsonschema:"only questions anchored to this task (UUIDv7 or .dyad/tasks/<slug>.md path)"`
	ReleaseID string `json:"release_id,omitempty" jsonschema:"only questions anchored to this release UUIDv7"`
}

type getQuestionInput struct {
	Path       string `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
	QuestionID string `json:"question_id" jsonschema:"canonical question UUIDv7"`
}

type resolveQuestionInput struct {
	Path         string `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
	QuestionID   string `json:"question_id" jsonschema:"canonical question UUIDv7"`
	Decision     string `json:"decision" jsonschema:"chosen decision text"`
	Consequences string `json:"consequences,omitempty" jsonschema:"expected consequences"`
	Accepted     bool   `json:"accepted,omitempty" jsonschema:"set only when a human explicitly agreed to this decision; otherwise the decision is recorded as proposed"`
}

type checkReleaseInput struct {
	Path      string `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
	ReleaseID string `json:"release_id" jsonschema:"canonical release UUIDv7"`
	Force     bool   `json:"force,omitempty" jsonschema:"record forced=true on the release to override open critical blockers"`
}

type completion struct {
	TaskID string `json:"task_id"`
	Status string `json:"status"`
	Digest string `json:"digest"`
	Done   bool   `json:"done"`
}

type searchTasksInput struct {
	Path            string `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
	Query           string `json:"query" jsonschema:"search query text"`
	Limit           int    `json:"limit,omitempty" jsonschema:"maximum results (1-100); defaults to the CLI default of 20"`
	IncludeArchived bool   `json:"include_archived,omitempty" jsonschema:"include sealed archive records in results"`
}

type heartbeatInput struct {
	Path           string `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
	TaskID         string `json:"task_id" jsonschema:"canonical task UUIDv7 or a .dyad/tasks/<slug>.md path (optionally @-prefixed)"`
	LeaseID        string `json:"lease_id,omitempty" jsonschema:"current lease token; omit to resolve this worktree's stored lease"`
	TTLSeconds     int    `json:"ttl_seconds,omitempty" jsonschema:"lease renewal window in seconds; defaults to the CLI default"`
	AcceptRevision bool   `json:"accept_revision,omitempty" jsonschema:"rebind to the current task revision after reviewing an external edit, instead of failing on digest mismatch"`
}

type releaseInput struct {
	Path           string `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
	TaskID         string `json:"task_id" jsonschema:"canonical task UUIDv7 or a .dyad/tasks/<slug>.md path (optionally @-prefixed)"`
	LeaseID        string `json:"lease_id,omitempty" jsonschema:"current lease token; omit to resolve this worktree's stored lease"`
	AcceptRevision bool   `json:"accept_revision,omitempty" jsonschema:"rebind to the current task revision after reviewing an external edit, instead of failing on digest mismatch"`
}

type transitionInput struct {
	Path           string `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
	TaskID         string `json:"task_id" jsonschema:"canonical task UUIDv7 or a .dyad/tasks/<slug>.md path (optionally @-prefixed)"`
	Status         string `json:"status" jsonschema:"target lifecycle status (for example in_progress, awaiting_review, blocked); done is complete_task"`
	LeaseID        string `json:"lease_id,omitempty" jsonschema:"current lease token; omit to resolve this worktree's stored lease"`
	AcceptRevision bool   `json:"accept_revision,omitempty" jsonschema:"rebind to the current task revision after reviewing an external edit, instead of failing on digest mismatch"`
}

func registerTypedTools(server *sdk.Server) {
	sdk.AddTool(server, &sdk.Tool{Name: "validate_workspace", Description: "Validate the current workspace documents and relationships; invalid workspaces return diagnostics as a tool error. The result also carries the disposable index generation and freshness so clients can detect staleness in one call."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in workspaceInput) (*sdk.CallToolResult, workspace.Report, error) {
			args := []string{"validate", "--json"}
			if in.Path != "" {
				args = append(args, "--", in.Path)
			}
			result, _, report, err := runTypedWithIndex(ctx, args, in.Path)
			if err != nil {
				return result, report, err
			}
			return result, report, nil
		})
	sdk.AddTool(server, &sdk.Tool{Name: "resolve_context", Description: "Return a bounded reading plan for a task and/or paths; read the referenced files with filesystem tools."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in contextInput) (*sdk.CallToolResult, contextresolve.Plan, error) {
			args := []string{"context", "resolve", "--json"}
			if in.Path != "" {
				args = append(args, "--path="+in.Path)
			}
			for _, path := range in.TargetPaths {
				args = append(args, "--for-path="+path)
			}
			if in.Limit < 0 {
				return nil, contextresolve.Plan{}, fmt.Errorf("limit must not be negative")
			}
			if in.Limit > 0 {
				args = append(args, "--limit="+strconv.Itoa(in.Limit))
			}
			if in.TaskID != "" {
				resolved, err := resolveTaskToolRef(in.Path, in.TaskID, "task_id")
				if err != nil {
					return nil, contextresolve.Plan{}, err
				}
				args = append(args, "--", resolved)
			}
			return runTyped[contextresolve.Plan](ctx, args)
		})
	sdk.AddTool(server, &sdk.Tool{Name: "claim_task", Description: "Claim a ready task in this local coordination domain and return its lease token. Coordinator must already be initialized."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in claimInput) (*sdk.CallToolResult, coordination.Lease, error) {
			resolvedTaskID, err := resolveTaskToolRef(in.Path, in.TaskID, "task_id")
			if err != nil {
				return nil, coordination.Lease{}, err
			}
			in.TaskID = resolvedTaskID
			args := []string{"task", "claim", "--json"}
			if in.Path != "" {
				args = append(args, "--path="+in.Path)
			}
			if in.SessionID != "" {
				args = append(args, "--session="+in.SessionID)
			}
			args = append(args, "--", in.TaskID)
			return runTyped[coordination.Lease](ctx, args)
		})
	sdk.AddTool(server, &sdk.Tool{Name: "raise_open_question", Description: "File a consequential open question in .dyad/questions during any workflow when ambiguity materially affects scope, behavior, security, compatibility, or acceptance. After filing, describe the question in full in your session report (verbatim text, priority, anchor, what it blocks, options or recommendation), never only that it was recorded, a count, or its ID, and invite an in-session answer. Exact duplicates of open questions are rejected with the existing question in the error."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in raiseQuestionInput) (*sdk.CallToolResult, workspace.RaiseResult, error) {
			args := []string{"question", "raise", "--json", "--question=" + in.Question, "--context=" + in.Context}
			if in.Path != "" {
				args = append(args, "--path="+in.Path)
			}
			if in.Priority != "" {
				args = append(args, "--priority="+in.Priority)
			}
			if in.TaskID != "" {
				resolved, err := resolveTaskToolRef(in.Path, in.TaskID, "task_id")
				if err != nil {
					return nil, workspace.RaiseResult{}, err
				}
				args = append(args, "--task="+resolved)
			}
			if in.ReleaseID != "" {
				if err := checkID(in.ReleaseID, "release_id"); err != nil {
					return nil, workspace.RaiseResult{}, err
				}
				args = append(args, "--release="+in.ReleaseID)
			}
			for _, scope := range in.PathScopes {
				args = append(args, "--scope="+scope)
			}
			return runTyped[workspace.RaiseResult](ctx, args)
		})
	sdk.AddTool(server, &sdk.Tool{Name: "list_open_questions", Description: "List questions with full text, open first then priority. Anchored open questions also surface through resolve_context for their task or release."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in listQuestionsInput) (*sdk.CallToolResult, []workspace.QuestionRecord, error) {
			args := []string{"question", "list", "--json"}
			if in.Path != "" {
				args = append(args, "--path="+in.Path)
			}
			if in.Status != "" {
				args = append(args, "--status="+in.Status)
			}
			if in.TaskID != "" {
				resolved, err := resolveTaskToolRef(in.Path, in.TaskID, "task_id")
				if err != nil {
					return nil, nil, err
				}
				args = append(args, "--task="+resolved)
			}
			if in.ReleaseID != "" {
				if err := checkID(in.ReleaseID, "release_id"); err != nil {
					return nil, nil, err
				}
				args = append(args, "--release="+in.ReleaseID)
			}
			return runTyped[[]workspace.QuestionRecord](ctx, args)
		})
	sdk.AddTool(server, &sdk.Tool{Name: "get_open_question", Description: "Show one question in full by canonical UUIDv7."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in getQuestionInput) (*sdk.CallToolResult, workspace.QuestionRecord, error) {
			if err := checkID(in.QuestionID, "question_id"); err != nil {
				return nil, workspace.QuestionRecord{}, err
			}
			args := []string{"question", "show", "--json"}
			if in.Path != "" {
				args = append(args, "--path="+in.Path)
			}
			args = append(args, "--", in.QuestionID)
			return runTyped[workspace.QuestionRecord](ctx, args)
		})
	sdk.AddTool(server, &sdk.Tool{Name: "resolve_open_question", Description: "Record the decision resolving a question and link it back, usually after the human answers in-session. The decision is proposed unless accepted=true asserts explicit human agreement. Confirm the resolution, with question and decision text, in your session report."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in resolveQuestionInput) (*sdk.CallToolResult, workspace.ResolveResult, error) {
			if err := checkID(in.QuestionID, "question_id"); err != nil {
				return nil, workspace.ResolveResult{}, err
			}
			args := []string{"question", "resolve", "--json", "--decision=" + in.Decision}
			if in.Path != "" {
				args = append(args, "--path="+in.Path)
			}
			if in.Consequences != "" {
				args = append(args, "--consequences="+in.Consequences)
			}
			if in.Accepted {
				args = append(args, "--accepted")
			}
			args = append(args, "--", in.QuestionID)
			return runTyped[workspace.ResolveResult](ctx, args)
		})
	sdk.AddTool(server, &sdk.Tool{Name: "check_release_questions", Description: "Report open critical questions blocking a release. With force=true, records forced=true on the release document as the override."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in checkReleaseInput) (*sdk.CallToolResult, workspace.ReleaseCheckResult, error) {
			if err := checkID(in.ReleaseID, "release_id"); err != nil {
				return nil, workspace.ReleaseCheckResult{}, err
			}
			args := []string{"question", "check-release", "--json"}
			if in.Path != "" {
				args = append(args, "--path="+in.Path)
			}
			if in.Force {
				args = append(args, "--force")
			}
			args = append(args, "--", in.ReleaseID)
			return runTyped[workspace.ReleaseCheckResult](ctx, args)
		})
	sdk.AddTool(server, &sdk.Tool{Name: "prepare_task", Description: "Create a new validated task document in its initial (unassigned) state with generated UUIDv7 identity and timestamps; no hand-authored frontmatter. References are validated against the workspace. Similar existing task titles are reported. Direct filesystem authoring remains supported."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in prepareTaskInput) (*sdk.CallToolResult, workspace.PrepareTaskResult, error) {
			if strings.TrimSpace(in.Title) == "" {
				return nil, workspace.PrepareTaskResult{}, fmt.Errorf("title is required")
			}
			if err := checkIDs(in.ParentID, "parent_id"); err != nil {
				return nil, workspace.PrepareTaskResult{}, err
			}
			for _, id := range in.DependsOn {
				if err := checkID(id, "depends_on"); err != nil {
					return nil, workspace.PrepareTaskResult{}, err
				}
			}
			for _, id := range in.DecisionRefs {
				if err := checkID(id, "decision_refs"); err != nil {
					return nil, workspace.PrepareTaskResult{}, err
				}
			}
			if err := checkIDs(in.ReleaseID, "release_id"); err != nil {
				return nil, workspace.PrepareTaskResult{}, err
			}
			args := []string{"prepare", "task", "--json", "--title=" + in.Title}
			if in.Path != "" {
				args = append(args, "--path="+in.Path)
			}
			if in.Body != "" {
				args = append(args, "--body="+in.Body)
			}
			for _, criterion := range in.Criteria {
				args = append(args, "--criteria="+criterion)
			}
			if in.ParentID != "" {
				args = append(args, "--parent="+in.ParentID)
			}
			for _, id := range in.DependsOn {
				args = append(args, "--depends-on="+id)
			}
			for _, id := range in.DecisionRefs {
				args = append(args, "--decision-ref="+id)
			}
			if in.ReleaseID != "" {
				args = append(args, "--release="+in.ReleaseID)
			}
			for _, scope := range in.PathScopes {
				args = append(args, "--scope="+scope)
			}
			return runTyped[workspace.PrepareTaskResult](ctx, args)
		})
	sdk.AddTool(server, &sdk.Tool{Name: "prepare_decision", Description: "Create a new validated decision document with generated UUIDv7 identity and timestamps; no hand-authored frontmatter. Recorded as proposed unless accepted=true asserts explicit human agreement. Direct filesystem authoring remains supported."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in prepareDecisionInput) (*sdk.CallToolResult, workspace.PrepareDecisionResult, error) {
			if strings.TrimSpace(in.Title) == "" {
				return nil, workspace.PrepareDecisionResult{}, fmt.Errorf("title is required")
			}
			args := []string{"prepare", "decision", "--json", "--title=" + in.Title}
			if in.Path != "" {
				args = append(args, "--path="+in.Path)
			}
			if in.Context != "" {
				args = append(args, "--context="+in.Context)
			}
			for _, option := range in.Options {
				args = append(args, "--option="+option)
			}
			if in.Decision != "" {
				args = append(args, "--decision="+in.Decision)
			}
			if in.Consequences != "" {
				args = append(args, "--consequences="+in.Consequences)
			}
			for _, scope := range in.PathScopes {
				args = append(args, "--scope="+scope)
			}
			if in.Accepted {
				args = append(args, "--accepted")
			}
			if in.Body != "" {
				args = append(args, "--body="+in.Body)
			}
			return runTyped[workspace.PrepareDecisionResult](ctx, args)
		})
	sdk.AddTool(server, &sdk.Tool{Name: "complete_task", Description: "Complete a claimed task after workspace validation, revision, dependency and acceptance-criteria checks. The lease resolves from this worktree when lease_id is omitted."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in completeInput) (*sdk.CallToolResult, completion, error) {
			resolvedTaskID, err := resolveTaskToolRef(in.Path, in.TaskID, "task_id")
			if err != nil {
				return nil, completion{}, err
			}
			in.TaskID = resolvedTaskID
			if err := checkIDs(in.LeaseID, "lease_id"); err != nil {
				return nil, completion{}, err
			}
			args := []string{"task", "complete", "--json"}
			if in.LeaseID != "" {
				args = append(args, "--lease="+in.LeaseID)
			}
			if in.AcceptRevision {
				args = append(args, "--accept-revision")
			}
			if in.Path != "" {
				args = append(args, "--path="+in.Path)
			}
			args = append(args, "--", in.TaskID)
			return runTyped[completion](ctx, args)
		})
	sdk.AddTool(server, &sdk.Tool{Name: "search_tasks", Description: "Search current workspace documents and promoted text artifacts; returns ranked hits with the index state (generation, freshness) that produced them, so this is also the find step of the execute loop."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in searchTasksInput) (*sdk.CallToolResult, index.SearchResult, error) {
			if strings.TrimSpace(in.Query) == "" {
				return nil, index.SearchResult{}, fmt.Errorf("query is required")
			}
			if in.Limit < 0 {
				return nil, index.SearchResult{}, fmt.Errorf("limit must not be negative")
			}
			args := []string{"search", "--json"}
			args = append(args, in.Query)
			if in.Path != "" {
				args = append(args, "--path="+in.Path)
			}
			if in.Limit > 0 {
				args = append(args, fmt.Sprintf("--limit=%d", in.Limit))
			}
			if in.IncludeArchived {
				args = append(args, "--include-archived")
			}
			return runTyped[index.SearchResult](ctx, args)
		})
	sdk.AddTool(server, &sdk.Tool{Name: "list_ready_tasks", Description: "List every task with its derived readiness (ready to claim, and why not) from current workspace files and local lease state."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in workspaceInput) (*sdk.CallToolResult, coordination.Readiness, error) {
			args := []string{"ready", "--json"}
			if in.Path != "" {
				args = append(args, "--path="+in.Path)
			}
			return runTyped[coordination.Readiness](ctx, args)
		})
	sdk.AddTool(server, &sdk.Tool{Name: "index_status", Description: "Refresh the current checkout's disposable index from workspace files and report its generation, validity, and freshness."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in workspaceInput) (*sdk.CallToolResult, index.State, error) {
			args := []string{"index", "status", "--json"}
			if in.Path != "" {
				args = append(args, in.Path)
			}
			return runTyped[index.State](ctx, args)
		})
	sdk.AddTool(server, &sdk.Tool{Name: "heartbeat_task", Description: "Renew a claimed task's lease before its deadline and return the fresh lease. The lease resolves from this worktree when lease_id is omitted."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in heartbeatInput) (*sdk.CallToolResult, coordination.Lease, error) {
			resolvedTaskID, err := resolveTaskToolRef(in.Path, in.TaskID, "task_id")
			if err != nil {
				return nil, coordination.Lease{}, err
			}
			in.TaskID = resolvedTaskID
			if err := checkIDs(in.LeaseID, "lease_id"); err != nil {
				return nil, coordination.Lease{}, err
			}
			args := []string{"task", "heartbeat", "--json"}
			if in.LeaseID != "" {
				args = append(args, "--lease="+in.LeaseID)
			}
			if in.AcceptRevision {
				args = append(args, "--accept-revision")
			}
			if in.TTLSeconds < 0 {
				return nil, coordination.Lease{}, fmt.Errorf("ttl_seconds must not be negative")
			}
			if in.TTLSeconds > 0 {
				args = append(args, fmt.Sprintf("--ttl=%ds", in.TTLSeconds))
			}
			if in.Path != "" {
				args = append(args, "--path="+in.Path)
			}
			args = append(args, "--", in.TaskID)
			return runTyped[coordination.Lease](ctx, args)
		})
	sdk.AddTool(server, &sdk.Tool{Name: "release_task", Description: "Release a claimed task's lease, returning active work to unassigned, and return the resulting digest. The lease resolves from this worktree when lease_id is omitted."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in releaseInput) (*sdk.CallToolResult, completion, error) {
			resolvedTaskID, err := resolveTaskToolRef(in.Path, in.TaskID, "task_id")
			if err != nil {
				return nil, completion{}, err
			}
			in.TaskID = resolvedTaskID
			if err := checkIDs(in.LeaseID, "lease_id"); err != nil {
				return nil, completion{}, err
			}
			args := []string{"task", "release", "--json"}
			if in.LeaseID != "" {
				args = append(args, "--lease="+in.LeaseID)
			}
			if in.AcceptRevision {
				args = append(args, "--accept-revision")
			}
			if in.Path != "" {
				args = append(args, "--path="+in.Path)
			}
			args = append(args, "--", in.TaskID)
			return runTyped[completion](ctx, args)
		})
	sdk.AddTool(server, &sdk.Tool{Name: "transition_task", Description: "Apply a guarded lifecycle transition to a claimed task (for example blocked, awaiting_review) and return the resulting digest. Completion stays complete_task. The lease resolves from this worktree when lease_id is omitted."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in transitionInput) (*sdk.CallToolResult, completion, error) {
			resolvedTaskID, err := resolveTaskToolRef(in.Path, in.TaskID, "task_id")
			if err != nil {
				return nil, completion{}, err
			}
			in.TaskID = resolvedTaskID
			if err := checkIDs(in.LeaseID, "lease_id"); err != nil {
				return nil, completion{}, err
			}
			if strings.TrimSpace(in.Status) == "" {
				return nil, completion{}, fmt.Errorf("status is required")
			}
			args := []string{"task", "transition", "--json"}
			if in.LeaseID != "" {
				args = append(args, "--lease="+in.LeaseID)
			}
			if in.AcceptRevision {
				args = append(args, "--accept-revision")
			}
			if in.Path != "" {
				args = append(args, "--path="+in.Path)
			}
			args = append(args, "--", in.TaskID, in.Status)
			return runTyped[completion](ctx, args)
		})
}

// checkIDs validates an optional ID: empty is allowed.
func checkIDs(value, field string) error {
	if value == "" {
		return nil
	}
	return checkID(value, field)
}

func checkID(value, field string) error {
	id, err := uuid.Parse(value)
	if err != nil || id.String() != value || id.Version() != 7 {
		return fmt.Errorf("%s must be a canonical UUIDv7", field)
	}
	return nil
}

// resolveTaskToolRef resolves a task tool's task_id — canonical UUIDv7 or a
// .dyad/tasks/<slug>.md path (optionally @-prefixed) — to the canonical UUID
// by reading the task file's frontmatter id. The UUID remains the identity
// passed downstream. A non-UUID, non-path value fails with a clear error.
func resolveTaskToolRef(repoPath, ref, field string) (string, error) {
	if ref == "" {
		return "", fmt.Errorf("%s is required", field)
	}
	if err := checkID(ref, field); err == nil {
		return ref, nil
	}
	candidate := strings.TrimPrefix(ref, "@")
	if !strings.HasSuffix(candidate, ".md") || strings.Contains(candidate, "\\") || strings.HasPrefix(candidate, "/") || strings.Contains(candidate, "..") {
		return "", fmt.Errorf("%s %q is not a canonical UUIDv7 or a .dyad/tasks/<slug>.md path", field, ref)
	}
	clean := path.Clean(candidate)
	if path.Dir(clean) != ".dyad/tasks" {
		return "", fmt.Errorf("%s %q must be a task file under .dyad/tasks/", field, ref)
	}
	root := repoPath
	if root == "" {
		root = "."
	}
	full := filepath.Join(root, filepath.FromSlash(clean))
	data, err := os.ReadFile(full)
	if err != nil {
		return "", fmt.Errorf("%s: no task document at %q (path may have been renamed or archived; use the canonical UUIDv7): %v", field, clean, err)
	}
	doc, diags := document.ParseMarkdown(clean, data)
	for _, d := range diags {
		if d.Severity == document.SeverityError {
			return "", fmt.Errorf("%s: task file %q is invalid: %s", field, clean, d.Message)
		}
	}
	if doc.Kind != document.KindTask || doc.ID == "" {
		return "", fmt.Errorf("%s: %q is not a task document", field, clean)
	}
	return doc.ID, nil
}

// runTypedWithIndex runs the validate command and, on success, best-effort
// enriches the report with the disposable index generation and freshness
// (audit 2.3.6). A failed index read leaves the fields zero rather than
// failing an otherwise successful validation.
func runTypedWithIndex(ctx context.Context, args []string, path string) (*sdk.CallToolResult, bool, workspace.Report, error) {
	_, report, err := runTyped[workspace.Report](ctx, args)
	if err != nil {
		return nil, false, report, err
	}
	statusArgs := []string{"index", "status", "--json"}
	if path != "" {
		statusArgs = append(statusArgs, path)
	}
	if _, state, indexErr := runTyped[index.State](ctx, statusArgs); indexErr == nil {
		report.IndexGeneration = state.Generation
		report.IndexFresh = state.Fresh
	}
	return nil, true, report, nil
}

// runTyped uses the CLI composition so MCP and CLI share all service and
// coordination behavior. Argument values are never interpreted by a shell.
func runTyped[T any](ctx context.Context, args []string) (*sdk.CallToolResult, T, error) {
	var value T
	var out, errOut bytes.Buffer
	command := cli.NewRootCommand(&out, &errOut)
	command.SetIn(strings.NewReader(""))
	command.SetArgs(args)
	if err := command.ExecuteContext(ctx); err != nil {
		message := strings.TrimSpace(out.String())
		if message == "" {
			message = strings.TrimSpace(errOut.String())
		}
		if message == "" {
			message = err.Error()
		}
		return nil, value, fmt.Errorf("%s", message)
	}
	if err := json.Unmarshal(out.Bytes(), &value); err != nil {
		return nil, value, fmt.Errorf("decode operation result: %w", err)
	}
	return nil, value, nil
}
