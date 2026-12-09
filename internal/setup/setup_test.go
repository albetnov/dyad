package setup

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
