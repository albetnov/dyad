package sqlite

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/task"
)

// numberMap resolves the project-local number of every id in ids. The internal
// key stays the join key; the number is display data only.
func numberMap(ctx context.Context, db *gorm.DB, table string, ids []int64) (map[int64]int64, error) {
	numbers := make(map[int64]int64, len(ids))
	if len(ids) == 0 {
		return numbers, nil
	}

	var rows []struct {
		ID     int64
		Number int64
	}
	statement := fmt.Sprintf("SELECT id, number FROM %s WHERE id IN ?", table)
	if err := db.WithContext(ctx).Raw(statement, ids).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("resolve %s numbers: %w", table, err)
	}
	for _, row := range rows {
		numbers[row.ID] = row.Number
	}
	return numbers, nil
}

// attachTaskNumbers fills the project-local numbers of references a task view
// displays.
func attachTaskNumbers(ctx context.Context, db *gorm.DB, tasks []task.Task) error {
	if len(tasks) == 0 {
		return nil
	}

	var parents, releases, decisions []int64
	for _, item := range tasks {
		if item.ParentID != nil {
			parents = append(parents, int64(*item.ParentID))
		}
		if item.ReleaseID != nil {
			releases = append(releases, int64(*item.ReleaseID))
		}
		if item.PartialReasonDecisionID != nil {
			decisions = append(decisions, int64(*item.PartialReasonDecisionID))
		}
	}

	parentNumbers, err := numberMap(ctx, db, "tasks", parents)
	if err != nil {
		return err
	}
	releaseNumbers, err := numberMap(ctx, db, "releases", releases)
	if err != nil {
		return err
	}
	decisionNumbers, err := numberMap(ctx, db, "decisions", decisions)
	if err != nil {
		return err
	}

	for index := range tasks {
		if tasks[index].ParentID != nil {
			if number, ok := parentNumbers[int64(*tasks[index].ParentID)]; ok {
				value := core.TaskNumber(number)
				tasks[index].ParentNumber = &value
			}
		}
		if tasks[index].ReleaseID != nil {
			if number, ok := releaseNumbers[int64(*tasks[index].ReleaseID)]; ok {
				value := core.ReleaseNumber(number)
				tasks[index].ReleaseNumber = &value
			}
		}
		if tasks[index].PartialReasonDecisionID != nil {
			if number, ok := decisionNumbers[int64(*tasks[index].PartialReasonDecisionID)]; ok {
				value := core.DecisionNumber(number)
				tasks[index].PartialReasonDecisionNumber = &value
			}
		}
	}
	return nil
}

// attachDecisionNumbers fills the numbers of superseded and superseding ADRs.
func attachDecisionNumbers(ctx context.Context, db *gorm.DB, decisions []decision.Decision) error {
	if len(decisions) == 0 {
		return nil
	}

	var ids []int64
	for _, item := range decisions {
		if item.SupersedesID != nil {
			ids = append(ids, int64(*item.SupersedesID))
		}
		if item.SupersededByID != nil {
			ids = append(ids, int64(*item.SupersededByID))
		}
	}
	numbers, err := numberMap(ctx, db, "decisions", ids)
	if err != nil {
		return err
	}

	for index := range decisions {
		if decisions[index].SupersedesID != nil {
			if number, ok := numbers[int64(*decisions[index].SupersedesID)]; ok {
				value := core.DecisionNumber(number)
				decisions[index].SupersedesNumber = &value
			}
		}
		if decisions[index].SupersededByID != nil {
			if number, ok := numbers[int64(*decisions[index].SupersededByID)]; ok {
				value := core.DecisionNumber(number)
				decisions[index].SupersededByNumber = &value
			}
		}
	}
	return nil
}

// attachQuestionNumbers fills the numbers of a question's task, release, and
// resolution anchors.
func attachQuestionNumbers(ctx context.Context, db *gorm.DB, questions []question.Question) error {
	if len(questions) == 0 {
		return nil
	}

	var tasks, releases, decisions []int64
	for _, item := range questions {
		if item.TaskID != nil {
			tasks = append(tasks, int64(*item.TaskID))
		}
		if item.ReleaseID != nil {
			releases = append(releases, int64(*item.ReleaseID))
		}
		if item.ResolutionDecisionID != nil {
			decisions = append(decisions, int64(*item.ResolutionDecisionID))
		}
	}
	taskNumbers, err := numberMap(ctx, db, "tasks", tasks)
	if err != nil {
		return err
	}
	releaseNumbers, err := numberMap(ctx, db, "releases", releases)
	if err != nil {
		return err
	}
	decisionNumbers, err := numberMap(ctx, db, "decisions", decisions)
	if err != nil {
		return err
	}

	for index := range questions {
		if questions[index].TaskID != nil {
			if number, ok := taskNumbers[int64(*questions[index].TaskID)]; ok {
				value := core.TaskNumber(number)
				questions[index].TaskNumber = &value
			}
		}
		if questions[index].ReleaseID != nil {
			if number, ok := releaseNumbers[int64(*questions[index].ReleaseID)]; ok {
				value := core.ReleaseNumber(number)
				questions[index].ReleaseNumber = &value
			}
		}
		if questions[index].ResolutionDecisionID != nil {
			if number, ok := decisionNumbers[int64(*questions[index].ResolutionDecisionID)]; ok {
				value := core.DecisionNumber(number)
				questions[index].ResolutionDecisionNumber = &value
			}
		}
	}
	return nil
}

// attachAttachmentTaskNumbers fills the owning task's number on each file.
func attachAttachmentTaskNumbers(ctx context.Context, db *gorm.DB, attachments []attachment.Attachment) error {
	if len(attachments) == 0 {
		return nil
	}

	var ids []int64
	for _, item := range attachments {
		if item.TaskID != nil {
			ids = append(ids, int64(*item.TaskID))
		}
	}
	numbers, err := numberMap(ctx, db, "tasks", ids)
	if err != nil {
		return err
	}

	for index := range attachments {
		if attachments[index].TaskID != nil {
			if number, ok := numbers[int64(*attachments[index].TaskID)]; ok {
				value := core.TaskNumber(number)
				attachments[index].TaskNumber = &value
			}
		}
	}
	return nil
}
