package setup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	indexsqlite "github.com/albetnov/dyad/internal/index/sqlite"
	"github.com/albetnov/dyad/internal/workspace"
	"github.com/google/uuid"
	"github.com/pelletier/go-toml/v2"
)

func TestTeardownPreviewApplyIsolationAndIdempotence(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(t.TempDir(), "cache")
	t.Setenv("XDG_CACHE_HOME", cache)
	git := fakeGit{root: root}
	service := NewService(git, workspace.NewService(git))
	service.userHome = func() (string, error) { return root, nil }
	if err := os.MkdirAll(filepath.Join(root, ".dyad", "tasks"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTeardownWorkspaceManifest(t, root)
	if err := os.WriteFile(filepath.Join(root, ".dyad", "tasks", "source.md"), []byte("authoritative"), 0o600); err != nil {
		t.Fatal(err)
	}
	indexPath, err := indexsqlite.PathForWorktree(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(indexPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(indexPath, []byte("derived"), 0o600); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(cache, "dyad", "new", "index", "other", "index.sqlite")
	if err := os.MkdirAll(filepath.Dir(other), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte("other worktree"), 0o600); err != nil {
		t.Fatal(err)
	}
	preview, err := service.Teardown(context.Background(), root, true, TeardownOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if preview.PlanDigest == "" || len(preview.Actions) != 2 {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	if _, err := os.Stat(filepath.Join(root, ".dyad", "tasks", "source.md")); err != nil {
		t.Fatalf("preview changed source: %v", err)
	}
	if _, err := os.Stat(indexPath); err != nil {
		t.Fatalf("preview changed index: %v", err)
	}
	if _, err := service.Teardown(context.Background(), root, false, TeardownOptions{ExpectedPlan: "stale"}); err == nil || !strings.Contains(err.Error(), "changed after preview") {
		t.Fatalf("stale plan error=%v", err)
	}
	if _, err := service.Teardown(context.Background(), root, false, TeardownOptions{ExpectedPlan: preview.PlanDigest}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(root, ".dyad"), filepath.Dir(indexPath)} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("target remains %s: %v", path, err)
		}
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("other worktree cache removed: %v", err)
	}
	again, err := service.Teardown(context.Background(), root, false, TeardownOptions{})
	if err != nil {
		t.Fatalf("idempotent teardown: %v", err)
	}
	if len(again.Actions) != 0 {
		t.Fatalf("repeat found actions: %+v", again.Actions)
	}
}

func TestTeardownRejectsIndexHashSymlinkWithoutTouchingExternalTarget(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(t.TempDir(), "cache")
	t.Setenv("XDG_CACHE_HOME", cache)
	if err := os.MkdirAll(filepath.Join(root, ".dyad"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTeardownWorkspaceManifest(t, root)
	outside := t.TempDir()
	sentinel := filepath.Join(outside, "sentinel")
	if err := os.WriteFile(sentinel, []byte("external target"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, indexDir, err := indexsqlite.WorktreeIndexLocation(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(indexDir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, indexDir); err != nil {
		t.Fatal(err)
	}
	git := fakeGit{root: root}
	s := NewService(git, workspace.NewService(git))
	if _, err := s.Teardown(context.Background(), root, true, TeardownOptions{}); err == nil {
		t.Fatal("preview accepted a symlink at the hashed index path")
	}
	if _, err := s.Teardown(context.Background(), root, false, TeardownOptions{}); err == nil {
		t.Fatal("apply accepted a symlink at the hashed index path")
	}
	if data, err := os.ReadFile(sentinel); err != nil || string(data) != "external target" {
		t.Fatalf("external target changed: %q err=%v", data, err)
	}
	if _, err := os.Stat(filepath.Join(root, ".dyad", "manifest.yaml")); err != nil {
		t.Fatalf("workspace changed despite unsafe index target: %v", err)
	}
}

func TestTeardownBlocksLegacyLedgerAndUnidentifiedDyadDirectory(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{name: "legacy raw mirror", files: map[string]string{"ledger": "classic raw data", "manifest.yaml": "schema: dyad/workspace@1\nid: 0190a219-7c00-7000-8000-000000000041\ncreated_at: \"2026-12-09T00:00:00Z\"\n"}, want: "legacy Classic raw mirror"},
		{name: "legacy only", files: map[string]string{"ledger": "incomplete classic raw data"}, want: "legacy Classic raw mirror"},
		{name: "unidentified directory", files: map[string]string{"notes.txt": "user data"}, want: "cannot identify this directory safely"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			s, root := service(t)
			t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
			for name, content := range test.files {
				path := filepath.Join(root, ".dyad", name)
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			before := snapshotTree(t, filepath.Join(root, ".dyad"))
			preview, err := s.Teardown(context.Background(), root, true, TeardownOptions{})
			if err != nil || !strings.Contains(strings.Join(preview.Conflicts, " "), test.want) {
				t.Fatalf("preview=%+v err=%v", preview, err)
			}
			if _, err := s.Teardown(context.Background(), root, false, TeardownOptions{ExpectedPlan: preview.PlanDigest}); err == nil {
				t.Fatal("apply removed an unrecognized or legacy directory")
			}
			if after := snapshotTree(t, filepath.Join(root, ".dyad")); !reflect.DeepEqual(before, after) {
				t.Fatalf("blocked teardown changed .dyad contents: before=%v after=%v", before, after)
			}
		})
	}
}

func TestRemoveTreeGuardedQuarantinesAndVerifiesDirectorySwaps(t *testing.T) {
	tests := []struct {
		name       string
		makeSwap   func(t *testing.T, target, outside string)
		verifySwap func(t *testing.T, target, outside string)
	}{
		{
			name: "ordinary directory replacement",
			makeSwap: func(t *testing.T, target, _ string) {
				moved := target + ".reviewed"
				if err := os.Rename(target, moved); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(target, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(target, "unreviewed"), []byte("keep"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			verifySwap: func(t *testing.T, target, _ string) {
				data, err := os.ReadFile(filepath.Join(target, "unreviewed"))
				if err != nil || string(data) != "keep" {
					t.Fatalf("replacement was removed: %q err=%v", data, err)
				}
			},
		},
		{
			name: "symlink replacement",
			makeSwap: func(t *testing.T, target, outside string) {
				if err := os.RemoveAll(target); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, target); err != nil {
					t.Fatal(err)
				}
			},
			verifySwap: func(t *testing.T, _, outside string) {
				data, err := os.ReadFile(filepath.Join(outside, "sentinel"))
				if err != nil || string(data) != "outside" {
					t.Fatalf("symlink target changed: %q err=%v", data, err)
				}
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			target := filepath.Join(root, "target")
			if err := os.Mkdir(target, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(target, "reviewed"), []byte("reviewed"), 0o600); err != nil {
				t.Fatal(err)
			}
			outside := t.TempDir()
			if err := os.WriteFile(filepath.Join(outside, "sentinel"), []byte("outside"), 0o600); err != nil {
				t.Fatal(err)
			}
			planned, found, err := planTree(root, target, "remove")
			if err != nil || !found {
				t.Fatalf("plan=%+v found=%v err=%v", planned, found, err)
			}
			err = removeTreeGuardedWithHooks(planned, func() error {
				test.makeSwap(t, target, outside)
				return nil
			}, nil)
			if err == nil {
				t.Fatalf("swap error=%v", err)
			}
			test.verifySwap(t, target, outside)
		})
	}
}

func TestRemoveTreeGuardedPreservesQuarantineWhenTargetIsRecreated(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "reviewed"), []byte("reviewed"), 0o600); err != nil {
		t.Fatal(err)
	}
	planned, found, err := planTree(root, target, "remove")
	if err != nil || !found {
		t.Fatalf("plan=%+v found=%v err=%v", planned, found, err)
	}
	err = removeTreeGuardedWithHooks(planned, nil, func() error {
		if err := os.Mkdir(target, 0o700); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(target, "concurrent"), []byte("keep"), 0o600)
	})
	if err == nil || !strings.Contains(err.Error(), "concurrently recreated") {
		t.Fatalf("recreation error=%v", err)
	}
	if data, err := os.ReadFile(filepath.Join(target, "concurrent")); err != nil || string(data) != "keep" {
		t.Fatalf("concurrent recreation changed: %q err=%v", data, err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	foundQuarantine := false
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".dyad-teardown-") {
			foundQuarantine = true
			if data, err := os.ReadFile(filepath.Join(root, entry.Name(), "reviewed")); err != nil || string(data) != "reviewed" {
				t.Fatalf("reviewed tree was not preserved in quarantine: %q err=%v", data, err)
			}
		}
	}
	if !foundQuarantine {
		t.Fatal("reviewed tree was not retained after concurrent recreation")
	}
}

func TestRemoveTreeGuardedQuarantineCollisionDoesNotOverwrite(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "reviewed"), []byte("reviewed"), 0o600); err != nil {
		t.Fatal(err)
	}
	collisionID, err := uuid.Parse("0190a219-7c00-7000-8000-000000000051")
	if err != nil {
		t.Fatal(err)
	}
	secondID, err := uuid.Parse("0190a219-7c00-7000-8000-000000000052")
	if err != nil {
		t.Fatal(err)
	}
	collision := filepath.Join(root, ".dyad-teardown-"+collisionID.String())
	if err := os.Mkdir(collision, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(collision, "keep"), []byte("collision"), 0o600); err != nil {
		t.Fatal(err)
	}
	planned, found, err := planTree(root, target, "remove")
	if err != nil || !found {
		t.Fatalf("plan=%+v found=%v err=%v", planned, found, err)
	}
	ids := []uuid.UUID{collisionID, secondID}
	index := 0
	newID := func() (uuid.UUID, error) {
		id := ids[index]
		index++
		return id, nil
	}
	if err := removeTreeGuardedWithNameGenerator(planned, nil, nil, newID); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(collision, "keep")); err != nil || string(data) != "collision" {
		t.Fatalf("collision target was overwritten: %q err=%v", data, err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("reviewed target remains after successful quarantine: %v", err)
	}
}

func TestTeardownQuarantineCapabilityFailurePrecedesOptionalConfigChanges(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, ".dyad")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "reviewed"), []byte("workspace"), 0o600); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(root, "AGENTS.md")
	if err := os.WriteFile(config, []byte("owned configuration"), 0o600); err != nil {
		t.Fatal(err)
	}
	planned, found, err := planTree(root, target, "remove")
	if err != nil || !found {
		t.Fatalf("plan=%+v found=%v err=%v", planned, found, err)
	}
	err = preflightTeardownTreeRenamesWith([]teardownTree{planned}, func(string, string, string, os.FileInfo) error {
		return errors.New("atomic no-replace unsupported by test filesystem")
	})
	if err == nil || !strings.Contains(err.Error(), "no teardown targets were changed") {
		t.Fatalf("capability error=%v", err)
	}
	if data, err := os.ReadFile(config); err != nil || string(data) != "owned configuration" {
		t.Fatalf("optional configuration changed before preflight: %q err=%v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(target, "reviewed")); err != nil || string(data) != "workspace" {
		t.Fatalf("workspace changed before preflight: %q err=%v", data, err)
	}
}

func TestSetupThenTeardownSmoke(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
	git := fakeGit{root: root}
	workspaceService := workspace.NewService(git)
	if _, err := workspaceService.Init(context.Background(), root, false); err != nil {
		t.Fatal(err)
	}
	s := NewService(git, workspaceService)
	s.skillFiles = dyadSkillFixture()
	s.userHome = func() (string, error) { return root, nil }
	if _, err := s.Run(context.Background(), root, false, Options{Instructions: true, Skills: true}); err != nil {
		t.Fatal(err)
	}
	preview, err := s.Teardown(context.Background(), root, true, TeardownOptions{RemoveAll: true})
	if err != nil || len(preview.Conflicts) != 0 {
		t.Fatalf("setup-to-teardown preview=%+v err=%v", preview, err)
	}
	if _, err := s.Teardown(context.Background(), root, false, TeardownOptions{RemoveAll: true, ExpectedPlan: preview.PlanDigest}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".dyad")); !os.IsNotExist(err) {
		t.Fatalf("workspace remained after setup-to-teardown smoke: %v", err)
	}
}

func TestTeardownRemovesOnlySetupOwnedFilesAndRecognizedMCPEntries(t *testing.T) {
	s, root := service(t)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
	agents := []byte("# Keep this user section\n")
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), agents, 0o600); err != nil {
		t.Fatal(err)
	}
	preexisting := dyadSkillFixture()["dyad/SKILL.md"].Data
	preexistingPath := filepath.Join(root, ".agents", "skills", "dyad", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(preexistingPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(preexistingPath, preexisting, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Run(context.Background(), root, false, Options{Instructions: true, Skills: true}); err != nil {
		t.Fatal(err)
	}
	manifestBytes, err := os.ReadFile(filepath.Join(root, manifestPath))
	if err != nil {
		t.Fatal(err)
	}
	var installed manifest
	if err := json.Unmarshal(manifestBytes, &installed); err != nil {
		t.Fatal(err)
	}
	if !installed.Owned["AGENTS.md"] || installed.Owned[".agents/skills/dyad/SKILL.md"] {
		t.Fatalf("incorrect setup ownership metadata: %+v", installed.Owned)
	}
	retiredPath := ".agents/skills/dyad-planning/SKILL.md"
	retiredBytes := []byte("previous setup-owned skill\n")
	if err := os.MkdirAll(filepath.Dir(filepath.Join(root, retiredPath)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, retiredPath), retiredBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	retiredUserFile := filepath.Join(root, ".agents/skills/dyad-planning/notes.md")
	if err := os.WriteFile(retiredUserFile, []byte("user-owned note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	installed.Files[retiredPath] = digest(retiredBytes)
	installed.Owned[retiredPath] = true
	updatedManifest, err := json.MarshalIndent(installed, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, manifestPath), append(updatedManifest, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".cursor"), 0o755); err != nil {
		t.Fatal(err)
	}
	cursor := filepath.Join(root, ".cursor", "mcp.json")
	if err := os.WriteFile(cursor, []byte(`{/* preserve this user comment */"mcpServers":{"dyad_workspace":{"type":"stdio","command":"dyad","args":["mcp"]},"dyad":{"command":"classic"},"other":{"command":"keep"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	codex := filepath.Join(root, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(codex), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(codex, []byte("[mcp_servers.dyad]\ncommand = \"classic\"\nargs = [\"mcp\"]\n\n[mcp_servers.dyad_workspace]\ncommand = \"dyad\"\nargs = [\"mcp\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	preview, err := s.Teardown(context.Background(), root, true, TeardownOptions{RemoveAll: true, Scope: "project"})
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Conflicts) != 0 {
		t.Fatalf("unexpected preview conflicts: %v", preview.Conflicts)
	}
	if len(preview.Actions) < 6 {
		t.Fatalf("preview omitted cleanup targets: %+v", preview.Actions)
	}
	if data, _ := os.ReadFile(cursor); !strings.Contains(string(data), `"dyad_workspace"`) {
		t.Fatal("preview removed MCP configuration")
	}
	if _, err := s.Teardown(context.Background(), root, false, TeardownOptions{RemoveAll: true, Scope: "project", ExpectedPlan: preview.PlanDigest}); err != nil {
		t.Fatal(err)
	}
	agentsAfter, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if err != nil || string(agentsAfter) != string(agents) {
		t.Fatalf("user instructions changed: %q err=%v", agentsAfter, err)
	}
	if data, err := os.ReadFile(preexistingPath); err != nil || !bytes.Equal(data, preexisting) {
		t.Fatalf("pre-existing skill removed: err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".agents", "skills", "dyad", "references", "init.md")); !os.IsNotExist(err) {
		t.Fatalf("setup-installed skill reference remains: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, retiredPath)); !os.IsNotExist(err) {
		t.Fatalf("retired setup-owned skill remains: %v", err)
	}
	if data, err := os.ReadFile(retiredUserFile); err != nil || string(data) != "user-owned note\n" {
		t.Fatalf("user file in retired skill directory changed: %q err=%v", data, err)
	}
	var cursorDoc map[string]any
	cursorData, err := os.ReadFile(cursor)
	if err != nil || func() error {
		var parseErr error
		cursorDoc, parseErr = decodeMCPJSONObject(cursorData)
		return parseErr
	}() != nil {
		t.Fatalf("invalid cursor config: %s err=%v", cursorData, err)
	}
	if !bytes.Contains(cursorData, []byte("preserve this user comment")) {
		t.Fatal("unrelated JSONC comment was removed")
	}
	if _, ok := cursorDoc["mcpServers"].(map[string]any)["dyad_workspace"]; ok {
		t.Fatal("Dyad MCP registration remains")
	}
	if _, ok := cursorDoc["mcpServers"].(map[string]any)["dyad"]; !ok {
		t.Fatal("Classic MCP registration was removed")
	}
	if _, ok := cursorDoc["mcpServers"].(map[string]any)["other"]; !ok {
		t.Fatal("unrelated MCP server was removed")
	}
	codexBytes, err := os.ReadFile(codex)
	if err != nil {
		t.Fatal(err)
	}
	var codexDoc map[string]any
	if err := toml.Unmarshal(codexBytes, &codexDoc); err != nil {
		t.Fatal(err)
	}
	entries := codexDoc["mcp_servers"].(map[string]any)
	if _, ok := entries["dyad_workspace"]; ok {
		t.Fatal("Codex Dyad entry remains")
	}
	if _, ok := entries["dyad"]; !ok {
		t.Fatal("Codex Classic entry was removed")
	}
}

func TestTeardownMCPRecognizesEverySupportedClientWithoutItsBinary(t *testing.T) {
	for _, scope := range []MCPScope{MCPProject, MCPUser} {
		for _, spec := range mcpCatalog {
			if !spec.supports(scope) {
				continue
			}
			t.Run(string(scope)+"/"+spec.id, func(t *testing.T) {
				rootPath := t.TempDir()
				home := t.TempDir()
				s, _ := service(t)
				s.git = fakeGit{root: rootPath}
				s.workspace = workspace.NewService(s.git)
				s.userHome = func() (string, error) { return home, nil }
				s.mcpEnv = func(key string) string {
					if key == "XDG_CONFIG_HOME" {
						return filepath.Join(home, "config")
					}
					return ""
				}
				s.mcpLookPathFn = func(string) (string, error) { return "", os.ErrNotExist }
				location, err := spec.paths(s, scope, rootPath)
				if err != nil {
					t.Fatal(err)
				}
				anchor, err := anchorMCPLocation(location)
				if err != nil {
					t.Fatal(err)
				}
				for _, rel := range anchor.paths {
					path := filepath.Join(anchor.root, rel)
					if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
						t.Fatal(err)
					}
					var data []byte
					if spec.toml {
						data, err = mergeMCPToml([]byte("[mcp_servers.keep]\ncommand = \"stay\"\nargs = []\n"), spec.container, "dyad")
					} else {
						data, err = mergeMCPJSON([]byte(`{"keep":{"command":"stay"}}`), spec.container, spec.entry("dyad"), spec.schema)
					}
					if err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(path, data, 0o600); err != nil {
						t.Fatal(err)
					}
				}
				files, _, conflicts, _, err := s.planMCPTeardown(rootPath, scope)
				if err != nil || len(conflicts) != 0 || len(files) != len(anchor.paths) {
					t.Fatalf("files=%+v conflicts=%v err=%v", files, conflicts, err)
				}
				for _, file := range files {
					root, err := os.OpenRoot(file.rootPath)
					if err != nil {
						t.Fatal(err)
					}
					if err := applyTeardownFile(file); err != nil {
						_ = root.Close()
						t.Fatal(err)
					}
					after, err := root.ReadFile(file.rootRel)
					_ = root.Close()
					if err != nil {
						t.Fatal(err)
					}
					present, _, err := existingMCPEntry(spec, after)
					if err != nil || present {
						t.Fatalf("registration remains in %s: present=%t err=%v", file.path, present, err)
					}
				}
			})
		}
	}
}

func TestTeardownEditedSetupAndMCPEntriesFailClosed(t *testing.T) {
	s, root := service(t)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
	if _, err := s.Run(context.Background(), root, false, Options{Instructions: true, Skills: true}); err != nil {
		t.Fatal(err)
	}
	agentsPath := filepath.Join(root, "AGENTS.md")
	if err := os.WriteFile(agentsPath, bytes.Replace([]byte(instructions), []byte("## Dyad"), []byte("## User Edited"), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".cursor"), 0o755); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(root, ".cursor", "mcp.json")
	if err := os.WriteFile(config, []byte(`{"mcpServers":{"dyad_workspace":{"command":"user-edited","args":["mcp"]},"keep":{"command":"stay"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	preview, err := s.Teardown(context.Background(), root, true, TeardownOptions{RemoveAll: true})
	if err != nil || len(preview.Conflicts) != 2 {
		t.Fatalf("preview=%+v err=%v", preview, err)
	}
	if _, err := s.Teardown(context.Background(), root, false, TeardownOptions{RemoveAll: true, ExpectedPlan: preview.PlanDigest}); err == nil {
		t.Fatal("apply ignored cleanup conflicts")
	}
	if _, err := os.Stat(filepath.Join(root, ".dyad", "setup.json")); err != nil {
		t.Fatalf("conflict removed ownership metadata: %v", err)
	}
	if data, _ := os.ReadFile(config); !strings.Contains(string(data), "user-edited") {
		t.Fatal("conflicting MCP entry was changed")
	}
}

func TestTeardownPreservesCommentsEditedInsideMCPEntry(t *testing.T) {
	commented := []byte(`{"mcpServers":{"dyad_workspace":{/* user note */"type":"stdio","command":"dyad","args":["mcp"]},"keep":{"command":"stay"}}}`)
	present, entry, err := existingMCPEntry(mcpAgent{container: "mcpServers"}, commented)
	if err != nil || !present || !equalMCP(entry, stdioMCPEntry("dyad")) {
		t.Fatalf("entry parse: present=%t entry=%v err=%v", present, entry, err)
	}
	containsComment, err := mcpEntryHasComments(mcpAgent{container: "mcpServers"}, commented)
	if err != nil || !containsComment {
		t.Fatalf("custom comment not detected: comment=%t err=%v", containsComment, err)
	}
}

func TestTeardownTreatsLegacyOwnershipAndDuplicateMCPKeysAsConflicts(t *testing.T) {
	s, root := service(t)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
	if _, err := s.Run(context.Background(), root, false, Options{Instructions: true}); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(root, manifestPath)
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var state map[string]any
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	delete(state, "owned")
	delete(state, "instruction_separators")
	legacy, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".cursor"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".cursor", "mcp.json"), []byte(`{"mcpServers":{"dyad_workspace":{"type":"stdio","command":"dyad","command":"dyad","args":["mcp"]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	preview, err := s.Teardown(context.Background(), root, true, TeardownOptions{RemoveAll: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Conflicts) != 2 {
		t.Fatalf("expected ownership and duplicate-key conflicts, got %v", preview.Conflicts)
	}
	if _, err := s.Teardown(context.Background(), root, false, TeardownOptions{RemoveAll: true, ExpectedPlan: preview.PlanDigest}); err == nil {
		t.Fatal("conflicted legacy cleanup applied")
	}
	if _, err := os.Stat(filepath.Join(root, ".dyad", "setup.json")); err != nil {
		t.Fatalf("conflict destroyed ownership metadata: %v", err)
	}
}

func TestTeardownUserScopeUsesUserManifestAndPreservesOtherSettings(t *testing.T) {
	s, root := service(t)
	home := t.TempDir()
	config := filepath.Join(home, "config")
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
	s.userHome = func() (string, error) { return home, nil }
	s.userInstructions = func(home string) (string, error) { return filepath.Join(home, ".codex", "AGENTS.md"), nil }
	s.mcpEnv = func(key string) string {
		if key == "XDG_CONFIG_HOME" {
			return config
		}
		return ""
	}
	userAgents := filepath.Join(home, ".codex", "AGENTS.md")
	base := []byte("# User-owned Codex instructions\n")
	if err := os.MkdirAll(filepath.Dir(userAgents), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(userAgents, base, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Run(context.Background(), root, false, Options{Instructions: true, Skills: true, Scope: "user"}); err != nil {
		t.Fatal(err)
	}
	cursor := filepath.Join(home, ".cursor", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(cursor), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cursor, []byte(`{"mcpServers":{"dyad_workspace":{"type":"stdio","command":"dyad","args":["mcp"]},"keep":{"command":"stay"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	preview, err := s.Teardown(context.Background(), root, true, TeardownOptions{RemoveAll: true, Scope: "user"})
	if err != nil || len(preview.Conflicts) != 0 {
		t.Fatalf("preview=%+v err=%v", preview, err)
	}
	if !strings.Contains(strings.Join(preview.Notes, " "), "shared across projects") {
		t.Fatalf("missing shared-user impact: %+v", preview.Notes)
	}
	if _, err := os.Stat(userAgents); err != nil {
		t.Fatalf("preview modified user instructions: %v", err)
	}
	result, err := s.Teardown(context.Background(), root, false, TeardownOptions{RemoveAll: true, Scope: "user", ExpectedPlan: preview.PlanDigest})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Completed) == 0 {
		t.Fatalf("apply did not report completed targets: %+v", result)
	}
	if data, err := os.ReadFile(userAgents); err != nil || string(data) != string(base) {
		t.Fatalf("user instructions were not restored: %q err=%v", data, err)
	}
	if _, err := os.Stat(filepath.Join(home, ".agents", "skills", "dyad", "SKILL.md")); !os.IsNotExist(err) {
		t.Fatalf("user skill remains: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".agents", "dyad", "setup.json")); !os.IsNotExist(err) {
		t.Fatalf("user ownership metadata remains: %v", err)
	}
	data, err := os.ReadFile(cursor)
	if err != nil || !strings.Contains(string(data), `"keep"`) || strings.Contains(string(data), `"dyad_workspace"`) {
		t.Fatalf("user MCP config not selectively cleaned: %s err=%v", data, err)
	}
}

func TestTeardownRejectsSymlinkSwapAndStaleMCPBeforeAnyDeletion(t *testing.T) {
	s, root := service(t)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
	if err := os.MkdirAll(filepath.Join(root, ".dyad", "local"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTeardownWorkspaceManifest(t, root)
	if err := os.WriteFile(filepath.Join(root, ".dyad", "local", "keep"), []byte("inside"), 0o600); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	sentinel := filepath.Join(outside, "sentinel")
	if err := os.WriteFile(sentinel, []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	preview, err := s.Teardown(context.Background(), root, true, TeardownOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(root, ".dyad")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, ".dyad")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Teardown(context.Background(), root, false, TeardownOptions{ExpectedPlan: preview.PlanDigest}); err == nil {
		t.Fatal("symlink swap was accepted")
	}
	if data, err := os.ReadFile(sentinel); err != nil || string(data) != "outside" {
		t.Fatalf("outside target changed: %q err=%v", data, err)
	}
	if info, err := os.Lstat(filepath.Join(root, ".dyad")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("replacement link was changed: info=%v err=%v", info, err)
	}
}

func TestTeardownRejectsSafetyRootReplacementWithIdenticalContent(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "repo")
	if err := os.MkdirAll(filepath.Join(root, ".dyad"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTeardownWorkspaceManifest(t, root)
	if err := os.WriteFile(filepath.Join(root, ".dyad", "task.md"), []byte("same"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CACHE_HOME", filepath.Join(parent, "cache"))
	git := fakeGit{root: root}
	s := NewService(git, workspace.NewService(git))
	preview, err := s.Teardown(context.Background(), root, true, TeardownOptions{})
	if err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(parent, "old-repo")
	if err := os.Rename(root, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".dyad"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".dyad", "task.md"), []byte("same"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Teardown(context.Background(), root, false, TeardownOptions{ExpectedPlan: preview.PlanDigest}); err == nil || !strings.Contains(err.Error(), "plan changed") {
		t.Fatalf("root replacement error=%v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".dyad", "task.md")); err != nil {
		t.Fatalf("replacement root was changed: %v", err)
	}
}

func TestTeardownMCPConcurrentEditPreventsAllChanges(t *testing.T) {
	s, root := service(t)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
	if err := os.MkdirAll(filepath.Join(root, ".dyad"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTeardownWorkspaceManifest(t, root)
	if err := os.WriteFile(filepath.Join(root, ".dyad", "source"), []byte("authoritative"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".cursor"), 0o755); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(root, ".cursor", "mcp.json")
	original := []byte(`{"mcpServers":{"dyad_workspace":{"type":"stdio","command":"dyad","args":["mcp"]},"keep":{"command":"stay"}}}`)
	if err := os.WriteFile(config, original, 0o600); err != nil {
		t.Fatal(err)
	}
	preview, err := s.Teardown(context.Background(), root, true, TeardownOptions{RemoveAll: true})
	if err != nil || len(preview.Conflicts) != 0 {
		t.Fatalf("preview=%+v err=%v", preview, err)
	}
	if err := os.WriteFile(config, bytes.Replace(original, []byte("stay"), []byte("changed"), 1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Teardown(context.Background(), root, false, TeardownOptions{RemoveAll: true, ExpectedPlan: preview.PlanDigest}); err == nil {
		t.Fatal("stale MCP plan was accepted")
	}
	if _, err := os.Stat(filepath.Join(root, ".dyad", "source")); err != nil {
		t.Fatalf("stale plan partially removed workspace: %v", err)
	}
}

func writeTeardownWorkspaceManifest(t *testing.T, root string) {
	t.Helper()
	manifest := "schema: dyad/workspace@1\nid: 0190a219-7c00-7000-8000-000000000041\ncreated_at: \"2026-12-09T00:00:00Z\"\n"
	if err := os.WriteFile(filepath.Join(root, ".dyad", "manifest.yaml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
}

func snapshotTree(t *testing.T, root string) map[string]string {
	t.Helper()
	result := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		value := info.Mode().String()
		if info.Mode()&os.ModeSymlink != 0 {
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			value += ":" + link
		} else if info.Mode().IsRegular() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			value += ":" + string(data)
		}
		result[rel] = value
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestTeardownPreservesPreviouslyExistingEmptyInstructionsFile(t *testing.T) {
	s, root := service(t)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
	path := filepath.Join(root, "AGENTS.md")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Run(context.Background(), root, false, Options{Instructions: true}); err != nil {
		t.Fatal(err)
	}
	preview, err := s.Teardown(context.Background(), root, true, TeardownOptions{RemoveAll: true})
	if err != nil || len(preview.Conflicts) != 0 {
		t.Fatalf("preview=%+v err=%v", preview, err)
	}
	if _, err := s.Teardown(context.Background(), root, false, TeardownOptions{RemoveAll: true, ExpectedPlan: preview.PlanDigest}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) != 0 {
		t.Fatalf("pre-existing empty file was removed or changed: %q err=%v", data, err)
	}
}

func TestTeardownPartialFailureReportsCompletedTargetsAndRetries(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "first")
	second := filepath.Join(root, "second")
	if err := os.WriteFile(first, []byte("first"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, []byte("second"), 0o600); err != nil {
		t.Fatal(err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	firstInfo, err := os.Lstat(first)
	if err != nil {
		t.Fatal(err)
	}
	secondInfo, err := os.Lstat(second)
	if err != nil {
		t.Fatal(err)
	}
	plan := teardownPlan{files: []teardownFile{
		{rootPath: root, rootRel: "first", path: first, rootInfo: rootInfo, objectInfo: firstInfo, before: []byte("first"), mode: 0o600, remove: true},
		{rootPath: root, rootRel: "second", path: second, rootInfo: rootInfo, objectInfo: secondInfo, before: []byte("second"), mode: 0o600, remove: true},
	}}
	completed, err := applyTeardownPlan(plan, func(index int) error {
		if index == 1 {
			return os.WriteFile(second, []byte("concurrent edit"), 0o600)
		}
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "partially applied") || len(completed) != 1 || completed[0] != first {
		t.Fatalf("completed=%v err=%v", completed, err)
	}
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Fatalf("completed target remains: %v", err)
	}
	if data, err := os.ReadFile(second); err != nil || string(data) != "concurrent edit" {
		t.Fatalf("concurrent content was deleted: %q err=%v", data, err)
	}
	latest, err := os.Stat(second)
	if err != nil {
		t.Fatal(err)
	}
	latestInfo, err := os.Lstat(second)
	if err != nil {
		t.Fatal(err)
	}
	retry := teardownPlan{files: []teardownFile{{rootPath: root, rootRel: "second", path: second, rootInfo: latestRootInfo(t, root), objectInfo: latestInfo, before: []byte("concurrent edit"), mode: latest.Mode().Perm(), remove: true}}}
	completed, err = applyTeardownPlan(retry, nil)
	if err != nil || len(completed) != 1 {
		t.Fatalf("retry completed=%v err=%v", completed, err)
	}
	if _, err := os.Stat(second); !os.IsNotExist(err) {
		t.Fatalf("retry target remains: %v", err)
	}
}

func latestRootInfo(t *testing.T, root string) os.FileInfo {
	t.Helper()
	info, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func TestTeardownRefusesSymlinksAndReportsSharedState(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
	git := fakeGit{root: root}
	service := NewService(git, workspace.NewService(git))
	service.userHome = func() (string, error) { return root, nil }
	if err := os.Mkdir(filepath.Join(root, ".dyad"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeTeardownWorkspaceManifest(t, root)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, ".dyad", "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Teardown(context.Background(), root, true, TeardownOptions{}); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("symlink was not refused: %v", err)
	}
	_ = os.Remove(filepath.Join(root, ".dyad", "link"))
	result, err := service.Teardown(context.Background(), root, true, TeardownOptions{RemoveAll: true, Scope: "user"})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(result.Notes, " ")
	if !strings.Contains(joined, "left unchanged") || !strings.Contains(joined, "coordinator") {
		t.Fatalf("missing partial-removal disclosure: %+v", result.Notes)
	}
}
