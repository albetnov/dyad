// Package glance derives the Glance page's ranked queues, fourteen-day intake
// window, and status band from the loaded ledger. It performs no I/O so the
// shell can render the same numbers at any size and tests stay deterministic.
package glance

import (
	"cmp"
	"slices"
	"time"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/task"
)

// WindowDays is the number of local days in the activity tally, today
// included.
const WindowDays = 14

// Day is one local day's intake count.
type Day struct {
	// Start is the day's local midnight.
	Start time.Time
	Count int
}

// Activity is the intake tally over the last WindowDays.
type Activity struct {
	Days []Day
	// Total is the number of records created inside the window.
	Total int
	// Peak is the largest single-day count.
	Peak int
	// The breakdown counts records by family inside the window.
	Tasks       int
	Questions   int
	Releases    int
	Attachments int
}

// StatusBand summarizes the task ledger. Held combines review and blocked;
// cancelled tasks are omitted.
type StatusBand struct {
	Open   int
	Active int
	Held   int
	Done   int
}

// Tasks ranks every open task by last movement, newest first. Terminal tasks
// are excluded.
func Tasks(tasks []task.Task) []task.Task {
	open := make([]task.Task, 0, len(tasks))
	for _, item := range tasks {
		switch item.Status {
		case task.StatusDone, task.StatusCancelled:
			continue
		}
		open = append(open, item)
	}
	slices.SortFunc(open, func(a, b task.Task) int {
		if order := b.UpdatedAt.Compare(a.UpdatedAt); order != 0 {
			return order
		}
		return cmp.Compare(b.ID, a.ID)
	})
	return open
}

// Questions ranks open questions by priority, then recency.
func Questions(questions []question.Question) []question.Question {
	open := make([]question.Question, 0, len(questions))
	for _, item := range questions {
		if item.Status != question.StatusOpen {
			continue
		}
		open = append(open, item)
	}
	slices.SortFunc(open, func(a, b question.Question) int {
		if order := cmp.Compare(priorityRank(b.Priority), priorityRank(a.Priority)); order != 0 {
			return order
		}
		if order := b.UpdatedAt.Compare(a.UpdatedAt); order != 0 {
			return order
		}
		return cmp.Compare(b.ID, a.ID)
	})
	return open
}

// Releases ranks milestones by declaration time, newest first.
func Releases(releases []release.Detail) []release.Detail {
	ranked := slices.Clone(releases)
	slices.SortFunc(ranked, func(a, b release.Detail) int {
		if order := b.Release.CreatedAt.Compare(a.Release.CreatedAt); order != 0 {
			return order
		}
		return cmp.Compare(b.Release.ID, a.Release.ID)
	})
	return ranked
}

// Attachments ranks stored files by upload time, newest first.
func Attachments(attachments []attachment.Attachment) []attachment.Attachment {
	ranked := slices.Clone(attachments)
	slices.SortFunc(ranked, func(a, b attachment.Attachment) int {
		if order := b.CreatedAt.Compare(a.CreatedAt); order != 0 {
			return order
		}
		return cmp.Compare(b.ID, a.ID)
	})
	return ranked
}

// Activity tallies records created inside the local fourteen-day window ending
// on now's day.
func Tally(now time.Time, tasks []task.Task, questions []question.Question, releases []release.Detail, attachments []attachment.Attachment) Activity {
	location := now.Location()
	first := startOfDay(now)
	first = first.AddDate(0, 0, -(WindowDays - 1))

	activity := Activity{Days: make([]Day, WindowDays)}
	for day := range activity.Days {
		activity.Days[day].Start = first.AddDate(0, 0, day)
	}

	count := func(created time.Time) int {
		if created.IsZero() {
			return -1
		}
		local := created.In(location)
		for day := range activity.Days {
			start := activity.Days[day].Start
			if !local.Before(start) && local.Before(start.AddDate(0, 0, 1)) {
				return day
			}
		}
		return -1
	}

	for _, item := range tasks {
		if day := count(item.CreatedAt); day >= 0 {
			activity.Days[day].Count++
			activity.Tasks++
		}
	}
	for _, item := range questions {
		if day := count(item.CreatedAt); day >= 0 {
			activity.Days[day].Count++
			activity.Questions++
		}
	}
	for _, item := range releases {
		if day := count(item.Release.CreatedAt); day >= 0 {
			activity.Days[day].Count++
			activity.Releases++
		}
	}
	for _, item := range attachments {
		if day := count(item.CreatedAt); day >= 0 {
			activity.Days[day].Count++
			activity.Attachments++
		}
	}

	for _, day := range activity.Days {
		activity.Total += day.Count
		activity.Peak = max(activity.Peak, day.Count)
	}
	return activity
}

// Band counts the task ledger by the four glance states.
func Band(tasks []task.Task) StatusBand {
	var band StatusBand
	for _, item := range tasks {
		switch item.Status {
		case task.StatusUnassigned:
			band.Open++
		case task.StatusInProgress:
			band.Active++
		case task.StatusAwaitingReview, task.StatusBlocked:
			band.Held++
		case task.StatusDone:
			band.Done++
		}
	}
	return band
}

func startOfDay(value time.Time) time.Time {
	year, month, day := value.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, value.Location())
}

func priorityRank(priority question.Priority) int {
	switch priority {
	case question.PriorityCritical:
		return 4
	case question.PriorityHigh:
		return 3
	case question.PriorityMedium:
		return 2
	case question.PriorityLow:
		return 1
	default:
		return 0
	}
}
