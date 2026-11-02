package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/albetnov/dyad/internal/task"
)

// TestTeaLifecycleFlow drives the real Bubble Tea program through the editing
// paths: create, status, claim, drawers, search, and quit.
func TestTeaLifecycleFlow(t *testing.T) {
	loader := newFakeLoader()
	options := baseOptions()
	options.Agent = task.AgentInfo{Label: "teatest", Harness: "test-harness", Model: "test-model"}
	backend := Backend{Loader: loader, Editor: loader, Catalog: loader}
	tm := teatest.NewTestModel(t, docketModel(New(context.Background(), backend, options)), teatest.WithInitialTermSize(100, 30))
	t.Cleanup(func() { _ = tm.Quit() })

	wait := func(text string) {
		t.Helper()
		teatest.WaitFor(t, tm.Output(), func(out []byte) bool {
			return strings.Contains(ansi.Strip(string(out)), text)
		}, teatest.WithDuration(3*time.Second), teatest.WithCheckInterval(20*time.Millisecond))
	}

	leader := func(keys string) {
		t.Helper()
		tm.Type(" ")
		for _, r := range keys {
			tm.Type(string(r))
		}
	}

	wait("maneku")

	// Create a task through the inspector form.
	leader("tn")
	wait("NEW TASK")
	tm.Type("teatest task")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyTab})
	tm.Type("oauth")
	wait("OAuth middleware")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	wait("TSK-6")

	// Move back to TSK-2 and apply a status transition. The new task is a
	// child of TSK-2, so the tree puts it after TSK-2's existing children.
	for range 3 {
		tm.Type("k")
	}
	leader("ts")
	wait("STATUS TSK-2")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	wait("REVIEW")

	// Claim as the configured self-reported identity, then force an unclaim.
	leader("tc")
	wait("teatest · test-harness")
	leader("tu")
	wait("OPEN")

	// Browse both drawers.
	leader("d")
	wait("DECISIONS")
	leader("q")
	wait("QUESTIONS")

	// Cut a blocked release through its forced-cut confirmation.
	tm.Type("3")
	wait("RELEASES")
	tm.Type("j")
	wait("BLOCKED")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	wait("Forced cut armed.")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	wait("FORCED")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEscape})

	// Search the tree.
	tm.Type("/")
	wait("esc clear")
	tm.Type("route")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEscape})

	tm.Type("q")
	final := tm.FinalModel(t, teatest.WithFinalTimeout(3*time.Second))
	if _, ok := final.(Model); !ok {
		t.Fatalf("final model = %T, want tui.Model", final)
	}

	if len(loader.added) != 1 || loader.added[0].Title != "teatest task" {
		t.Fatalf("AddTask calls = %+v", loader.added)
	}
	if loader.added[0].ParentID == nil || *loader.added[0].ParentID != 2 {
		t.Fatalf("created parent = %v, want TSK-2", loader.added[0].ParentID)
	}
	if len(loader.statusUpdates) != 1 || loader.statusUpdates[0].Status != task.StatusAwaitingReview {
		t.Fatalf("UpdateStatus calls = %+v", loader.statusUpdates)
	}
	if len(loader.claims) != 1 || loader.claims[0].Agent.Label != "teatest" {
		t.Fatalf("Claim calls = %+v", loader.claims)
	}
	if len(loader.unclaims) != 1 || loader.unclaims[0] != 2 {
		t.Fatalf("Unclaim calls = %+v, want TSK-2", loader.unclaims)
	}
}

// TestTeaGlanceFlow drives the routed shell from its shipped home page.
func TestTeaGlanceFlow(t *testing.T) {
	loader := newFakeLoader()
	backend := Backend{Loader: loader, Editor: loader, Catalog: loader, Projects: loader}
	tm := teatest.NewTestModel(t, New(context.Background(), backend, baseOptions()),
		teatest.WithInitialTermSize(120, 30))
	t.Cleanup(func() { _ = tm.Quit() })

	wait := func(text string) {
		t.Helper()
		teatest.WaitFor(t, tm.Output(), func(out []byte) bool {
			return strings.Contains(ansi.Strip(string(out)), text)
		}, teatest.WithDuration(3*time.Second), teatest.WithCheckInterval(20*time.Millisecond))
	}

	leader := func(keys string) {
		t.Helper()
		tm.Type(" ")
		for _, r := range keys {
			tm.Type(string(r))
		}
	}

	wait("GLANCE")
	tm.Type("2")
	wait("TASKS")
	tm.Type("1")
	wait("GLANCE")
	leader("p")
	wait("DESCRIBE")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEscape})
	wait("GLANCE")
	tm.Type("3")
	wait("RELEASES")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEscape})
	wait("GLANCE")
	tm.Type("q")
}
