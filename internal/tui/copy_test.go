package tui

import (
	"strings"
	"testing"
)

func TestCopyTaskPathAndIDKeys(t *testing.T) {
	backend := fixtureBackend()
	// Fixture path is "tasks/preview.md" (workspace-relative without the
	// .dyad/ prefix the real snapshot carries); copy must still produce the
	// @-prefixed paste-ready form from Document.Path verbatim.
	model := New(t.Context(), backend, Options{})
	model.data = backend.data
	model.loading = false
	model.width, model.height = 80, 24
	model.taskID = fixtureTaskID

	for _, tc := range []struct {
		name     string
		page     page
		key      rune
		contains string
	}{
		{name: "detail path", page: pageTask, key: 'y', contains: "@tasks/preview.md"},
		{name: "detail ID", page: pageTask, key: 'Y', contains: fixtureTaskID},
		{name: "docket path", page: pageDocket, key: 'y', contains: "@tasks/preview.md"},
		{name: "docket ID", page: pageDocket, key: 'Y', contains: fixtureTaskID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model.page = tc.page
			updated, cmd := model.handleKey(key(tc.key))
			next := updated.(Model)
			if cmd == nil {
				t.Fatal("copy key returned no command (expected OSC52 SetClipboard cmd)")
			}
			if !strings.Contains(next.message, tc.contains) {
				t.Fatalf("message %q does not contain %q", next.message, tc.contains)
			}
			if len(backend.actions) != 0 {
				t.Fatalf("copy key fired a guarded action: %v", backend.actions)
			}
		})
	}

	// Copy keys must not fire on non-task pages.
	model.page = pageDecisions
	updated, cmd := model.handleKey(key('y'))
	if cmd != nil {
		t.Fatalf("copy key on decisions page returned cmd %v, want nil", cmd)
	}
	_ = updated
}

func TestTaskCaseFileShowsFullIDAndPath(t *testing.T) {
	backend := fixtureBackend()
	model := New(t.Context(), backend, Options{})
	model.data = backend.data
	model.loading = false
	model.width, model.height = 80, 24
	model.taskID = fixtureTaskID
	model.page = pageTask
	lines := model.taskSummaryLines(76)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, fixtureTaskID) {
		t.Fatalf("case file omits full canonical ID:\n%s", joined)
	}
	task := backend.data.Snapshot.Documents[1]
	if !strings.Contains(joined, task.Path) {
		t.Fatalf("case file omits task path %q:\n%s", task.Path, joined)
	}
	// The full footer is width-truncated; assert the discoverable hints in
	// the raw hint string via the help body instead.
	help := strings.Join(model.helpBody(30), "\n")
	if !strings.Contains(help, "Copy task path") || !strings.Contains(help, "copy task ID") {
		t.Fatalf("help omits copy hints:\n%s", help)
	}
}
