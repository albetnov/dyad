package sqlite

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
)

// DecisionRepository is the GORM-backed decision repository.
type DecisionRepository struct {
	db *gorm.DB
}

// NewDecisionRepository constructs a decision repository.
func NewDecisionRepository(db *gorm.DB) *DecisionRepository {
	return &DecisionRepository{db: db}
}

var _ decision.Repository = (*DecisionRepository)(nil)

// Create inserts a decision and its path scopes atomically.
func (r *DecisionRepository) Create(ctx context.Context, d decision.Decision) (decision.Decision, error) {
	var createdID core.DecisionID
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, err := decisionRowFromDecision(d)
		if err != nil {
			return err
		}
		number, err := nextProjectNumber(ctx, tx, "decisions", int64(d.ProjectID))
		if err != nil {
			return err
		}
		row.Number = number
		if err := gorm.G[decisionRow](tx).Create(ctx, &row); err != nil {
			return err
		}
		if err := replaceDecisionPathScopes(ctx, tx, row.ID, d.PathScopes); err != nil {
			return err
		}
		createdID = core.DecisionID(row.ID)
		return nil
	})
	if err != nil {
		return decision.Decision{}, translateError(err)
	}
	return r.Get(ctx, createdID)
}

// Get returns a decision by ID, including its path scopes.
func (r *DecisionRepository) Get(ctx context.Context, id core.DecisionID) (decision.Decision, error) {
	row, err := gorm.G[decisionRow](r.db).
		Where("id = ?", int64(id)).
		First(ctx)
	if err != nil {
		return decision.Decision{}, translateError(err)
	}

	found, err := decisionFromRow(row)
	if err != nil {
		return decision.Decision{}, err
	}
	decisions := []decision.Decision{found}
	if err := attachDecisionPathScopes(ctx, r.db, decisions); err != nil {
		return decision.Decision{}, translateError(err)
	}
	if err := attachDecisionNumbers(ctx, r.db, decisions); err != nil {
		return decision.Decision{}, err
	}
	return decisions[0], nil
}

// GetByNumber returns a project's decision by its project-local number.
func (r *DecisionRepository) GetByNumber(ctx context.Context, projectID core.ProjectID, number core.DecisionNumber) (decision.Decision, error) {
	row, err := gorm.G[decisionRow](r.db).
		Where("project_id = ? AND number = ?", int64(projectID), int64(number)).
		First(ctx)
	if err != nil {
		return decision.Decision{}, translateError(err)
	}

	found, err := decisionFromRow(row)
	if err != nil {
		return decision.Decision{}, err
	}
	decisions := []decision.Decision{found}
	if err := attachDecisionPathScopes(ctx, r.db, decisions); err != nil {
		return decision.Decision{}, translateError(err)
	}
	if err := attachDecisionNumbers(ctx, r.db, decisions); err != nil {
		return decision.Decision{}, err
	}
	return decisions[0], nil
}

// List returns decisions for a project, optionally filtered by status.
func (r *DecisionRepository) List(ctx context.Context, projectID core.ProjectID, status *decision.Status) ([]decision.Decision, error) {
	query := gorm.G[decisionRow](r.db).
		Where("project_id = ?", int64(projectID))
	if status != nil {
		query = query.Where("status = ?", string(*status))
	}

	rows, err := query.Order("id ASC").Find(ctx)
	if err != nil {
		return nil, translateError(err)
	}

	decisions := make([]decision.Decision, 0, len(rows))
	for _, row := range rows {
		converted, err := decisionFromRow(row)
		if err != nil {
			return nil, err
		}
		decisions = append(decisions, converted)
	}
	if err := attachDecisionPathScopes(ctx, r.db, decisions); err != nil {
		return nil, translateError(err)
	}
	if err := attachDecisionNumbers(ctx, r.db, decisions); err != nil {
		return nil, err
	}
	return decisions, nil
}

// UpdateStatus atomically applies an expected-status transition.
func (r *DecisionRepository) UpdateStatus(ctx context.Context, id core.DecisionID, from decision.Status, to decision.Status, at time.Time) (decision.Decision, error) {
	result := r.db.WithContext(ctx).
		Model(&decisionRow{}).
		Where("id = ? AND status = ?", int64(id), string(from)).
		UpdateColumns(map[string]any{
			"status":     string(to),
			"decided_at": at,
			"updated_at": at,
		})
	if result.Error != nil {
		return decision.Decision{}, translateError(result.Error)
	}
	if result.RowsAffected == 0 {
		if _, err := r.Get(ctx, id); err != nil {
			return decision.Decision{}, err
		}
		return decision.Decision{}, fmt.Errorf("%w: decision %s status changed", core.ErrConflict, id)
	}
	return r.Get(ctx, id)
}

// Supersede atomically links an accepted decision to an accepted replacement.
func (r *DecisionRepository) Supersede(ctx context.Context, oldID core.DecisionID, newID core.DecisionID, at time.Time) (decision.Decision, error) {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		oldResult := tx.Model(&decisionRow{}).
			Where("id = ? AND status = ? AND superseded_by_id IS NULL", int64(oldID), string(decision.StatusAccepted)).
			UpdateColumns(map[string]any{
				"status":           string(decision.StatusSuperseded),
				"superseded_by_id": int64(newID),
				"superseded_at":    at,
				"updated_at":       at,
			})
		if oldResult.Error != nil {
			return oldResult.Error
		}
		if oldResult.RowsAffected == 0 {
			return fmt.Errorf("%w: decision %s cannot be superseded", core.ErrConflict, oldID)
		}

		newResult := tx.Model(&decisionRow{}).
			Where("id = ? AND status = ? AND supersedes_id IS NULL", int64(newID), string(decision.StatusAccepted)).
			UpdateColumns(map[string]any{
				"supersedes_id": int64(oldID),
				"updated_at":    at,
			})
		if newResult.Error != nil {
			return newResult.Error
		}
		if newResult.RowsAffected == 0 {
			return fmt.Errorf("%w: decision %s cannot be the replacement", core.ErrConflict, newID)
		}
		return nil
	})
	if err != nil {
		return decision.Decision{}, translateError(err)
	}
	return r.Get(ctx, oldID)
}

func decisionRowFromDecision(d decision.Decision) (decisionRow, error) {
	optionsJSON, err := json.Marshal(d.OptionsConsidered)
	if err != nil {
		return decisionRow{}, fmt.Errorf("encode decision options: %w", err)
	}

	row := decisionRow{
		ID:           int64(d.ID),
		ProjectID:    int64(d.ProjectID),
		Number:       int64(d.Number),
		Title:        d.Title,
		Context:      d.Context,
		OptionsJSON:  string(optionsJSON),
		Decision:     d.Decision,
		Consequences: d.Consequences,
		Status:       string(d.Status),
		DecidedAt:    cloneTime(d.DecidedAt),
		SupersededAt: cloneTime(d.SupersededAt),
		CreatedAt:    d.CreatedAt,
		UpdatedAt:    d.UpdatedAt,
	}
	if d.SupersedesID != nil {
		id := int64(*d.SupersedesID)
		row.SupersedesID = &id
	}
	if d.SupersededByID != nil {
		id := int64(*d.SupersededByID)
		row.SupersededByID = &id
	}
	return row, nil
}

func decisionFromRow(row decisionRow) (decision.Decision, error) {
	var options []string
	if row.OptionsJSON != "" {
		if err := json.Unmarshal([]byte(row.OptionsJSON), &options); err != nil {
			return decision.Decision{}, fmt.Errorf("decode decision options: %w", err)
		}
	}

	d := decision.Decision{
		ID:                core.DecisionID(row.ID),
		ProjectID:         core.ProjectID(row.ProjectID),
		Number:            core.DecisionNumber(row.Number),
		Title:             row.Title,
		Context:           row.Context,
		OptionsConsidered: options,
		Decision:          row.Decision,
		Consequences:      row.Consequences,
		Status:            decision.Status(row.Status),
		DecidedAt:         cloneTime(row.DecidedAt),
		SupersededAt:      cloneTime(row.SupersededAt),
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
	}
	if row.SupersedesID != nil {
		id := core.DecisionID(*row.SupersedesID)
		d.SupersedesID = &id
	}
	if row.SupersededByID != nil {
		id := core.DecisionID(*row.SupersededByID)
		d.SupersededByID = &id
	}
	return d, nil
}

func replaceDecisionPathScopes(ctx context.Context, tx *gorm.DB, decisionID int64, pathScopes []string) error {
	if _, err := gorm.G[decisionPathScopeRow](tx).
		Where("decision_id = ?", decisionID).
		Delete(ctx); err != nil {
		return err
	}
	if len(pathScopes) == 0 {
		return nil
	}

	rows := make([]decisionPathScopeRow, 0, len(pathScopes))
	for position, scope := range pathScopes {
		rows = append(rows, decisionPathScopeRow{
			DecisionID: decisionID,
			Position:   position,
			Scope:      scope,
		})
	}
	return gorm.G[decisionPathScopeRow](tx).CreateInBatches(ctx, &rows, len(rows))
}

func attachDecisionPathScopes(ctx context.Context, db *gorm.DB, decisions []decision.Decision) error {
	if len(decisions) == 0 {
		return nil
	}

	ids := make([]int64, 0, len(decisions))
	indexes := make(map[int64]int, len(decisions))
	for index := range decisions {
		id := int64(decisions[index].ID)
		ids = append(ids, id)
		indexes[id] = index
	}

	rows, err := gorm.G[decisionPathScopeRow](db).
		Where("decision_id IN ?", ids).
		Order("decision_id ASC, position ASC").
		Find(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		index := indexes[row.DecisionID]
		decisions[index].PathScopes = append(decisions[index].PathScopes, row.Scope)
	}
	return nil
}
