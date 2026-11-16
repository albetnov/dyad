package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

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

type projectOutput struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	RootPath    string `json:"root_path"`
	CreatedAt   string `json:"created_at"`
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
	DecisionIDs             []string                    `json:"decision_ids,omitempty"`
	ReleaseID               string                      `json:"release_id,omitempty"`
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
	ReleaseID            string   `json:"release_id,omitempty"`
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

type releaseBlockerOutput struct {
	QuestionID string `json:"question_id"`
	TaskID     string `json:"task_id,omitempty"`
	Question   string `json:"question"`
}

type releaseOutput struct {
	ID           string                 `json:"id"`
	ProjectID    string                 `json:"project_id"`
	Name         string                 `json:"name"`
	VersionTag   string                 `json:"version_tag"`
	Status       string                 `json:"status"`
	GitCommit    string                 `json:"git_commit,omitempty"`
	GitTag       string                 `json:"git_tag,omitempty"`
	GitRemoteURL string                 `json:"git_remote_url,omitempty"`
	Forced       bool                   `json:"forced,omitempty"`
	CutAt        string                 `json:"cut_at,omitempty"`
	Blockers     []releaseBlockerOutput `json:"blockers,omitempty"`
	CreatedAt    string                 `json:"created_at"`
	UpdatedAt    string                 `json:"updated_at"`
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
	ID      core.TaskNumber
	Task    task.Task
	Deleted bool
	Err     error
}

type executionBundleOutput struct {
	Task             taskOutput              `json:"task"`
	Parent           *taskOutput             `json:"parent,omitempty"`
	Children         []taskOutput            `json:"children"`
	Decisions        []decisionOutput        `json:"decisions"`
	RelatedDecisions []relatedDecisionOutput `json:"related_decisions,omitempty"`
	Questions        []questionOutput        `json:"questions"`
	Attachments      []attachmentOutput      `json:"attachments"`
	Markdown         string                  `json:"markdown"`
}

type relatedDecisionOutput struct {
	ReferencedID string         `json:"referenced_id"`
	Effective    decisionOutput `json:"effective"`
}

func writeProject(w io.Writer, p project.Project, asJSON bool) error {
	output := projectOutput{
		ID:          p.ID.String(),
		Name:        p.Name,
		Description: p.Description,
		RootPath:    p.RootPath,
		CreatedAt:   p.CreatedAt.UTC().Format(time.RFC3339Nano),
	}

	if asJSON {
		return writeJSON(w, output)
	}

	if _, err := fmt.Fprintf(w, "Registered %s (%s) at %s\n", p.Name, p.ID, p.RootPath); err != nil {
		return err
	}
	if p.Description != "" {
		if _, err := fmt.Fprintf(w, "\n%s\n", p.Description); err != nil {
			return err
		}
	}
	return nil
}

// writeProjectProfile prints the project identity and cover for `project show`
// and `project describe`.
func writeProjectProfile(w io.Writer, p project.Project, asJSON bool) error {
	output := projectOutput{
		ID:          p.ID.String(),
		Name:        p.Name,
		Description: p.Description,
		RootPath:    p.RootPath,
		CreatedAt:   p.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
	if asJSON {
		return writeJSON(w, output)
	}

	if _, err := fmt.Fprintf(w, "%s  %s\n", p.ID, p.Name); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "Root: %s\n", p.RootPath); err != nil {
		return err
	}
	if p.Description != "" {
		if _, err := fmt.Fprintf(w, "\n%s\n", p.Description); err != nil {
			return err
		}
	}
	return nil
}

func writeRelease(w io.Writer, item release.Release, blockers []release.Blocker, asJSON bool) error {
	if asJSON {
		return writeJSON(w, releaseToOutput(item, blockers))
	}

	if _, err := fmt.Fprintf(w, "%s  %s  %s  %s\n", item.ID, item.Status, item.VersionTag, item.Name); err != nil {
		return err
	}
	if item.GitCommit != "" {
		if _, err := fmt.Fprintf(w, "Git commit: %s\n", item.GitCommit); err != nil {
			return err
		}
	}
	if item.GitTag != "" {
		if _, err := fmt.Fprintf(w, "Git tag: %s\n", item.GitTag); err != nil {
			return err
		}
	}
	if item.GitRemoteURL != "" {
		if _, err := fmt.Fprintf(w, "Git remote: %s\n", item.GitRemoteURL); err != nil {
			return err
		}
	}
	if item.Forced {
		if _, err := fmt.Fprintln(w, "Forced: yes, cut overrode open critical questions"); err != nil {
			return err
		}
	}
	if item.CutAt != nil {
		if _, err := fmt.Fprintf(w, "Cut: %s\n", item.CutAt.UTC().Format(time.RFC3339Nano)); err != nil {
			return err
		}
	}
	if len(blockers) > 0 {
		if _, err := fmt.Fprintf(w, "Blocked by %d open critical question(s):\n", len(blockers)); err != nil {
			return err
		}
		for _, blocker := range blockers {
			if _, err := fmt.Fprintf(w, "- %s %s\n", blocker.QuestionID, blocker.Question); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeReleases(w io.Writer, releases []release.Release, asJSON bool) error {
	if asJSON {
		outputs := make([]releaseOutput, 0, len(releases))
		for _, item := range releases {
			outputs = append(outputs, releaseToOutput(item, nil))
		}
		return writeJSON(w, outputs)
	}

	if len(releases) == 0 {
		_, err := fmt.Fprintln(w, "No releases.")
		return err
	}

	writer := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(writer, "ID\tSTATUS\tVERSION\tNAME"); err != nil {
		return err
	}
	for _, item := range releases {
		if _, err := fmt.Fprintf(writer, "%s\t%s\t%s\t%s\n", item.ID, item.Status, item.VersionTag, item.Name); err != nil {
			return err
		}
	}
	return writer.Flush()
}

func releaseToOutput(item release.Release, blockers []release.Blocker) releaseOutput {
	output := releaseOutput{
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
		output.CutAt = item.CutAt.UTC().Format(time.RFC3339Nano)
	}
	for _, blocker := range blockers {
		converted := releaseBlockerOutput{
			QuestionID: blocker.QuestionNumber.String(),
			Question:   blocker.Question,
		}
		if blocker.TaskNumber != nil {
			converted.TaskID = blocker.TaskNumber.String()
		}
		output.Blockers = append(output.Blockers, converted)
	}
	return output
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
		if _, err := fmt.Fprintf(writer, "%s\t%s\t%s\t%s\n", t.Number, t.Status, claimant(t), t.Title); err != nil {
			return err
		}
	}
	return writer.Flush()
}

func writeDeletedTask(w io.Writer, number core.TaskNumber, asJSON bool) error {
	if asJSON {
		return writeJSON(w, deleteTaskOutput{ID: number.String(), Deleted: true})
	}

	_, err := fmt.Fprintf(w, "Deleted %s.\n", number)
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
		output.SupersedesID = d.SupersedesNumber.String()
	}
	if d.SupersededByNumber != nil {
		output.SupersededByID = d.SupersededByNumber.String()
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
	if q.ReleaseID != nil {
		if _, err := fmt.Fprintf(w, "Release: %s\n", q.ReleaseID); err != nil {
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
	if _, err := fmt.Fprintln(writer, "ID\tSTATUS\tPRIORITY\tTASK\tRELEASE\tQUESTION"); err != nil {
		return err
	}
	for _, q := range questions {
		taskID := "-"
		if q.TaskID != nil {
			taskID = q.TaskID.String()
		}
		releaseID := "-"
		if q.ReleaseID != nil {
			releaseID = q.ReleaseID.String()
		}
		if _, err := fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\t%s\n", q.ID, q.Status, q.Priority, taskID, releaseID, q.Question); err != nil {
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
		output.TaskID = q.TaskNumber.String()
	}
	if q.ReleaseNumber != nil {
		output.ReleaseID = q.ReleaseNumber.String()
	}
	if q.ResolutionDecisionNumber != nil {
		output.ResolutionDecisionID = q.ResolutionDecisionNumber.String()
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

	attachments := make([]attachmentOutput, 0, len(b.Attachments))
	for _, item := range b.Attachments {
		attachments = append(attachments, attachmentToOutput(item))
	}

	output := executionBundleOutput{
		Task:        taskToOutput(b.Task),
		Children:    children,
		Decisions:   decisions,
		Questions:   questions,
		Attachments: attachments,
		Markdown:    b.Markdown(),
	}
	for _, related := range b.RelatedDecisions {
		output.RelatedDecisions = append(output.RelatedDecisions, relatedDecisionOutput{ReferencedID: related.Referenced.Number.String(), Effective: decisionToOutput(related.Effective)})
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
		ID:                 t.Number.String(),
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
	for _, number := range t.DecisionNumbers {
		output.DecisionIDs = append(output.DecisionIDs, number.String())
	}
	if t.ParentNumber != nil {
		output.ParentID = t.ParentNumber.String()
	}
	if t.ReleaseNumber != nil {
		output.ReleaseID = t.ReleaseNumber.String()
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

type attachmentOutput struct {
	ID           string `json:"id"`
	ProjectID    string `json:"project_id"`
	TaskID       string `json:"task_id,omitempty"`
	Filename     string `json:"filename"`
	Path         string `json:"path"`
	URI          string `json:"uri"`
	MediaType    string `json:"media_type"`
	Size         int64  `json:"size"`
	Caption      string `json:"caption,omitempty"`
	CreatedAt    string `json:"created_at"`
	SupersededBy string `json:"superseded_by,omitempty"`
}

func attachmentOwner(a attachment.Attachment) string {
	if a.TaskID == nil {
		return "PROJ"
	}
	return a.TaskID.String()
}

type searchResultOutput struct {
	Kind        string `json:"kind"`
	ID          string `json:"id"`
	ProjectID   string `json:"project_id"`
	ProjectName string `json:"project_name"`
	Title       string `json:"title"`
	Snippet     string `json:"snippet,omitempty"`
}

func writeAttachment(w io.Writer, a attachment.Attachment, asJSON bool) error {
	if asJSON {
		return writeJSON(w, attachmentToOutput(a))
	}

	if _, err := fmt.Fprintf(w, "%s  %s  %s  %s  %d bytes\n", a.ID, attachmentOwner(a), a.Filename, a.MediaType, a.Size); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "Path: %s\n", a.Path); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "URI: %s\n", a.URI()); err != nil {
		return err
	}
	if a.Caption != "" {
		if _, err := fmt.Fprintf(w, "Caption: %s\n", a.Caption); err != nil {
			return err
		}
	}
	if a.SupersededByID != nil {
		if _, err := fmt.Fprintf(w, "Superseded by: %s\n", *a.SupersededByID); err != nil {
			return err
		}
	}
	return nil
}

func writeAttachments(w io.Writer, attachments []attachment.Attachment, asJSON bool) error {
	if asJSON {
		outputs := make([]attachmentOutput, 0, len(attachments))
		for _, item := range attachments {
			outputs = append(outputs, attachmentToOutput(item))
		}
		return writeJSON(w, outputs)
	}

	if len(attachments) == 0 {
		_, err := fmt.Fprintln(w, "No attachments.")
		return err
	}

	writer := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(writer, "ID\tTASK\tMEDIA TYPE\tSIZE\tFILENAME"); err != nil {
		return err
	}
	for _, item := range attachments {
		if _, err := fmt.Fprintf(writer, "%s\t%s\t%s\t%d\t%s\n",
			item.ID, attachmentOwner(item), item.MediaType, item.Size, item.Filename); err != nil {
			return err
		}
	}
	return writer.Flush()
}

func attachmentToOutput(a attachment.Attachment) attachmentOutput {
	taskID := ""
	if a.TaskNumber != nil {
		taskID = a.TaskNumber.String()
	}
	output := attachmentOutput{
		ID:        a.ID.String(),
		ProjectID: a.ProjectID.String(),
		TaskID:    taskID,
		Filename:  a.Filename,
		Path:      a.Path,
		URI:       a.URI(),
		MediaType: a.MediaType,
		Size:      a.Size,
		Caption:   a.Caption,
		CreatedAt: a.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
	if a.SupersededByID != nil {
		output.SupersededBy = a.SupersededByID.String()
	}
	return output
}

type attachmentDeleteOutput struct {
	Deleted []string `json:"deleted"`
	Current string   `json:"current,omitempty"`
}

type attachmentDownloadOutput struct {
	ID        string `json:"id"`
	Path      string `json:"path"`
	Filename  string `json:"filename"`
	MediaType string `json:"media_type"`
	Size      int64  `json:"size"`
	URI       string `json:"uri"`
}

func attachmentDownloadToOutput(d attachment.Download) attachmentDownloadOutput {
	return attachmentDownloadOutput{
		ID:        d.Attachment.ID.String(),
		Path:      d.Path,
		Filename:  d.Attachment.Filename,
		MediaType: d.Attachment.MediaType,
		Size:      d.Attachment.Size,
		URI:       d.Attachment.URI(),
	}
}

func writeSearchResults(w io.Writer, results []search.Result, asJSON bool) error {
	if asJSON {
		outputs := make([]searchResultOutput, 0, len(results))
		for _, result := range results {
			outputs = append(outputs, searchResultOutput{
				Kind:        string(result.Kind),
				ID:          result.ID,
				ProjectID:   result.ProjectID.String(),
				ProjectName: result.ProjectName,
				Title:       result.Title,
				Snippet:     result.Snippet,
			})
		}
		return writeJSON(w, outputs)
	}

	if len(results) == 0 {
		_, err := fmt.Fprintln(w, "No matches.")
		return err
	}

	for _, result := range results {
		if _, err := fmt.Fprintf(w, "%s  %s  %s  %s\n",
			result.ProjectName, result.Kind, result.ID, result.Title); err != nil {
			return err
		}
		if result.Snippet != "" {
			if _, err := fmt.Fprintf(w, "  %s\n", result.Snippet); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeJSON(w io.Writer, value any) error {
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(value)
}
