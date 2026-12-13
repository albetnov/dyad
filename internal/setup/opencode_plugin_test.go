package setup

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigureHooksOpenCodePluginLifecycle(t *testing.T) {
	s, root := service(t)
	ctx := context.Background()
	binary := filepath.Join(root, "dyad")
	writeTestFile(t, binary, "#!/bin/sh\n")
	pluginPath := filepath.Join(root, ".opencode", "plugins", "dyad.ts")

	preview, err := s.ConfigureHooks(ctx, root, "project", []string{"opencode"}, binary, true, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Actions) != 1 || preview.Actions[0].Action != "create" {
		t.Fatalf("preview actions = %+v", preview.Actions)
	}
	if _, err := s.ConfigureHooks(ctx, root, "project", []string{"opencode"}, binary, false, preview.PlanDigest); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(pluginPath)
	if err != nil {
		t.Fatal(err)
	}
	if !isDyadPluginSource(data) || !strings.Contains(string(data), `"`+binary+`"`) {
		t.Fatalf("generated plugin missing marker/binary: %.200s", data)
	}
	again, err := s.ConfigureHooks(ctx, root, "project", []string{"opencode"}, binary, true, "")
	if err != nil {
		t.Fatal(err)
	}
	if again.Actions[0].Action != "unchanged" {
		t.Fatalf("repeat preview = %+v, want unchanged", again.Actions)
	}
	statuses, err := s.HookStatus(ctx, root, "project", binary)
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range statuses {
		if status.Client == "opencode" && status.State != "installed" {
			t.Fatalf("opencode status = %+v, want installed", status)
		}
	}

	files, _, conflicts, _, err := s.planHooksTeardown(root, MCPProject)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, file := range files {
		if file.path == pluginPath {
			found = file.remove
			if err := applyTeardownFile(file); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !found {
		t.Fatalf("teardown plan did not remove plugin: files=%+v conflicts=%v", files, conflicts)
	}
	if _, err := os.Stat(pluginPath); !os.IsNotExist(err) {
		t.Fatalf("plugin remains after teardown: %v", err)
	}
}

func TestConfigureHooksOpenCodeRefusesForeignPlugin(t *testing.T) {
	s, root := service(t)
	pluginPath := filepath.Join(root, ".opencode", "plugins", "dyad.ts")
	writeTestFile(t, pluginPath, "// my own plugin\n")
	if _, err := s.ConfigureHooks(context.Background(), root, "project", []string{"opencode"}, "/opt/dyad", false, ""); err == nil {
		t.Fatal("foreign plugin file overwritten without error")
	}
	data, _ := os.ReadFile(pluginPath)
	if string(data) != "// my own plugin\n" {
		t.Fatalf("foreign plugin modified: %s", data)
	}
}

func TestOpenCodePluginHarness(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available for plugin harness")
	}
	dir := t.TempDir()
	// Fake dyad binary: canned Claude-shaped JSON per event kind.
	fakeBinary := filepath.Join(dir, "dyad")
	script := "#!/bin/sh\ninput=$(cat)\ncase \"$input\" in\n*PostToolUse*) echo '{\"hookSpecificOutput\":{\"hookEventName\":\"PostToolUse\",\"additionalContext\":\"invalid doc\"}}' ;;\n*Stop*) echo '{\"decision\":\"block\",\"reason\":\"fix it now\"}' ;;\nesac\n"
	if err := os.WriteFile(fakeBinary, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dyad.mjs"), opencodePluginSource(fakeBinary), 0o644); err != nil {
		t.Fatal(err)
	}
	harness := `
import plugin from "./dyad.mjs";
let afterCallback = null;
const syntheticCalls = [];
const ctx = {
  location: { directory: "/repo" },
  tool: { hook: async (name, fn) => { afterCallback = fn; return { dispose() {} }; } },
  event: { subscribe: () => (async function* () {
    yield { type: "session.execution.succeeded", data: { sessionID: "s1" } };
  })() },
  session: { synthetic: async (args) => { syntheticCalls.push(args); } },
};
const cleanup = await plugin.setup(ctx);
const result = { content: "ok" };
await afterCallback({ status: "completed", tool: "write", sessionID: "s1", input: { path: ".dyad/tasks/a.md" }, result });
await new Promise((r) => setTimeout(r, 500));
if (cleanup) cleanup();
console.log(JSON.stringify({ content: result.content, syntheticCalls }));
`
	if err := os.WriteFile(filepath.Join(dir, "harness.mjs"), []byte(harness), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, filepath.Join(dir, "harness.mjs")).CombinedOutput()
	if err != nil {
		t.Fatalf("plugin harness failed: %v\n%s", err, out)
	}
	text := string(out)
	if !strings.Contains(text, "invalid doc") {
		t.Fatalf("per-edit context not appended to result: %s", text)
	}
	if !strings.Contains(text, "fix it now") || !strings.Contains(text, "syntheticCalls\":[{\"sessionID\":\"s1\"") {
		t.Fatalf("stop block reason not synthesized: %s", text)
	}
}
