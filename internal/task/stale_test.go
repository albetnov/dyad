package task

import (
	"testing"
	"time"
)

func TestStaleClaim(t *testing.T) {
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	old := now.Add(-25 * time.Hour)
	recent := now.Add(-time.Hour)

	tests := []struct {
		name string
		task Task
		want bool
	}{
		{
			name: "stale in progress claim",
			task: Task{Status: StatusInProgress, ClaimedAt: &old, UpdatedAt: old},
			want: true,
		},
		{
			name: "stale claim with recent movement",
			task: Task{Status: StatusInProgress, ClaimedAt: &old, UpdatedAt: recent},
			want: false,
		},
		{
			name: "recent claim",
			task: Task{Status: StatusInProgress, ClaimedAt: &recent, UpdatedAt: old},
			want: false,
		},
		{
			name: "not in progress",
			task: Task{Status: StatusBlocked, ClaimedAt: &old, UpdatedAt: old},
			want: false,
		},
		{
			name: "no claim",
			task: Task{Status: StatusInProgress, UpdatedAt: old},
			want: false,
		},
		{
			name: "future movement",
			task: Task{Status: StatusInProgress, ClaimedAt: &old, UpdatedAt: now.Add(time.Hour)},
			want: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.task.StaleClaim(now); got != test.want {
				t.Fatalf("StaleClaim() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestHasClaim(t *testing.T) {
	label := "agent-a"
	if (Task{}).HasClaim() {
		t.Fatal("empty task reported a claim")
	}
	if !(Task{ClaimedBy: &label}).HasClaim() {
		t.Fatal("label-only claim was not reported")
	}
}
