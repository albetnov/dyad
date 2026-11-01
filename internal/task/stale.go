package task

import "time"

// StaleClaimAfter is how long an in-progress claim may stand without any task
// movement before the shell flags it as stale.
const StaleClaimAfter = 24 * time.Hour

// HasClaim reports whether the task carries self-reported claim metadata.
func (t Task) HasClaim() bool {
	return t.ClaimedBy != nil || t.ClaimedAt != nil ||
		t.ClaimedByHarness != nil || t.ClaimedByModel != nil ||
		t.ClaimedBySession != nil
}

// StaleClaim reports whether an in-progress task has a claim that has not
// moved for longer than StaleClaimAfter. Movement is the later of the task's
// update time and its claim time; Dyad has no separate activity log, so every
// service write counts as movement.
func (t Task) StaleClaim(now time.Time) bool {
	if t.Status != StatusInProgress || t.ClaimedAt == nil {
		return false
	}
	last := t.UpdatedAt
	if last.IsZero() || t.ClaimedAt.After(last) {
		last = *t.ClaimedAt
	}
	if now.Before(last) {
		return false
	}
	return now.Sub(last) > StaleClaimAfter
}
