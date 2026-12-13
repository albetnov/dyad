package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/workspace"
)

func TestHookCommandPostToolUseAndStop(t *testing.T) {
	root := initGitRepo(t)
	t.Setenv("XDG_STATE_HOME", filepath.Join(t.TempDir(), "state"))
	var out, errOut bytes.Buffer
	if code := Execute(t.Context(), []string{"init", root}, &out, &errOut); code != 0 {
		t.Fatalf("init exit=%d stderr=%q", code, errOut.String())
	}
	out.Reset()

	taskPath := writeCLITask(t, root, "hooked.md", "0190a219-7c00-7000-8000-000000000099", "Hooked task", "Body.")
	invalidPath := filepath.Join(root, ".dyad", "tasks", "hooked.md")
	if err := os.WriteFile(invalidPath, []byte("---\nschema: dyad/task@1\nid: not-a-uuid\n---\n\n# Hooked task\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	service := workspace.NewService(gitCLI{})
	post := `{"hook_event_name":"PostToolUse","session_id":"hook-test","cwd":"` + root + `","tool_name":"Write","tool_input":{"file_path":"` + invalidPath + `"}}`
	postOut := &bytes.Buffer{}
	postCmd := newHookCommand(service, gitCLI{}, strings.NewReader(post), postOut)
	if err := postCmd.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	var postPayload struct {
		HookSpecificOutput struct {
			HookEventName     string `json:"hookEventName"`
			AdditionalContext string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(postOut.Bytes(), &postPayload); err != nil {
		t.Fatalf("post-tool-use output %q: %v", postOut.String(), err)
	}
	if postPayload.HookSpecificOutput.HookEventName != "PostToolUse" || !strings.Contains(postPayload.HookSpecificOutput.AdditionalContext, "invalid") {
		t.Fatalf("unexpected post-tool-use output: %s", postOut.String())
	}

	stop := `{"hook_event_name":"Stop","session_id":"hook-test","cwd":"` + root + `"}`
	stopOut := &bytes.Buffer{}
	stopCmd := newHookCommand(service, gitCLI{}, strings.NewReader(stop), stopOut)
	if err := stopCmd.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	var stopPayload struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := json.Unmarshal(stopOut.Bytes(), &stopPayload); err != nil {
		t.Fatalf("stop output %q: %v", stopOut.String(), err)
	}
	if stopPayload.Decision != "block" || !strings.Contains(stopPayload.Reason, "id_invalid") && !strings.Contains(stopPayload.Reason, "not-a-uuid") && !strings.Contains(stopPayload.Reason, "UUIDv7") {
		t.Fatalf("unexpected stop output: %s", stopOut.String())
	}
	_ = taskPath
}

func TestHookCommandSilentOnMalformedPayload(t *testing.T) {
	root := initGitRepo(t)
	t.Setenv("XDG_STATE_HOME", filepath.Join(t.TempDir(), "state"))
	out := &bytes.Buffer{}
	cmd := newHookCommand(workspace.NewService(gitCLI{}), gitCLI{}, strings.NewReader("{nope"), out)
	if err := cmd.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatalf("malformed payload produced output: %q", out.String())
	}
	_ = root
}
