package export

import (
	"sort"
	"time"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/task"
)

func snapshotFromDataset(dataset Dataset, exportedAt time.Time) Snapshot {
	snapshot := Snapshot{
		Format:      FormatName,
		Version:     FormatVersion,
		ExportedAt:  exportedAt.UTC(),
		Project:     ProjectSnapshot{Name: dataset.Project.Name, Description: dataset.Project.Description},
		Releases:    make([]ReleaseSnapshot, 0, len(dataset.Releases)),
		Decisions:   make([]DecisionSnapshot, 0, len(dataset.Decisions)),
		Tasks:       make([]TaskSnapshot, 0, len(dataset.Tasks)),
		Questions:   make([]QuestionSnapshot, 0, len(dataset.Questions)),
		Attachments: make([]AttachmentSnapshot, 0, len(dataset.Attachments)),
	}

	releases := append([]release.Release(nil), dataset.Releases...)
	sort.Slice(releases, func(i, j int) bool { return releases[i].Number < releases[j].Number })
	for _, item := range releases {
		snapshot.Releases = append(snapshot.Releases, ReleaseSnapshot{
			ID:           item.Number.String(),
			Name:         item.Name,
			VersionTag:   item.VersionTag,
			GitCommit:    item.GitCommit,
			GitTag:       item.GitTag,
			GitRemoteURL: item.GitRemoteURL,
			Status:       item.Status.String(),
			Forced:       item.Forced,
			CutAt:        cloneTime(item.CutAt),
			CreatedAt:    item.CreatedAt.UTC(),
			UpdatedAt:    item.UpdatedAt.UTC(),
		})
	}

	decisions := append([]decision.Decision(nil), dataset.Decisions...)
	sort.Slice(decisions, func(i, j int) bool { return decisions[i].Number < decisions[j].Number })
	for _, item := range decisions {
		snapshot.Decisions = append(snapshot.Decisions, DecisionSnapshot{
			ID:                item.Number.String(),
			Title:             item.Title,
			Context:           item.Context,
			OptionsConsidered: append([]string(nil), item.OptionsConsidered...),
			Decision:          item.Decision,
			Consequences:      item.Consequences,
			PathScopes:        append([]string(nil), item.PathScopes...),
			Status:            item.Status.String(),
			SupersedesID:      decisionNumberString(item.SupersedesNumber),
			SupersededByID:    decisionNumberString(item.SupersededByNumber),
			DecidedAt:         cloneTime(item.DecidedAt),
			SupersededAt:      cloneTime(item.SupersededAt),
			CreatedAt:         item.CreatedAt.UTC(),
			UpdatedAt:         item.UpdatedAt.UTC(),
		})
	}

	tasks := append([]task.Task(nil), dataset.Tasks...)
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].ID < tasks[j].ID })
	for _, item := range tasks {
		decisionIDs := make([]string, 0, len(item.DecisionNumbers))
		for _, number := range item.DecisionNumbers {
			decisionIDs = append(decisionIDs, number.String())
		}
		criteria := make([]AcceptanceCriterionSnapshot, 0, len(item.AcceptanceCriteria))
		for _, criterion := range item.AcceptanceCriteria {
			criteria = append(criteria, AcceptanceCriterionSnapshot{
				Text:      criterion.Text,
				Satisfied: criterion.Satisfied,
			})
		}
		snapshot.Tasks = append(snapshot.Tasks, TaskSnapshot{
			ID:                      item.Number.String(),
			ParentID:                taskNumberString(item.ParentNumber),
			Title:                   item.Title,
			Description:             item.Description,
			PathScopes:              append([]string(nil), item.PathScopes...),
			AcceptanceCriteria:      criteria,
			DecisionIDs:             decisionIDs,
			ReleaseID:               releaseNumberString(item.ReleaseNumber),
			Status:                  item.Status.String(),
			CompletionRatio:         cloneFloat(item.CompletionRatio),
			PartialReasonDecisionID: decisionNumberString(item.PartialReasonDecisionNumber),
			ClaimedBy:               cloneString(item.ClaimedBy),
			ClaimedByHarness:        cloneString(item.ClaimedByHarness),
			ClaimedByModel:          cloneString(item.ClaimedByModel),
			ClaimedBySession:        cloneString(item.ClaimedBySession),
			ClaimedAt:               cloneTime(item.ClaimedAt),
			LastSummary:             item.LastSummary,
			CreatedAt:               item.CreatedAt.UTC(),
			UpdatedAt:               item.UpdatedAt.UTC(),
		})
	}

	questions := append([]question.Question(nil), dataset.Questions...)
	sort.Slice(questions, func(i, j int) bool { return questions[i].Number < questions[j].Number })
	for _, item := range questions {
		snapshot.Questions = append(snapshot.Questions, QuestionSnapshot{
			ID:                   item.Number.String(),
			TaskID:               taskNumberString(item.TaskNumber),
			ReleaseID:            releaseNumberString(item.ReleaseNumber),
			PathScopes:           append([]string(nil), item.PathScopes...),
			Question:             item.Question,
			Context:              item.Context,
			Priority:             item.Priority.String(),
			Status:               item.Status.String(),
			ResolutionDecisionID: decisionNumberString(item.ResolutionDecisionNumber),
			ResolvedAt:           cloneTime(item.ResolvedAt),
			CreatedAt:            item.CreatedAt.UTC(),
			UpdatedAt:            item.UpdatedAt.UTC(),
		})
	}

	attachments := append([]attachment.Attachment(nil), dataset.Attachments...)
	sort.Slice(attachments, func(i, j int) bool { return attachments[i].ID < attachments[j].ID })
	for _, item := range attachments {
		entry := AttachmentSnapshot{
			ID:        item.ID.String(),
			TaskID:    taskNumberString(item.TaskNumber),
			Filename:  item.Filename,
			MediaType: item.MediaType,
			Size:      item.Size,
			Caption:   item.Caption,
			CreatedAt: item.CreatedAt.UTC(),
		}
		if item.SupersededByID != nil {
			entry.SupersededBy = item.SupersededByID.String()
		}
		snapshot.Attachments = append(snapshot.Attachments, entry)
	}

	return snapshot
}

func countsFor(dataset Dataset) Counts {
	return Counts{
		Releases:    len(dataset.Releases),
		Decisions:   len(dataset.Decisions),
		Tasks:       len(dataset.Tasks),
		Questions:   len(dataset.Questions),
		Attachments: len(dataset.Attachments),
	}
}

func taskNumberString(value *core.TaskNumber) *string {
	if value == nil {
		return nil
	}
	return new(value.String())
}

func decisionNumberString(value *core.DecisionNumber) *string {
	if value == nil {
		return nil
	}
	return new(value.String())
}

func releaseNumberString(value *core.ReleaseNumber) *string {
	if value == nil {
		return nil
	}
	return new(value.String())
}

func cloneString(value *string) *string {
	if value == nil {
		return nil
	}
	return new(*value)
}

func cloneTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	return new(value.UTC())
}

func cloneFloat(value *float64) *float64 {
	if value == nil {
		return nil
	}
	return new(*value)
}
