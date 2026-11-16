package sqlite

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/export"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/task"
)

// ExportRepository is the GORM-backed snapshot repository.
type ExportRepository struct {
	db *gorm.DB
}

// NewExportRepository constructs a snapshot repository.
func NewExportRepository(db *gorm.DB) *ExportRepository {
	return &ExportRepository{db: db}
}

var _ export.Repository = (*ExportRepository)(nil)

// Load returns one project and its full graph ordered by record ID.
func (r *ExportRepository) Load(ctx context.Context, projectID core.ProjectID) (export.Dataset, error) {
	projectRecord, err := gorm.G[projectRow](r.db).
		Where("id = ?", int64(projectID)).
		First(ctx)
	if err != nil {
		return export.Dataset{}, translateError(err)
	}

	dataset := export.Dataset{
		Project: projectFromRow(projectRecord),
	}

	releaseRows, err := gorm.G[releaseRow](r.db).
		Where("project_id = ?", int64(projectID)).
		Order("id ASC").
		Find(ctx)
	if err != nil {
		return export.Dataset{}, translateError(err)
	}
	for _, row := range releaseRows {
		dataset.Releases = append(dataset.Releases, releaseFromRow(row))
	}

	decisionRows, err := gorm.G[decisionRow](r.db).
		Where("project_id = ?", int64(projectID)).
		Order("id ASC").
		Find(ctx)
	if err != nil {
		return export.Dataset{}, translateError(err)
	}
	decisions := make([]decision.Decision, 0, len(decisionRows))
	for _, row := range decisionRows {
		converted, err := decisionFromRow(row)
		if err != nil {
			return export.Dataset{}, err
		}
		decisions = append(decisions, converted)
	}
	if err := attachDecisionPathScopes(ctx, r.db, decisions); err != nil {
		return export.Dataset{}, translateError(err)
	}
	if err := attachDecisionNumbers(ctx, r.db, decisions); err != nil {
		return export.Dataset{}, err
	}
	dataset.Decisions = decisions

	taskRows, err := gorm.G[taskRow](r.db).
		Where("project_id = ?", int64(projectID)).
		Order("id ASC").
		Find(ctx)
	if err != nil {
		return export.Dataset{}, translateError(err)
	}
	tasks := make([]task.Task, 0, len(taskRows))
	for _, row := range taskRows {
		tasks = append(tasks, taskFromRow(row))
	}
	if err := attachTaskContext(ctx, r.db, tasks); err != nil {
		return export.Dataset{}, translateError(err)
	}
	if err := attachTaskNumbers(ctx, r.db, tasks); err != nil {
		return export.Dataset{}, err
	}
	dataset.Tasks = tasks

	questionRows, err := gorm.G[questionRow](r.db).
		Where("project_id = ?", int64(projectID)).
		Order("id ASC").
		Find(ctx)
	if err != nil {
		return export.Dataset{}, translateError(err)
	}
	questions := make([]question.Question, 0, len(questionRows))
	for _, row := range questionRows {
		questions = append(questions, questionFromRow(row))
	}
	if err := attachQuestionPathScopes(ctx, r.db, questions); err != nil {
		return export.Dataset{}, translateError(err)
	}
	if err := attachQuestionNumbers(ctx, r.db, questions); err != nil {
		return export.Dataset{}, err
	}
	dataset.Questions = questions

	attachmentRows, err := gorm.G[attachmentRow](r.db).
		Where("project_id = ?", int64(projectID)).
		Order("id ASC").
		Find(ctx)
	if err != nil {
		return export.Dataset{}, translateError(err)
	}
	for _, row := range attachmentRows {
		dataset.Attachments = append(dataset.Attachments, attachmentFromRow(row))
	}
	if err := attachAttachmentTaskNumbers(ctx, r.db, dataset.Attachments); err != nil {
		return export.Dataset{}, err
	}

	return dataset, nil
}

// Inventory reports record owners, the target project's numbers, and the
// highest ID in every family.
func (r *ExportRepository) Inventory(ctx context.Context, target core.ProjectID) (export.Inventory, error) {
	inventory := export.Inventory{
		ReleaseOwners:    make(map[core.ReleaseID]core.ProjectID),
		DecisionOwners:   make(map[core.DecisionID]core.ProjectID),
		TaskOwners:       make(map[core.TaskID]core.ProjectID),
		QuestionOwners:   make(map[core.QuestionID]core.ProjectID),
		AttachmentOwners: make(map[core.AttachmentID]core.ProjectID),
		ReleaseNumbers:   make(map[core.ReleaseNumber]core.ReleaseID),
		DecisionNumbers:  make(map[core.DecisionNumber]core.DecisionID),
		TaskNumbers:      make(map[core.TaskNumber]core.TaskID),
		QuestionNumbers:  make(map[core.QuestionNumber]core.QuestionID),
	}

	releaseRows, err := gorm.G[releaseRow](r.db).Select("id", "project_id", "number").Find(ctx)
	if err != nil {
		return export.Inventory{}, translateError(err)
	}
	for _, row := range releaseRows {
		inventory.ReleaseOwners[core.ReleaseID(row.ID)] = core.ProjectID(row.ProjectID)
		if core.ProjectID(row.ProjectID) == target {
			inventory.ReleaseNumbers[core.ReleaseNumber(row.Number)] = core.ReleaseID(row.ID)
		}
		if core.ReleaseID(row.ID) > inventory.MaxReleaseID {
			inventory.MaxReleaseID = core.ReleaseID(row.ID)
		}
	}

	decisionRows, err := gorm.G[decisionRow](r.db).Select("id", "project_id", "number").Find(ctx)
	if err != nil {
		return export.Inventory{}, translateError(err)
	}
	for _, row := range decisionRows {
		inventory.DecisionOwners[core.DecisionID(row.ID)] = core.ProjectID(row.ProjectID)
		if core.ProjectID(row.ProjectID) == target {
			inventory.DecisionNumbers[core.DecisionNumber(row.Number)] = core.DecisionID(row.ID)
		}
		if core.DecisionID(row.ID) > inventory.MaxDecisionID {
			inventory.MaxDecisionID = core.DecisionID(row.ID)
		}
	}

	taskRows, err := gorm.G[taskRow](r.db).Select("id", "project_id", "number").Find(ctx)
	if err != nil {
		return export.Inventory{}, translateError(err)
	}
	for _, row := range taskRows {
		inventory.TaskOwners[core.TaskID(row.ID)] = core.ProjectID(row.ProjectID)
		if core.ProjectID(row.ProjectID) == target {
			inventory.TaskNumbers[core.TaskNumber(row.Number)] = core.TaskID(row.ID)
		}
		if core.TaskID(row.ID) > inventory.MaxTaskID {
			inventory.MaxTaskID = core.TaskID(row.ID)
		}
	}

	questionRows, err := gorm.G[questionRow](r.db).Select("id", "project_id", "number").Find(ctx)
	if err != nil {
		return export.Inventory{}, translateError(err)
	}
	for _, row := range questionRows {
		inventory.QuestionOwners[core.QuestionID(row.ID)] = core.ProjectID(row.ProjectID)
		if core.ProjectID(row.ProjectID) == target {
			inventory.QuestionNumbers[core.QuestionNumber(row.Number)] = core.QuestionID(row.ID)
		}
		if core.QuestionID(row.ID) > inventory.MaxQuestionID {
			inventory.MaxQuestionID = core.QuestionID(row.ID)
		}
	}

	attachmentRows, err := gorm.G[attachmentRow](r.db).Select("id", "project_id").Find(ctx)
	if err != nil {
		return export.Inventory{}, translateError(err)
	}
	for _, row := range attachmentRows {
		inventory.AttachmentOwners[core.AttachmentID(row.ID)] = core.ProjectID(row.ProjectID)
		if core.AttachmentID(row.ID) > inventory.MaxAttachmentID {
			inventory.MaxAttachmentID = core.AttachmentID(row.ID)
		}
	}

	return inventory, nil
}

// Apply writes an import plan in one transaction.
func (r *ExportRepository) Apply(ctx context.Context, plan export.Plan) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if plan.ProjectDescription != nil {
			if _, err := gorm.G[projectRow](tx).
				Where("id = ?", int64(plan.ProjectID)).
				Update(ctx, "description", *plan.ProjectDescription); err != nil {
				return err
			}
		}
		if plan.Replace {
			if err := deleteProjectGraph(ctx, tx, plan.ProjectID); err != nil {
				return err
			}
		}

		for _, record := range plan.Releases {
			if record.Action == export.ActionSkip {
				continue
			}
			if err := upsertRelease(ctx, tx, record); err != nil {
				return err
			}
		}
		for _, record := range plan.Decisions {
			if record.Action == export.ActionSkip {
				continue
			}
			if err := upsertDecision(ctx, tx, record); err != nil {
				return err
			}
		}
		for _, record := range plan.Tasks {
			if record.Action == export.ActionSkip {
				continue
			}
			if err := upsertTask(ctx, tx, record); err != nil {
				return err
			}
		}
		for _, record := range plan.Questions {
			if record.Action == export.ActionSkip {
				continue
			}
			if err := upsertQuestion(ctx, tx, record); err != nil {
				return err
			}
		}
		for _, record := range plan.Attachments {
			if record.Action == export.ActionSkip {
				continue
			}
			if err := upsertAttachment(ctx, tx, record); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return translateError(err)
	}
	return nil
}

func upsertRelease(ctx context.Context, tx *gorm.DB, record export.Record[release.Release]) error {
	row := releaseRowFromRelease(record.Value)
	if record.Action == export.ActionUpdate {
		if _, err := gorm.G[releaseRow](tx).Where("id = ?", row.ID).Delete(ctx); err != nil {
			return err
		}
	}
	if err := gorm.G[releaseRow](tx).Create(ctx, &row); err != nil {
		return fmt.Errorf("insert release %s: %w", record.Value.ID, err)
	}
	return nil
}

func upsertDecision(ctx context.Context, tx *gorm.DB, record export.Record[decision.Decision]) error {
	row, err := decisionRowFromDecision(record.Value)
	if err != nil {
		return err
	}
	if record.Action == export.ActionUpdate {
		if _, err := gorm.G[decisionPathScopeRow](tx).
			Where("decision_id = ?", row.ID).
			Delete(ctx); err != nil {
			return err
		}
		if _, err := gorm.G[decisionRow](tx).Where("id = ?", row.ID).Delete(ctx); err != nil {
			return err
		}
	}
	if err := gorm.G[decisionRow](tx).Create(ctx, &row); err != nil {
		return fmt.Errorf("insert decision %s: %w", record.Value.ID, err)
	}
	if err := replaceDecisionPathScopes(ctx, tx, row.ID, record.Value.PathScopes); err != nil {
		return err
	}
	return nil
}

func upsertTask(ctx context.Context, tx *gorm.DB, record export.Record[task.Task]) error {
	row := taskRowFromTask(record.Value)
	if record.Action == export.ActionUpdate {
		if err := tx.Exec("DELETE FROM task_decision_refs WHERE task_id = ?", row.ID).Error; err != nil {
			return err
		}
		if _, err := gorm.G[taskPathScopeRow](tx).
			Where("task_id = ?", row.ID).
			Delete(ctx); err != nil {
			return err
		}
		if _, err := gorm.G[taskAcceptanceCriterionRow](tx).
			Where("task_id = ?", row.ID).
			Delete(ctx); err != nil {
			return err
		}
		if _, err := gorm.G[taskRow](tx).Where("id = ?", row.ID).Delete(ctx); err != nil {
			return err
		}
	}
	if err := gorm.G[taskRow](tx).Create(ctx, &row); err != nil {
		return fmt.Errorf("insert task %s: %w", record.Value.ID, err)
	}
	if err := replaceTaskContext(ctx, tx, row.ID, record.Value.PathScopes, record.Value.AcceptanceCriteria); err != nil {
		return err
	}
	if err := replaceTaskDecisionRefs(ctx, tx, row.ProjectID, row.ID, record.Value.DecisionIDs); err != nil {
		return err
	}
	return nil
}

func upsertQuestion(ctx context.Context, tx *gorm.DB, record export.Record[question.Question]) error {
	row := questionRowFromQuestion(record.Value)
	if record.Action == export.ActionUpdate {
		if _, err := gorm.G[questionPathScopeRow](tx).
			Where("question_id = ?", row.ID).
			Delete(ctx); err != nil {
			return err
		}
		if _, err := gorm.G[questionRow](tx).Where("id = ?", row.ID).Delete(ctx); err != nil {
			return err
		}
	}
	if err := gorm.G[questionRow](tx).Create(ctx, &row); err != nil {
		return fmt.Errorf("insert question %s: %w", record.Value.ID, err)
	}
	if err := replaceQuestionPathScopes(ctx, tx, row.ID, record.Value.PathScopes); err != nil {
		return err
	}
	return nil
}

func upsertAttachment(ctx context.Context, tx *gorm.DB, record export.AttachmentRecord) error {
	row := attachmentRowFromAttachment(record.Value, record.IndexedText)
	// Imported payloads are materialized, so the row is always a full copy.
	row.StorageKind = string(attachment.StorageFull)
	row.DeltaBaseID = nil
	if record.Action == export.ActionUpdate {
		if _, err := gorm.G[attachmentRow](tx).Where("id = ?", row.ID).Delete(ctx); err != nil {
			return err
		}
	}
	if err := gorm.G[attachmentRow](tx).Create(ctx, &row); err != nil {
		return fmt.Errorf("insert attachment %s: %w", record.Value.ID, err)
	}
	return nil
}

func deleteProjectGraph(ctx context.Context, tx *gorm.DB, projectID core.ProjectID) error {
	taskRows, err := gorm.G[taskRow](tx).Select("id").Where("project_id = ?", int64(projectID)).Find(ctx)
	if err != nil {
		return translateError(err)
	}
	taskIDs := make([]int64, 0, len(taskRows))
	for _, row := range taskRows {
		taskIDs = append(taskIDs, row.ID)
	}

	decisionRows, err := gorm.G[decisionRow](tx).Select("id").Where("project_id = ?", int64(projectID)).Find(ctx)
	if err != nil {
		return translateError(err)
	}
	decisionIDs := make([]int64, 0, len(decisionRows))
	for _, row := range decisionRows {
		decisionIDs = append(decisionIDs, row.ID)
	}

	questionRows, err := gorm.G[questionRow](tx).Select("id").Where("project_id = ?", int64(projectID)).Find(ctx)
	if err != nil {
		return translateError(err)
	}
	questionIDs := make([]int64, 0, len(questionRows))
	for _, row := range questionRows {
		questionIDs = append(questionIDs, row.ID)
	}

	if len(taskIDs) > 0 {
		if err := tx.Exec("DELETE FROM task_decision_refs WHERE task_id IN ?", taskIDs).Error; err != nil {
			return err
		}
		if _, err := gorm.G[taskPathScopeRow](tx).Where("task_id IN ?", taskIDs).Delete(ctx); err != nil {
			return err
		}
		if _, err := gorm.G[taskAcceptanceCriterionRow](tx).Where("task_id IN ?", taskIDs).Delete(ctx); err != nil {
			return err
		}
	}
	if len(decisionIDs) > 0 {
		if _, err := gorm.G[decisionPathScopeRow](tx).Where("decision_id IN ?", decisionIDs).Delete(ctx); err != nil {
			return err
		}
	}
	if len(questionIDs) > 0 {
		if _, err := gorm.G[questionPathScopeRow](tx).Where("question_id IN ?", questionIDs).Delete(ctx); err != nil {
			return err
		}
	}

	if _, err := gorm.G[attachmentRow](tx).Where("project_id = ?", int64(projectID)).Delete(ctx); err != nil {
		return err
	}
	if _, err := gorm.G[questionRow](tx).Where("project_id = ?", int64(projectID)).Delete(ctx); err != nil {
		return err
	}
	if _, err := gorm.G[taskRow](tx).Where("project_id = ?", int64(projectID)).Delete(ctx); err != nil {
		return err
	}
	if _, err := gorm.G[decisionRow](tx).Where("project_id = ?", int64(projectID)).Delete(ctx); err != nil {
		return err
	}
	if _, err := gorm.G[releaseRow](tx).Where("project_id = ?", int64(projectID)).Delete(ctx); err != nil {
		return err
	}
	return nil
}
