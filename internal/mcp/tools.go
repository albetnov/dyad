package mcp

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/bundle"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/search"
	"github.com/albetnov/dyad/internal/task"
)

type listTasksInput struct {
	Status    string `json:"status,omitempty" jsonschema:"optional status filter: unassigned, in_progress, awaiting_review, blocked, done, cancelled"`
	ReleaseID string `json:"release_id,omitempty" jsonschema:"optional release filter: a release identifier such as REL-1, or unreleased for tasks without a milestone"`
	Owner     string `json:"owner,omitempty" jsonschema:"optional claim filter: unclaimed, claimed, mine, stale"`
	AgentID   string `json:"agent_id,omitempty" jsonschema:"optional claim label used by owner=mine; defaults to the MCP client name, matching claim_task"`
	Criteria  string `json:"criteria,omitempty" jsonschema:"optional acceptance-criteria filter: unmet, met, partial"`
}

type getProjectInput struct{}

type updateProjectInput struct {
	Description *string `json:"description" jsonschema:"replacement Markdown cover; an empty string clears it"`
}

type projectView struct {
	ID          string `json:"id" jsonschema:"project identifier"`
	Name        string `json:"name" jsonschema:"project name"`
	Description string `json:"description,omitempty" jsonschema:"Markdown cover description"`
	RootPath    string `json:"root_path" jsonschema:"registered repository root"`
	CreatedAt   string `json:"created_at" jsonschema:"registration timestamp"`
}

type listTasksOutput struct {
	Tasks []taskView `json:"tasks" jsonschema:"tasks in the current project"`
}

type getTaskExecutionBundleInput struct {
	TaskID string `json:"task_id" jsonschema:"task identifier such as TSK-1"`
}

type executionBundleView struct {
	Task        taskView         `json:"task" jsonschema:"the requested task with structured context"`
	Parent      *taskView        `json:"parent,omitempty" jsonschema:"parent task, when present"`
	Children    []taskView       `json:"children" jsonschema:"direct child tasks ordered by task ID"`
	Decisions   []decisionView   `json:"decisions" jsonschema:"project-wide decision log entries; task bundles do not include decisions"`
	Questions   []questionView   `json:"questions" jsonschema:"open questions anchored to the task or its release, plus project-wide questions, ordered by question ID"`
	Attachments []attachmentView `json:"attachments" jsonschema:"files attached to the task, ordered by attachment ID"`
	Markdown    string           `json:"markdown" jsonschema:"prompt-ready Markdown rendering of the bundle"`
}

type searchInput struct {
	Query     string `json:"query" jsonschema:"full-text search query"`
	Kind      string `json:"kind,omitempty" jsonschema:"optional record kind: task, decision, question, attachment"`
	ProjectID string `json:"project_id,omitempty" jsonschema:"optional project identifier; omitted searches all registered projects"`
	Limit     int    `json:"limit,omitempty" jsonschema:"maximum results between 1 and 100; defaults to 20"`
}

type searchOutput struct {
	Results []searchResultView `json:"results" jsonschema:"matches ranked by relevance"`
}

type searchResultView struct {
	Kind        string `json:"kind" jsonschema:"record kind"`
	ID          string `json:"id" jsonschema:"record identifier"`
	ProjectID   string `json:"project_id" jsonschema:"project identifier"`
	ProjectName string `json:"project_name" jsonschema:"registered project name"`
	Title       string `json:"title" jsonschema:"record title"`
	Snippet     string `json:"snippet,omitempty" jsonschema:"matched text with bracket markers"`
}

type attachFileInput struct {
	TaskID  string `json:"task_id,omitempty" jsonschema:"optional task identifier such as TSK-1; omit to attach the file to the project itself"`
	Path    string `json:"path" jsonschema:"local file path to copy into the attachment store"`
	Caption string `json:"caption,omitempty" jsonschema:"text summary indexed for visual assets"`
}

type listAttachmentsInput struct {
	TaskID            string `json:"task_id,omitempty" jsonschema:"optional task identifier such as TSK-1"`
	IncludeSuperseded bool   `json:"include_superseded,omitempty" jsonschema:"include superseded revisions; defaults to current revisions only"`
}

type downloadAttachmentInput struct {
	AttachmentID string `json:"attachment_id" jsonschema:"attachment identifier such as ATT-1 or dyad://attachment/ATT-1"`
}

type downloadAttachmentOutput struct {
	AttachmentID string `json:"attachment_id" jsonschema:"materialized attachment identifier"`
	URI          string `json:"uri" jsonschema:"stable dyad:// attachment reference"`
	Path         string `json:"path" jsonschema:"local file to edit; removed when the server exits"`
	Filename     string `json:"filename" jsonschema:"original file name"`
	MediaType    string `json:"media_type" jsonschema:"detected media type"`
	Size         int64  `json:"size" jsonschema:"file size in bytes"`
}

type updateAttachmentInput struct {
	AttachmentID string  `json:"attachment_id" jsonschema:"attachment identifier such as ATT-1 or dyad://attachment/ATT-1"`
	Path         string  `json:"path" jsonschema:"local file with the new revision; its name and media type do not replace the attachment's"`
	Caption      *string `json:"caption,omitempty" jsonschema:"replacement caption; omitted keeps the previous one"`
}

type deleteAttachmentInput struct {
	AttachmentID string `json:"attachment_id" jsonschema:"attachment identifier such as ATT-1 or dyad://attachment/ATT-1"`
}

type deleteAttachmentOutput struct {
	Deleted []string `json:"deleted" jsonschema:"removed revision identifiers, oldest first"`
	Current string   `json:"current,omitempty" jsonschema:"revision that is current after deleting one non-text revision"`
}

type supersedeAttachmentInput struct {
	AttachmentID string `json:"attachment_id" jsonschema:"older attachment identifier such as ATT-1"`
	SupersededBy string `json:"superseded_by" jsonschema:"newer revision identifier such as ATT-2"`
}

type listAttachmentsOutput struct {
	Attachments []attachmentView `json:"attachments" jsonschema:"attachments in the current project"`
}

type attachmentRangeInput struct {
	Section   string `json:"section,omitempty" jsonschema:"Markdown section id or heading title; returns the heading through its subsections"`
	StartLine int    `json:"start_line,omitempty" jsonschema:"first line of a 1-based inclusive line range; omit when section is set"`
	EndLine   int    `json:"end_line,omitempty" jsonschema:"last line of the inclusive line range; defaults to start_line"`
}

type getAttachmentInput struct {
	AttachmentID string `json:"attachment_id" jsonschema:"attachment identifier such as ATT-1 or dyad://attachment/ATT-1"`
	Offset       *int64 `json:"offset,omitempty" jsonschema:"byte offset to start reading; defaults to 0"`
	Limit        *int   `json:"limit,omitempty" jsonschema:"maximum bytes to return between 1 and 8388608; defaults to 65536"`
	// ReadInRanges selects ordered line or Markdown section ranges. It cannot
	// be combined with offset or limit.
	ReadInRanges []attachmentRangeInput `json:"read_in_ranges,omitempty" jsonschema:"ordered line ranges for any text media, or Markdown sections; cannot be combined with offset or limit"`
}

type markdownSectionView struct {
	ID        string `json:"id" jsonschema:"stable section id usable in read_in_ranges.section"`
	Title     string `json:"title" jsonschema:"heading text without leading or closing hashes"`
	Level     int    `json:"level" jsonschema:"heading level from 1 to 6"`
	StartLine int    `json:"start_line" jsonschema:"first line of the heading"`
	EndLine   int    `json:"end_line" jsonschema:"last line owned by the section, including subsections"`
}

type attachmentRangeView struct {
	Section   string `json:"section,omitempty" jsonschema:"resolved Markdown section id; absent for a line range"`
	Title     string `json:"title,omitempty" jsonschema:"resolved Markdown heading; absent for a line range"`
	StartLine int    `json:"start_line" jsonschema:"first returned line"`
	EndLine   int    `json:"end_line" jsonschema:"last returned line"`
	Content   string `json:"content" jsonschema:"UTF-8 content of the range"`
	Returned  int    `json:"returned_bytes" jsonschema:"number of UTF-8 bytes returned"`
}

type getAttachmentOutput struct {
	ID        string `json:"id" jsonschema:"attachment identifier"`
	ProjectID string `json:"project_id" jsonschema:"project identifier"`
	TaskID    string `json:"task_id,omitempty" jsonschema:"owning task, or absent for a project-owned file"`
	Filename  string `json:"filename" jsonschema:"original file name"`
	URI       string `json:"uri" jsonschema:"stable dyad:// attachment reference"`
	MediaType string `json:"media_type" jsonschema:"detected media type"`
	Size      int64  `json:"size" jsonschema:"file size in bytes"`
	Caption   string `json:"caption,omitempty" jsonschema:"text summary indexed for visual assets"`
	Mode      string `json:"mode" jsonschema:"read mode: content, ranges, sections, image, or base64"`
	Encoding  string `json:"encoding" jsonschema:"payload encoding: utf8 text, base64 bytes, or image in the tool result"`
	Content   string `json:"content,omitempty" jsonschema:"decoded UTF-8 text for text media"`
	Data      string `json:"data,omitempty" jsonschema:"base64 payload for binary media"`
	Offset    int64  `json:"offset" jsonschema:"offset of the returned payload"`
	Returned  int    `json:"returned_bytes" jsonschema:"number of bytes returned"`
	Truncated bool   `json:"truncated" jsonschema:"whether more bytes remain"`
	Next      *int64 `json:"next_offset,omitempty" jsonschema:"offset to request next; present when truncated"`
	// Sections is the Markdown table of contents. It is present for Markdown
	// reads and is the whole response when no range or byte page is requested.
	Sections []markdownSectionView `json:"sections,omitempty" jsonschema:"Markdown table of contents with line spans"`
	// Ranges carries the resolved read_in_ranges payloads.
	Ranges []attachmentRangeView `json:"ranges,omitempty" jsonschema:"resolved ranges requested with read_in_ranges"`
}

type declareReleaseInput struct {
	Name         string `json:"name" jsonschema:"release name"`
	VersionTag   string `json:"version_tag" jsonschema:"release version tag such as v1.0.0-beta"`
	GitCommit    string `json:"git_commit,omitempty" jsonschema:"passive Git commit SHA"`
	GitTag       string `json:"git_tag,omitempty" jsonschema:"passive Git tag"`
	GitRemoteURL string `json:"git_remote_url,omitempty" jsonschema:"passive Git remote URL"`
}

type listReleasesInput struct {
	Status string `json:"status,omitempty" jsonschema:"optional status filter: planned, cut"`
}

type listReleasesOutput struct {
	Releases []releaseView `json:"releases" jsonschema:"releases in the current project"`
}

type getReleaseInput struct {
	ReleaseID string `json:"release_id" jsonschema:"release identifier such as REL-1"`
}

type cutReleaseInput struct {
	ReleaseID    string  `json:"release_id" jsonschema:"release identifier such as REL-1"`
	GitCommit    *string `json:"git_commit,omitempty" jsonschema:"passive Git commit SHA; omitted keeps the declared value"`
	GitTag       *string `json:"git_tag,omitempty" jsonschema:"passive Git tag; omitted keeps the declared value"`
	GitRemoteURL *string `json:"git_remote_url,omitempty" jsonschema:"passive Git remote URL; omitted keeps the declared value"`
	Force        bool    `json:"force,omitempty" jsonschema:"cut despite open critical questions and record the override"`
}

type releaseBlockerView struct {
	QuestionID string `json:"question_id" jsonschema:"open critical question identifier"`
	TaskID     string `json:"task_id,omitempty" jsonschema:"task anchor when the question is task-anchored"`
	Question   string `json:"question" jsonschema:"question text"`
}

type releaseView struct {
	ID           string               `json:"id" jsonschema:"release identifier"`
	ProjectID    string               `json:"project_id" jsonschema:"project identifier"`
	Name         string               `json:"name" jsonschema:"release name"`
	VersionTag   string               `json:"version_tag" jsonschema:"release version tag"`
	Status       string               `json:"status" jsonschema:"release status: planned or cut"`
	GitCommit    string               `json:"git_commit,omitempty" jsonschema:"passive Git commit SHA"`
	GitTag       string               `json:"git_tag,omitempty" jsonschema:"passive Git tag"`
	GitRemoteURL string               `json:"git_remote_url,omitempty" jsonschema:"passive Git remote URL"`
	Forced       bool                 `json:"forced,omitempty" jsonschema:"whether the cut overrode open critical questions"`
	CutAt        string               `json:"cut_at,omitempty" jsonschema:"cut timestamp"`
	Blockers     []releaseBlockerView `json:"blockers,omitempty" jsonschema:"open critical questions that block or were overridden by the cut"`
	CreatedAt    string               `json:"created_at" jsonschema:"creation timestamp"`
	UpdatedAt    string               `json:"updated_at" jsonschema:"last update timestamp"`
}

type attachmentView struct {
	ID           string `json:"id" jsonschema:"attachment identifier"`
	ProjectID    string `json:"project_id" jsonschema:"project identifier"`
	TaskID       string `json:"task_id,omitempty" jsonschema:"owning task, or absent for a project-owned file"`
	Filename     string `json:"filename" jsonschema:"original file name"`
	URI          string `json:"uri" jsonschema:"stable dyad:// attachment reference"`
	MediaType    string `json:"media_type" jsonschema:"detected media type"`
	Size         int64  `json:"size" jsonschema:"logical file size in bytes"`
	Caption      string `json:"caption,omitempty" jsonschema:"text summary indexed for visual assets"`
	CreatedAt    string `json:"created_at" jsonschema:"upload timestamp"`
	SupersededBy string `json:"superseded_by,omitempty" jsonschema:"newer revision that replaced this one; absent on the current revision"`
}

type raiseDecisionRequestInput struct {
	Title             string   `json:"title" jsonschema:"decision title"`
	Context           string   `json:"context,omitempty" jsonschema:"background context"`
	OptionsConsidered []string `json:"options_considered,omitempty" jsonschema:"options considered before deciding"`
	Decision          string   `json:"decision" jsonschema:"chosen decision"`
	Consequences      string   `json:"consequences,omitempty" jsonschema:"expected consequences"`
	PathScopes        []string `json:"path_scopes,omitempty" jsonschema:"relative path scopes or globs this decision applies to"`
}

type listDecisionsInput struct {
	Status string `json:"status,omitempty" jsonschema:"optional status filter: proposed, accepted, rejected, superseded"`
}

type listDecisionsOutput struct {
	Decisions []decisionView `json:"decisions" jsonschema:"decisions in the current project"`
}

type getDecisionInput struct {
	DecisionID string `json:"decision_id" jsonschema:"decision identifier such as DEC-1"`
}

type updateDecisionStatusInput struct {
	DecisionID string `json:"decision_id" jsonschema:"decision identifier such as DEC-1"`
	Status     string `json:"status" jsonschema:"new status: accepted or rejected"`
}

type supersedeDecisionInput struct {
	DecisionID   string `json:"decision_id" jsonschema:"decision to mark as superseded"`
	SupersededBy string `json:"superseded_by" jsonschema:"accepted replacement decision identifier"`
}

type decisionView struct {
	ID                string   `json:"id" jsonschema:"decision identifier"`
	ProjectID         string   `json:"project_id" jsonschema:"project identifier"`
	Title             string   `json:"title" jsonschema:"decision title"`
	Context           string   `json:"context,omitempty" jsonschema:"background context"`
	OptionsConsidered []string `json:"options_considered" jsonschema:"options considered before deciding"`
	Decision          string   `json:"decision" jsonschema:"chosen decision"`
	Consequences      string   `json:"consequences,omitempty" jsonschema:"expected consequences"`
	PathScopes        []string `json:"path_scopes" jsonschema:"relative path scopes or globs"`
	Status            string   `json:"status" jsonschema:"decision status"`
	SupersedesID      string   `json:"supersedes_id,omitempty" jsonschema:"decision superseded by this one"`
	SupersededByID    string   `json:"superseded_by_id,omitempty" jsonschema:"replacement decision"`
	DecidedAt         string   `json:"decided_at,omitempty" jsonschema:"acceptance or rejection timestamp"`
	SupersededAt      string   `json:"superseded_at,omitempty" jsonschema:"supersession timestamp"`
	CreatedAt         string   `json:"created_at" jsonschema:"creation timestamp"`
	UpdatedAt         string   `json:"updated_at" jsonschema:"last update timestamp"`
}

type raiseOpenQuestionInput struct {
	Question   string   `json:"question" jsonschema:"open question text"`
	Context    string   `json:"context,omitempty" jsonschema:"background context"`
	TaskID     string   `json:"task_id,omitempty" jsonschema:"optional task anchor such as TSK-1"`
	ReleaseID  string   `json:"release_id,omitempty" jsonschema:"optional release anchor such as REL-1"`
	PathScopes []string `json:"path_scopes,omitempty" jsonschema:"relative path scopes or globs"`
	Priority   string   `json:"priority,omitempty" jsonschema:"priority: low, medium, high, critical"`
}

type listQuestionsInput struct {
	Status    string `json:"status,omitempty" jsonschema:"optional status filter: open, resolved"`
	ReleaseID string `json:"release_id,omitempty" jsonschema:"optional release identifier such as REL-1"`
}

type listQuestionsOutput struct {
	Questions []questionView `json:"questions" jsonschema:"questions in the current project"`
}

type getQuestionInput struct {
	QuestionID string `json:"question_id" jsonschema:"question identifier such as Q-1"`
}

type resolveOpenQuestionInput struct {
	QuestionID   string `json:"question_id" jsonschema:"question identifier such as Q-1"`
	Decision     string `json:"decision" jsonschema:"chosen decision that resolves the question"`
	Consequences string `json:"consequences,omitempty" jsonschema:"expected consequences"`
}

type resolveOpenQuestionOutput struct {
	Question questionView `json:"question" jsonschema:"resolved question"`
	Decision decisionView `json:"decision" jsonschema:"accepted decision created from the question"`
}

type questionView struct {
	ID                   string   `json:"id" jsonschema:"question identifier"`
	ProjectID            string   `json:"project_id" jsonschema:"project identifier"`
	TaskID               string   `json:"task_id,omitempty" jsonschema:"task anchor"`
	ReleaseID            string   `json:"release_id,omitempty" jsonschema:"release anchor"`
	PathScopes           []string `json:"path_scopes" jsonschema:"relative path scopes or globs"`
	Question             string   `json:"question" jsonschema:"question text"`
	Context              string   `json:"context,omitempty" jsonschema:"background context"`
	Priority             string   `json:"priority" jsonschema:"question priority"`
	Status               string   `json:"status" jsonschema:"question status"`
	ResolutionDecisionID string   `json:"resolution_decision_id,omitempty" jsonschema:"accepted decision that resolved the question"`
	ResolvedAt           string   `json:"resolved_at,omitempty" jsonschema:"resolution timestamp"`
	CreatedAt            string   `json:"created_at" jsonschema:"creation timestamp"`
	UpdatedAt            string   `json:"updated_at" jsonschema:"last update timestamp"`
}

type claimTaskInput struct {
	TaskID  string `json:"task_id" jsonschema:"task identifier such as TSK-1"`
	AgentID string `json:"agent_id,omitempty" jsonschema:"self-reported agent label"`
	Harness string `json:"harness,omitempty" jsonschema:"self-reported harness name; MCP client info is used when omitted"`
	Model   string `json:"model,omitempty" jsonschema:"self-reported model name"`
}

type acceptanceCriterionInput struct {
	Text      string `json:"text" jsonschema:"acceptance criterion text"`
	Satisfied bool   `json:"satisfied,omitempty" jsonschema:"whether the criterion is satisfied"`
}

type createTaskInput struct {
	Title              string                     `json:"title" jsonschema:"task title"`
	Description        string                     `json:"description,omitempty" jsonschema:"task description"`
	ParentID           string                     `json:"parent_id,omitempty" jsonschema:"optional parent task identifier such as TSK-1"`
	ReleaseID          string                     `json:"release_id,omitempty" jsonschema:"optional release milestone identifier such as REL-1"`
	PathScopes         []string                   `json:"path_scopes,omitempty" jsonschema:"relative path scopes or globs"`
	AcceptanceCriteria []acceptanceCriterionInput `json:"acceptance_criteria,omitempty" jsonschema:"structured acceptance criteria"`
}

type updateTaskInput struct {
	TaskID                  string                      `json:"task_id" jsonschema:"task identifier such as TSK-1"`
	Title                   *string                     `json:"title,omitempty" jsonschema:"new task title"`
	Description             *string                     `json:"description,omitempty" jsonschema:"new task description; empty string clears it"`
	ParentID                *string                     `json:"parent_id,omitempty" jsonschema:"new parent task identifier; empty string clears the parent"`
	ReleaseID               *string                     `json:"release_id,omitempty" jsonschema:"new release milestone identifier; empty string clears the release"`
	PathScopes              *[]string                   `json:"path_scopes,omitempty" jsonschema:"replacement relative path scopes or globs"`
	AcceptanceCriteria      *[]acceptanceCriterionInput `json:"acceptance_criteria,omitempty" jsonschema:"replacement acceptance criteria"`
	ClearParent             bool                        `json:"clear_parent,omitempty" jsonschema:"clear the parent task; cannot be combined with a non-empty parent_id"`
	ClearRelease            bool                        `json:"clear_release,omitempty" jsonschema:"clear the release milestone; cannot be combined with a non-empty release_id"`
	ClearPathScopes         bool                        `json:"clear_path_scopes,omitempty" jsonschema:"clear all path scopes; cannot be combined with path_scopes"`
	ClearAcceptanceCriteria bool                        `json:"clear_acceptance_criteria,omitempty" jsonschema:"clear all acceptance criteria; cannot be combined with acceptance_criteria"`
}

type updateTaskStatusInput struct {
	TaskID                  string  `json:"task_id" jsonschema:"task identifier such as TSK-1"`
	Status                  string  `json:"status" jsonschema:"new status: unassigned, in_progress, awaiting_review, blocked, done, cancelled"`
	Summary                 string  `json:"summary,omitempty" jsonschema:"short summary of the update"`
	CompletionRatio         float64 `json:"completion_ratio,omitempty" jsonschema:"partial completion ratio between 0.1 and 0.9; requires partial_reason_decision_id"`
	PartialReasonDecisionID string  `json:"partial_reason_decision_id,omitempty" jsonschema:"accepted decision such as DEC-1 documenting why remaining scope was deferred"`
}

type deleteTaskInput struct {
	TaskID string `json:"task_id" jsonschema:"task identifier such as TSK-1"`
}

type deleteTaskOutput struct {
	ID      string `json:"id" jsonschema:"deleted task identifier"`
	Deleted bool   `json:"deleted" jsonschema:"whether the task was deleted"`
}

type createTasksInput struct {
	Tasks []createTaskInput `json:"tasks" jsonschema:"tasks to create"`
}

type updateTasksInput struct {
	Updates []updateTaskInput `json:"updates" jsonschema:"task metadata updates"`
}

type deleteTasksInput struct {
	TaskIDs []string `json:"task_ids" jsonschema:"task identifiers such as TSK-1"`
}

type bulkTaskResult struct {
	Index   int       `json:"index" jsonschema:"zero-based position in the input list"`
	ID      string    `json:"id,omitempty" jsonschema:"task identifier"`
	Task    *taskView `json:"task,omitempty" jsonschema:"created or updated task"`
	Deleted bool      `json:"deleted,omitempty" jsonschema:"whether the task was deleted"`
	Error   string    `json:"error,omitempty" jsonschema:"per-item error; absent on success"`
}

type bulkTasksOutput struct {
	Results []bulkTaskResult `json:"results" jsonschema:"one result per input item"`
}

type acceptanceCriterionView struct {
	Text      string `json:"text" jsonschema:"acceptance criterion text"`
	Satisfied bool   `json:"satisfied" jsonschema:"whether the criterion is satisfied"`
}

type taskView struct {
	ID                      string                    `json:"id" jsonschema:"task identifier"`
	ProjectID               string                    `json:"project_id" jsonschema:"project identifier"`
	ParentID                string                    `json:"parent_id,omitempty" jsonschema:"parent task identifier"`
	ReleaseID               string                    `json:"release_id,omitempty" jsonschema:"release milestone identifier"`
	Title                   string                    `json:"title" jsonschema:"task title"`
	Description             string                    `json:"description,omitempty" jsonschema:"task description"`
	PathScopes              []string                  `json:"path_scopes" jsonschema:"relative path scopes or globs"`
	AcceptanceCriteria      []acceptanceCriterionView `json:"acceptance_criteria" jsonschema:"structured acceptance criteria"`
	Status                  string                    `json:"status" jsonschema:"task status"`
	ClaimedBy               string                    `json:"claimed_by,omitempty" jsonschema:"self-reported claimant label"`
	ClaimedByHarness        string                    `json:"claimed_by_harness,omitempty" jsonschema:"self-reported harness"`
	ClaimedByModel          string                    `json:"claimed_by_model,omitempty" jsonschema:"self-reported model"`
	ClaimedBySession        string                    `json:"claimed_by_session,omitempty" jsonschema:"session identifier for audit metadata"`
	ClaimedAt               string                    `json:"claimed_at,omitempty" jsonschema:"claim timestamp"`
	LastSummary             string                    `json:"last_summary,omitempty" jsonschema:"last status update summary"`
	CompletionRatio         *float64                  `json:"completion_ratio,omitempty" jsonschema:"partial completion ratio between 0.1 and 0.9"`
	PartialReasonDecisionID string                    `json:"partial_reason_decision_id,omitempty" jsonschema:"accepted decision documenting why remaining scope was deferred"`
	CreatedAt               string                    `json:"created_at" jsonschema:"creation timestamp"`
	UpdatedAt               string                    `json:"updated_at" jsonschema:"last update timestamp"`
}

func (s *Server) createTask(ctx context.Context, _ *mcpgo.CallToolRequest, input createTaskInput) (*mcpgo.CallToolResult, taskView, error) {
	var parentID *core.TaskID
	if strings.TrimSpace(input.ParentID) != "" {
		parsed, err := s.resolveTask(ctx, input.ParentID)
		if err != nil {
			return nil, taskView{}, toolError(err)
		}
		parentID = &parsed
	}
	var releaseID *core.ReleaseID
	if strings.TrimSpace(input.ReleaseID) != "" {
		parsed, err := s.resolveRelease(ctx, input.ReleaseID)
		if err != nil {
			return nil, taskView{}, toolError(err)
		}
		releaseID = &parsed
	}

	created, err := s.tasks.Add(ctx, task.AddInput{
		ProjectID:          s.projectID,
		ParentID:           parentID,
		Title:              input.Title,
		Description:        input.Description,
		PathScopes:         input.PathScopes,
		AcceptanceCriteria: acceptanceCriteriaFromInput(input.AcceptanceCriteria),
		ReleaseID:          releaseID,
	})
	if err != nil {
		return nil, taskView{}, toolError(err)
	}
	return nil, newTaskView(created), nil
}

func acceptanceCriteriaFromInput(values []acceptanceCriterionInput) []task.AcceptanceCriterion {
	criteria := make([]task.AcceptanceCriterion, 0, len(values))
	for _, value := range values {
		criteria = append(criteria, task.AcceptanceCriterion{
			Text:      value.Text,
			Satisfied: value.Satisfied,
		})
	}
	return criteria
}

func (s *Server) updateTask(ctx context.Context, _ *mcpgo.CallToolRequest, input updateTaskInput) (*mcpgo.CallToolResult, taskView, error) {
	update, err := s.updateInfoInput(ctx, input)
	if err != nil {
		return nil, taskView{}, toolError(err)
	}

	updated, err := s.tasks.UpdateInfo(ctx, update)
	if err != nil {
		return nil, taskView{}, toolError(err)
	}
	return nil, newTaskView(updated), nil
}

func (s *Server) updateInfoInput(ctx context.Context, input updateTaskInput) (task.UpdateInfoInput, error) {
	taskID, err := s.resolveTask(ctx, input.TaskID)
	if err != nil {
		return task.UpdateInfoInput{}, err
	}

	update := task.UpdateInfoInput{
		TaskID:       taskID,
		Title:        input.Title,
		Description:  input.Description,
		PathScopes:   input.PathScopes,
		ClearParent:  input.ClearParent,
		ClearRelease: input.ClearRelease,
	}
	if input.ParentID != nil {
		if strings.TrimSpace(*input.ParentID) == "" {
			update.ClearParent = true
		} else {
			if input.ClearParent {
				return task.UpdateInfoInput{}, fmt.Errorf("%w: parent id and clear parent are mutually exclusive", core.ErrInvalidInput)
			}
			parsed, err := s.resolveTask(ctx, *input.ParentID)
			if err != nil {
				return task.UpdateInfoInput{}, err
			}
			update.ParentID = &parsed
		}
	}
	if input.ReleaseID != nil {
		if strings.TrimSpace(*input.ReleaseID) == "" {
			update.ClearRelease = true
		} else {
			if input.ClearRelease {
				return task.UpdateInfoInput{}, fmt.Errorf("%w: release id and clear release are mutually exclusive", core.ErrInvalidInput)
			}
			parsed, err := s.resolveRelease(ctx, *input.ReleaseID)
			if err != nil {
				return task.UpdateInfoInput{}, err
			}
			update.ReleaseID = &parsed
		}
	}
	if input.ClearPathScopes {
		if input.PathScopes != nil {
			return task.UpdateInfoInput{}, fmt.Errorf("%w: path scopes and clear path scopes are mutually exclusive", core.ErrInvalidInput)
		}
		empty := []string{}
		update.PathScopes = &empty
	}
	if input.AcceptanceCriteria != nil {
		criteria := acceptanceCriteriaFromInput(*input.AcceptanceCriteria)
		update.AcceptanceCriteria = &criteria
	}
	if input.ClearAcceptanceCriteria {
		if input.AcceptanceCriteria != nil {
			return task.UpdateInfoInput{}, fmt.Errorf("%w: acceptance criteria and clear acceptance criteria are mutually exclusive", core.ErrInvalidInput)
		}
		empty := []task.AcceptanceCriterion{}
		update.AcceptanceCriteria = &empty
	}
	return update, nil
}

func (s *Server) deleteTask(ctx context.Context, _ *mcpgo.CallToolRequest, input deleteTaskInput) (*mcpgo.CallToolResult, deleteTaskOutput, error) {
	taskID, err := s.resolveTask(ctx, input.TaskID)
	if err != nil {
		return nil, deleteTaskOutput{}, toolError(err)
	}

	if err := s.tasks.Delete(ctx, taskID); err != nil {
		return nil, deleteTaskOutput{}, toolError(err)
	}
	return nil, deleteTaskOutput{ID: canonicalTaskNumber(input.TaskID), Deleted: true}, nil
}

func (s *Server) createTasks(ctx context.Context, _ *mcpgo.CallToolRequest, input createTasksInput) (*mcpgo.CallToolResult, bulkTasksOutput, error) {
	if len(input.Tasks) == 0 {
		return nil, bulkTasksOutput{}, toolError(fmt.Errorf("%w: at least one task is required", core.ErrInvalidInput))
	}

	results := make([]bulkTaskResult, len(input.Tasks))
	for index, item := range input.Tasks {
		results[index].Index = index

		var parentID *core.TaskID
		if strings.TrimSpace(item.ParentID) != "" {
			parsed, err := s.resolveTask(ctx, item.ParentID)
			if err != nil {
				results[index].Error = toolError(err).Error()
				continue
			}
			parentID = &parsed
		}
		var releaseID *core.ReleaseID
		if strings.TrimSpace(item.ReleaseID) != "" {
			parsed, err := s.resolveRelease(ctx, item.ReleaseID)
			if err != nil {
				results[index].Error = toolError(err).Error()
				continue
			}
			releaseID = &parsed
		}

		created, err := s.tasks.Add(ctx, task.AddInput{
			ProjectID:          s.projectID,
			ParentID:           parentID,
			Title:              item.Title,
			Description:        item.Description,
			PathScopes:         item.PathScopes,
			AcceptanceCriteria: acceptanceCriteriaFromInput(item.AcceptanceCriteria),
			ReleaseID:          releaseID,
		})
		if err != nil {
			results[index].Error = toolError(err).Error()
			continue
		}

		view := newTaskView(created)
		results[index].ID = view.ID
		results[index].Task = &view
	}
	return nil, bulkTasksOutput{Results: results}, nil
}

func (s *Server) updateTasks(ctx context.Context, _ *mcpgo.CallToolRequest, input updateTasksInput) (*mcpgo.CallToolResult, bulkTasksOutput, error) {
	if len(input.Updates) == 0 {
		return nil, bulkTasksOutput{}, toolError(fmt.Errorf("%w: at least one task update is required", core.ErrInvalidInput))
	}

	results := make([]bulkTaskResult, len(input.Updates))
	for index, item := range input.Updates {
		results[index].Index = index
		results[index].ID = strings.TrimSpace(item.TaskID)

		update, err := s.updateInfoInput(ctx, item)
		if err != nil {
			results[index].Error = toolError(err).Error()
			continue
		}

		updated, err := s.tasks.UpdateInfo(ctx, update)
		if err != nil {
			results[index].Error = toolError(err).Error()
			continue
		}

		view := newTaskView(updated)
		results[index].ID = view.ID
		results[index].Task = &view
	}
	return nil, bulkTasksOutput{Results: results}, nil
}

func (s *Server) deleteTasks(ctx context.Context, _ *mcpgo.CallToolRequest, input deleteTasksInput) (*mcpgo.CallToolResult, bulkTasksOutput, error) {
	if len(input.TaskIDs) == 0 {
		return nil, bulkTasksOutput{}, toolError(fmt.Errorf("%w: at least one task id is required", core.ErrInvalidInput))
	}

	results := make([]bulkTaskResult, len(input.TaskIDs))
	for index, value := range input.TaskIDs {
		results[index].Index = index
		results[index].ID = strings.TrimSpace(value)

		taskID, err := s.resolveTask(ctx, value)
		if err != nil {
			results[index].Error = toolError(err).Error()
			continue
		}
		if err := s.tasks.Delete(ctx, taskID); err != nil {
			results[index].Error = toolError(err).Error()
			continue
		}

		results[index].ID = canonicalTaskNumber(value)
		results[index].Deleted = true
	}
	return nil, bulkTasksOutput{Results: results}, nil
}

func (s *Server) listTasks(ctx context.Context, req *mcpgo.CallToolRequest, input listTasksInput) (*mcpgo.CallToolResult, listTasksOutput, error) {
	var status *task.Status
	if strings.TrimSpace(input.Status) != "" {
		parsed, err := task.ParseStatus(input.Status)
		if err != nil {
			return nil, listTasksOutput{}, toolError(err)
		}
		status = &parsed
	}
	var releaseID *core.ReleaseID
	unassignedRelease := strings.EqualFold(strings.TrimSpace(input.ReleaseID), task.UnreleasedRelease)
	if strings.TrimSpace(input.ReleaseID) != "" && !unassignedRelease {
		parsed, err := s.resolveRelease(ctx, input.ReleaseID)
		if err != nil {
			return nil, listTasksOutput{}, toolError(err)
		}
		releaseID = &parsed
	}
	var owner *task.OwnerFilter
	if strings.TrimSpace(input.Owner) != "" {
		parsed, err := task.ParseOwnerFilter(input.Owner)
		if err != nil {
			return nil, listTasksOutput{}, toolError(err)
		}
		owner = &parsed
	}
	var criteria *task.CriteriaFilter
	if strings.TrimSpace(input.Criteria) != "" {
		parsed, err := task.ParseCriteriaFilter(input.Criteria)
		if err != nil {
			return nil, listTasksOutput{}, toolError(err)
		}
		criteria = &parsed
	}

	claimant := strings.TrimSpace(input.AgentID)
	if claimant == "" {
		claimant = requestClientName(req)
	}

	tasks, err := s.tasks.List(ctx, task.ListInput{
		ProjectID:         s.projectID,
		Status:            status,
		ReleaseID:         releaseID,
		UnassignedRelease: unassignedRelease,
		Owner:             owner,
		Claimant:          claimant,
		Criteria:          criteria,
	})
	if err != nil {
		return nil, listTasksOutput{}, toolError(err)
	}

	views := make([]taskView, 0, len(tasks))
	for _, t := range tasks {
		views = append(views, newTaskView(t))
	}
	return nil, listTasksOutput{Tasks: views}, nil
}

func (s *Server) getTaskExecutionBundle(ctx context.Context, _ *mcpgo.CallToolRequest, input getTaskExecutionBundleInput) (*mcpgo.CallToolResult, executionBundleView, error) {
	taskID, err := s.resolveTask(ctx, input.TaskID)
	if err != nil {
		return nil, executionBundleView{}, toolError(err)
	}

	b, err := bundle.Build(ctx, taskID, s.tasks, s.questions, s.attachments)
	if err != nil {
		return nil, executionBundleView{}, toolError(err)
	}

	view := newExecutionBundleView(b)
	result := &mcpgo.CallToolResult{
		Content: []mcpgo.Content{
			&mcpgo.TextContent{Text: view.Markdown},
		},
	}
	return result, view, nil
}

func (s *Server) claimTask(ctx context.Context, req *mcpgo.CallToolRequest, input claimTaskInput) (*mcpgo.CallToolResult, taskView, error) {
	taskID, err := s.resolveTask(ctx, input.TaskID)
	if err != nil {
		return nil, taskView{}, toolError(err)
	}

	agent := task.AgentInfo{
		Label:     input.AgentID,
		Harness:   input.Harness,
		Model:     input.Model,
		SessionID: s.sessionIDFor(req),
	}
	if strings.TrimSpace(agent.Label) == "" {
		agent.Label = requestClientName(req)
	}
	if strings.TrimSpace(agent.Harness) == "" {
		agent.Harness = requestClientHarness(req)
	}

	claimed, err := s.tasks.Claim(ctx, task.ClaimInput{
		TaskID: taskID,
		Agent:  agent,
	})
	if err != nil {
		return nil, taskView{}, toolError(err)
	}
	return nil, newTaskView(claimed), nil
}

func (s *Server) updateTaskStatus(ctx context.Context, _ *mcpgo.CallToolRequest, input updateTaskStatusInput) (*mcpgo.CallToolResult, taskView, error) {
	taskID, err := s.resolveTask(ctx, input.TaskID)
	if err != nil {
		return nil, taskView{}, toolError(err)
	}
	status, err := task.ParseStatus(input.Status)
	if err != nil {
		return nil, taskView{}, toolError(err)
	}

	update := task.UpdateStatusInput{
		TaskID:  taskID,
		Status:  status,
		Summary: input.Summary,
	}
	if input.CompletionRatio != 0 {
		ratio := input.CompletionRatio
		update.CompletionRatio = &ratio
	}
	if strings.TrimSpace(input.PartialReasonDecisionID) != "" {
		decisionID, err := s.resolveDecision(ctx, input.PartialReasonDecisionID)
		if err != nil {
			return nil, taskView{}, toolError(err)
		}
		update.PartialReasonDecisionID = &decisionID
	}

	updated, err := s.tasks.UpdateStatus(ctx, update)
	if err != nil {
		return nil, taskView{}, toolError(err)
	}
	return nil, newTaskView(updated), nil
}

func (s *Server) raiseDecisionRequest(ctx context.Context, _ *mcpgo.CallToolRequest, input raiseDecisionRequestInput) (*mcpgo.CallToolResult, decisionView, error) {
	created, err := s.decisions.Create(ctx, decision.CreateInput{
		ProjectID:         s.projectID,
		Title:             input.Title,
		Context:           input.Context,
		OptionsConsidered: input.OptionsConsidered,
		Decision:          input.Decision,
		Consequences:      input.Consequences,
		PathScopes:        input.PathScopes,
	})
	if err != nil {
		return nil, decisionView{}, toolError(err)
	}
	return nil, newDecisionView(created), nil
}

func (s *Server) listDecisions(ctx context.Context, _ *mcpgo.CallToolRequest, input listDecisionsInput) (*mcpgo.CallToolResult, listDecisionsOutput, error) {
	var status *decision.Status
	if strings.TrimSpace(input.Status) != "" {
		parsed, err := decision.ParseStatus(input.Status)
		if err != nil {
			return nil, listDecisionsOutput{}, toolError(err)
		}
		status = &parsed
	}

	decisions, err := s.decisions.List(ctx, decision.ListInput{
		ProjectID: s.projectID,
		Status:    status,
	})
	if err != nil {
		return nil, listDecisionsOutput{}, toolError(err)
	}

	views := make([]decisionView, 0, len(decisions))
	for _, d := range decisions {
		views = append(views, newDecisionView(d))
	}
	return nil, listDecisionsOutput{Decisions: views}, nil
}

func (s *Server) getDecision(ctx context.Context, _ *mcpgo.CallToolRequest, input getDecisionInput) (*mcpgo.CallToolResult, decisionView, error) {
	decisionID, err := s.resolveDecision(ctx, input.DecisionID)
	if err != nil {
		return nil, decisionView{}, toolError(err)
	}

	found, err := s.decisions.Get(ctx, decisionID)
	if err != nil {
		return nil, decisionView{}, toolError(err)
	}
	return nil, newDecisionView(found), nil
}

func (s *Server) updateDecisionStatus(ctx context.Context, _ *mcpgo.CallToolRequest, input updateDecisionStatusInput) (*mcpgo.CallToolResult, decisionView, error) {
	decisionID, err := s.resolveDecision(ctx, input.DecisionID)
	if err != nil {
		return nil, decisionView{}, toolError(err)
	}
	status, err := decision.ParseStatus(input.Status)
	if err != nil {
		return nil, decisionView{}, toolError(err)
	}

	var updated decision.Decision
	switch status {
	case decision.StatusAccepted:
		updated, err = s.decisions.Accept(ctx, decisionID)
	case decision.StatusRejected:
		updated, err = s.decisions.Reject(ctx, decisionID)
	default:
		err = fmt.Errorf("%w: status %s requires the supersede_decision tool", core.ErrInvalidInput, status)
	}
	if err != nil {
		return nil, decisionView{}, toolError(err)
	}
	return nil, newDecisionView(updated), nil
}

func (s *Server) supersedeDecision(ctx context.Context, _ *mcpgo.CallToolRequest, input supersedeDecisionInput) (*mcpgo.CallToolResult, decisionView, error) {
	decisionID, err := s.resolveDecision(ctx, input.DecisionID)
	if err != nil {
		return nil, decisionView{}, toolError(err)
	}
	supersededBy, err := s.resolveDecision(ctx, input.SupersededBy)
	if err != nil {
		return nil, decisionView{}, toolError(err)
	}

	updated, err := s.decisions.Supersede(ctx, decisionID, supersededBy)
	if err != nil {
		return nil, decisionView{}, toolError(err)
	}
	return nil, newDecisionView(updated), nil
}

func (s *Server) raiseOpenQuestion(ctx context.Context, _ *mcpgo.CallToolRequest, input raiseOpenQuestionInput) (*mcpgo.CallToolResult, questionView, error) {
	var taskID *core.TaskID
	if strings.TrimSpace(input.TaskID) != "" {
		parsed, err := s.resolveTask(ctx, input.TaskID)
		if err != nil {
			return nil, questionView{}, toolError(err)
		}
		taskID = &parsed
	}

	var priority question.Priority
	if strings.TrimSpace(input.Priority) != "" {
		parsed, err := question.ParsePriority(input.Priority)
		if err != nil {
			return nil, questionView{}, toolError(err)
		}
		priority = parsed
	}
	var releaseID *core.ReleaseID
	if strings.TrimSpace(input.ReleaseID) != "" {
		parsed, err := s.resolveRelease(ctx, input.ReleaseID)
		if err != nil {
			return nil, questionView{}, toolError(err)
		}
		releaseID = &parsed
	}

	created, err := s.questions.Create(ctx, question.CreateInput{
		ProjectID:  s.projectID,
		TaskID:     taskID,
		ReleaseID:  releaseID,
		PathScopes: input.PathScopes,
		Question:   input.Question,
		Context:    input.Context,
		Priority:   priority,
	})
	if err != nil {
		return nil, questionView{}, toolError(err)
	}
	return nil, newQuestionView(created), nil
}

func (s *Server) listQuestions(ctx context.Context, _ *mcpgo.CallToolRequest, input listQuestionsInput) (*mcpgo.CallToolResult, listQuestionsOutput, error) {
	var status *question.Status
	if strings.TrimSpace(input.Status) != "" {
		parsed, err := question.ParseStatus(input.Status)
		if err != nil {
			return nil, listQuestionsOutput{}, toolError(err)
		}
		status = &parsed
	}
	var releaseID *core.ReleaseID
	if strings.TrimSpace(input.ReleaseID) != "" {
		parsed, err := s.resolveRelease(ctx, input.ReleaseID)
		if err != nil {
			return nil, listQuestionsOutput{}, toolError(err)
		}
		releaseID = &parsed
	}

	questions, err := s.questions.List(ctx, question.ListInput{
		ProjectID: s.projectID,
		Status:    status,
		ReleaseID: releaseID,
	})
	if err != nil {
		return nil, listQuestionsOutput{}, toolError(err)
	}

	views := make([]questionView, 0, len(questions))
	for _, q := range questions {
		views = append(views, newQuestionView(q))
	}
	return nil, listQuestionsOutput{Questions: views}, nil
}

func (s *Server) getQuestion(ctx context.Context, _ *mcpgo.CallToolRequest, input getQuestionInput) (*mcpgo.CallToolResult, questionView, error) {
	questionID, err := s.resolveQuestion(ctx, input.QuestionID)
	if err != nil {
		return nil, questionView{}, toolError(err)
	}

	found, err := s.questions.Get(ctx, questionID)
	if err != nil {
		return nil, questionView{}, toolError(err)
	}
	return nil, newQuestionView(found), nil
}

func (s *Server) resolveOpenQuestion(ctx context.Context, _ *mcpgo.CallToolRequest, input resolveOpenQuestionInput) (*mcpgo.CallToolResult, resolveOpenQuestionOutput, error) {
	questionID, err := s.resolveQuestion(ctx, input.QuestionID)
	if err != nil {
		return nil, resolveOpenQuestionOutput{}, toolError(err)
	}

	resolution, err := s.questions.Resolve(ctx, question.ResolveInput{
		QuestionID:   questionID,
		Decision:     input.Decision,
		Consequences: input.Consequences,
	})
	if err != nil {
		return nil, resolveOpenQuestionOutput{}, toolError(err)
	}
	return nil, resolveOpenQuestionOutput{
		Question: newQuestionView(resolution.Question),
		Decision: newDecisionView(resolution.Decision),
	}, nil
}

func (s *Server) searchRecords(ctx context.Context, _ *mcpgo.CallToolRequest, input searchInput) (*mcpgo.CallToolResult, searchOutput, error) {
	request := search.Input{
		Text:  input.Query,
		Kind:  input.Kind,
		Limit: input.Limit,
	}
	if strings.TrimSpace(input.ProjectID) != "" {
		projectID, err := core.ParseProjectID(input.ProjectID)
		if err != nil {
			return nil, searchOutput{}, toolError(err)
		}
		request.ProjectID = &projectID
	}

	results, err := s.search.Search(ctx, request)
	if err != nil {
		return nil, searchOutput{}, toolError(err)
	}

	views := make([]searchResultView, 0, len(results))
	for _, result := range results {
		views = append(views, searchResultView{
			Kind:        string(result.Kind),
			ID:          result.ID,
			ProjectID:   result.ProjectID.String(),
			ProjectName: result.ProjectName,
			Title:       result.Title,
			Snippet:     result.Snippet,
		})
	}
	return nil, searchOutput{Results: views}, nil
}

func (s *Server) getProject(ctx context.Context, _ *mcpgo.CallToolRequest, _ getProjectInput) (*mcpgo.CallToolResult, projectView, error) {
	if s.projects == nil {
		return nil, projectView{}, toolError(fmt.Errorf("%w: project profile is unavailable", core.ErrInvalidInput))
	}
	found, err := s.projects.Get(ctx, s.projectID)
	if err != nil {
		return nil, projectView{}, toolError(err)
	}
	return nil, newProjectView(found), nil
}

func (s *Server) updateProject(ctx context.Context, _ *mcpgo.CallToolRequest, input updateProjectInput) (*mcpgo.CallToolResult, projectView, error) {
	if s.projects == nil {
		return nil, projectView{}, toolError(fmt.Errorf("%w: project profile is unavailable", core.ErrInvalidInput))
	}
	if input.Description == nil {
		return nil, projectView{}, toolError(fmt.Errorf("%w: description is required; use an empty string to clear it", core.ErrInvalidInput))
	}
	updated, err := s.projects.UpdateDescription(ctx, s.projectID, *input.Description)
	if err != nil {
		return nil, projectView{}, toolError(err)
	}
	return nil, newProjectView(updated), nil
}

func newProjectView(found project.Project) projectView {
	return projectView{
		ID:          found.ID.String(),
		Name:        found.Name,
		Description: found.Description,
		RootPath:    found.RootPath,
		CreatedAt:   found.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
}

func (s *Server) attachFile(ctx context.Context, _ *mcpgo.CallToolRequest, input attachFileInput) (*mcpgo.CallToolResult, attachmentView, error) {
	var taskID *core.TaskID
	if strings.TrimSpace(input.TaskID) != "" {
		parsed, err := s.resolveTask(ctx, input.TaskID)
		if err != nil {
			return nil, attachmentView{}, toolError(err)
		}
		taskID = &parsed
	}

	created, err := s.attachments.Add(ctx, attachment.AddInput{
		ProjectID:  s.projectID,
		TaskID:     taskID,
		SourcePath: input.Path,
		Caption:    input.Caption,
	})
	if err != nil {
		return nil, attachmentView{}, toolError(err)
	}
	s.registerAttachmentResource(created)
	return nil, newAttachmentView(created), nil
}

func (s *Server) listAttachments(ctx context.Context, _ *mcpgo.CallToolRequest, input listAttachmentsInput) (*mcpgo.CallToolResult, listAttachmentsOutput, error) {
	request := attachment.ListInput{ProjectID: s.projectID, IncludeSuperseded: input.IncludeSuperseded}
	if strings.TrimSpace(input.TaskID) != "" {
		taskID, err := s.resolveTask(ctx, input.TaskID)
		if err != nil {
			return nil, listAttachmentsOutput{}, toolError(err)
		}
		request.TaskID = &taskID
	}

	attachments, err := s.attachments.List(ctx, request)
	if err != nil {
		return nil, listAttachmentsOutput{}, toolError(err)
	}

	views := make([]attachmentView, 0, len(attachments))
	for _, item := range attachments {
		views = append(views, newAttachmentView(item))
	}
	return nil, listAttachmentsOutput{Attachments: views}, nil
}

func (s *Server) downloadAttachment(ctx context.Context, _ *mcpgo.CallToolRequest, input downloadAttachmentInput) (*mcpgo.CallToolResult, downloadAttachmentOutput, error) {
	id, err := attachment.ParseReference(input.AttachmentID)
	if err != nil {
		return nil, downloadAttachmentOutput{}, toolError(err)
	}

	dir, err := s.downloadDir()
	if err != nil {
		return nil, downloadAttachmentOutput{}, toolError(err)
	}
	download, err := s.attachments.Download(ctx, id, dir)
	if err != nil {
		return nil, downloadAttachmentOutput{}, toolError(err)
	}
	return nil, downloadAttachmentOutput{
		AttachmentID: download.Attachment.ID.String(),
		URI:          download.Attachment.URI(),
		Path:         download.Path,
		Filename:     download.Attachment.Filename,
		MediaType:    download.Attachment.MediaType,
		Size:         download.Attachment.Size,
	}, nil
}

func (s *Server) updateAttachment(ctx context.Context, _ *mcpgo.CallToolRequest, input updateAttachmentInput) (*mcpgo.CallToolResult, attachmentView, error) {
	id, err := attachment.ParseReference(input.AttachmentID)
	if err != nil {
		return nil, attachmentView{}, toolError(err)
	}

	updated, err := s.attachments.Update(ctx, attachment.UpdateInput{
		ID:         id,
		SourcePath: input.Path,
		Caption:    input.Caption,
	})
	if err != nil {
		return nil, attachmentView{}, toolError(err)
	}
	s.registerAttachmentResource(updated)
	s.unregisterAttachmentResource(id)
	return nil, newAttachmentView(updated), nil
}

func (s *Server) deleteAttachment(ctx context.Context, _ *mcpgo.CallToolRequest, input deleteAttachmentInput) (*mcpgo.CallToolResult, deleteAttachmentOutput, error) {
	id, err := attachment.ParseReference(input.AttachmentID)
	if err != nil {
		return nil, deleteAttachmentOutput{}, toolError(err)
	}

	result, err := s.attachments.Delete(ctx, id)
	if err != nil {
		return nil, deleteAttachmentOutput{}, toolError(err)
	}

	deleted := make([]string, 0, len(result.Deleted))
	for _, revision := range result.Deleted {
		deleted = append(deleted, revision.String())
		s.unregisterAttachmentResource(revision)
	}
	output := deleteAttachmentOutput{Deleted: deleted}
	if result.Current != nil {
		output.Current = result.Current.String()
	}
	return nil, output, nil
}

func (s *Server) supersedeAttachment(ctx context.Context, _ *mcpgo.CallToolRequest, input supersedeAttachmentInput) (*mcpgo.CallToolResult, attachmentView, error) {
	id, err := attachment.ParseReference(input.AttachmentID)
	if err != nil {
		return nil, attachmentView{}, toolError(err)
	}
	successor, err := attachment.ParseReference(input.SupersededBy)
	if err != nil {
		return nil, attachmentView{}, toolError(err)
	}

	updated, err := s.attachments.Supersede(ctx, id, successor)
	if err != nil {
		return nil, attachmentView{}, toolError(err)
	}
	s.unregisterAttachmentResource(id)
	return nil, newAttachmentView(updated), nil
}

func (s *Server) getAttachment(ctx context.Context, _ *mcpgo.CallToolRequest, input getAttachmentInput) (*mcpgo.CallToolResult, getAttachmentOutput, error) {
	id, err := attachment.ParseReference(input.AttachmentID)
	if err != nil {
		return nil, getAttachmentOutput{}, toolError(err)
	}

	found, err := s.attachments.Get(ctx, id)
	if err != nil {
		return nil, getAttachmentOutput{}, toolError(err)
	}

	if len(input.ReadInRanges) > 0 {
		if input.Offset != nil || input.Limit != nil {
			return nil, getAttachmentOutput{}, toolError(fmt.Errorf("%w: read_in_ranges cannot be combined with offset or limit", core.ErrInvalidInput))
		}
		requested := make([]attachment.RangeInput, 0, len(input.ReadInRanges))
		for _, item := range input.ReadInRanges {
			requested = append(requested, attachment.RangeInput{
				StartLine: item.StartLine,
				EndLine:   item.EndLine,
				Section:   item.Section,
			})
		}
		resolved, err := s.attachments.ReadRanges(ctx, id, requested)
		if err != nil {
			return nil, getAttachmentOutput{}, toolError(err)
		}

		output := newGetAttachmentOutput(found)
		output.Mode = "ranges"
		output.Encoding = "utf8"
		output.Ranges = make([]attachmentRangeView, 0, len(resolved))
		for _, item := range resolved {
			output.Ranges = append(output.Ranges, attachmentRangeView{
				Section:   item.Section,
				Title:     item.Title,
				StartLine: item.StartLine,
				EndLine:   item.EndLine,
				Content:   string(item.Data),
				Returned:  len(item.Data),
			})
			output.Returned += len(item.Data)
		}
		if attachment.IsMarkdownMedia(found.MediaType) {
			sections, err := s.attachments.MarkdownSections(ctx, id)
			if err != nil {
				return nil, getAttachmentOutput{}, toolError(err)
			}
			output.Sections = newMarkdownSectionViews(sections)
		}
		return nil, output, nil
	}

	// A Markdown attachment lists its sections by default so an agent can
	// choose a range instead of paging the whole document into context.
	if attachment.IsMarkdownMedia(found.MediaType) && input.Offset == nil && input.Limit == nil {
		sections, err := s.attachments.MarkdownSections(ctx, id)
		if err != nil {
			return nil, getAttachmentOutput{}, toolError(err)
		}
		if len(sections) > 0 {
			output := newGetAttachmentOutput(found)
			output.Mode = "sections"
			output.Encoding = "utf8"
			output.Sections = newMarkdownSectionViews(sections)
			return nil, output, nil
		}
	}

	offset := int64(0)
	if input.Offset != nil {
		offset = *input.Offset
	}
	limit := 0
	if input.Limit != nil {
		limit = *input.Limit
	}
	if limit == 0 && attachment.IsRasterImageMedia(found.MediaType) && found.Size <= attachment.MaxReadLimit {
		limit = int(found.Size)
	}
	content, err := s.attachments.Read(ctx, attachment.ReadInput{ID: id, Offset: offset, Limit: limit})
	if err != nil {
		return nil, getAttachmentOutput{}, toolError(err)
	}

	mediaType := content.Attachment.MediaType
	output := newGetAttachmentOutput(content.Attachment)
	output.Size = content.Size
	output.Offset = content.Offset
	output.Returned = len(content.Data)
	output.Truncated = content.Truncated
	if content.Truncated {
		output.Next = new(content.NextOffset)
	}
	if attachment.IsMarkdownMedia(mediaType) {
		sections, err := s.attachments.MarkdownSections(ctx, id)
		if err != nil {
			return nil, getAttachmentOutput{}, toolError(err)
		}
		output.Sections = newMarkdownSectionViews(sections)
	}

	if attachment.IsRasterImageMedia(mediaType) && content.Offset == 0 && !content.Truncated {
		output.Mode = "image"
		output.Encoding = "image"
		result := &mcpgo.CallToolResult{Content: []mcpgo.Content{
			&mcpgo.ImageContent{Data: content.Data, MIMEType: mediaType},
		}}
		return result, output, nil
	}

	if attachment.IsTextMedia(mediaType) {
		output.Mode = "content"
		output.Encoding = "utf8"
		output.Content = string(content.Data)
		return nil, output, nil
	}

	output.Mode = "base64"
	output.Encoding = "base64"
	output.Data = base64.StdEncoding.EncodeToString(content.Data)
	return nil, output, nil
}

func newGetAttachmentOutput(item attachment.Attachment) getAttachmentOutput {
	output := getAttachmentOutput{
		ID:        item.ID.String(),
		ProjectID: item.ProjectID.String(),
		Filename:  item.Filename,
		URI:       item.URI(),
		MediaType: item.MediaType,
		Size:      item.Size,
		Caption:   item.Caption,
	}
	if item.TaskID != nil {
		output.TaskID = item.TaskID.String()
	}
	return output
}

func newMarkdownSectionViews(sections []attachment.MarkdownSection) []markdownSectionView {
	views := make([]markdownSectionView, 0, len(sections))
	for _, section := range sections {
		views = append(views, markdownSectionView{
			ID:        section.ID,
			Title:     section.Title,
			Level:     section.Level,
			StartLine: section.StartLine,
			EndLine:   section.EndLine,
		})
	}
	return views
}

func (s *Server) declareRelease(ctx context.Context, _ *mcpgo.CallToolRequest, input declareReleaseInput) (*mcpgo.CallToolResult, releaseView, error) {
	created, err := s.releases.Declare(ctx, release.DeclareInput{
		ProjectID:    s.projectID,
		Name:         input.Name,
		VersionTag:   input.VersionTag,
		GitCommit:    input.GitCommit,
		GitTag:       input.GitTag,
		GitRemoteURL: input.GitRemoteURL,
	})
	if err != nil {
		return nil, releaseView{}, toolError(err)
	}
	return nil, newReleaseView(created, nil), nil
}

func (s *Server) listReleases(ctx context.Context, _ *mcpgo.CallToolRequest, input listReleasesInput) (*mcpgo.CallToolResult, listReleasesOutput, error) {
	var status *release.Status
	if strings.TrimSpace(input.Status) != "" {
		parsed, err := release.ParseStatus(input.Status)
		if err != nil {
			return nil, listReleasesOutput{}, toolError(err)
		}
		status = &parsed
	}

	releases, err := s.releases.List(ctx, release.ListInput{
		ProjectID: s.projectID,
		Status:    status,
	})
	if err != nil {
		return nil, listReleasesOutput{}, toolError(err)
	}

	views := make([]releaseView, 0, len(releases))
	for _, item := range releases {
		views = append(views, newReleaseView(item, nil))
	}
	return nil, listReleasesOutput{Releases: views}, nil
}

func (s *Server) getRelease(ctx context.Context, _ *mcpgo.CallToolRequest, input getReleaseInput) (*mcpgo.CallToolResult, releaseView, error) {
	releaseID, err := s.resolveRelease(ctx, input.ReleaseID)
	if err != nil {
		return nil, releaseView{}, toolError(err)
	}

	found, err := s.releases.Get(ctx, releaseID)
	if err != nil {
		return nil, releaseView{}, toolError(err)
	}
	blockers, err := s.releases.Blockers(ctx, releaseID)
	if err != nil {
		return nil, releaseView{}, toolError(err)
	}
	return nil, newReleaseView(found, blockers), nil
}

func (s *Server) cutRelease(ctx context.Context, _ *mcpgo.CallToolRequest, input cutReleaseInput) (*mcpgo.CallToolResult, releaseView, error) {
	releaseID, err := s.resolveRelease(ctx, input.ReleaseID)
	if err != nil {
		return nil, releaseView{}, toolError(err)
	}

	cut, err := s.releases.Cut(ctx, release.CutInput{
		ReleaseID:    releaseID,
		GitCommit:    input.GitCommit,
		GitTag:       input.GitTag,
		GitRemoteURL: input.GitRemoteURL,
		Force:        input.Force,
	})
	if err != nil {
		return nil, releaseView{}, toolError(err)
	}
	blockers, err := s.releases.Blockers(ctx, releaseID)
	if err != nil {
		return nil, releaseView{}, toolError(err)
	}
	return nil, newReleaseView(cut, blockers), nil
}

func newReleaseView(item release.Release, blockers []release.Blocker) releaseView {
	view := releaseView{
		ID:           item.Number.String(),
		ProjectID:    item.ProjectID.String(),
		Name:         item.Name,
		VersionTag:   item.VersionTag,
		Status:       item.Status.String(),
		GitCommit:    item.GitCommit,
		GitTag:       item.GitTag,
		GitRemoteURL: item.GitRemoteURL,
		Forced:       item.Forced,
		CreatedAt:    item.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt:    item.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
	if item.CutAt != nil {
		view.CutAt = item.CutAt.UTC().Format(time.RFC3339Nano)
	}
	for _, blocker := range blockers {
		converted := releaseBlockerView{
			QuestionID: blocker.QuestionNumber.String(),
			Question:   blocker.Question,
		}
		if blocker.TaskNumber != nil {
			converted.TaskID = blocker.TaskNumber.String()
		}
		view.Blockers = append(view.Blockers, converted)
	}
	return view
}

func newAttachmentView(a attachment.Attachment) attachmentView {
	taskID := ""
	if a.TaskID != nil {
		taskID = a.TaskID.String()
	}
	view := attachmentView{
		ID:        a.ID.String(),
		ProjectID: a.ProjectID.String(),
		TaskID:    taskID,
		Filename:  a.Filename,
		URI:       a.URI(),
		MediaType: a.MediaType,
		Size:      a.Size,
		Caption:   a.Caption,
		CreatedAt: a.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
	if a.SupersededByID != nil {
		view.SupersededBy = a.SupersededByID.String()
	}
	return view
}

func newQuestionView(q question.Question) questionView {
	view := questionView{
		ID:         q.Number.String(),
		ProjectID:  q.ProjectID.String(),
		PathScopes: append([]string{}, q.PathScopes...),
		Question:   q.Question,
		Context:    q.Context,
		Priority:   q.Priority.String(),
		Status:     q.Status.String(),
		CreatedAt:  q.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt:  q.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
	if q.TaskNumber != nil {
		view.TaskID = q.TaskNumber.String()
	}
	if q.ReleaseNumber != nil {
		view.ReleaseID = q.ReleaseNumber.String()
	}
	if q.ResolutionDecisionNumber != nil {
		view.ResolutionDecisionID = q.ResolutionDecisionNumber.String()
	}
	if q.ResolvedAt != nil {
		view.ResolvedAt = q.ResolvedAt.UTC().Format(time.RFC3339Nano)
	}
	return view
}

func newDecisionView(d decision.Decision) decisionView {
	view := decisionView{
		ID:                d.Number.String(),
		ProjectID:         d.ProjectID.String(),
		Title:             d.Title,
		Context:           d.Context,
		OptionsConsidered: append([]string{}, d.OptionsConsidered...),
		Decision:          d.Decision,
		Consequences:      d.Consequences,
		PathScopes:        append([]string{}, d.PathScopes...),
		Status:            d.Status.String(),
		CreatedAt:         d.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt:         d.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
	if d.SupersedesNumber != nil {
		view.SupersedesID = d.SupersedesNumber.String()
	}
	if d.SupersededByNumber != nil {
		view.SupersededByID = d.SupersededByNumber.String()
	}
	if d.DecidedAt != nil {
		view.DecidedAt = d.DecidedAt.UTC().Format(time.RFC3339Nano)
	}
	if d.SupersededAt != nil {
		view.SupersededAt = d.SupersededAt.UTC().Format(time.RFC3339Nano)
	}
	return view
}

func newExecutionBundleView(b bundle.Bundle) executionBundleView {
	children := make([]taskView, 0, len(b.Children))
	for _, child := range b.Children {
		children = append(children, newTaskView(child))
	}

	decisions := make([]decisionView, 0, len(b.Decisions))
	for _, d := range b.Decisions {
		decisions = append(decisions, newDecisionView(d))
	}

	questions := make([]questionView, 0, len(b.Questions))
	for _, q := range b.Questions {
		questions = append(questions, newQuestionView(q))
	}

	attachments := make([]attachmentView, 0, len(b.Attachments))
	for _, item := range b.Attachments {
		attachments = append(attachments, newAttachmentView(item))
	}

	view := executionBundleView{
		Task:        newTaskView(b.Task),
		Children:    children,
		Decisions:   decisions,
		Questions:   questions,
		Attachments: attachments,
		Markdown:    b.Markdown(),
	}
	if b.Parent != nil {
		parent := newTaskView(*b.Parent)
		view.Parent = &parent
	}
	return view
}

func newTaskView(t task.Task) taskView {
	criteria := make([]acceptanceCriterionView, 0, len(t.AcceptanceCriteria))
	for _, criterion := range t.AcceptanceCriteria {
		criteria = append(criteria, acceptanceCriterionView{
			Text:      criterion.Text,
			Satisfied: criterion.Satisfied,
		})
	}

	view := taskView{
		ID:                 t.Number.String(),
		ProjectID:          t.ProjectID.String(),
		Title:              t.Title,
		Description:        t.Description,
		PathScopes:         append([]string{}, t.PathScopes...),
		AcceptanceCriteria: criteria,
		Status:             t.Status.String(),
		ClaimedBy:          stringValue(t.ClaimedBy),
		ClaimedByHarness:   stringValue(t.ClaimedByHarness),
		ClaimedByModel:     stringValue(t.ClaimedByModel),
		ClaimedBySession:   stringValue(t.ClaimedBySession),
		LastSummary:        t.LastSummary,
		CreatedAt:          t.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt:          t.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
	if t.ParentNumber != nil {
		view.ParentID = t.ParentNumber.String()
	}
	if t.ReleaseNumber != nil {
		view.ReleaseID = t.ReleaseNumber.String()
	}
	if t.ClaimedAt != nil {
		view.ClaimedAt = t.ClaimedAt.UTC().Format(time.RFC3339Nano)
	}
	if t.CompletionRatio != nil {
		ratio := *t.CompletionRatio
		view.CompletionRatio = &ratio
	}
	if t.PartialReasonDecisionNumber != nil {
		view.PartialReasonDecisionID = t.PartialReasonDecisionNumber.String()
	}
	return view
}

// resolveTask maps a public task number to the internal key within the
// session's project.
func (s *Server) resolveTask(ctx context.Context, value string) (core.TaskID, error) {
	number, err := core.ParseTaskNumber(value)
	if err != nil {
		return 0, err
	}
	found, err := s.tasks.GetByNumber(ctx, s.projectID, number)
	if err != nil {
		return 0, err
	}
	return found.ID, nil
}

// resolveDecision maps a public decision number to the internal key.
func (s *Server) resolveDecision(ctx context.Context, value string) (core.DecisionID, error) {
	number, err := core.ParseDecisionNumber(value)
	if err != nil {
		return 0, err
	}
	found, err := s.decisions.GetByNumber(ctx, s.projectID, number)
	if err != nil {
		return 0, err
	}
	return found.ID, nil
}

// resolveQuestion maps a public question number to the internal key.
func (s *Server) resolveQuestion(ctx context.Context, value string) (core.QuestionID, error) {
	number, err := core.ParseQuestionNumber(value)
	if err != nil {
		return 0, err
	}
	found, err := s.questions.GetByNumber(ctx, s.projectID, number)
	if err != nil {
		return 0, err
	}
	return found.ID, nil
}

// resolveRelease maps a public release number to the internal key.
func (s *Server) resolveRelease(ctx context.Context, value string) (core.ReleaseID, error) {
	number, err := core.ParseReleaseNumber(value)
	if err != nil {
		return 0, err
	}
	found, err := s.releases.GetByNumber(ctx, s.projectID, number)
	if err != nil {
		return 0, err
	}
	return found.ID, nil
}

func canonicalTaskNumber(value string) string {
	number, err := core.ParseTaskNumber(value)
	if err != nil {
		return strings.TrimSpace(value)
	}
	return number.String()
}

func requestClientName(req *mcpgo.CallToolRequest) string {
	if req == nil {
		return ""
	}
	info := req.ClientInfo()
	if info == nil {
		return ""
	}
	return strings.TrimSpace(info.Name)
}

func requestClientHarness(req *mcpgo.CallToolRequest) string {
	if req == nil {
		return ""
	}
	info := req.ClientInfo()
	if info == nil {
		return ""
	}
	name := strings.TrimSpace(info.Name)
	version := strings.TrimSpace(info.Version)
	switch {
	case name == "":
		return version
	case version == "":
		return name
	default:
		return name + " " + version
	}
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
