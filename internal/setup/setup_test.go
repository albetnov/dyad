package setup

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/workspace"
)

type fakeGit struct {
	root    string
	ignored map[string]bool
}

func (g fakeGit) TopLevel(context.Context, string) (string, error) { return g.root, nil }
func (g fakeGit) IsIgnored(_ context.Context, _ string, path string) (bool, error) {
	return g.ignored[path], nil
}

func service(t *testing.T) (*Service, string) {
	t.Helper()
	root := t.TempDir()
	git := fakeGit{root: root}
	return NewService(git, workspace.NewService(git)), root
}

func TestSetupPreviewApplyAndRepeat(t *testing.T) {
	s, root := service(t)
	ctx := context.Background()
	original := []byte("# Existing project instructions\nKeep this line.\n")
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), original, 0o644); err != nil {
		t.Fatal(err)
	}
	options := Options{Instructions: true, Skills: true}
	preview, err := s.Run(ctx, root, true, options)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Actions) != 10 {
		t.Fatalf("preview actions = %+v", preview.Actions)
	}
	if _, err := os.Stat(filepath.Join(root, ".dyad")); !os.IsNotExist(err) {
		t.Fatalf("preview wrote workspace: %v", err)
	}
	after, _ := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if !bytes.Equal(after, original) {
		t.Fatal("preview modified instructions")
	}
	result, err := s.Run(ctx, root, false, options)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Actions) != len(preview.Actions) {
		t.Fatalf("preview/apply differ: %+v %+v", preview, result)
	}
	after, _ = os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if !bytes.HasPrefix(after, original) || !bytes.Contains(after, []byte(instructions)) {
		t.Fatalf("instructions not preserved: %s", after)
	}
	for _, path := range []string{".dyad/manifest.yaml", ".dyad/setup.json", ".agents/skills/dyad-planning/SKILL.md", ".agents/skills/dyad-migration/agents/openai.yaml"} {
		if _, err := os.Stat(filepath.Join(root, path)); err != nil {
			t.Fatalf("missing %s: %v", path, err)
		}
	}
	again, err := s.Run(ctx, root, false, options)
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range again.Actions {
		if action.Action != "unchanged" {
			t.Fatalf("repeat unexpectedly modifies files: %+v", again.Actions)
		}
	}
	againBytes, _ := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if !bytes.Equal(after, againBytes) {
		t.Fatal("repeat changed AGENTS.md")
	}
}

func TestSetupUpdateOnlyChangesUnmodifiedManagedContent(t *testing.T) {
	s, root := service(t)
	ctx := context.Background()
	options := Options{Instructions: true, Skills: true}
	if _, err := s.Run(ctx, root, false, options); err != nil {
		t.Fatal(err)
	}
	manifestFile := filepath.Join(root, manifestPath)
	bytesBefore, err := os.ReadFile(manifestFile)
	if err != nil {
		t.Fatal(err)
	}
	var state manifest
	if err := json.Unmarshal(bytesBefore, &state); err != nil {
		t.Fatal(err)
	}
	oldSkill := []byte("old installed skill\n")
	skill := ".agents/skills/dyad-planning/SKILL.md"
	if err := os.WriteFile(filepath.Join(root, skill), oldSkill, 0o644); err != nil {
		t.Fatal(err)
	}
	state.Files[skill] = digest(oldSkill)
	oldInstructions := []byte(strings.Replace(instructions, "## Dyad", "## Dyad old", 1))
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), append(append([]byte("before\n"), oldInstructions...), []byte("after\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	state.Files["AGENTS.md"] = digest(oldInstructions)
	stateJSON, _ := json.MarshalIndent(state, "", "  ")
	if err := os.WriteFile(manifestFile, append(stateJSON, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Run(ctx, root, false, Options{Instructions: true, Skills: true, Update: true}); err != nil {
		t.Fatal(err)
	}
	agents, _ := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if string(agents) != "before\n"+instructions+"after\n" {
		t.Fatalf("outside instructions changed: %q", agents)
	}
	updated, _ := os.ReadFile(filepath.Join(root, skill))
	if bytes.Equal(updated, oldSkill) || !bytes.Contains(updated, []byte("name: dyad-planning")) {
		t.Fatalf("skill not refreshed: %q", updated)
	}
	if err := os.WriteFile(filepath.Join(root, skill), []byte("user edit"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Run(ctx, root, false, Options{Instructions: true, Skills: true, Update: true}); err == nil {
		t.Fatal("modified skill was not rejected")
	}
	got, _ := os.ReadFile(filepath.Join(root, skill))
	if string(got) != "user edit" {
		t.Fatalf("overwrote user edit: %q", got)
	}
	if err := os.WriteFile(filepath.Join(root, skill), updated, 0o644); err != nil {
		t.Fatal(err)
	}
	editedInstructions := strings.Replace(string(agents), "## Dyad", "## Dyad (edited)", 1)
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte(editedInstructions), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Run(ctx, root, false, Options{Instructions: true, Skills: true, Update: true}); err == nil {
		t.Fatal("modified instruction section was not rejected")
	}
	got, _ = os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if string(got) != editedInstructions {
		t.Fatal("overwrote user instruction edit")
	}
}

func TestSetupConflictAndSymlinkArePreflighted(t *testing.T) {
	for _, kind := range []string{"different skill", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			s, root := service(t)
			if err := os.MkdirAll(filepath.Join(root, ".agents", "skills", "dyad-planning"), 0o755); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(root, ".agents", "skills", "dyad-planning", "SKILL.md")
			if kind == "symlink" {
				target := filepath.Join(t.TempDir(), "outside")
				if err := os.WriteFile(target, []byte("keep"), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, path); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(path, []byte("user skill"), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Run(context.Background(), root, false, Options{Instructions: true, Skills: true}); err == nil {
				t.Fatal("expected conflict")
			}
			if _, err := os.Stat(filepath.Join(root, ".dyad")); !os.IsNotExist(err) {
				t.Fatalf("conflict wrote workspace: %v", err)
			}
		})
	}
}

func TestExplicitUserScopeUsesSeparateHomeAndPreservesInstructions(t *testing.T) {
	s, root := service(t)
	home := t.TempDir()
	s.userHome = func() (string, error) { return home, nil }
	s.userInstructions = func(home string) (string, error) { return filepath.Join(home, ".codex", "AGENTS.md"), nil }
	if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o755); err != nil {
		t.Fatal(err)
	}
	previous := []byte("# User preferences\n")
	if err := os.WriteFile(filepath.Join(home, ".codex", "AGENTS.md"), previous, 0o644); err != nil {
		t.Fatal(err)
	}
	options := Options{Scope: "user", Instructions: true, Skills: true}
	preview, err := s.Run(context.Background(), root, true, options)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Scope != "user" || !strings.Contains(fmtActions(preview.Actions), filepath.Join(home, ".agents/skills/dyad-planning/SKILL.md")) {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	if _, err := os.Stat(filepath.Join(home, ".agents")); !os.IsNotExist(err) {
		t.Fatalf("preview wrote user files: %v", err)
	}
	if _, err := s.Run(context.Background(), root, false, options); err != nil {
		t.Fatal(err)
	}
	userInstructions, err := os.ReadFile(filepath.Join(home, ".codex", "AGENTS.md"))
	if err != nil || !bytes.HasPrefix(userInstructions, previous) || !bytes.Contains(userInstructions, []byte(instructions)) {
		t.Fatalf("user instructions: %q: %v", userInstructions, err)
	}
	for _, path := range []string{".agents/skills/dyad-planning/SKILL.md", ".agents/dyad/setup.json"} {
		if _, err := os.Stat(filepath.Join(home, path)); err != nil {
			t.Fatalf("user file %s: %v", path, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatalf("user scope created project instructions: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".dyad", "manifest.yaml")); err != nil {
		t.Fatalf("workspace missing: %v", err)
	}
	if _, err := s.Run(context.Background(), root, false, Options{Scope: "user", Instructions: true, Skills: true, Update: true}); err != nil {
		t.Fatalf("user update: %v", err)
	}
}

func fmtActions(actions []Action) string {
	var paths []string
	for _, action := range actions {
		paths = append(paths, action.Path)
	}
	return strings.Join(paths, " ")
}

func TestProjectScopeDoesNotReadUserHome(t *testing.T) {
	s, root := service(t)
	s.userHome = func() (string, error) { t.Fatal("project scope consulted user home"); return "", nil }
	if _, err := s.Run(context.Background(), root, false, Options{Instructions: true, Skills: true}); err != nil {
		t.Fatal(err)
	}
}

func TestSetupRejectsInvalidScopeAndIgnoredAgentFiles(t *testing.T) {
	root := t.TempDir()
	git := fakeGit{root: root, ignored: map[string]bool{"AGENTS.md": true}}
	s := NewService(git, workspace.NewService(git))
	if _, err := s.Run(context.Background(), root, false, Options{Instructions: true}); err == nil || !strings.Contains(err.Error(), "ignored") {
		t.Fatalf("expected ignore error: %v", err)
	}
	if _, err := s.Run(context.Background(), root, false, Options{Scope: "elsewhere"}); err == nil || !strings.Contains(err.Error(), "scope") {
		t.Fatalf("expected scope error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".dyad")); !os.IsNotExist(err) {
		t.Fatalf("invalid setup wrote workspace: %v", err)
	}
}

func TestSetupRejectsChangesSincePreview(t *testing.T) {
	s, root := service(t)
	options := Options{Instructions: true, Skills: true}
	preview, err := s.Run(context.Background(), root, true, options)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("# Added after preview\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	options.ExpectedPlan = preview.PlanDigest
	if _, err := s.Run(context.Background(), root, false, options); err == nil || !strings.Contains(err.Error(), "changed after preview") {
		t.Fatalf("expected stale preview error, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".dyad")); !os.IsNotExist(err) {
		t.Fatalf("stale preview changed workspace: %v", err)
	}
}

func TestSetupMCPPreflightsBothConfirmedDigestsBeforeAnyWrite(t *testing.T) {
	for _, stale := range []string{"workspace", "mcp"} {
		t.Run(stale, func(t *testing.T) {
			s, root := service(t)
			options := Options{Instructions: true, Skills: true}
			workspacePreview, err := s.Run(context.Background(), root, true, options)
			if err != nil {
				t.Fatal(err)
			}
			cursorPath := filepath.Join(root, ".cursor", "mcp.json")
			if stale == "mcp" {
				if err := os.MkdirAll(filepath.Dir(cursorPath), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(cursorPath, []byte(`{"mcpServers":{"other":{"command":"original"}}}`), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			mcpPreview, err := s.ConfigureMCP(context.Background(), root, "project", []string{"cursor"}, "dyad", true, "")
			if err != nil {
				t.Fatal(err)
			}
			if stale == "workspace" {
				if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("# user edit\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				if _, err := s.ConfigureMCP(context.Background(), root, "project", []string{"cursor"}, "dyad", true, mcpPreview.PlanDigest); err != nil {
					t.Fatal(err)
				}
				options.ExpectedPlan = workspacePreview.PlanDigest
				if _, err := s.Run(context.Background(), root, true, options); err == nil {
					t.Fatal("stale workspace confirmation was accepted")
				}
				if _, err := os.Stat(cursorPath); !os.IsNotExist(err) {
					t.Fatalf("MCP config changed after stale workspace confirmation: %v", err)
				}
			} else {
				concurrent := []byte(`{"mcpServers":{"other":{"command":"user edit"}}}`)
				if err := os.WriteFile(cursorPath, concurrent, 0o600); err != nil {
					t.Fatal(err)
				}
				if _, err := s.ConfigureMCP(context.Background(), root, "project", []string{"cursor"}, "dyad", true, mcpPreview.PlanDigest); err == nil {
					t.Fatal("stale MCP confirmation was accepted")
				}
				if _, err := os.Stat(filepath.Join(root, ".dyad")); !os.IsNotExist(err) {
					t.Fatalf("workspace changed after stale MCP confirmation: %v", err)
				}
				data, err := os.ReadFile(cursorPath)
				if err != nil || !bytes.Equal(data, concurrent) {
					t.Fatalf("concurrent MCP edit was changed: %s err=%v", data, err)
				}
			}
		})
	}
}

func TestUserScopeAllowsCodexHomeOutsideUserHome(t *testing.T) {
	s, root := service(t)
	base := t.TempDir()
	home := filepath.Join(base, "home")
	codexHome := filepath.Join(base, "other", "codex")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	s.userHome = func() (string, error) { return home, nil }
	s.userInstructions = func(string) (string, error) { return filepath.Join(codexHome, "AGENTS.md"), nil }
	options := Options{Scope: "user", Instructions: true, Skills: true}
	preview, err := s.Run(context.Background(), root, true, options)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fmtActions(preview.Actions), filepath.Join(codexHome, "AGENTS.md")) {
		t.Fatalf("wrong instruction path: %+v", preview)
	}
	if _, err := s.Run(context.Background(), root, false, options); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(codexHome, "AGENTS.md")); err != nil {
		t.Fatalf("Codex instructions: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".agents", "skills", "dyad-planning", "SKILL.md")); err != nil {
		t.Fatalf("user skill: %v", err)
	}
	if _, err := s.Run(context.Background(), root, false, Options{Scope: "user", Instructions: true, Skills: true, Update: true}); err != nil {
		t.Fatalf("user update: %v", err)
	}
}

func TestMCPClientCatalogAndProjectScopeLimits(t *testing.T) {
	s, _ := service(t)
	s.mcpLookPathFn = func(string) (string, error) { return "", os.ErrNotExist }
	clients, err := s.MCPClients("project")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"omp", "opencode", "claude", "codex", "pi", "agy", "cursor", "copilot", "zed"}
	if len(clients) != len(want) {
		t.Fatalf("catalog length=%d: %+v", len(clients), clients)
	}
	for i, client := range clients {
		if client.ID != want[i] {
			t.Fatalf("catalog[%d]=%q, want %q", i, client.ID, want[i])
		}
		unsupported := client.ID == "agy" || client.ID == "zed"
		if client.Supported == unsupported {
			t.Fatalf("%s supported=%t", client.ID, client.Supported)
		}
	}
	userClients, err := s.MCPClients("user")
	if err != nil {
		t.Fatal(err)
	}
	for _, client := range userClients {
		if !client.Supported {
			t.Fatalf("%s missing user-scope support", client.ID)
		}
	}
}

func TestMCPJSONConfigPreviewMergeRepeatAndConflict(t *testing.T) {
	s, root := service(t)
	path := filepath.Join(root, ".cursor", "mcp.json")
	original := []byte("{\n  // preserve this comment\n  \"other\": {\"enabled\": true},\n  \"mcpServers\": {\"dyad\": {\"command\": \"classic\", \"args\": [\"mcp\"]}}\n}\n")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	preview, err := s.ConfigureMCP(context.Background(), root, "project", []string{"cursor"}, "dyad", true, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Actions) != 1 || preview.Actions[0].Action != "add" {
		t.Fatalf("preview=%+v", preview)
	}
	afterPreview, _ := os.ReadFile(path)
	if !bytes.Equal(original, afterPreview) {
		t.Fatal("dry run changed existing config")
	}
	_, err = s.ConfigureMCP(context.Background(), root, "project", []string{"cursor"}, "dyad", false, preview.PlanDigest)
	if err != nil {
		t.Fatal(err)
	}
	merged, _ := os.ReadFile(path)
	if !bytes.Contains(merged, []byte("preserve this comment")) || !bytes.Contains(merged, []byte(`"other"`)) || !bytes.Contains(merged, []byte(`"dyad_workspace"`)) || !bytes.Contains(merged, []byte(`"dyad": {"command": "classic"`)) {
		t.Fatalf("merge lost content: %s", merged)
	}
	repeat, err := s.ConfigureMCP(context.Background(), root, "project", []string{"cursor"}, "dyad", false, "")
	if err != nil {
		t.Fatal(err)
	}
	if repeat.Actions[0].Action != "unchanged" {
		t.Fatalf("repeat=%+v", repeat)
	}
	beforeConflict := bytes.Clone(merged)
	if err := os.WriteFile(path, []byte(`{"mcpServers":{"dyad_workspace":{"command":"some-other-command","args":[]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfigureMCP(context.Background(), root, "project", []string{"cursor"}, "dyad", true, ""); err == nil {
		t.Fatal("conflicting entry was accepted")
	}
	unchangedConflict, _ := os.ReadFile(path)
	if bytes.Equal(beforeConflict, unchangedConflict) {
		t.Fatal("conflict fixture was not installed")
	}
}

func TestMCPPreflightsAllClientsAndPreservesCodexTOML(t *testing.T) {
	s, root := service(t)
	codex := filepath.Join(root, ".codex", "config.toml")
	original := []byte("# user comment\n[other]\nvalue = true\n\n[mcp_servers.dyad]\ncommand = \"classic\"\nargs = [\"mcp\"]\n")
	if err := os.MkdirAll(filepath.Dir(codex), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(codex, original, 0o600); err != nil {
		t.Fatal(err)
	}
	conflict := filepath.Join(root, ".cursor", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(conflict), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(conflict, []byte(`{"mcpServers":{"dyad_workspace":{"command":"edited","args":[]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfigureMCP(context.Background(), root, "project", []string{"codex", "cursor"}, "dyad", false, ""); err == nil {
		t.Fatal("expected a preflight conflict")
	}
	if after, _ := os.ReadFile(codex); !bytes.Equal(after, original) {
		t.Fatalf("codex was written before conflict: %s", after)
	}
	if err := os.Remove(conflict); err != nil {
		t.Fatal(err)
	}
	result, err := s.ConfigureMCP(context.Background(), root, "project", []string{"codex"}, "dyad", false, "")
	if err != nil {
		t.Fatal(err)
	}
	if result.Actions[0].Action != "add" {
		t.Fatalf("action=%+v", result.Actions)
	}
	after, _ := os.ReadFile(codex)
	if !bytes.HasPrefix(after, original) || !bytes.Contains(after, []byte("[mcp_servers.dyad_workspace]")) || !bytes.Contains(after, []byte("[mcp_servers.dyad]")) {
		t.Fatalf("TOML not appended safely: %s", after)
	}
}

func TestMCPUnsupportedProjectAndUserScopePaths(t *testing.T) {
	s, root := service(t)
	home := t.TempDir()
	s.userHome = func() (string, error) { return home, nil }
	s.mcpEnv = func(key string) string { return "" }
	project, err := s.ConfigureMCP(context.Background(), root, "project", []string{"agy", "zed"}, "dyad", true, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(project.Actions) != 0 || len(project.Notes) != 2 {
		t.Fatalf("unsupported project preview=%+v", project)
	}
	user, err := s.ConfigureMCP(context.Background(), root, "user", []string{"agy", "zed"}, "dyad", true, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(user.Actions) != 2 {
		t.Fatalf("user preview=%+v", user)
	}
	for _, action := range user.Actions {
		if !strings.HasPrefix(action.Path, home) {
			t.Fatalf("user path escaped temp home: %+v", action)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".gemini")); !os.IsNotExist(err) {
		t.Fatalf("user dry run wrote config: %v", err)
	}
}

func TestMCPProjectScopeRejectsSymlinkTargetsAndParents(t *testing.T) {
	for _, target := range []string{"target", "parent"} {
		t.Run(target, func(t *testing.T) {
			s, root := service(t)
			outside := t.TempDir()
			outsideConfig := filepath.Join(outside, "mcp.json")
			original := []byte(`{"keep":true}`)
			if err := os.WriteFile(outsideConfig, original, 0o640); err != nil {
				t.Fatal(err)
			}
			if target == "target" {
				if err := os.MkdirAll(filepath.Join(root, ".cursor"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outsideConfig, filepath.Join(root, ".cursor", "mcp.json")); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Symlink(outside, filepath.Join(root, ".cursor")); err != nil {
				t.Fatal(err)
			}
			if _, err := s.ConfigureMCP(context.Background(), root, "project", []string{"cursor"}, "dyad", false, ""); err == nil {
				t.Fatal("expected symlinked project config to be rejected")
			}
			data, err := os.ReadFile(outsideConfig)
			if err != nil || !bytes.Equal(data, original) {
				t.Fatalf("outside config changed: %s err=%v", data, err)
			}
		})
	}
}

func TestMCPStalePreviewPreservesConcurrentConfigAndOtherClients(t *testing.T) {
	s, root := service(t)
	cursor := filepath.Join(root, ".cursor", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(cursor), 0o755); err != nil {
		t.Fatal(err)
	}
	original := []byte(`{"mcpServers":{"other":{"command":"keep"}}}`)
	if err := os.WriteFile(cursor, original, 0o640); err != nil {
		t.Fatal(err)
	}
	preview, err := s.ConfigureMCP(context.Background(), root, "project", []string{"codex", "cursor"}, "dyad", true, "")
	if err != nil {
		t.Fatal(err)
	}
	concurrent := []byte(`{"mcpServers":{"other":{"command":"user-edit"}}}`)
	if err := os.WriteFile(cursor, concurrent, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(cursor, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfigureMCP(context.Background(), root, "project", []string{"codex", "cursor"}, "dyad", false, preview.PlanDigest); err == nil {
		t.Fatal("expected concurrent edit to stale the plan")
	}
	if _, err := os.Stat(filepath.Join(root, ".codex", "config.toml")); !os.IsNotExist(err) {
		t.Fatalf("other client was written despite stale preview: %v", err)
	}
	data, err := os.ReadFile(cursor)
	info, statErr := os.Stat(cursor)
	if err != nil || statErr != nil || !bytes.Equal(data, concurrent) {
		t.Fatalf("concurrent config was not preserved: %s err=%v stat=%v", data, err, statErr)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("concurrent mode changed: %o", info.Mode().Perm())
	}
}

func TestMCPWriteFailurePreservesExistingBytesAndMode(t *testing.T) {
	rootPath := t.TempDir()
	path := filepath.Join(rootPath, ".cursor", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	original := []byte("{\n  // preserve on failure\n  \"mcpServers\": {\"other\": {\"command\": \"keep\"}}\n}\n")
	if err := os.WriteFile(path, original, 0o640); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	location := projectMCPPath(rootPath, filepath.Join(".cursor", "mcp.json"))
	var cursor mcpAgent
	for _, spec := range mcpCatalog {
		if spec.id == "cursor" {
			cursor = spec
			break
		}
	}
	plan, err := planMCPFile(root, location, cursor, "dyad")
	if err != nil {
		t.Fatal(err)
	}
	commitFailure := fmt.Errorf("injected commit I/O failure")
	err = safeWriteMCPWithCommit(plan, func(*os.Root, string, string, bool) error { return commitFailure })
	if err != commitFailure {
		t.Fatalf("expected injected write failure, got %v", err)
	}
	data, err := os.ReadFile(path)
	info, statErr := os.Stat(path)
	if err != nil || statErr != nil || !bytes.Equal(data, original) {
		t.Fatalf("write failure changed existing bytes: %s err=%v stat=%v", data, err, statErr)
	}
	if info.Mode().Perm() != 0o640 {
		t.Fatalf("write failure changed existing mode: %o", info.Mode().Perm())
	}
}

func TestMCPNativeCLIUnavailablePreviewIsExplicitAndWriteFree(t *testing.T) {
	for _, test := range []struct{ client, scope string }{{"opencode", "project"}, {"claude", "project"}, {"copilot", "user"}} {
		t.Run(test.client+"/"+test.scope, func(t *testing.T) {
			s, root := service(t)
			home := t.TempDir()
			s.userHome = func() (string, error) { return home, nil }
			s.mcpEnv = func(string) string { return "" }
			s.mcpLookPathFn = func(string) (string, error) { return "", fmt.Errorf("not installed") }
			preview, err := s.ConfigureMCP(context.Background(), root, test.scope, []string{test.client}, "dyad", true, "")
			if err != nil {
				t.Fatal(err)
			}
			if len(preview.Actions) != 1 || preview.Actions[0].Action != "unavailable" || len(preview.Notes) == 0 {
				t.Fatalf("missing actionable limitation: %+v", preview)
			}
			if _, err := os.Stat(preview.Actions[0].Path); !os.IsNotExist(err) {
				t.Fatalf("native CLI preview wrote configuration: %v", err)
			}
		})
	}
}

func TestMCPConfiguresEveryProjectSupportedClientInTemporaryWorkspace(t *testing.T) {
	s, root := service(t)
	s.mcpLookPathFn = func(name string) (string, error) { return "/mock/" + name, nil }
	var cliCalls []string
	s.mcpRunFn = func(_ context.Context, dir string, name string, args []string, env map[string]string) ([]byte, error) {
		cliCalls = append(cliCalls, name)
		return writeMockMCPCLIConfig(t, dir, name, args, env)
	}
	ids := []string{"omp", "opencode", "claude", "codex", "pi", "cursor", "copilot"}
	result, err := s.ConfigureMCP(context.Background(), root, "project", ids, "dyad", false, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Actions) != len(ids) {
		t.Fatalf("actions=%+v", result.Actions)
	}
	for _, action := range result.Actions {
		if !strings.HasPrefix(action.Path, root) {
			t.Fatalf("client path escaped fixture: %+v", action)
		}
		data, err := os.ReadFile(action.Path)
		if err != nil {
			t.Fatalf("%s config: %v", action.Client, err)
		}
		if !bytes.Contains(data, []byte("dyad")) || !bytes.Contains(data, []byte("mcp")) {
			t.Fatalf("%s config missing server entry: %s", action.Client, data)
		}
	}
	if len(cliCalls) != 2 || cliCalls[0] != "opencode" || cliCalls[1] != "claude" {
		t.Fatalf("native client CLI calls=%v", cliCalls)
	}
}

func writeMockMCPCLIConfig(t *testing.T, dir, name string, args []string, env map[string]string) ([]byte, error) {
	t.Helper()
	var path, container string
	var entry map[string]any
	command := args[len(args)-2]
	switch name {
	case "opencode":
		container = "mcp/servers"
		entry = openCodeMCPEntry(command)
		path = filepath.Join(dir, "opencode.json")
		for _, arg := range args {
			if arg == "--global" {
				path = filepath.Join(env["XDG_CONFIG_HOME"], "opencode", "opencode.json")
			}
		}
	case "claude":
		container = "mcpServers"
		entry = stdioMCPEntry(command)
		path = filepath.Join(dir, ".mcp.json")
	default:
		return nil, fmt.Errorf("unexpected client %q", name)
	}
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	merged, err := mergeMCPJSON(data, container, entry, "")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, merged, 0o600); err != nil {
		return nil, err
	}
	return nil, nil
}

func TestMCPUsesNativeClientCLIForOwnedFormats(t *testing.T) {
	s, root := service(t)
	s.mcpLookPathFn = func(name string) (string, error) { return "/mock/" + name, nil }
	var gotName, gotDir string
	var gotArgs []string
	cliCalls := 0
	s.mcpRunFn = func(_ context.Context, dir, name string, args []string, env map[string]string) ([]byte, error) {
		cliCalls++
		gotName, gotDir, gotArgs = name, dir, args
		return writeMockMCPCLIConfig(t, dir, name, args, env)
	}
	if err := os.WriteFile(filepath.Join(root, "opencode.json"), []byte("{\n  // keep this comment\n  \"mcp\": {\"servers\": {\"dyad\": {\"type\": \"local\", \"command\": [\"dyad-classic\", \"mcp\"]}}}\n}\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	preview, err := s.ConfigureMCP(context.Background(), root, "project", []string{"opencode"}, "dyad-bin", true, "")
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.ConfigureMCP(context.Background(), root, "project", []string{"opencode"}, "dyad-bin", false, preview.PlanDigest)
	if err != nil {
		t.Fatal(err)
	}
	if result.Actions[0].Action != "verified" || gotName != "opencode" || gotDir == root || strings.Join(gotArgs, " ") != "mcp add dyad_workspace -- dyad-bin mcp" {
		t.Fatalf("result=%+v cli=%s %v dir=%s", result, gotName, gotArgs, gotDir)
	}
	result, err = s.ConfigureMCP(context.Background(), root, "project", []string{"opencode"}, "dyad-bin", false, "")
	if err != nil {
		t.Fatal(err)
	}
	if result.Actions[0].Action != "unchanged" || cliCalls != 1 {
		t.Fatalf("repeat update should preserve and verify native config: %+v", result)
	}
	data, err := os.ReadFile(filepath.Join(root, "opencode.json"))
	if err != nil || !bytes.Contains(data, []byte(`"dyad"`)) || !bytes.Contains(data, []byte(`"dyad_workspace"`)) || !bytes.Contains(data, []byte("keep this comment")) {
		t.Fatalf("Classic and new entries did not coexist: %s err=%v", data, err)
	}
	info, err := os.Stat(filepath.Join(root, "opencode.json"))
	if err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("existing config mode was not preserved: info=%v err=%v", info, err)
	}
}

func TestMCPFindsExistingEntryAcrossOpenCodeConfigVariants(t *testing.T) {
	s, root := service(t)
	jsonPath := filepath.Join(root, "opencode.json")
	jsoncPath := filepath.Join(root, "opencode.jsonc")
	if err := os.WriteFile(jsonPath, []byte(`{"mcp":{"other":{"type":"local"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jsoncPath, []byte(`{"mcp":{"servers":{"dyad_workspace":{"type":"local","command":["dyad","mcp"]},"dyad":{"type":"local","command":["classic","mcp"]}}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s.mcpLookPathFn = func(string) (string, error) { t.Fatal("idempotent config should not need a CLI"); return "", nil }
	result, err := s.ConfigureMCP(context.Background(), root, "project", []string{"opencode"}, "dyad", false, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Actions) != 1 || result.Actions[0].Action != "unchanged" || result.Actions[0].Path != jsoncPath {
		t.Fatalf("result=%+v", result)
	}
	data, _ := os.ReadFile(jsonPath)
	if !bytes.Contains(data, []byte(`"other"`)) {
		t.Fatalf("unrelated config changed: %s", data)
	}
}

func TestMigrationReplacesRecognizedClassicFiles(t *testing.T) {
	s, root := service(t)
	oldInstructions, err := os.ReadFile("testdata/classic-instructions.txt")
	if err != nil {
		t.Fatal(err)
	}
	original := append(append([]byte("project guidance\n\n"), oldInstructions...), []byte("other guidance\n")...)
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), original, 0644); err != nil {
		t.Fatal(err)
	}
	for _, base := range []string{".agents/skills", ".claude/skills"} {
		for _, name := range []string{"dyad-planning", "dyad-migration"} {
			data, err := os.ReadFile("testdata/" + name + ".txt")
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(root, base, name)
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), data, 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
	options := Options{Instructions: true, Skills: true, Migrating: true}
	preview, err := s.Run(context.Background(), root, true, options)
	if err != nil {
		t.Fatal(err)
	}
	unchanged, _ := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if !bytes.Equal(unchanged, original) {
		t.Fatal("preview modified instructions")
	}
	if err := os.Mkdir(filepath.Join(root, ".dyad"), 0755); err != nil {
		t.Fatal(err)
	}
	options.ExpectedPlan = preview.PlanDigest
	if _, err := s.Run(context.Background(), root, false, options); err != nil {
		t.Fatal(err)
	}
	actual, _ := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if string(actual) != "project guidance\n\n"+instructions+"other guidance\n" {
		t.Fatalf("incorrect instruction replacement: %s", actual)
	}
	for _, base := range []string{".agents/skills", ".claude/skills"} {
		data, err := os.ReadFile(filepath.Join(root, base, "dyad-planning", "SKILL.md"))
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte("start_task")) {
			t.Fatal("Classic skill was not replaced")
		}
	}
}

func TestMigrationRejectsModifiedClassicContent(t *testing.T) {
	s, root := service(t)
	old, err := os.ReadFile("testdata/classic-instructions.txt")
	if err != nil {
		t.Fatal(err)
	}
	old = bytes.Replace(old, []byte("local project task ledger"), []byte("customized task ledger"), 1)
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), old, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Run(context.Background(), root, true, Options{Instructions: true, Migrating: true}); err == nil {
		t.Fatal("modified Classic instructions were accepted")
	}
	got, _ := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if !bytes.Equal(got, old) {
		t.Fatal("preview changed customized instructions")
	}
}
