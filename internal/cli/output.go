package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/albetnov/dyad/internal/bundle"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/task"
)

type projectOutput struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	RootPath string `json:"root_path"`
}

type acceptanceCriterionOutput struct {
	Text      string `json:"text"`
	Satisfied bool   `json:"satisfied"`
}

type taskOutput struct {
	ID                      string                      `json:"id"`
	ProjectID               string                      `json:"project_id"`
	ParentID                string                      `json:"parent_id,omitempty"`
	Title                   string                      `json:"title"`
	Description             string                      `json:"description,omitempty"`
	PathScopes              []string                    `json:"path_scopes"`
	AcceptanceCriteria      []acceptanceCriterionOutput `json:"acceptance_criteria"`
	Status                  string                      `json:"status"`
	ClaimedBy               string                      `json:"claimed_by,omitempty"`
	ClaimedByHarness        string                      `json:"claimed_by_harness,omitempty"`
	ClaimedByModel          string                      `json:"claimed_by_model,omitempty"`
	ClaimedBySession        string                      `json:"claimed_by_session,omitempty"`
	ClaimedAt               string                      `json:"claimed_at,omitempty"`
	LastSummary             string                      `json:"last_summary,omitempty"`
	CompletionRatio         *float64                    `json:"completion_ratio,omitempty"`
	PartialReasonDecisionID string                      `json:"partial_reason_decision_id,omitempty"`
	CreatedAt               string                      `json:"created_at"`
	UpdatedAt               string                      `json:"updated_at"`
}

type decisionOutput struct {
	ID                string   `json:"id"`
	ProjectID         string   `json:"project_id"`
	Title             string   `json:"title"`
	Context           string   `json:"context,omitempty"`
	OptionsConsidered []string `json:"options_considered"`
	Decision          string   `json:"decision"`
	Consequences      string   `json:"consequences,omitempty"`
	PathScopes        []string `json:"path_scopes"`
	Status            string   `json:"status"`
	SupersedesID      string   `json:"supersedes_id,omitempty"`
	SupersededByID    string   `json:"superseded_by_id,omitempty"`
	DecidedAt         string   `json:"decided_at,omitempty"`
	SupersededAt      string   `json:"superseded_at,omitempty"`
	CreatedAt         string   `json:"created_at"`
	UpdatedAt         string   `json:"updated_at"`
}

type questionOutput struct {
	ID                   string   `json:"id"`
	ProjectID            string   `json:"project_id"`
	TaskID               string   `json:"task_id,omitempty"`
	PathScopes           []string `json:"path_scopes"`
	Question             string   `json:"question"`
	Context              string   `json:"context,omitempty"`
	Priority             string   `json:"priority"`
	Status               string   `json:"status"`
	ResolutionDecisionID string   `json:"resolution_decision_id,omitempty"`
	ResolvedAt           string   `json:"resolved_at,omitempty"`
	CreatedAt            string   `json:"created_at"`
	UpdatedAt            string   `json:"updated_at"`
}

type questionResolutionOutput struct {
	Question questionOutput `json:"question"`
	Decision decisionOutput `json:"decision"`
}

type deleteTaskOutput struct {
	ID      string `json:"id"`
	Deleted bool   `json:"deleted"`
}

type bulkTaskOutput struct {
	Index   int         `json:"index"`
	ID      string      `json:"id,omitempty"`
	Task    *taskOutput `json:"task,omitempty"`
	Deleted bool        `json:"deleted,omitempty"`
	Error   string      `json:"error,omitempty"`
}

type bulkTaskOutcome struct {
	Index   int
	ID      core.TaskID
	Task    task.Task
	Deleted bool
	Err     error
}

type executionBundleOutput struct {
	Task      taskOutput       `json:"task"`
	Parent    *taskOutput      `json:"parent,omitempty"`
	Children  []taskOutput     `json:"children"`
	Decisions []decisionOutput `json:"decisions"`
	Questions []questionOutput `json:"questions"`
	Markdown  string           `json:"markdown"`
}

func writeProject(w io.Writer, p project.Project, asJSON bool) error {
	output := projectOutput{
		ID:       p.ID.String(),
		Name:     p.Name,
		RootPath: p.RootPath,
	}

	if asJSON {
		return writeJSON(w, output)
	}

	_, err := fmt.Fprintf(w, "Registered %s (%s) at %s\n", p.Name, p.ID, p.RootPath)
	return err
}

func writeTask(w io.Writer, t task.Task, asJSON bool) error {
	if asJSON {
		return writeJSON(w, taskToOutput(t))
	}

	_, err := fmt.Fprintf(w, "%s  %s  %s  %s\n", t.ID, t.Status, claimant(t), t.Title)
	return err
}

func writeTasks(w io.Writer, tasks []task.Task, asJSON bool) error {
	if asJSON {
		outputs := make([]taskOutput, 0, len(tasks))
		for _, t := range tasks {
			outputs = append(outputs, taskToOutput(t))
		}
		return writeJSON(w, outputs)
	}

	if len(tasks) == 0 {
		_, err := fmt.Fprintln(w, "No tasks.")
		return err
	}

	writer := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(writer, "ID\tSTATUS\tCLAIMED BY\tTITLE"); err != nil {
		return err
	}
	for _, t := range tasks {
		if _, err := fmt.Fprintf(writer, "%s\t%s\t%s\t%s\n", t.ID, t.Status, claimant(t), t.Title); err != nil {
			return err
		}
	}
	return writer.Flush()
}

func writeDeletedTask(w io.Writer, id core.TaskID, asJSON bool) error {
	if asJSON {
		return writeJSON(w, deleteTaskOutput{ID: id.String(), Deleted: true})
	}

	_, err := fmt.Fprintf(w, "Deleted %s.\n", id)
	return err
}

func writeDecision(w io.Writer, d decision.Decision, asJSON bool) error {
	if asJSON {
		return writeJSON(w, decisionToOutput(d))
	}

	if _, err := fmt.Fprintf(w, "%s  %s  %s\n", d.ID, d.Status, d.Title); err != nil {
		return err
	}
	if d.Context != "" {
		if _, err := fmt.Fprintf(w, "Context: %s\n", d.Context); err != nil {
			return err
		}
	}
	if len(d.OptionsConsidered) > 0 {
		if _, err := fmt.Fprintln(w, "Options considered:"); err != nil {
			return err
		}
		for _, option := range d.OptionsConsidered {
			if _, err := fmt.Fprintf(w, "- %s\n", option); err != nil {
				return err
			}
		}
	}
	if _, err := fmt.Fprintf(w, "Decision: %s\n", d.Decision); err != nil {
		return err
	}
	if d.Consequences != "" {
		if _, err := fmt.Fprintf(w, "Consequences: %s\n", d.Consequences); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(w, "Path scopes: %s\n", displayList(d.PathScopes)); err != nil {
		return err
	}
	if d.SupersedesID != nil {
		if _, err := fmt.Fprintf(w, "Supersedes: %s\n", d.SupersedesID); err != nil {
			return err
		}
	}
	if d.SupersededByID != nil {
		if _, err := fmt.Fprintf(w, "Superseded by: %s\n", d.SupersededByID); err != nil {
			return err
		}
	}
	if d.DecidedAt != nil {
		if _, err := fmt.Fprintf(w, "Decided: %s\n", d.DecidedAt.UTC().Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}
	if d.SupersededAt != nil {
		if _, err := fmt.Fprintf(w, "Superseded: %s\n", d.SupersededAt.UTC().Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}
	return nil
}

func writeDecisions(w io.Writer, decisions []decision.Decision, asJSON bool) error {
	if asJSON {
		outputs := make([]decisionOutput, 0, len(decisions))
		for _, d := range decisions {
			outputs = append(outputs, decisionToOutput(d))
		}
		return writeJSON(w, outputs)
	}

	if len(decisions) == 0 {
		_, err := fmt.Fprintln(w, "No decisions.")
		return err
	}

	writer := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(writer, "ID\tSTATUS\tPATH SCOPES\tTITLE"); err != nil {
		return err
	}
	for _, d := range decisions {
		if _, err := fmt.Fprintf(writer, "%s\t%s\t%s\t%s\n", d.ID, d.Status, displayList(d.PathScopes), d.Title); err != nil {
			return err
		}
	}
	return writer.Flush()
}

func decisionToOutput(d decision.Decision) decisionOutput {
	output := decisionOutput{
		ID:                d.ID.String(),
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
	if d.SupersedesID != nil {
		output.SupersedesID = d.SupersedesID.String()
	}
	if d.SupersededByID != nil {
		output.SupersededByID = d.SupersededByID.String()
	}
	if d.DecidedAt != nil {
		output.DecidedAt = d.DecidedAt.UTC().Format(time.RFC3339Nano)
	}
	if d.SupersededAt != nil {
		output.SupersededAt = d.SupersededAt.UTC().Format(time.RFC3339Nano)
	}
	return output
}

func displayList(values []string) string {
	if len(values) == 0 {
		return "-"
	}
	return strings.Join(values, ", ")
}

func writeQuestion(w io.Writer, q question.Question, asJSON bool) error {
	if asJSON {
		return writeJSON(w, questionToOutput(q))
	}

	if _, err := fmt.Fprintf(w, "%s  %s  %s  %s\n", q.ID, q.Status, q.Priority, q.Question); err != nil {
		return err
	}
	if q.TaskID != nil {
		if _, err := fmt.Fprintf(w, "Task: %s\n", q.TaskID); err != nil {
			return err
		}
	}
	if q.Context != "" {
		if _, err := fmt.Fprintf(w, "Context: %s\n", q.Context); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(w, "Path scopes: %s\n", displayList(q.PathScopes)); err != nil {
		return err
	}
	if q.ResolutionDecisionID != nil {
		if _, err := fmt.Fprintf(w, "Resolved by: %s\n", q.ResolutionDecisionID); err != nil {
			return err
		}
	}
	if q.ResolvedAt != nil {
		if _, err := fmt.Fprintf(w, "Resolved: %s\n", q.ResolvedAt.UTC().Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}
	return nil
}

func writeQuestions(w io.Writer, questions []question.Question, asJSON bool) error {
	if asJSON {
		outputs := make([]questionOutput, 0, len(questions))
		for _, q := range questions {
			outputs = append(outputs, questionToOutput(q))
		}
		return writeJSON(w, outputs)
	}

	if len(questions) == 0 {
		_, err := fmt.Fprintln(w, "No questions.")
		return err
	}

	writer := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(writer, "ID\tSTATUS\tPRIORITY\tTASK\tQUESTION"); err != nil {
		return err
	}
	for _, q := range questions {
		taskID := "-"
		if q.TaskID != nil {
			taskID = q.TaskID.String()
		}
		if _, err := fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\n", q.ID, q.Status, q.Priority, taskID, q.Question); err != nil {
			return err
		}
	}
	return writer.Flush()
}

func writeQuestionResolution(w io.Writer, resolution question.Resolution, asJSON bool) error {
	if asJSON {
		return writeJSON(w, questionResolutionOutput{
			Question: questionToOutput(resolution.Question),
			Decision: decisionToOutput(resolution.Decision),
		})
	}

	_, err := fmt.Fprintf(w, "Resolved %s -> %s\n", resolution.Question.ID, resolution.Decision.ID)
	return err
}

func questionToOutput(q question.Question) questionOutput {
	output := questionOutput{
		ID:         q.ID.String(),
		ProjectID:  q.ProjectID.String(),
		PathScopes: append([]string{}, q.PathScopes...),
		Question:   q.Question,
		Context:    q.Context,
		Priority:   q.Priority.String(),
		Status:     q.Status.String(),
		CreatedAt:  q.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt:  q.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
	if q.TaskID != nil {
		output.TaskID = q.TaskID.String()
	}
	if q.ResolutionDecisionID != nil {
		output.ResolutionDecisionID = q.ResolutionDecisionID.String()
	}
	if q.ResolvedAt != nil {
		output.ResolvedAt = q.ResolvedAt.UTC().Format(time.RFC3339Nano)
	}
	return output
}

func writeBulkTasks(w io.Writer, results []bulkTaskOutcome, asJSON bool) error {
	if asJSON {
		outputs := make([]bulkTaskOutput, 0, len(results))
		for _, result := range results {
			output := bulkTaskOutput{
				Index:   result.Index,
				Deleted: result.Deleted,
			}
			if result.ID.Valid() {
				output.ID = result.ID.String()
			}
			if result.Err != nil {
				output.Error = result.Err.Error()
			} else if result.Deleted {
				output.ID = result.ID.String()
			} else {
				converted := taskToOutput(result.Task)
				output.ID = converted.ID
				output.Task = &converted
			}
			outputs = append(outputs, output)
		}
		return writeJSON(w, outputs)
	}

	for _, result := range results {
		switch {
		case result.Err != nil && result.ID.Valid():
			if _, err := fmt.Fprintf(w, "Failed %s: %v\n", result.ID, result.Err); err != nil {
				return err
			}
		case result.Err != nil:
			if _, err := fmt.Fprintf(w, "Failed item %d: %v\n", result.Index+1, result.Err); err != nil {
				return err
			}
		case result.Deleted:
			if _, err := fmt.Fprintf(w, "Deleted %s.\n", result.ID); err != nil {
				return err
			}
		default:
			if err := writeTask(w, result.Task, false); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeBundle(w io.Writer, b bundle.Bundle, asJSON bool) error {
	if !asJSON {
		_, err := fmt.Fprintln(w, b.Markdown())
		return err
	}

	children := make([]taskOutput, 0, len(b.Children))
	for _, child := range b.Children {
		children = append(children, taskToOutput(child))
	}

	decisions := make([]decisionOutput, 0, len(b.Decisions))
	for _, d := range b.Decisions {
		decisions = append(decisions, decisionToOutput(d))
	}

	questions := make([]questionOutput, 0, len(b.Questions))
	for _, q := range b.Questions {
		questions = append(questions, questionToOutput(q))
	}

	output := executionBundleOutput{
		Task:      taskToOutput(b.Task),
		Children:  children,
		Decisions: decisions,
		Questions: questions,
		Markdown:  b.Markdown(),
	}
	if b.Parent != nil {
		parent := taskToOutput(*b.Parent)
		output.Parent = &parent
	}
	return writeJSON(w, output)
}

func bulkTaskError(results []bulkTaskOutcome) error {
	var first error
	failed := 0
	for _, result := range results {
		if result.Err == nil {
			continue
		}
		failed++
		if first == nil {
			first = result.Err
		}
	}
	if first == nil {
		return nil
	}
	return fmt.Errorf("%d of %d task operations failed: %w", failed, len(results), first)
}

func taskToOutput(t task.Task) taskOutput {
	criteria := make([]acceptanceCriterionOutput, 0, len(t.AcceptanceCriteria))
	for _, criterion := range t.AcceptanceCriteria {
		criteria = append(criteria, acceptanceCriterionOutput{
			Text:      criterion.Text,
			Satisfied: criterion.Satisfied,
		})
	}

	output := taskOutput{
		ID:                 t.ID.String(),
		ProjectID:          t.ProjectID.String(),
		Title:              t.Title,
		Description:        t.Description,
		PathScopes:         append([]string{}, t.PathScopes...),
		AcceptanceCriteria: criteria,
		Status:             t.Status.String(),
		LastSummary:        t.LastSummary,
		CreatedAt:          t.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt:          t.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
	if t.ParentID != nil {
		output.ParentID = t.ParentID.String()
	}
	if t.ClaimedBy != nil {
		output.ClaimedBy = *t.ClaimedBy
	}
	if t.ClaimedByHarness != nil {
		output.ClaimedByHarness = *t.ClaimedByHarness
	}
	if t.ClaimedByModel != nil {
		output.ClaimedByModel = *t.ClaimedByModel
	}
	if t.ClaimedBySession != nil {
		output.ClaimedBySession = *t.ClaimedBySession
	}
	if t.ClaimedAt != nil {
		output.ClaimedAt = t.ClaimedAt.UTC().Format(time.RFC3339Nano)
	}
	if t.CompletionRatio != nil {
		ratio := *t.CompletionRatio
		output.CompletionRatio = &ratio
	}
	if t.PartialReasonDecisionID != nil {
		output.PartialReasonDecisionID = t.PartialReasonDecisionID.String()
	}
	return output
}

func claimant(t task.Task) string {
	if t.ClaimedBy != nil && *t.ClaimedBy != "" {
		return *t.ClaimedBy
	}
	if t.ClaimedAt != nil {
		return "unknown"
	}
	return "unclaimed"
}

func writeJSON(w io.Writer, value any) error {
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(value)
}
