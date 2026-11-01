package glance

import (
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/task"
)

var day = 24 * time.Hour

func at(hour int) time.Time {
	return time.Date(2026, 11, 1, hour, 0, 0, 0, time.UTC)
}

func TestTasksRanksOpenByMovement(t *testing.T) {
	items := []task.Task{
		{ID: 1, Title: "done", Status: task.StatusDone, UpdatedAt: at(10)},
		{ID: 2, Title: "older", Status: task.StatusBlocked, UpdatedAt: at(8)},
		{ID: 3, Title: "newer", Status: task.StatusInProgress, UpdatedAt: at(9)},
		{ID: 4, Title: "cancelled", Status: task.StatusCancelled, UpdatedAt: at(11)},
		{ID: 5, Title: "tie-low", Status: task.StatusUnassigned, UpdatedAt: at(9)},
	}
	ranked := Tasks(items)
	if len(ranked) != 3 {
		t.Fatalf("len = %d, want 3", len(ranked))
	}
	got := []core.TaskID{ranked[0].ID, ranked[1].ID, ranked[2].ID}
	want := []core.TaskID{5, 3, 2}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
}

func TestQuestionsRanksPriorityThenRecency(t *testing.T) {
	items := []question.Question{
		{ID: 1, Status: question.StatusOpen, Priority: question.PriorityLow, UpdatedAt: at(12)},
		{ID: 2, Status: question.StatusOpen, Priority: question.PriorityCritical, UpdatedAt: at(8)},
		{ID: 3, Status: question.StatusResolved, Priority: question.PriorityCritical, UpdatedAt: at(12)},
		{ID: 4, Status: question.StatusOpen, Priority: question.PriorityHigh, UpdatedAt: at(11)},
		{ID: 5, Status: question.StatusOpen, Priority: question.PriorityHigh, UpdatedAt: at(9)},
	}
	ranked := Questions(items)
	got := []core.QuestionID{ranked[0].ID, ranked[1].ID, ranked[2].ID}
	want := []core.QuestionID{2, 4, 5}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
	if len(ranked) != 4 {
		t.Fatalf("len = %d, want 4", len(ranked))
	}
}

func TestReleasesAndAttachmentsRankNewest(t *testing.T) {
	releases := []release.Detail{
		{Release: release.Release{ID: 1, CreatedAt: at(8)}},
		{Release: release.Release{ID: 2, CreatedAt: at(10)}},
		{Release: release.Release{ID: 3, CreatedAt: at(9)}},
	}
	rankedReleases := Releases(releases)
	if rankedReleases[0].Release.ID != 2 || rankedReleases[2].Release.ID != 1 {
		t.Fatalf("release order = %+v", rankedReleases)
	}

	files := []attachment.Attachment{
		{ID: 1, CreatedAt: at(8)},
		{ID: 2, CreatedAt: at(10)},
		{ID: 3, CreatedAt: at(9)},
	}
	rankedFiles := Attachments(files)
	if rankedFiles[0].ID != 2 || rankedFiles[2].ID != 1 {
		t.Fatalf("file order = %+v", rankedFiles)
	}
}

func TestActivityWindow(t *testing.T) {
	now := time.Date(2026, 11, 1, 15, 30, 0, 0, time.UTC)
	tasks := []task.Task{
		{CreatedAt: now.Add(-13 * day)}, // first day
		{CreatedAt: now},                // today
		{CreatedAt: now.Add(-14 * day)}, // outside
	}
	questions := []question.Question{
		{CreatedAt: time.Date(2026, 10, 18, 23, 59, 0, 0, time.UTC)}, // outside
		{CreatedAt: time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC)},   // first day
	}
	releases := []release.Detail{
		{Release: release.Release{CreatedAt: time.Date(2026, 10, 25, 12, 0, 0, 0, time.UTC)}},
	}
	files := []attachment.Attachment{
		{CreatedAt: now.Add(time.Hour)}, // later today still counts
		{CreatedAt: time.Time{}},        // ignored
	}

	activity := Tally(now, tasks, questions, releases, files)
	if len(activity.Days) != WindowDays {
		t.Fatalf("days = %d", len(activity.Days))
	}
	if activity.Total != 5 {
		t.Fatalf("total = %d, want 5", activity.Total)
	}
	if activity.Tasks != 2 || activity.Questions != 1 || activity.Releases != 1 || activity.Attachments != 1 {
		t.Fatalf("breakdown = %+v", activity)
	}
	if activity.Peak != 2 {
		t.Fatalf("peak = %d, want 2", activity.Peak)
	}
	if !activity.Days[0].Start.Equal(time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("first day = %v", activity.Days[0].Start)
	}
	if activity.Days[0].Count != 2 {
		t.Fatalf("first day count = %d, want 2", activity.Days[0].Count)
	}
	if activity.Days[WindowDays-1].Count != 2 {
		t.Fatalf("today count = %d, want 2", activity.Days[WindowDays-1].Count)
	}
}

func TestBand(t *testing.T) {
	band := Band([]task.Task{
		{Status: task.StatusUnassigned},
		{Status: task.StatusUnassigned},
		{Status: task.StatusInProgress},
		{Status: task.StatusAwaitingReview},
		{Status: task.StatusBlocked},
		{Status: task.StatusDone},
		{Status: task.StatusCancelled},
	})
	want := StatusBand{Open: 2, Active: 1, Held: 2, Done: 1}
	if band != want {
		t.Fatalf("band = %+v, want %+v", band, want)
	}
}
