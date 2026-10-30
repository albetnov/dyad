package sqlite

import (
	"context"

	"gorm.io/gorm"

	"github.com/albetnov/dyad/internal/task"
)

func replaceTaskContext(ctx context.Context, tx *gorm.DB, taskID int64, pathScopes []string, criteria []task.AcceptanceCriterion) error {
	if err := replaceTaskPathScopes(ctx, tx, taskID, pathScopes); err != nil {
		return err
	}
	return replaceTaskAcceptanceCriteria(ctx, tx, taskID, criteria)
}

func replaceTaskPathScopes(ctx context.Context, tx *gorm.DB, taskID int64, pathScopes []string) error {
	if _, err := gorm.G[taskPathScopeRow](tx).
		Where("task_id = ?", taskID).
		Delete(ctx); err != nil {
		return err
	}
	if len(pathScopes) == 0 {
		return nil
	}

	rows := make([]taskPathScopeRow, 0, len(pathScopes))
	for position, scope := range pathScopes {
		rows = append(rows, taskPathScopeRow{
			TaskID:   taskID,
			Position: position,
			Scope:    scope,
		})
	}
	return gorm.G[taskPathScopeRow](tx).CreateInBatches(ctx, &rows, len(rows))
}

func replaceTaskAcceptanceCriteria(ctx context.Context, tx *gorm.DB, taskID int64, criteria []task.AcceptanceCriterion) error {
	if _, err := gorm.G[taskAcceptanceCriterionRow](tx).
		Where("task_id = ?", taskID).
		Delete(ctx); err != nil {
		return err
	}
	if len(criteria) == 0 {
		return nil
	}

	rows := make([]taskAcceptanceCriterionRow, 0, len(criteria))
	for position, criterion := range criteria {
		rows = append(rows, taskAcceptanceCriterionRow{
			TaskID:    taskID,
			Position:  position,
			Text:      criterion.Text,
			Satisfied: criterion.Satisfied,
		})
	}
	return gorm.G[taskAcceptanceCriterionRow](tx).CreateInBatches(ctx, &rows, len(rows))
}

func attachTaskContext(ctx context.Context, db *gorm.DB, tasks []task.Task) error {
	if len(tasks) == 0 {
		return nil
	}

	ids := make([]int64, 0, len(tasks))
	indexes := make(map[int64]int, len(tasks))
	for index := range tasks {
		id := int64(tasks[index].ID)
		ids = append(ids, id)
		indexes[id] = index
	}

	pathScopeRows, err := gorm.G[taskPathScopeRow](db).
		Where("task_id IN ?", ids).
		Order("task_id ASC, position ASC").
		Find(ctx)
	if err != nil {
		return err
	}
	for _, row := range pathScopeRows {
		index := indexes[row.TaskID]
		tasks[index].PathScopes = append(tasks[index].PathScopes, row.Scope)
	}

	criterionRows, err := gorm.G[taskAcceptanceCriterionRow](db).
		Where("task_id IN ?", ids).
		Order("task_id ASC, position ASC").
		Find(ctx)
	if err != nil {
		return err
	}
	for _, row := range criterionRows {
		index := indexes[row.TaskID]
		tasks[index].AcceptanceCriteria = append(tasks[index].AcceptanceCriteria, task.AcceptanceCriterion{
			Text:      row.Text,
			Satisfied: row.Satisfied,
		})
	}
	return nil
}
