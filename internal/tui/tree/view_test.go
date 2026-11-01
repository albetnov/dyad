package tree

import (
	"strings"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/keys"
	"github.com/albetnov/dyad/internal/tui/theme"
)

func TestStaleClaimMark(t *testing.T) {
	now := time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)
	m := New(theme.New(false, false), keys.Default(), func() time.Time { return now })
	m.SetLoadState(true, nil)
	claimedAt := now.Add(-25 * time.Hour)
	m.SetTasks([]task.Task{{
		ID:        core.TaskID(1),
		ProjectID: core.ProjectID(1),
		Title:     "Abandoned",
		Status:    task.StatusInProgress,
		ClaimedBy: new("agent-a"),
		ClaimedAt: &claimedAt,
		CreatedAt: claimedAt,
		UpdatedAt: claimedAt,
	}})
	m.SetGeometry(60, 12, 0)

	content := strings.Join(m.Content(), "\n")
	if !strings.Contains(content, "STALE CLAIM") {
		t.Fatalf("tree is missing the stale claim mark:\n%s", content)
	}
}

func TestTileDepthGeometry(t *testing.T) {
	for _, c := range []struct {
		depth, width, offset, content int
	}{
		{0, 44, 0, 0},
		{1, 44, 2, 0},
		{5, 44, 8, 2},
		{1, 28, 2, 0},
		{2, 28, 4, 0},
		{3, 28, 4, 2},
		{1, 24, 0, 2},
	} {
		offset, content := tileDepth(c.depth, c.width)
		if offset != c.offset || content != c.content {
			t.Fatalf("tileDepth(%d, %d) = %d, %d; want %d, %d",
				c.depth, c.width, offset, content, c.offset, c.content)
		}
		if offset%2 != 0 {
			t.Fatalf("tileDepth(%d, %d) offset = %d, want an even step", c.depth, c.width, offset)
		}
	}

	if !tileMarkFits(24, 5) {
		t.Fatal("a 24-cell tile cannot carry TSK-1 and its claim mark")
	}
	if tileMarkFits(23, 5) {
		t.Fatal("a 23-cell tile claims room for TSK-1 and its claim mark")
	}
	if tileMarkFits(24, 6) {
		t.Fatal("a 24-cell tile claims room for a six-cell ID and its claim mark")
	}
}
