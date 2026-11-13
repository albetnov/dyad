package glance

import (
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/task"
)

// ProjectSummary is one registered project and its task status band.
type ProjectSummary struct {
	Project project.Project
	Band    StatusBand
}

// Portfolio combines every registered project with its task counts. Projects
// with no tasks remain present with an empty status band.
func Portfolio(projects []project.Project, tasksByProject map[core.ProjectID][]task.Task) []ProjectSummary {
	summaries := make([]ProjectSummary, len(projects))
	for i, item := range projects {
		summaries[i] = ProjectSummary{Project: item, Band: Band(tasksByProject[item.ID])}
	}
	return summaries
}

// AddBands returns the aggregate counts for a portfolio.
func AddBands(summaries []ProjectSummary) StatusBand {
	var total StatusBand
	for _, item := range summaries {
		total.Open += item.Band.Open
		total.Active += item.Band.Active
		total.Held += item.Band.Held
		total.Done += item.Band.Done
	}
	return total
}
