package task

import (
	"fmt"
	"strings"
	"time"

	"github.com/albetnov/dyad/internal/core"
)

// UnreleasedRelease is the filter value for tasks without a release milestone.
// It is not a valid release identifier.
const UnreleasedRelease = "unreleased"

// OwnerFilter selects tasks by self-reported claim metadata.
type OwnerFilter string

const (
	OwnerUnclaimed OwnerFilter = "unclaimed"
	OwnerClaimed   OwnerFilter = "claimed"
	OwnerMine      OwnerFilter = "mine"
	OwnerStale     OwnerFilter = "stale"
)

// Valid reports whether f is a known owner filter.
func (f OwnerFilter) Valid() bool {
	switch f {
	case OwnerUnclaimed, OwnerClaimed, OwnerMine, OwnerStale:
		return true
	default:
		return false
	}
}

// ParseOwnerFilter parses a case-insensitive owner filter value.
func ParseOwnerFilter(value string) (OwnerFilter, error) {
	filter := OwnerFilter(strings.ToLower(strings.TrimSpace(value)))
	if !filter.Valid() {
		return "", fmt.Errorf("%w: invalid owner filter %q", core.ErrInvalidInput, value)
	}
	return filter, nil
}

// Matches reports whether t satisfies the owner filter. self is the claim
// label used by OwnerMine; an empty self never matches.
func (f OwnerFilter) Matches(t Task, self string, now time.Time) bool {
	switch f {
	case OwnerUnclaimed:
		return !t.HasClaim()
	case OwnerClaimed:
		return t.HasClaim()
	case OwnerMine:
		return t.HasClaim() && self != "" && t.ClaimedBy != nil && *t.ClaimedBy == self
	case OwnerStale:
		return t.StaleClaim(now)
	default:
		return false
	}
}

// CriteriaFilter selects tasks by acceptance-criteria state.
type CriteriaFilter string

const (
	CriteriaUnmet   CriteriaFilter = "unmet"
	CriteriaMet     CriteriaFilter = "met"
	CriteriaPartial CriteriaFilter = "partial"
)

// Valid reports whether f is a known criteria filter.
func (f CriteriaFilter) Valid() bool {
	switch f {
	case CriteriaUnmet, CriteriaMet, CriteriaPartial:
		return true
	default:
		return false
	}
}

// ParseCriteriaFilter parses a case-insensitive acceptance-criteria filter
// value.
func ParseCriteriaFilter(value string) (CriteriaFilter, error) {
	filter := CriteriaFilter(strings.ToLower(strings.TrimSpace(value)))
	if !filter.Valid() {
		return "", fmt.Errorf("%w: invalid criteria filter %q", core.ErrInvalidInput, value)
	}
	return filter, nil
}

// Matches reports whether t satisfies the criteria filter. "met" requires at
// least one criterion; a task without acceptance criteria has nothing met.
func (f CriteriaFilter) Matches(t Task) bool {
	switch f {
	case CriteriaUnmet:
		for _, criterion := range t.AcceptanceCriteria {
			if !criterion.Satisfied {
				return true
			}
		}
		return false
	case CriteriaMet:
		if len(t.AcceptanceCriteria) == 0 {
			return false
		}
		for _, criterion := range t.AcceptanceCriteria {
			if !criterion.Satisfied {
				return false
			}
		}
		return true
	case CriteriaPartial:
		return t.CompletionRatio != nil
	default:
		return false
	}
}
