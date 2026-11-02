package task

import (
	"errors"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/core"
)

func claimedTask(by string, at time.Time) Task {
	return Task{
		Status:    StatusInProgress,
		ClaimedBy: &by,
		ClaimedAt: &at,
		UpdatedAt: at,
	}
}

func TestParseOwnerFilter(t *testing.T) {
	for _, value := range []string{"unclaimed", "CLAIMED", " mine ", "stale"} {
		if _, err := ParseOwnerFilter(value); err != nil {
			t.Fatalf("ParseOwnerFilter(%q) error = %v", value, err)
		}
	}
	if _, err := ParseOwnerFilter("anyone"); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("ParseOwnerFilter(invalid) error = %v, want ErrInvalidInput", err)
	}
}

func TestOwnerFilterMatches(t *testing.T) {
	old := testNow.Add(-25 * time.Hour)
	claimed := claimedTask("agent-a", testNow)
	stale := claimedTask("agent-a", old)

	cases := []struct {
		name   string
		filter OwnerFilter
		task   Task
		self   string
		want   bool
	}{
		{name: "unclaimed matches task without claim", filter: OwnerUnclaimed, task: Task{}, want: true},
		{name: "unclaimed rejects claimed task", filter: OwnerUnclaimed, task: claimed},
		{name: "claimed matches claimed task", filter: OwnerClaimed, task: claimed, want: true},
		{name: "claimed rejects unclaimed task", filter: OwnerClaimed, task: Task{}},
		{name: "mine matches same claimant", filter: OwnerMine, task: claimed, self: "agent-a", want: true},
		{name: "mine rejects other claimant", filter: OwnerMine, task: claimed, self: "agent-b"},
		{name: "mine rejects empty self", filter: OwnerMine, task: claimed},
		{name: "stale matches old claim", filter: OwnerStale, task: stale, want: true},
		{name: "stale rejects fresh claim", filter: OwnerStale, task: claimed},
		{name: "invalid filter matches nothing", filter: OwnerFilter("bogus"), task: claimed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.filter.Matches(tc.task, tc.self, testNow); got != tc.want {
				t.Fatalf("Matches() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestParseCriteriaFilter(t *testing.T) {
	for _, value := range []string{"unmet", "MET", " partial "} {
		if _, err := ParseCriteriaFilter(value); err != nil {
			t.Fatalf("ParseCriteriaFilter(%q) error = %v", value, err)
		}
	}
	if _, err := ParseCriteriaFilter("all"); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("ParseCriteriaFilter(invalid) error = %v, want ErrInvalidInput", err)
	}
}

func TestCriteriaFilterMatches(t *testing.T) {
	ratio := 0.5
	unmet := Task{AcceptanceCriteria: []AcceptanceCriterion{{Text: "a", Satisfied: true}, {Text: "b"}}}
	met := Task{AcceptanceCriteria: []AcceptanceCriterion{{Text: "a", Satisfied: true}}}
	partial := Task{CompletionRatio: &ratio}

	cases := []struct {
		name   string
		filter CriteriaFilter
		task   Task
		want   bool
	}{
		{name: "unmet matches when a criterion is unsatisfied", filter: CriteriaUnmet, task: unmet, want: true},
		{name: "unmet rejects fully satisfied task", filter: CriteriaUnmet, task: met},
		{name: "met matches fully satisfied task", filter: CriteriaMet, task: met, want: true},
		{name: "met rejects unsatisfied criterion", filter: CriteriaMet, task: unmet},
		{name: "met rejects task without criteria", filter: CriteriaMet, task: Task{}},
		{name: "partial matches tracked delivery", filter: CriteriaPartial, task: partial, want: true},
		{name: "partial rejects untracked delivery", filter: CriteriaPartial, task: met},
		{name: "invalid filter matches nothing", filter: CriteriaFilter("bogus"), task: met},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.filter.Matches(tc.task); got != tc.want {
				t.Fatalf("Matches() = %v, want %v", got, tc.want)
			}
		})
	}
}
