package sqlite

import (
	"context"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/release"
	"gorm.io/gorm"
)

// WithinResolution binds the question and decision writes to one transaction.
func (r *QuestionRepository) WithinResolution(ctx context.Context, clock core.Clock, fn func(question.Repository, question.DecisionPromoter) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(NewQuestionRepository(tx), decision.NewService(NewDecisionRepository(tx), clock))
	})
}

// WithinCut binds blocker reads and the release update to one transaction.
func (r *ReleaseRepository) WithinCut(ctx context.Context, fn func(release.Repository, release.BlockerLookup) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		questions := question.NewService(NewQuestionRepository(tx), nil, nil, nil, nil)
		return fn(NewReleaseRepository(tx), questions)
	})
}

// WithinSupersede binds chain validation and the link update to one transaction.
func (r *AttachmentRepository) WithinSupersede(ctx context.Context, fn func(attachment.Repository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return fn(NewAttachmentRepository(tx)) })
}
