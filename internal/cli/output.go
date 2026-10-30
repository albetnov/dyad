package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"text/tabwriter"
	"time"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/task"
)

type projectOutput struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	RootPath string `json:"root_path"`
}

type taskOutput struct {
	ID               string `json:"id"`
	ProjectID        string `json:"project_id"`
	ParentID         string `json:"parent_id,omitempty"`
	Title            string `json:"title"`
	Description      string `json:"description,omitempty"`
	Status           string `json:"status"`
	ClaimedBy        string `json:"claimed_by,omitempty"`
	ClaimedByHarness string `json:"claimed_by_harness,omitempty"`
	ClaimedByModel   string `json:"claimed_by_model,omitempty"`
	ClaimedBySession string `json:"claimed_by_session,omitempty"`
	ClaimedAt        string `json:"claimed_at,omitempty"`
	LastSummary      string `json:"last_summary,omitempty"`
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
}

type deleteTaskOutput struct {
	ID      string `json:"id"`
	Deleted bool   `json:"deleted"`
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

func taskToOutput(t task.Task) taskOutput {
	output := taskOutput{
		ID:          t.ID.String(),
		ProjectID:   t.ProjectID.String(),
		Title:       t.Title,
		Description: t.Description,
		Status:      t.Status.String(),
		LastSummary: t.LastSummary,
		CreatedAt:   t.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt:   t.UpdatedAt.UTC().Format(time.RFC3339Nano),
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
