package mcp

import (
	"context"
	"fmt"
	"strings"
	"time"

	mcpgo "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
)

type listTasksInput struct {
	Status string `json:"status,omitempty" jsonschema:"optional status filter: unassigned, in_progress, awaiting_review, blocked, done, cancelled"`
}

type listTasksOutput struct {
	Tasks []taskView `json:"tasks" jsonschema:"tasks in the current project"`
}

type claimTaskInput struct {
	TaskID  string `json:"task_id" jsonschema:"task identifier such as TSK-1"`
	AgentID string `json:"agent_id,omitempty" jsonschema:"self-reported agent label"`
	Harness string `json:"harness,omitempty" jsonschema:"self-reported harness name; MCP client info is used when omitted"`
	Model   string `json:"model,omitempty" jsonschema:"self-reported model name"`
}

type createTaskInput struct {
	Title       string `json:"title" jsonschema:"task title"`
	Description string `json:"description,omitempty" jsonschema:"task description"`
	ParentID    string `json:"parent_id,omitempty" jsonschema:"optional parent task identifier such as TSK-1"`
}

type updateTaskInput struct {
	TaskID      string  `json:"task_id" jsonschema:"task identifier such as TSK-1"`
	Title       *string `json:"title,omitempty" jsonschema:"new task title"`
	Description *string `json:"description,omitempty" jsonschema:"new task description; empty string clears it"`
	ParentID    *string `json:"parent_id,omitempty" jsonschema:"new parent task identifier; empty string clears the parent"`
	ClearParent bool    `json:"clear_parent,omitempty" jsonschema:"clear the parent task; cannot be combined with a non-empty parent_id"`
}

type updateTaskStatusInput struct {
	TaskID  string `json:"task_id" jsonschema:"task identifier such as TSK-1"`
	Status  string `json:"status" jsonschema:"new status: unassigned, in_progress, awaiting_review, blocked, done, cancelled"`
	Summary string `json:"summary,omitempty" jsonschema:"short summary of the update"`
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

type taskView struct {
	ID               string `json:"id" jsonschema:"task identifier"`
	ProjectID        string `json:"project_id" jsonschema:"project identifier"`
	ParentID         string `json:"parent_id,omitempty" jsonschema:"parent task identifier"`
	Title            string `json:"title" jsonschema:"task title"`
	Description      string `json:"description,omitempty" jsonschema:"task description"`
	Status           string `json:"status" jsonschema:"task status"`
	ClaimedBy        string `json:"claimed_by,omitempty" jsonschema:"self-reported claimant label"`
	ClaimedByHarness string `json:"claimed_by_harness,omitempty" jsonschema:"self-reported harness"`
	ClaimedByModel   string `json:"claimed_by_model,omitempty" jsonschema:"self-reported model"`
	ClaimedBySession string `json:"claimed_by_session,omitempty" jsonschema:"session identifier for audit metadata"`
	ClaimedAt        string `json:"claimed_at,omitempty" jsonschema:"claim timestamp"`
	LastSummary      string `json:"last_summary,omitempty" jsonschema:"last status update summary"`
	CreatedAt        string `json:"created_at" jsonschema:"creation timestamp"`
	UpdatedAt        string `json:"updated_at" jsonschema:"last update timestamp"`
}

func (s *Server) createTask(ctx context.Context, _ *mcpgo.CallToolRequest, input createTaskInput) (*mcpgo.CallToolResult, taskView, error) {
	var parentID *core.TaskID
	if strings.TrimSpace(input.ParentID) != "" {
		parsed, err := core.ParseTaskID(input.ParentID)
		if err != nil {
			return nil, taskView{}, toolError(err)
		}
		parentID = &parsed
	}

	created, err := s.tasks.Add(ctx, task.AddInput{
		ProjectID:   s.projectID,
		ParentID:    parentID,
		Title:       input.Title,
		Description: input.Description,
	})
	if err != nil {
		return nil, taskView{}, toolError(err)
	}
	return nil, newTaskView(created), nil
}

func (s *Server) updateTask(ctx context.Context, _ *mcpgo.CallToolRequest, input updateTaskInput) (*mcpgo.CallToolResult, taskView, error) {
	update, err := updateInfoInput(input)
	if err != nil {
		return nil, taskView{}, toolError(err)
	}

	updated, err := s.tasks.UpdateInfo(ctx, update)
	if err != nil {
		return nil, taskView{}, toolError(err)
	}
	return nil, newTaskView(updated), nil
}

func updateInfoInput(input updateTaskInput) (task.UpdateInfoInput, error) {
	taskID, err := core.ParseTaskID(input.TaskID)
	if err != nil {
		return task.UpdateInfoInput{}, err
	}

	update := task.UpdateInfoInput{
		TaskID:      taskID,
		Title:       input.Title,
		Description: input.Description,
		ClearParent: input.ClearParent,
	}
	if input.ParentID != nil {
		if strings.TrimSpace(*input.ParentID) == "" {
			update.ClearParent = true
		} else {
			if input.ClearParent {
				return task.UpdateInfoInput{}, fmt.Errorf("%w: parent id and clear parent are mutually exclusive", core.ErrInvalidInput)
			}
			parsed, err := core.ParseTaskID(*input.ParentID)
			if err != nil {
				return task.UpdateInfoInput{}, err
			}
			update.ParentID = &parsed
		}
	}
	return update, nil
}

func (s *Server) deleteTask(ctx context.Context, _ *mcpgo.CallToolRequest, input deleteTaskInput) (*mcpgo.CallToolResult, deleteTaskOutput, error) {
	taskID, err := core.ParseTaskID(input.TaskID)
	if err != nil {
		return nil, deleteTaskOutput{}, toolError(err)
	}

	if err := s.tasks.Delete(ctx, taskID); err != nil {
		return nil, deleteTaskOutput{}, toolError(err)
	}
	return nil, deleteTaskOutput{ID: taskID.String(), Deleted: true}, nil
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
			parsed, err := core.ParseTaskID(item.ParentID)
			if err != nil {
				results[index].Error = toolError(err).Error()
				continue
			}
			parentID = &parsed
		}

		created, err := s.tasks.Add(ctx, task.AddInput{
			ProjectID:   s.projectID,
			ParentID:    parentID,
			Title:       item.Title,
			Description: item.Description,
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

		update, err := updateInfoInput(item)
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

		taskID, err := core.ParseTaskID(value)
		if err != nil {
			results[index].Error = toolError(err).Error()
			continue
		}
		if err := s.tasks.Delete(ctx, taskID); err != nil {
			results[index].Error = toolError(err).Error()
			continue
		}

		results[index].ID = taskID.String()
		results[index].Deleted = true
	}
	return nil, bulkTasksOutput{Results: results}, nil
}

func (s *Server) listTasks(ctx context.Context, _ *mcpgo.CallToolRequest, input listTasksInput) (*mcpgo.CallToolResult, listTasksOutput, error) {
	var status *task.Status
	if strings.TrimSpace(input.Status) != "" {
		parsed, err := task.ParseStatus(input.Status)
		if err != nil {
			return nil, listTasksOutput{}, toolError(err)
		}
		status = &parsed
	}

	tasks, err := s.tasks.List(ctx, task.ListInput{
		ProjectID: s.projectID,
		Status:    status,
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

func (s *Server) claimTask(ctx context.Context, req *mcpgo.CallToolRequest, input claimTaskInput) (*mcpgo.CallToolResult, taskView, error) {
	taskID, err := core.ParseTaskID(input.TaskID)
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
	taskID, err := core.ParseTaskID(input.TaskID)
	if err != nil {
		return nil, taskView{}, toolError(err)
	}
	status, err := task.ParseStatus(input.Status)
	if err != nil {
		return nil, taskView{}, toolError(err)
	}

	updated, err := s.tasks.UpdateStatus(ctx, task.UpdateStatusInput{
		TaskID:  taskID,
		Status:  status,
		Summary: input.Summary,
	})
	if err != nil {
		return nil, taskView{}, toolError(err)
	}
	return nil, newTaskView(updated), nil
}

func newTaskView(t task.Task) taskView {
	view := taskView{
		ID:               t.ID.String(),
		ProjectID:        t.ProjectID.String(),
		Title:            t.Title,
		Description:      t.Description,
		Status:           t.Status.String(),
		ClaimedBy:        stringValue(t.ClaimedBy),
		ClaimedByHarness: stringValue(t.ClaimedByHarness),
		ClaimedByModel:   stringValue(t.ClaimedByModel),
		ClaimedBySession: stringValue(t.ClaimedBySession),
		LastSummary:      t.LastSummary,
		CreatedAt:        t.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt:        t.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
	if t.ParentID != nil {
		view.ParentID = t.ParentID.String()
	}
	if t.ClaimedAt != nil {
		view.ClaimedAt = t.ClaimedAt.UTC().Format(time.RFC3339Nano)
	}
	return view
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
