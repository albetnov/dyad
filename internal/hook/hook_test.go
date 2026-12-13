package hook

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/workspace"
)

type fakeValidator struct {
	root          string
	fileDiags     []document.Diagnostic
	report        workspace.Report
	validateCalls int
}

func (f *fakeValidator) DiscoverRoot(context.Context, string) (string, error) {
	return f.root, nil
}

func (f *fakeValidator) ValidateFile(_ context.Context, _, _ string) (workspace.FileValidation, error) {
	return workspace.FileValidation{Root: f.root, Digest: "digest-1", Diagnostics: f.fileDiags}, nil
}

func (f *fakeValidator) Validate(context.Context, string) (workspace.Report, error) {
	f.validateCalls++
	return f.report, nil
}

type fakeGit struct{ paths []string }

func (f fakeGit) DyadChangedPaths(context.Context, string) ([]string, error) {
	return f.paths, nil
}

type memoryStore struct{ states map[string]SessionState }

func newMemoryStore() *memoryStore { return &memoryStore{states: map[string]SessionState{}} }

func (m *memoryStore) Load(root, sessionID string) SessionState {
	if state, ok := m.states[root+"\x00"+sessionID]; ok {
		return state
	}
	return emptyState(root, sessionID)
}

func (m *memoryStore) Save(state SessionState) error {
	m.states[state.Root+"\x00"+state.SessionID] = state
	return nil
}

func invalidReport() workspace.Report {
	return workspace.Report{
		Valid: false,
		Diagnostics: []document.Diagnostic{{
			Code: "id_invalid", Severity: document.SeverityError,
			Path: ".dyad/tasks/bad.md", Line: 3, Field: "id",
			Message: "bad id", Remediation: "Use a UUIDv7.",
		}},
	}
}

func TestParsePayloadShapes(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		kind Kind
		ok   bool
	}{
		{"claude post", `{"hook_event_name":"PostToolUse","session_id":"s1","cwd":"/repo","tool_name":"Edit","tool_input":{"file_path":"/repo/.dyad/tasks/a.md"}}`, KindPostToolUse, true},
		{"codex stop", `{"hook_event_name":"Stop","session_id":"s1","cwd":"/repo","stop_hook_active":true}`, KindStop, true},
		{"adapter tool only", `{"sessionID":"s2","tool_name":"Write","tool_input":{"file_path":".dyad/tasks/a.md"}}`, KindPostToolUse, true},
		{"malformed", `{`, KindUnknown, false},
		{"unrelated event", `{"hook_event_name":"SessionStart","session_id":"s1"}`, KindUnknown, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			payload, ok := ParsePayload([]byte(test.raw))
			if ok != test.ok || payload.Kind != test.kind {
				t.Fatalf("ParsePayload = (%#v, %v), want kind %v ok %v", payload, ok, test.kind, test.ok)
			}
		})
	}
}

func TestPostToolUseScopesAndRecordsTouch(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".dyad", "tasks"), 0o755); err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(root, ".dyad", "tasks", "a.md")
	if err := os.WriteFile(filePath, []byte("# a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	store := newMemoryStore()
	validator := &fakeValidator{root: root}
	service := NewService(validator, fakeGit{}, store)

	result := service.Handle(context.Background(), Payload{
		Kind: KindPostToolUse, SessionID: "s1", Cwd: root, ToolName: "Edit", FilePath: filePath,
	})
	if !result.Silent() {
		t.Fatalf("clean edit result = %#v, want silent", result)
	}
	state := store.Load(root, "s1")
	if _, ok := state.Touched[".dyad/tasks/a.md"]; !ok {
		t.Fatalf("touch not recorded: %#v", state.Touched)
	}

	// Non-edit tool and non-.dyad paths are silent no-ops.
	for _, payload := range []Payload{
		{Kind: KindPostToolUse, SessionID: "s1", Cwd: root, ToolName: "Read", FilePath: filePath},
		{Kind: KindPostToolUse, SessionID: "s1", Cwd: root, ToolName: "Edit", FilePath: filepath.Join(root, "main.go")},
	} {
		if got := service.Handle(context.Background(), payload); !got.Silent() {
			t.Fatalf("out-of-scope payload %#v produced %#v", payload, got)
		}
	}
}

func TestPostToolUseInvalidFileReturnsContext(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".dyad", "tasks"), 0o755); err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(root, ".dyad", "tasks", "bad.md")
	if err := os.WriteFile(filePath, []byte("# bad\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	validator := &fakeValidator{root: root, fileDiags: invalidReport().Diagnostics}
	service := NewService(validator, fakeGit{}, newMemoryStore())
	result := service.Handle(context.Background(), Payload{
		Kind: KindPostToolUse, SessionID: "s1", Cwd: root, ToolName: "Write", FilePath: filePath,
	})
	if !strings.Contains(result.PostToolUseContext, "bad id") {
		t.Fatalf("context = %q, want diagnostic message", result.PostToolUseContext)
	}
}

func TestStopBlocksOnceThenAdvisory(t *testing.T) {
	root := t.TempDir()
	store := newMemoryStore()
	validator := &fakeValidator{root: root, report: invalidReport()}
	service := NewService(validator, fakeGit{}, store)
	// Seed a touch without a matching clean digest.
	state := store.Load(root, "s1")
	state.Touched[".dyad/tasks/bad.md"] = "some-digest"
	if err := store.Save(state); err != nil {
		t.Fatal(err)
	}
	stop := Payload{Kind: KindStop, SessionID: "s1", Cwd: root}

	first := service.Handle(context.Background(), stop)
	if first.BlockReason == "" || first.SystemMessage != "" {
		t.Fatalf("first stop = %#v, want block", first)
	}
	second := service.Handle(context.Background(), stop)
	if second.BlockReason != "" || second.SystemMessage == "" {
		t.Fatalf("second stop = %#v, want advisory", second)
	}
	activated := stop
	activated.StopHookActive = true
	third := service.Handle(context.Background(), activated)
	if third.BlockReason != "" || third.SystemMessage == "" {
		t.Fatalf("stop_hook_active stop = %#v, want advisory", third)
	}
}

func TestStopSilentWhenUnchangedAndRecordsCleanPass(t *testing.T) {
	root := t.TempDir()
	store := newMemoryStore()
	validator := &fakeValidator{root: root, report: workspace.Report{Valid: true}}
	service := NewService(validator, fakeGit{}, store)
	state := store.Load(root, "s1")
	state.Touched[".dyad/tasks/a.md"] = "digest-1"
	if err := store.Save(state); err != nil {
		t.Fatal(err)
	}
	stop := Payload{Kind: KindStop, SessionID: "s1", Cwd: root}
	if got := service.Handle(context.Background(), stop); !got.Silent() {
		t.Fatalf("validating stop = %#v, want silent", got)
	}
	if validator.validateCalls != 1 {
		t.Fatalf("validate calls = %d, want 1", validator.validateCalls)
	}
	if got := service.Handle(context.Background(), stop); !got.Silent() {
		t.Fatalf("unchanged stop = %#v, want silent", got)
	}
	if validator.validateCalls != 1 {
		t.Fatalf("validate calls after unchanged stop = %d, want still 1", validator.validateCalls)
	}
}

func TestStopGitFallbackDetectsShellEdits(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".dyad", "tasks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".dyad", "tasks", "shell.md"), []byte("# shell\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	validator := &fakeValidator{root: root, report: invalidReport()}
	service := NewService(validator, fakeGit{paths: []string{".dyad/tasks/shell.md"}}, newMemoryStore())
	result := service.Handle(context.Background(), Payload{Kind: KindStop, SessionID: "s1", Cwd: root})
	if result.BlockReason == "" {
		t.Fatalf("git-detected shell edit stop = %#v, want block", result)
	}
}

func TestFileStoreRoundTripAndCorruptDegrades(t *testing.T) {
	dir := t.TempDir()
	store := NewFileStore(dir)
	state := emptyState("/repo", "s1")
	state.Touched[".dyad/tasks/a.md"] = "d1"
	if err := store.Save(state); err != nil {
		t.Fatal(err)
	}
	loaded := store.Load("/repo", "s1")
	if loaded.Touched[".dyad/tasks/a.md"] != "d1" {
		t.Fatalf("loaded state = %#v", loaded)
	}
	if err := os.WriteFile(store.path("/repo", "s1"), []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	degraded := store.Load("/repo", "s1")
	if len(degraded.Touched) != 0 || degraded.Root != "/repo" {
		t.Fatalf("corrupt state degraded to %#v, want empty", degraded)
	}
}
