package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/albetnov/dyad/internal/cli"
	"github.com/albetnov/dyad/internal/contextresolve"
	"github.com/albetnov/dyad/internal/coordination"
	"github.com/albetnov/dyad/internal/workspace"
	"github.com/google/uuid"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type workspaceInput struct {
	Path string `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
}

type contextInput struct {
	Path        string   `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
	TaskID      string   `json:"task_id,omitempty" jsonschema:"canonical task UUID; omit to resolve paths without an assignment"`
	TargetPaths []string `json:"target_paths,omitempty" jsonschema:"workspace-relative paths to include in the reading plan"`
	Limit       int      `json:"limit,omitempty" jsonschema:"maximum references; defaults to 80 and is capped at 500"`
}

type claimInput struct {
	Path      string `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
	TaskID    string `json:"task_id" jsonschema:"canonical task UUID"`
	SessionID string `json:"session_id,omitempty" jsonschema:"local session identifier; generated if omitted"`
}

type completeInput struct {
	Path           string `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
	TaskID         string `json:"task_id" jsonschema:"canonical task UUID"`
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
	TaskID     string   `json:"task_id,omitempty" jsonschema:"anchoring task UUIDv7"`
	ReleaseID  string   `json:"release_id,omitempty" jsonschema:"anchoring release UUIDv7"`
	PathScopes []string `json:"path_scopes,omitempty" jsonschema:"workspace-relative path scopes"`
}

type listQuestionsInput struct {
	Path      string `json:"path,omitempty" jsonschema:"repository path; defaults to the server working directory"`
	Status    string `json:"status,omitempty" jsonschema:"open, resolved, or omit for all"`
	TaskID    string `json:"task_id,omitempty" jsonschema:"only questions anchored to this task UUIDv7"`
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

func registerTypedTools(server *sdk.Server) {
	sdk.AddTool(server, &sdk.Tool{Name: "validate_workspace", Description: "Validate the current workspace documents and relationships; invalid workspaces return diagnostics as a tool error."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in workspaceInput) (*sdk.CallToolResult, workspace.Report, error) {
			args := []string{"validate", "--json"}
			if in.Path != "" {
				args = append(args, "--", in.Path)
			}
			return runTyped[workspace.Report](ctx, args)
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
				if err := checkID(in.TaskID, "task_id"); err != nil {
					return nil, contextresolve.Plan{}, err
				}
				args = append(args, "--", in.TaskID)
			}
			return runTyped[contextresolve.Plan](ctx, args)
		})
	sdk.AddTool(server, &sdk.Tool{Name: "claim_task", Description: "Claim a ready task in this local coordination domain and return its lease token. Coordinator must already be initialized."},
		func(ctx context.Context, _ *sdk.CallToolRequest, in claimInput) (*sdk.CallToolResult, coordination.Lease, error) {
			if err := checkID(in.TaskID, "task_id"); err != nil {
				return nil, coordination.Lease{}, err
			}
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
				if err := checkID(in.TaskID, "task_id"); err != nil {
					return nil, workspace.RaiseResult{}, err
				}
				args = append(args, "--task="+in.TaskID)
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
				if err := checkID(in.TaskID, "task_id"); err != nil {
					return nil, nil, err
				}
				args = append(args, "--task="+in.TaskID)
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
			if err := checkID(in.TaskID, "task_id"); err != nil {
				return nil, completion{}, err
			}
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
