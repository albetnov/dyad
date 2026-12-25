package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestTaskPathReferenceAcceptedByLifecycleCommands(t *testing.T) {
	root := initGitRepo(t)
	state := filepath.Join(t.TempDir(), "xdg-state")
	t.Setenv("XDG_STATE_HOME", state)
	var out, errOut bytes.Buffer
	run := func(args ...string) int {
		out.Reset()
		errOut.Reset()
		return Execute(t.Context(), args, &out, &errOut)
	}
	if code := run("init", root); code != 0 {
		t.Fatalf("init exit=%d stderr=%q", code, errOut.String())
	}
	const taskID = "0190a219-7c00-7000-8000-0000000000a1"
	writeCLITask(t, root, "path-ref-task.md", taskID, "Path reference task", "Body.")
	if code := run("coord", "init", root, "--confirm-no-prior-workers"); code != 0 {
		t.Fatalf("coord init exit=%d stderr=%q", code, errOut.String())
	}

	// @-prefixed path form (as pasted from the TUI copy affordance).
	if code := run("task", "claim", "@.dyad/tasks/path-ref-task.md", "--path", root, "--json"); code != 0 {
		t.Fatalf("claim by @path exit=%d stderr=%q stdout=%q", code, errOut.String(), out.String())
	}
	if !strings.Contains(out.String(), taskID) {
		t.Fatalf("claim by path did not report canonical ID: %q", out.String())
	}

	// Bare workspace-relative path form for heartbeat (tokenless same-worktree).
	if code := run("task", "heartbeat", ".dyad/tasks/path-ref-task.md", "--path", root, "--json"); code != 0 {
		t.Fatalf("heartbeat by path exit=%d stderr=%q stdout=%q", code, errOut.String(), out.String())
	}

	// Bad references fail clearly, never silently.
	if code := run("task", "heartbeat", ".dyad/tasks/missing.md", "--path", root, "--json"); code == 0 {
		t.Fatal("heartbeat by missing path should fail")
	}
	combined := out.String() + errOut.String()
	if !strings.Contains(combined, "missing") && !strings.Contains(combined, "renamed") && !strings.Contains(combined, "not found") {
		t.Fatalf("missing-path error unclear: %q", combined)
	}
	if code := run("task", "heartbeat", "not-a-uuid", "--path", root, "--json"); code == 0 {
		t.Fatal("heartbeat with invalid reference should fail")
	}

	// Path form releases too, and context resolve accepts it.
	if code := run("task", "release", "@.dyad/tasks/path-ref-task.md", "--path", root, "--json"); code != 0 {
		t.Fatalf("release by path exit=%d stderr=%q stdout=%q", code, errOut.String(), out.String())
	}
	if code := run("context", "resolve", "@.dyad/tasks/path-ref-task.md", "--path", root, "--json"); code != 0 {
		t.Fatalf("context resolve by path exit=%d stderr=%q stdout=%q", code, errOut.String(), out.String())
	}
	var plan struct {
		TaskID string `json:"task_id"`
	}
	if err := json.Unmarshal(out.Bytes(), &plan); err != nil || plan.TaskID != taskID {
		t.Fatalf("context resolve by path: plan task_id=%q err=%v stdout=%q", plan.TaskID, err, out.String())
	}
}
