package sqlite

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/question"
)

// QuestionRepository is the GORM-backed question repository.
type QuestionRepository struct {
	db *gorm.DB
}

// NewQuestionRepository constructs a question repository.
func NewQuestionRepository(db *gorm.DB) *QuestionRepository {
	return &QuestionRepository{db: db}
}

var _ question.Repository = (*QuestionRepository)(nil)

// Create inserts a question and its path scopes atomically.
func (r *QuestionRepository) Create(ctx context.Context, q question.Question) (question.Question, error) {
	var createdID core.QuestionID
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row := questionRowFromQuestion(q)
		number, err := nextProjectNumber(ctx, tx, "questions", int64(q.ProjectID))
		if err != nil {
			return err
		}
		row.Number = number
		if err := gorm.G[questionRow](tx).Create(ctx, &row); err != nil {
			return err
		}
		if err := replaceQuestionPathScopes(ctx, tx, row.ID, q.PathScopes); err != nil {
			return err
		}
		createdID = core.QuestionID(row.ID)
		return nil
	})
	if err != nil {
		return question.Question{}, translateError(err)
	}
	return r.Get(ctx, createdID)
}

// Get returns a question by ID, including its path scopes.
func (r *QuestionRepository) Get(ctx context.Context, id core.QuestionID) (question.Question, error) {
	row, err := gorm.G[questionRow](r.db).
		Where("id = ?", int64(id)).
		First(ctx)
	if err != nil {
		return question.Question{}, translateError(err)
	}

	questions := []question.Question{questionFromRow(row)}
	if err := attachQuestionPathScopes(ctx, r.db, questions); err != nil {
		return question.Question{}, translateError(err)
	}
	if err := attachQuestionNumbers(ctx, r.db, questions); err != nil {
		return question.Question{}, err
	}
	return questions[0], nil
}

// GetByNumber returns a project's question by its project-local number.
func (r *QuestionRepository) GetByNumber(ctx context.Context, projectID core.ProjectID, number core.QuestionNumber) (question.Question, error) {
	row, err := gorm.G[questionRow](r.db).
		Where("project_id = ? AND number = ?", int64(projectID), int64(number)).
		First(ctx)
	if err != nil {
		return question.Question{}, translateError(err)
	}

	questions := []question.Question{questionFromRow(row)}
	if err := attachQuestionPathScopes(ctx, r.db, questions); err != nil {
		return question.Question{}, translateError(err)
	}
	if err := attachQuestionNumbers(ctx, r.db, questions); err != nil {
		return question.Question{}, err
	}
	return questions[0], nil
}

// List returns questions for a project, optionally filtered by status.
func (r *QuestionRepository) List(ctx context.Context, projectID core.ProjectID, status *question.Status) ([]question.Question, error) {
	query := gorm.G[questionRow](r.db).
		Where("project_id = ?", int64(projectID))
	if status != nil {
		query = query.Where("status = ?", string(*status))
	}

	rows, err := query.Order("id ASC").Find(ctx)
	if err != nil {
		return nil, translateError(err)
	}

	questions := make([]question.Question, 0, len(rows))
	for _, row := range rows {
		questions = append(questions, questionFromRow(row))
	}
	if err := attachQuestionPathScopes(ctx, r.db, questions); err != nil {
		return nil, translateError(err)
	}
	if err := attachQuestionNumbers(ctx, r.db, questions); err != nil {
		return nil, err
	}
	return questions, nil
}

// Resolve atomically marks an open question resolved and links its ADR.
func (r *QuestionRepository) Resolve(ctx context.Context, id core.QuestionID, decisionID core.DecisionID, at time.Time) (question.Question, error) {
	result := r.db.WithContext(ctx).
		Model(&questionRow{}).
		Where("id = ? AND status = ?", int64(id), string(question.StatusOpen)).
		UpdateColumns(map[string]any{
			"status":                 string(question.StatusResolved),
			"resolution_decision_id": int64(decisionID),
			"resolved_at":            at,
			"updated_at":             at,
		})
	if result.Error != nil {
		return question.Question{}, translateError(result.Error)
	}
	if result.RowsAffected == 0 {
		if _, err := r.Get(ctx, id); err != nil {
			return question.Question{}, err
		}
		return question.Question{}, fmt.Errorf("%w: question %s status changed", core.ErrConflict, id)
	}
	return r.Get(ctx, id)
}

// CriticalOpenForRelease returns open critical questions tagged to the release
// or anchored to tasks assigned to it.
func (r *QuestionRepository) CriticalOpenForRelease(ctx context.Context, projectID core.ProjectID, releaseID core.ReleaseID) ([]question.Question, error) {
	rows, err := gorm.G[questionRow](r.db).
		Where(
			"project_id = ? AND status = ? AND priority = ? AND (release_id = ? OR task_id IN (SELECT id FROM tasks WHERE release_id = ?))",
			int64(projectID),
			string(question.StatusOpen),
			string(question.PriorityCritical),
			int64(releaseID),
			int64(releaseID),
		).
		Order("id ASC").
		Find(ctx)
	if err != nil {
		return nil, translateError(err)
	}

	questions := make([]question.Question, 0, len(rows))
	for _, row := range rows {
		questions = append(questions, questionFromRow(row))
	}
	if err := attachQuestionPathScopes(ctx, r.db, questions); err != nil {
		return nil, translateError(err)
	}
	if err := attachQuestionNumbers(ctx, r.db, questions); err != nil {
		return nil, err
	}
	return questions, nil
}

func questionRowFromQuestion(q question.Question) questionRow {
	row := questionRow{
		ID:                   int64(q.ID),
		ProjectID:            int64(q.ProjectID),
		Number:               int64(q.Number),
		Question:             q.Question,
		Context:              q.Context,
		Priority:             string(q.Priority),
		Status:               string(q.Status),
		ReleaseID:            cloneReleaseIDValue(q.ReleaseID),
		ResolutionDecisionID: nil,
		ResolvedAt:           cloneTime(q.ResolvedAt),
		CreatedAt:            q.CreatedAt,
		UpdatedAt:            q.UpdatedAt,
	}
	if q.TaskID != nil {
		id := int64(*q.TaskID)
		row.TaskID = &id
	}
	if q.ResolutionDecisionID != nil {
		id := int64(*q.ResolutionDecisionID)
		row.ResolutionDecisionID = &id
	}
	return row
}

func questionFromRow(row questionRow) question.Question {
	q := question.Question{
		ID:         core.QuestionID(row.ID),
		ProjectID:  core.ProjectID(row.ProjectID),
		Number:     core.QuestionNumber(row.Number),
		Question:   row.Question,
		Context:    row.Context,
		Priority:   question.Priority(row.Priority),
		Status:     question.Status(row.Status),
		ReleaseID:  releaseIDValue(row.ReleaseID),
		ResolvedAt: cloneTime(row.ResolvedAt),
		CreatedAt:  row.CreatedAt,
		UpdatedAt:  row.UpdatedAt,
	}
	if row.TaskID != nil {
		id := core.TaskID(*row.TaskID)
		q.TaskID = &id
	}
	if row.ResolutionDecisionID != nil {
		id := core.DecisionID(*row.ResolutionDecisionID)
		q.ResolutionDecisionID = &id
	}
	return q
}

func replaceQuestionPathScopes(ctx context.Context, tx *gorm.DB, questionID int64, pathScopes []string) error {
	if _, err := gorm.G[questionPathScopeRow](tx).
		Where("question_id = ?", questionID).
		Delete(ctx); err != nil {
		return err
	}
	if len(pathScopes) == 0 {
		return nil
	}

	rows := make([]questionPathScopeRow, 0, len(pathScopes))
	for position, scope := range pathScopes {
		rows = append(rows, questionPathScopeRow{
			QuestionID: questionID,
			Position:   position,
			Scope:      scope,
		})
	}
	return gorm.G[questionPathScopeRow](tx).CreateInBatches(ctx, &rows, len(rows))
}

func attachQuestionPathScopes(ctx context.Context, db *gorm.DB, questions []question.Question) error {
	if len(questions) == 0 {
		return nil
	}

	ids := make([]int64, 0, len(questions))
	indexes := make(map[int64]int, len(questions))
	for index := range questions {
		id := int64(questions[index].ID)
		ids = append(ids, id)
		indexes[id] = index
	}

	rows, err := gorm.G[questionPathScopeRow](db).
		Where("question_id IN ?", ids).
		Order("question_id ASC, position ASC").
		Find(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		index := indexes[row.QuestionID]
		questions[index].PathScopes = append(questions[index].PathScopes, row.Scope)
	}
	return nil
}
