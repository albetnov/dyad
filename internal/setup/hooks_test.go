package setup

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestConfigureHooksMergesPreservesForeignAndIsIdempotent(t *testing.T) {
	s, root := service(t)
	ctx := context.Background()
	settingsPath := filepath.Join(root, ".claude", "settings.local.json")
	writeTestFile(t, settingsPath, `{
  "theme": "dark",
  "hooks": {
    "PostToolUse": [
      {"matcher": "Write", "hooks": [{"type": "command", "command": "/foreign/tool hook"}]}
    ]
  }
}
`)
	binary := filepath.Join(root, "dyad")
	writeTestFile(t, binary, "#!/bin/sh\n")

	preview, err := s.ConfigureHooks(ctx, root, "project", []string{"claude"}, binary, true, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Actions) != 1 || preview.Actions[0].Action != "update" {
		t.Fatalf("preview actions = %+v", preview.Actions)
	}
	result, err := s.ConfigureHooks(ctx, root, "project", []string{"claude"}, binary, false, preview.PlanDigest)
	if err != nil {
		t.Fatal(err)
	}
	_ = result
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["theme"] != "dark" {
		t.Fatalf("foreign setting lost: %s", data)
	}
	indexes, err := dyadHookGroupIndexes(decoded)
	if err != nil {
		t.Fatal(err)
	}
	if len(indexes["PostToolUse"]) != 1 || len(indexes["Stop"]) != 1 {
		t.Fatalf("dyad groups not installed: %v in %s", indexes, data)
	}
	if !strings.Contains(string(data), "/foreign/tool hook") {
		t.Fatalf("foreign hook lost: %s", data)
	}
	if !strings.Contains(string(data), binary+" hook") {
		t.Fatalf("dyad command not resolved binary: %s", data)
	}

	again, err := s.ConfigureHooks(ctx, root, "project", []string{"claude"}, binary, true, "")
	if err != nil {
		t.Fatal(err)
	}
	if again.Actions[0].Action != "unchanged" {
		t.Fatalf("repeat preview action = %+v, want unchanged", again.Actions)
	}

	statuses, err := s.HookStatus(ctx, root, "project", binary)
	if err != nil {
		t.Fatal(err)
	}
	var claudeStatus HookStatus
	for _, status := range statuses {
		if status.Client == "claude" {
			claudeStatus = status
		}
	}
	if claudeStatus.State != "installed" {
		t.Fatalf("claude hook status = %+v, want installed", claudeStatus)
	}
}

func TestConfigureHooksRefusesMalformedManifest(t *testing.T) {
	s, root := service(t)
	settingsPath := filepath.Join(root, ".claude", "settings.local.json")
	writeTestFile(t, settingsPath, "{not json")
	if _, err := s.ConfigureHooks(context.Background(), root, "project", []string{"claude"}, "/opt/dyad", false, ""); err == nil {
		t.Fatal("malformed manifest configured without error")
	}
	data, _ := os.ReadFile(settingsPath)
	if string(data) != "{not json" {
		t.Fatalf("malformed manifest was overwritten: %s", data)
	}
}

func TestConfigureHooksPlanGuardAndUnknownClient(t *testing.T) {
	s, root := service(t)
	ctx := context.Background()
	preview, err := s.ConfigureHooks(ctx, root, "project", []string{"codex"}, "/opt/dyad", true, "")
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(root, ".codex", "hooks.json"), `{"hooks":{}}`)
	if _, err := s.ConfigureHooks(ctx, root, "project", []string{"codex"}, "/opt/dyad", false, preview.PlanDigest); err == nil || !strings.Contains(err.Error(), "changed after preview") {
		t.Fatalf("stale plan apply err = %v, want changed-after-preview", err)
	}
	if _, err := s.ConfigureHooks(ctx, root, "project", []string{"cursor"}, "/opt/dyad", true, ""); err == nil {
		t.Fatal("unknown hooks client accepted")
	}
}

func TestHooksTeardownRemovesOnlyDyadEntries(t *testing.T) {
	s, root := service(t)
	ctx := context.Background()
	settingsPath := filepath.Join(root, ".claude", "settings.local.json")
	writeTestFile(t, settingsPath, `{"theme":"dark","hooks":{"PostToolUse":[{"matcher":"Write","hooks":[{"type":"command","command":"/foreign/tool hook"}]}]}}`+"\n")
	binary := filepath.Join(root, "dyad")
	writeTestFile(t, binary, "#!/bin/sh\n")
	if _, err := s.ConfigureHooks(ctx, root, "project", []string{"claude"}, binary, false, ""); err != nil {
		t.Fatal(err)
	}
	files, _, conflicts, _, err := s.planHooksTeardown(root, MCPProject)
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) != 0 || len(files) != 1 {
		t.Fatalf("teardown plan files=%d conflicts=%v", len(files), conflicts)
	}
	if err := applyTeardownFile(files[0]); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), binary) {
		t.Fatalf("dyad hook entries remain after teardown: %s", data)
	}
	if !strings.Contains(string(data), "/foreign/tool hook") || !strings.Contains(string(data), `"dark"`) {
		t.Fatalf("foreign settings lost in teardown: %s", data)
	}
}

func TestHookStatusMissingAndDrifted(t *testing.T) {
	s, root := service(t)
	ctx := context.Background()
	statuses, err := s.HookStatus(ctx, root, "project", "/opt/dyad")
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range statuses {
		if status.State != "missing" {
			t.Fatalf("status without manifest = %+v, want missing", status)
		}
	}
	writeTestFile(t, filepath.Join(root, ".codex", "hooks.json"),
		`{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"/opt/dyad hook"}]}]}}`+"\n")
	statuses, err = s.HookStatus(ctx, root, "project", "/opt/dyad")
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range statuses {
		if status.Client == "codex" && status.State != "drifted" {
			t.Fatalf("codex status = %+v, want drifted", status)
		}
	}
}
