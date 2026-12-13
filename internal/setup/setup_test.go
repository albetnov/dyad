package setup

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/albetnov/dyad/internal/workspace"
	"github.com/albetnov/dyad/skills"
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
	s := NewService(git, workspace.NewService(git))
	s.skillFiles = dyadSkillFixture()
	return s, root
}

func dyadSkillFixture() fstest.MapFS {
	return fstest.MapFS{
		"dyad/SKILL.md":                &fstest.MapFile{Data: []byte("---\nname: dyad\n---\nDyad skill\n")},
		"dyad/agents/openai.yaml":      &fstest.MapFile{Data: []byte("interface:\n  display_name: Dyad\n")},
		"dyad/references/init.md":      &fstest.MapFile{Data: []byte("Initialize a Dyad workspace.\n")},
		"dyad/references/plan/plan.md": &fstest.MapFile{Data: []byte("Plan work in Dyad.\n")},
	}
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
	if len(preview.Actions) < 10 {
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
	for _, path := range []string{".dyad/manifest.yaml", ".dyad/setup.json", ".agents/skills/dyad/SKILL.md", ".agents/skills/dyad/references/plan/plan.md"} {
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

func TestSetupInterruptedSkillInstallRecoversReceiptInBothScopes(t *testing.T) {
	for _, scope := range []string{"project", "user"} {
		t.Run(scope, func(t *testing.T) {
			s, root := service(t)
			home := t.TempDir()
			if scope == "user" {
				s.userHome = func() (string, error) { return home, nil }
				s.userInstructions = func(home string) (string, error) { return filepath.Join(home, ".codex", "AGENTS.md"), nil }
			}
			options := Options{Skills: true, Scope: scope}
			if _, err := s.Run(context.Background(), root, false, options); err != nil {
				t.Fatalf("initial setup: %v", err)
			}
			fixture := dyadSkillFixture()
			fixture["dyad/references/upgraded.md"] = &fstest.MapFile{Data: []byte("New skill resource from an upgrade.\n")}
			s.skillFiles = fixture
			options.Update = true
			targetRel := filepath.Join(".agents", "skills", "dyad", "references", "upgraded.md")
			target := filepath.Join(root, targetRel)
			if scope == "user" {
				target = filepath.Join(home, targetRel)
			}
			injected := false
			s.afterApplyFile = func(path string) error {
				if path == targetRel && !injected {
					injected = true
					return fmt.Errorf("injected interruption after upgrade skill link")
				}
				return nil
			}
			if _, err := s.Run(context.Background(), root, false, options); err == nil || !strings.Contains(err.Error(), "injected interruption") {
				t.Fatalf("setup error = %v, want injected interruption", err)
			}
			if !injected {
				t.Fatal("failure hook did not run after the skill file was installed")
			}
			metadata := filepath.Join(root, manifestPath)
			base := root
			if scope == "user" {
				metadata = filepath.Join(home, ".agents", "dyad", "setup.json")
				base = home
			}
			data, err := os.ReadFile(metadata)
			if err != nil {
				t.Fatalf("read intent checkpoint: %v", err)
			}
			var state manifest
			state = manifest{}
			if err := json.Unmarshal(data, &state); err != nil {
				t.Fatal(err)
			}
			key := filepath.ToSlash(target)
			if scope == "project" {
				key = filepath.ToSlash(targetRel)
			}
			pending, ok := state.Pending[key]
			if !ok || pending.Digest != state.Files[key] || !state.Owned[key] {
				t.Fatalf("interrupted install lacks pending ownership proof: %+v", state)
			}
			marker := filepath.Join(base, pending.Marker)
			markerInfo, err := os.Stat(marker)
			if err != nil {
				t.Fatalf("stat durable receipt: %v", err)
			}
			targetInfo, err := os.Stat(target)
			if err != nil || !os.SameFile(markerInfo, targetInfo) {
				t.Fatalf("installed file is not linked to durable receipt: marker=%v target=%v err=%v", markerInfo, targetInfo, err)
			}

			s.afterApplyFile = nil
			retry, err := s.Run(context.Background(), root, false, options)
			if err != nil {
				t.Fatalf("retry setup: %v", err)
			}
			data, err = os.ReadFile(metadata)
			if err != nil {
				t.Fatal(err)
			}
			state = manifest{}
			if err := json.Unmarshal(data, &state); err != nil {
				t.Fatal(err)
			}
			pending, ok = state.Pending[key]
			if !ok || pending.Digest != state.Files[key] || !state.Owned[key] {
				t.Fatalf("retry did not retain durable ownership receipt: pending=%+v owned=%t actions=%+v manifest=%s", state.Pending, state.Owned[key], retry.Actions, data)
			}
			if pending.CurrentID == "" {
				t.Fatalf("retry did not record durable current file identity: %+v", pending)
			}
			markerInfo, err = os.Stat(marker)
			if err != nil {
				t.Fatalf("retry removed durable receipt: %v", err)
			}
			targetInfo, err = os.Stat(target)
			if err != nil || !os.SameFile(markerInfo, targetInfo) {
				t.Fatalf("retry did not preserve receipt identity: marker=%v target=%v err=%v", markerInfo, targetInfo, err)
			}

			if scope == "project" {
				preview, err := s.Teardown(context.Background(), root, true, TeardownOptions{RemoveAll: true, Scope: scope})
				if err != nil || len(preview.Conflicts) != 0 {
					t.Fatalf("teardown preview=%+v err=%v", preview, err)
				}
				if _, err := s.Teardown(context.Background(), root, false, TeardownOptions{RemoveAll: true, Scope: scope, ExpectedPlan: preview.PlanDigest}); err != nil {
					t.Fatalf("teardown recovered skill: %v", err)
				}
			} else {
				files, _, conflicts, _, err := s.planAgentTeardown(root, scope)
				if err != nil || len(conflicts) != 0 {
					t.Fatalf("user agent teardown plan conflicts=%v err=%v", conflicts, err)
				}
				if _, err := applyTeardownPlan(teardownPlan{files: files}, nil); err != nil {
					t.Fatalf("apply user agent teardown: %v", err)
				}
			}
			if _, err := os.Stat(target); !os.IsNotExist(err) {
				t.Fatalf("teardown left recovered skill: %v", err)
			}
		})
	}
}

func TestSetupReceiptRacePreservesByteIdenticalReplacement(t *testing.T) {
	for _, scope := range []string{"project", "user"} {
		t.Run(scope, func(t *testing.T) {
			s, root := service(t)
			home := t.TempDir()
			if scope == "user" {
				s.userHome = func() (string, error) { return home, nil }
				s.userInstructions = func(home string) (string, error) { return filepath.Join(home, ".codex", "AGENTS.md"), nil }
			}
			options := Options{Skills: true, Scope: scope}
			if _, err := s.Run(context.Background(), root, false, options); err != nil {
				t.Fatal(err)
			}
			targetRel := filepath.Join(".agents", "skills", "dyad", "SKILL.md")
			target := filepath.Join(root, targetRel)
			if scope == "user" {
				target = filepath.Join(home, targetRel)
			}
			want, err := fs.ReadFile(s.skillFiles, "dyad/SKILL.md")
			if err != nil {
				t.Fatal(err)
			}
			replaced := false
			s.beforeApplyFile = func(path string) error {
				if path == targetRel && !replaced {
					if err := os.Remove(target); err != nil {
						return err
					}
					if err := os.WriteFile(target, want, 0o644); err != nil {
						return err
					}
					replaced = true
				}
				return nil
			}
			if _, err := s.Run(context.Background(), root, false, options); err != nil {
				t.Fatalf("setup retry after byte-identical race: %v", err)
			}
			if !replaced {
				t.Fatal("race hook did not replace the target after setup planning")
			}
			files, _, conflicts, _, err := s.planAgentTeardown(root, scope)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(strings.Join(conflicts, " "), "setup receipt") {
				t.Fatalf("teardown did not report lost receipt identity: %v", conflicts)
			}
			for _, file := range files {
				if file.path == target {
					t.Fatal("teardown planned to remove a byte-identical replacement")
				}
			}
			if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, want) {
				t.Fatalf("replacement was not preserved: %q err=%v", got, err)
			}
		})
	}
}

func TestTeardownRejectsByteIdenticalReplacementAfterPreview(t *testing.T) {
	s, root := service(t)
	if _, err := s.Run(context.Background(), root, false, Options{Skills: true}); err != nil {
		t.Fatal(err)
	}
	files, _, conflicts, _, err := s.planAgentTeardown(root, "project")
	if err != nil || len(conflicts) != 0 {
		t.Fatalf("agent teardown plan conflicts=%v err=%v", conflicts, err)
	}
	target := filepath.Join(root, ".agents", "skills", "dyad", "SKILL.md")
	want, err := fs.ReadFile(s.skillFiles, "dyad/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, want, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := verifyTeardownPlan(teardownPlan{files: files}); err == nil || !strings.Contains(err.Error(), "changed after teardown preview") {
		t.Fatalf("teardown verification accepted byte-identical replacement after preview: %v", err)
	}
	if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("teardown removed or changed replacement: %q err=%v", got, err)
	}
}

func TestSetupUpdateQuarantinesConcurrentReplacementWithoutClobbering(t *testing.T) {
	for _, scope := range []string{"project", "user"} {
		t.Run(scope, func(t *testing.T) {
			s, root := service(t)
			home := t.TempDir()
			if scope == "user" {
				s.userHome = func() (string, error) { return home, nil }
				s.userInstructions = func(home string) (string, error) { return filepath.Join(home, ".codex", "AGENTS.md"), nil }
			}
			options := Options{Skills: true, Scope: scope}
			if _, err := s.Run(context.Background(), root, false, options); err != nil {
				t.Fatal(err)
			}
			fixture := dyadSkillFixture()
			fixture["dyad/SKILL.md"] = &fstest.MapFile{Data: []byte("updated Dyad skill content\n")}
			s.skillFiles = fixture
			options.Update = true
			targetRel := filepath.Join(".agents", "skills", "dyad", "SKILL.md")
			target := filepath.Join(root, targetRel)
			if scope == "user" {
				target = filepath.Join(home, targetRel)
			}
			before, err := os.ReadFile(target)
			if err != nil {
				t.Fatal(err)
			}
			injected := false
			s.beforeReplaceFile = func(path string) error {
				if path != targetRel {
					return nil
				}
				if err := os.Remove(target); err != nil {
					return err
				}
				if err := os.WriteFile(target, before, 0o644); err != nil {
					return err
				}
				injected = true
				return nil
			}
			if _, err := s.Run(context.Background(), root, false, options); err == nil || !strings.Contains(err.Error(), "replaced during setup") {
				t.Fatalf("setup did not reject the concurrent replacement: %v", err)
			}
			if !injected {
				t.Fatal("replacement hook did not run at the rename boundary")
			}
			if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, before) {
				t.Fatalf("concurrent target was clobbered: %q err=%v", got, err)
			}
			matches, err := filepath.Glob(filepath.Join(filepath.Dir(target), ".dyad-setup-backup-*"))
			if err != nil || len(matches) != 0 {
				t.Fatalf("failed quarantine did not restore target cleanly: backups=%v err=%v", matches, err)
			}
		})
	}
}

func TestSetupUpdateRecoversAfterTargetQuarantineInBothScopes(t *testing.T) {
	for _, scope := range []string{"project", "user"} {
		t.Run(scope, func(t *testing.T) {
			s, root := service(t)
			home := t.TempDir()
			if scope == "user" {
				s.userHome = func() (string, error) { return home, nil }
				s.userInstructions = func(home string) (string, error) { return filepath.Join(home, ".codex", "AGENTS.md"), nil }
			}
			options := Options{Skills: true, Scope: scope}
			if _, err := s.Run(context.Background(), root, false, options); err != nil {
				t.Fatal(err)
			}
			fixture := dyadSkillFixture()
			updated := []byte("updated Dyad skill content\n")
			fixture["dyad/SKILL.md"] = &fstest.MapFile{Data: updated}
			s.skillFiles = fixture
			options.Update = true
			targetRel := filepath.Join(".agents", "skills", "dyad", "SKILL.md")
			target := filepath.Join(root, targetRel)
			if scope == "user" {
				target = filepath.Join(home, targetRel)
			}
			injected := false
			s.afterReplaceQuarantine = func(path string) error {
				if path == targetRel && !injected {
					injected = true
					return fmt.Errorf("injected interruption after quarantine")
				}
				return nil
			}
			if _, err := s.Run(context.Background(), root, false, options); err == nil || !strings.Contains(err.Error(), "injected interruption") {
				t.Fatalf("setup did not stop after quarantining the target: %v", err)
			}
			if !injected {
				t.Fatal("quarantine interruption hook did not run")
			}
			if _, err := os.Stat(target); !os.IsNotExist(err) {
				t.Fatalf("target should remain recoverably quarantined: %v", err)
			}
			key := filepath.ToSlash(target)
			if scope == "project" {
				key = filepath.ToSlash(targetRel)
			}
			data, err := os.ReadFile(func() string {
				if scope == "user" {
					return filepath.Join(home, ".agents", "dyad", "setup.json")
				}
				return filepath.Join(root, manifestPath)
			}())
			if err != nil {
				t.Fatal(err)
			}
			var state manifest
			if err := json.Unmarshal(data, &state); err != nil {
				t.Fatal(err)
			}
			pending := state.Pending[key]
			if pending.Backup == "" {
				t.Fatalf("update intent omitted recovery path: %+v", pending)
			}
			backup := filepath.Join(root, pending.Backup)
			if scope == "user" {
				backup = filepath.Join(home, pending.Backup)
			}
			if _, err := os.Stat(backup); err != nil {
				t.Fatalf("quarantined original is not recoverable: %v", err)
			}
			s.afterReplaceQuarantine = nil
			if _, err := s.Run(context.Background(), root, false, options); err != nil {
				t.Fatalf("retry did not recover quarantined update: %v", err)
			}
			if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, updated) {
				t.Fatalf("retry content=%q err=%v", got, err)
			}
			if _, err := os.Stat(backup); !os.IsNotExist(err) {
				t.Fatalf("retry left update backup: %v", err)
			}
		})
	}
}

func TestTeardownAfterQuarantinedUpdateCleansBackupAndRetriesInBothScopes(t *testing.T) {
	for _, scope := range []string{"project", "user"} {
		for _, replacePrior := range []bool{false, true} {
			name := "clean-retry"
			if replacePrior {
				name = "same-byte-replacement"
			}
			t.Run(filepath.Join(scope, name), func(t *testing.T) {
				s, root := service(t)
				home := t.TempDir()
				if scope == "user" {
					s.userHome = func() (string, error) { return home, nil }
					s.userInstructions = func(home string) (string, error) { return filepath.Join(home, ".codex", "AGENTS.md"), nil }
				}
				options := Options{Skills: true, Scope: scope}
				if _, err := s.Run(context.Background(), root, false, options); err != nil {
					t.Fatal(err)
				}
				fixture := dyadSkillFixture()
				updated := []byte("updated Dyad skill content\n")
				fixture["dyad/SKILL.md"] = &fstest.MapFile{Data: updated}
				s.skillFiles = fixture
				options.Update = true
				targetRel := filepath.Join(".agents", "skills", "dyad", "SKILL.md")
				target := filepath.Join(root, targetRel)
				metadata := filepath.Join(root, manifestPath)
				if scope == "user" {
					target = filepath.Join(home, targetRel)
					metadata = filepath.Join(home, ".agents", "dyad", "setup.json")
				}
				injected := false
				s.afterReplaceQuarantine = func(path string) error {
					if path == targetRel && !injected {
						injected = true
						return fmt.Errorf("injected interruption after quarantine")
					}
					return nil
				}
				if _, err := s.Run(context.Background(), root, false, options); err == nil || !strings.Contains(err.Error(), "injected interruption") {
					t.Fatalf("setup did not stop after quarantining the target: %v", err)
				}
				if !injected {
					t.Fatal("quarantine interruption hook did not run")
				}
				data, err := os.ReadFile(metadata)
				if err != nil {
					t.Fatal(err)
				}
				var state manifest
				if err := json.Unmarshal(data, &state); err != nil {
					t.Fatal(err)
				}
				key := filepath.ToSlash(target)
				if scope == "project" {
					key = filepath.ToSlash(targetRel)
				}
				pending := state.Pending[key]
				backup := filepath.Join(root, pending.Backup)
				if scope == "user" {
					backup = filepath.Join(home, pending.Backup)
				}
				if pending.Backup == "" || pending.PreviousMarker == "" {
					t.Fatalf("update checkpoint omitted prior artifacts: %+v", pending)
				}
				if pending.PreviousID == "" {
					t.Fatalf("update checkpoint omitted durable prior file identity: %+v", pending)
				}
				if _, err := os.Stat(backup); err != nil {
					t.Fatalf("quarantined original is unavailable: %v", err)
				}
				if _, err := os.Stat(target); !os.IsNotExist(err) {
					t.Fatalf("interrupted target should be absent: %v", err)
				}
				s.afterReplaceQuarantine = nil
				if _, err := s.Run(context.Background(), root, false, options); err != nil {
					t.Fatalf("recover interrupted update before teardown: %v", err)
				}
				if _, err := os.Stat(target); err != nil {
					t.Fatalf("setup retry did not restore updated target: %v", err)
				}
				data, err = os.ReadFile(metadata)
				if err != nil {
					t.Fatal(err)
				}
				state = manifest{}
				if err := json.Unmarshal(data, &state); err != nil {
					t.Fatal(err)
				}
				pending = state.Pending[key]
				if pending.CurrentID == "" {
					t.Fatalf("completed update omitted durable current file identity: %+v", pending)
				}

				planned, _, conflicts, _, err := s.planAgentTeardown(root, scope)
				if err != nil || len(conflicts) != 0 {
					t.Fatalf("teardown planning conflicts=%v err=%v", conflicts, err)
				}
				nonFinalize := 0
				for _, file := range planned {
					if !file.finalize {
						nonFinalize++
					}
				}
				if nonFinalize == 0 {
					t.Fatal("teardown did not plan quarantined backup cleanup")
				}
				var preview TeardownResult
				if scope == "project" {
					preview, err = s.Teardown(context.Background(), root, true, TeardownOptions{RemoveAll: true, Scope: scope})
					if err != nil || len(preview.Conflicts) != 0 {
						t.Fatalf("teardown preview conflicts=%v err=%v", preview.Conflicts, err)
					}
				} else {
					sort.Slice(planned, func(i, j int) bool {
						if planned[i].finalize != planned[j].finalize {
							return !planned[i].finalize
						}
						return planned[i].path < planned[j].path
					})
				}
				s.beforeTeardownTarget = func(index int) error {
					if index == nonFinalize {
						return fmt.Errorf("injected interruption before teardown finalization")
					}
					return nil
				}
				var teardownErr error
				if scope == "project" {
					_, teardownErr = s.Teardown(context.Background(), root, false, TeardownOptions{RemoveAll: true, Scope: scope, ExpectedPlan: preview.PlanDigest})
				} else {
					_, teardownErr = applyTeardownPlan(teardownPlan{files: planned}, s.beforeTeardownTarget)
				}
				if teardownErr == nil || !strings.Contains(teardownErr.Error(), "injected interruption") {
					t.Fatalf("teardown did not interrupt after backup cleanup: %v", teardownErr)
				}
				if _, err := os.Stat(backup); !os.IsNotExist(err) {
					t.Fatalf("teardown interruption did not clean backup first: %v", err)
				}
				previousReceipt := filepath.Join(root, pending.PreviousMarker)
				currentReceipt := filepath.Join(root, pending.Marker)
				if scope == "user" {
					previousReceipt = filepath.Join(home, pending.PreviousMarker)
					currentReceipt = filepath.Join(home, pending.Marker)
				}
				previousBytes, err := os.ReadFile(previousReceipt)
				if err != nil {
					t.Fatalf("prior receipt was removed before finalization: %v", err)
				}
				if replacePrior {
					previousInfo, err := os.Stat(previousReceipt)
					if err != nil {
						t.Fatal(err)
					}
					temp, err := os.CreateTemp(filepath.Dir(previousReceipt), ".independent-receipt-*")
					if err != nil {
						t.Fatal(err)
					}
					tempPath := temp.Name()
					if _, err := temp.Write(previousBytes); err != nil {
						_ = temp.Close()
						t.Fatal(err)
					}
					if err := temp.Chmod(previousInfo.Mode().Perm()); err != nil {
						_ = temp.Close()
						t.Fatal(err)
					}
					if err := temp.Close(); err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { _ = os.Remove(tempPath) })
					if err := os.Remove(previousReceipt); err != nil {
						t.Fatal(err)
					}
					if err := os.Rename(tempPath, previousReceipt); err != nil {
						t.Fatal(err)
					}
					replacementInfo, err := os.Stat(previousReceipt)
					if err != nil || os.SameFile(previousInfo, replacementInfo) {
						t.Fatalf("test did not create an independent byte-identical receipt: info=%v err=%v", replacementInfo, err)
					}
					if got, err := os.ReadFile(previousReceipt); err != nil || !bytes.Equal(got, previousBytes) {
						t.Fatalf("same-byte replacement content=%q err=%v", got, err)
					}
				}

				s.beforeTeardownTarget = nil
				if scope == "project" && replacePrior {
					retry, err := s.Teardown(context.Background(), root, true, TeardownOptions{RemoveAll: true, Scope: scope})
					if err != nil || !strings.Contains(strings.Join(retry.Conflicts, " "), "durable file identity") {
						t.Fatalf("teardown retry did not report unproven replacement: conflicts=%v err=%v", retry.Conflicts, err)
					}
				} else if scope == "user" && replacePrior {
					retryFiles, _, retryConflicts, _, err := s.planAgentTeardown(root, scope)
					if err != nil || !strings.Contains(strings.Join(retryConflicts, " "), "durable file identity") {
						t.Fatalf("teardown retry did not report unproven replacement: conflicts=%v err=%v", retryConflicts, err)
					}
					for _, file := range retryFiles {
						if file.path == previousReceipt {
							t.Fatal("retry planned deletion of a byte-identical receipt with unproven identity")
						}
					}
				} else if scope == "project" {
					retry, err := s.Teardown(context.Background(), root, true, TeardownOptions{RemoveAll: true, Scope: scope})
					if err != nil || len(retry.Conflicts) != 0 {
						t.Fatalf("teardown retry preview conflicts=%v err=%v", retry.Conflicts, err)
					}
					if _, err := s.Teardown(context.Background(), root, false, TeardownOptions{RemoveAll: true, Scope: scope, ExpectedPlan: retry.PlanDigest}); err != nil {
						t.Fatalf("teardown retry failed: %v", err)
					}
				} else {
					retryFiles, _, retryConflicts, _, err := s.planAgentTeardown(root, scope)
					if err != nil || len(retryConflicts) != 0 {
						t.Fatalf("teardown retry conflicts=%v err=%v", retryConflicts, err)
					}
					sort.Slice(retryFiles, func(i, j int) bool {
						if retryFiles[i].finalize != retryFiles[j].finalize {
							return !retryFiles[i].finalize
						}
						return retryFiles[i].path < retryFiles[j].path
					})
					if _, err := applyTeardownPlan(teardownPlan{files: retryFiles}, nil); err != nil {
						t.Fatalf("teardown retry failed: %v", err)
					}
				}
				if replacePrior {
					if _, err := os.Stat(backup); !os.IsNotExist(err) {
						t.Fatalf("interrupted teardown unexpectedly restored quarantined backup: %v", err)
					}
					for _, receipt := range []string{currentReceipt, previousReceipt} {
						if _, err := os.Stat(receipt); err != nil {
							t.Fatalf("retry did not preserve receipt %s: %v", receipt, err)
						}
					}
					if _, err := os.Stat(metadata); err != nil {
						t.Fatalf("retry did not preserve ownership manifest: %v", err)
					}
				} else {
					if _, err := os.Stat(backup); !os.IsNotExist(err) {
						t.Fatalf("teardown retry left quarantined backup: %v", err)
					}
					for _, receipt := range []string{currentReceipt, previousReceipt} {
						if _, err := os.Stat(receipt); !os.IsNotExist(err) {
							t.Fatalf("teardown retry left receipt %s: %v", receipt, err)
						}
					}
					if scope == "user" {
						if _, err := os.Stat(metadata); !os.IsNotExist(err) {
							t.Fatalf("teardown retry left ownership manifest: %v", err)
						}
					} else if _, err := os.Stat(filepath.Join(root, ".dyad")); !os.IsNotExist(err) {
						t.Fatalf("project teardown retry left workspace metadata: %v", err)
					}
				}
			})
		}
	}
}

func TestUserTeardownRetriesAfterPartialReceiptFinalization(t *testing.T) {
	s, root := service(t)
	home := t.TempDir()
	s.userHome = func() (string, error) { return home, nil }
	s.userInstructions = func(home string) (string, error) { return filepath.Join(home, ".codex", "AGENTS.md"), nil }
	options := Options{Skills: true, Scope: "user"}
	if _, err := s.Run(context.Background(), root, false, options); err != nil {
		t.Fatal(err)
	}
	fixture := dyadSkillFixture()
	fixture["dyad/SKILL.md"] = &fstest.MapFile{Data: []byte("updated Dyad skill content\n")}
	s.skillFiles = fixture
	options.Update = true
	targetRel := filepath.Join(".agents", "skills", "dyad", "SKILL.md")
	injected := false
	s.afterReplaceQuarantine = func(path string) error {
		if path == targetRel && !injected {
			injected = true
			return fmt.Errorf("injected setup interruption after quarantine")
		}
		return nil
	}
	if _, err := s.Run(context.Background(), root, false, options); err == nil || !strings.Contains(err.Error(), "injected setup interruption") {
		t.Fatalf("setup did not stop after quarantine: %v", err)
	}
	s.afterReplaceQuarantine = nil
	if _, err := s.Run(context.Background(), root, false, options); err != nil {
		t.Fatalf("recover interrupted update before teardown: %v", err)
	}
	manifestPath := filepath.Join(home, ".agents", "dyad", "setup.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var state manifest
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	files, _, conflicts, _, err := s.planAgentTeardown(root, "user")
	if err != nil || len(conflicts) != 0 {
		t.Fatalf("teardown planning conflicts=%v err=%v", conflicts, err)
	}
	sort.Slice(files, func(i, j int) bool {
		if files[i].finalize != files[j].finalize {
			return !files[i].finalize
		}
		return files[i].path < files[j].path
	})
	nonFinalize, finalize := 0, 0
	for _, file := range files {
		if file.finalize {
			finalize++
		} else {
			nonFinalize++
		}
	}
	if nonFinalize == 0 || finalize < 2 {
		t.Fatalf("expected backup then multiple receipt finalizers; files=%+v", files)
	}
	completed, err := applyTeardownPlan(teardownPlan{files: files}, func(index int) error {
		if index == nonFinalize+1 {
			return fmt.Errorf("injected interruption after first receipt finalization")
		}
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "injected interruption after first receipt") || len(completed) != nonFinalize+1 {
		t.Fatalf("teardown did not stop after one receipt finalization: completed=%v err=%v", completed, err)
	}

	retryFiles, _, retryConflicts, _, err := s.planAgentTeardown(root, "user")
	if err != nil || len(retryConflicts) != 0 {
		t.Fatalf("teardown retry conflicts=%v err=%v", retryConflicts, err)
	}
	sort.Slice(retryFiles, func(i, j int) bool {
		if retryFiles[i].finalize != retryFiles[j].finalize {
			return !retryFiles[i].finalize
		}
		return retryFiles[i].path < retryFiles[j].path
	})
	if _, err := applyTeardownPlan(teardownPlan{files: retryFiles}, nil); err != nil {
		t.Fatalf("teardown retry failed: %v", err)
	}
	for _, pending := range state.Pending {
		if _, err := os.Stat(filepath.Join(home, pending.Marker)); !os.IsNotExist(err) {
			t.Fatalf("retry left current receipt %s: %v", pending.Marker, err)
		}
		if pending.PreviousMarker != "" {
			if _, err := os.Stat(filepath.Join(home, pending.PreviousMarker)); !os.IsNotExist(err) {
				t.Fatalf("retry left prior receipt %s: %v", pending.PreviousMarker, err)
			}
		}
	}
	if _, err := os.Stat(manifestPath); !os.IsNotExist(err) {
		t.Fatalf("retry left setup manifest: %v", err)
	}
}

func TestUserTeardownRemovesSkillBeforeReceiptAndRetries(t *testing.T) {
	s, root := service(t)
	home := t.TempDir()
	s.userHome = func() (string, error) { return home, nil }
	s.userInstructions = func(home string) (string, error) { return filepath.Join(home, ".codex", "AGENTS.md"), nil }
	if _, err := s.Run(context.Background(), root, false, Options{Skills: true, Scope: "user"}); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(home, ".agents", "dyad", "setup.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var state manifest
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	files, _, conflicts, _, err := s.planAgentTeardown(root, "user")
	if err != nil || len(conflicts) != 0 {
		t.Fatalf("teardown plan conflicts=%v err=%v", conflicts, err)
	}
	sort.Slice(files, func(i, j int) bool {
		if files[i].finalize != files[j].finalize {
			return !files[i].finalize
		}
		return files[i].path < files[j].path
	})
	skillCount := 0
	for _, file := range files {
		if strings.Contains(file.rootRel, filepath.Join("skills", "dyad")) && !file.finalize {
			skillCount++
		}
	}
	if skillCount == 0 || skillCount != len(state.Pending) {
		t.Fatalf("unexpected skill/receipt plan: skills=%d receipts=%d files=%+v", skillCount, len(state.Pending), files)
	}
	completed, err := applyTeardownPlan(teardownPlan{files: files}, func(index int) error {
		if index == skillCount {
			return fmt.Errorf("injected interruption before receipt cleanup")
		}
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "injected interruption") || len(completed) != skillCount {
		t.Fatalf("teardown interruption completed=%v err=%v", completed, err)
	}
	for key, receipt := range state.Pending {
		target := filepath.Join(home, filepath.FromSlash(key))
		if _, err := os.Stat(target); !os.IsNotExist(err) {
			t.Fatalf("skill was not removed before receipt %s: %v", key, err)
		}
		if _, err := os.Stat(filepath.Join(home, receipt.Marker)); err != nil {
			t.Fatalf("receipt was removed before skill teardown completed: %s: %v", receipt.Marker, err)
		}
	}

	retryFiles, _, retryConflicts, _, err := s.planAgentTeardown(root, "user")
	if err != nil || len(retryConflicts) != 0 {
		t.Fatalf("teardown retry conflicts=%v err=%v", retryConflicts, err)
	}
	sort.Slice(retryFiles, func(i, j int) bool {
		if retryFiles[i].finalize != retryFiles[j].finalize {
			return !retryFiles[i].finalize
		}
		return retryFiles[i].path < retryFiles[j].path
	})
	if _, err := applyTeardownPlan(teardownPlan{files: retryFiles}, nil); err != nil {
		t.Fatalf("teardown retry: %v", err)
	}
	for _, receipt := range state.Pending {
		if _, err := os.Stat(filepath.Join(home, receipt.Marker)); !os.IsNotExist(err) {
			t.Fatalf("teardown retry left receipt %s: %v", receipt.Marker, err)
		}
	}
	if _, err := os.Stat(manifestPath); !os.IsNotExist(err) {
		t.Fatalf("teardown retry left ownership manifest: %v", err)
	}
}

func TestTeardownAllowsAbsentPendingInstallAfterInterruption(t *testing.T) {
	for _, scope := range []string{"project", "user"} {
		t.Run(scope, func(t *testing.T) {
			s, root := service(t)
			home := t.TempDir()
			if scope == "user" {
				s.userHome = func() (string, error) { return home, nil }
				s.userInstructions = func(home string) (string, error) { return filepath.Join(home, ".codex", "AGENTS.md"), nil }
			}
			metadata := manifestPath
			if scope == "user" {
				metadata = filepath.Join(".agents", "dyad", "setup.json")
			}
			s.afterApplyFile = func(path string) error {
				if path == metadata {
					return fmt.Errorf("injected interruption after pending checkpoint")
				}
				return nil
			}
			if _, err := s.Run(context.Background(), root, false, Options{Skills: true, Scope: scope}); err == nil || !strings.Contains(err.Error(), "injected interruption") {
				t.Fatalf("setup did not stop after the intent checkpoint: %v", err)
			}
			_, actions, conflicts, _, err := s.planAgentTeardown(root, scope)
			if err != nil {
				t.Fatal(err)
			}
			if len(conflicts) != 0 {
				t.Fatalf("teardown blocked on absent pending targets and receipts: %v", conflicts)
			}
			foundAbsent := false
			for _, action := range actions {
				if action.Action == "already absent" {
					foundAbsent = true
					break
				}
			}
			if !foundAbsent {
				t.Fatalf("teardown did not report absent pending skill paths: %+v", actions)
			}
		})
	}
}

func TestSetupDoesNotClaimOrRemovePreexistingIdenticalSkill(t *testing.T) {
	s, root := service(t)
	path := filepath.Join(root, ".agents", "skills", "dyad", "SKILL.md")
	want, err := fs.ReadFile(s.skillFiles, "dyad/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, want, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Run(context.Background(), root, false, Options{Skills: true}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, manifestPath))
	if err != nil {
		t.Fatal(err)
	}
	var state manifest
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	key := filepath.ToSlash(filepath.Join(".agents", "skills", "dyad", "SKILL.md"))
	if state.Owned[key] {
		t.Fatalf("byte-identical pre-existing file was marked owned: %+v", state)
	}
	if _, ok := state.Pending[key]; ok {
		t.Fatalf("byte-identical pre-existing file received pending receipt: %+v", state.Pending[key])
	}
	preview, err := s.Teardown(context.Background(), root, true, TeardownOptions{RemoveAll: true})
	if err != nil || len(preview.Conflicts) != 0 {
		t.Fatalf("teardown preview=%+v err=%v", preview, err)
	}
	if _, err := s.Teardown(context.Background(), root, false, TeardownOptions{RemoveAll: true, ExpectedPlan: preview.PlanDigest}); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("teardown removed or changed pre-existing skill: got=%q err=%v", got, err)
	}
}

func TestTeardownPreservesUnprovenPendingSkillTarget(t *testing.T) {
	s, root := service(t)
	targetRel := filepath.Join(".agents", "skills", "dyad", "references", "init.md")
	target := filepath.Join(root, targetRel)
	s.afterApplyFile = func(path string) error {
		if path == targetRel {
			return fmt.Errorf("injected interruption")
		}
		return nil
	}
	if _, err := s.Run(context.Background(), root, false, Options{Skills: true}); err == nil {
		t.Fatal("setup succeeded despite injected interruption")
	}
	want, err := fs.ReadFile(s.skillFiles, "dyad/references/init.md")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, want, 0o644); err != nil {
		t.Fatal(err)
	}
	files, _, conflicts, _, err := s.planAgentTeardown(root, "project")
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) == 0 || !strings.Contains(strings.Join(conflicts, " "), "setup receipt") {
		t.Fatalf("teardown did not report ambiguous pending ownership: %v", conflicts)
	}
	for _, file := range files {
		if file.path == target {
			t.Fatal("teardown planned to remove an identical but unproven pending target")
		}
	}
	if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, want) {
		t.Fatalf("ambiguous target was not preserved: %q err=%v", got, err)
	}
}

func TestSetupInstallsAndTracksCompleteEmbeddedDyadTree(t *testing.T) {
	s, root := service(t)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
	s.skillFiles = skills.Files
	if _, err := s.Run(context.Background(), root, false, Options{Skills: true}); err != nil {
		t.Fatal(err)
	}
	count := 0
	err := fs.WalkDir(skills.Files, "dyad", func(sourcePath string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		count++
		rel := strings.TrimPrefix(sourcePath, "dyad/")
		want, err := fs.ReadFile(skills.Files, sourcePath)
		if err != nil {
			return err
		}
		target := filepath.Join(root, ".agents", "skills", "dyad", filepath.FromSlash(rel))
		got, err := os.ReadFile(target)
		if err != nil {
			return fmt.Errorf("read installed %s: %w", rel, err)
		}
		if !bytes.Equal(got, want) {
			return fmt.Errorf("installed %s differs from embedded source", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("compare installed Dyad skill tree: %v", err)
	}
	if count == 0 {
		t.Fatal("embedded Dyad skill tree is empty")
	}
	data, err := os.ReadFile(filepath.Join(root, manifestPath))
	if err != nil {
		t.Fatal(err)
	}
	var state manifest
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	if len(state.Files) != count {
		t.Fatalf("manifest tracks %d files, embedded tree has %d", len(state.Files), count)
	}
	for key, hash := range state.Files {
		if !strings.HasPrefix(key, ".agents/skills/dyad/") || !state.Owned[key] || hash == "" {
			t.Fatalf("unexpected skill ownership entry %s=%q owned=%t", key, hash, state.Owned[key])
		}
	}
	preview, err := s.Teardown(context.Background(), root, true, TeardownOptions{RemoveAll: true})
	if err != nil || len(preview.Conflicts) != 0 {
		t.Fatalf("teardown preview=%+v err=%v", preview, err)
	}
	if _, err := s.Teardown(context.Background(), root, false, TeardownOptions{RemoveAll: true, ExpectedPlan: preview.PlanDigest}); err != nil {
		t.Fatal(err)
	}
	for key := range state.Files {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(key))); !os.IsNotExist(err) {
			t.Fatalf("teardown left installed skill file %s: %v", key, err)
		}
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
	skill := ".agents/skills/dyad/SKILL.md"
	if err := os.Remove(filepath.Join(root, skill)); err != nil {
		t.Fatal(err)
	}
	originalSkill, err := fs.ReadFile(s.skillFiles, "dyad/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, setupReceiptPath(".", "project", skill, digest(originalSkill)))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, skill), oldSkill, 0o644); err != nil {
		t.Fatal(err)
	}
	state.Files[skill] = digest(oldSkill)
	delete(state.Pending, skill)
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
	if bytes.Equal(updated, oldSkill) || !bytes.Contains(updated, []byte("name: dyad")) {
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

func TestSetupUpdateReplacesOldSkillTreeWithPreviewedOwnedRetirements(t *testing.T) {
	s, root := service(t)
	ctx := context.Background()
	if _, err := s.Run(ctx, root, false, Options{Instructions: true}); err != nil {
		t.Fatal(err)
	}
	manifestFile := filepath.Join(root, manifestPath)
	manifestBytes, err := os.ReadFile(manifestFile)
	if err != nil {
		t.Fatal(err)
	}
	var state manifest
	if err := json.Unmarshal(manifestBytes, &state); err != nil {
		t.Fatal(err)
	}
	ownedPath := ".agents/skills/dyad-planning/SKILL.md"
	ownedBytes := []byte("previous owned planning skill\n")
	unownedPath := ".agents/skills/dyad-migration/SKILL.md"
	unownedBytes := []byte("pre-existing migration skill\n")
	symlinkPath := ".agents/skills/dyad-migration/agents/openai.yaml"
	for path, content := range map[string][]byte{ownedPath: ownedBytes, unownedPath: unownedBytes} {
		absolute := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(absolute), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(absolute, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	outside := filepath.Join(t.TempDir(), "outside.yaml")
	if err := os.WriteFile(outside, []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(filepath.Join(root, symlinkPath)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, symlinkPath)); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string][]byte{ownedPath: ownedBytes, unownedPath: unownedBytes, symlinkPath: []byte("expected old metadata")} {
		key := filepath.ToSlash(path)
		state.Files[key] = digest(content)
		state.Owned[key] = path == ownedPath || path == symlinkPath
	}
	unknownPath := "custom/unknown.txt"
	state.Files[unknownPath] = digest([]byte("unknown"))
	state.Owned[unknownPath] = true
	manifestBytes, err = json.MarshalIndent(state, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestFile, append(manifestBytes, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}

	options := Options{Instructions: true, Skills: true, Update: true}
	preview, err := s.Run(ctx, root, true, options)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Conflicts) != 3 {
		t.Fatalf("expected unowned, symlink, and unknown-target conflicts, got %v", preview.Conflicts)
	}
	if _, err := os.Stat(filepath.Join(root, ".agents/skills/dyad/SKILL.md")); !os.IsNotExist(err) {
		t.Fatalf("preview installed the new skill: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ownedPath)); err != nil {
		t.Fatalf("preview removed an old skill: %v", err)
	}
	options.ExpectedPlan = preview.PlanDigest
	result, err := s.Run(ctx, root, false, options)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"SKILL.md", "agents/openai.yaml", "references/init.md", "references/plan/plan.md"} {
		if _, err := os.Stat(filepath.Join(root, ".agents/skills/dyad", filepath.FromSlash(file))); err != nil {
			t.Fatalf("new skill file %s was not installed: %v", file, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ownedPath)); !os.IsNotExist(err) {
		t.Fatalf("owned old skill remains: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(root, unownedPath)); err != nil || !bytes.Equal(got, unownedBytes) {
		t.Fatalf("unowned old skill changed: %q err=%v", got, err)
	}
	if info, err := os.Lstat(filepath.Join(root, symlinkPath)); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("old symlink was removed or followed: info=%v err=%v", info, err)
	}
	if len(result.Conflicts) != 3 {
		t.Fatalf("apply hid preserved conflicts: %v", result.Conflicts)
	}
	finalBytes, err := os.ReadFile(manifestFile)
	if err != nil {
		t.Fatal(err)
	}
	state = manifest{}
	if err := json.Unmarshal(finalBytes, &state); err != nil {
		t.Fatal(err)
	}
	if _, ok := state.Files[ownedPath]; ok {
		t.Fatalf("removed file remains in ownership manifest: %+v", state.Files)
	}
	if state.Files[unownedPath] == "" || state.Files[unknownPath] == "" {
		t.Fatalf("preserved targets lost manifest evidence: %+v", state.Files)
	}
}

func TestClassicCutoverPreservesUnrecognizedSkillFiles(t *testing.T) {
	s, root := service(t)
	oldPath := filepath.Join(root, ".agents/skills/dyad-planning/SKILL.md")
	oldBytes := []byte("customized Classic skill\n")
	if err := os.MkdirAll(filepath.Dir(oldPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldPath, oldBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	options := Options{Skills: true, Migrating: true}
	preview, err := s.Run(context.Background(), root, true, options)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Conflicts) != 1 || !strings.Contains(preview.Conflicts[0], "recognized Classic") {
		t.Fatalf("customized Classic skill was not reported: %+v", preview)
	}
	options.ExpectedPlan = preview.PlanDigest
	result, err := s.Run(context.Background(), root, false, options)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Conflicts) != 1 {
		t.Fatalf("apply hid the preserved Classic conflict: %+v", result)
	}
	if got, err := os.ReadFile(oldPath); err != nil || !bytes.Equal(got, oldBytes) {
		t.Fatalf("customized Classic skill changed: %q err=%v", got, err)
	}
	if _, err := os.Stat(filepath.Join(root, ".agents/skills/dyad/SKILL.md")); err != nil {
		t.Fatalf("new skill was not installed: %v", err)
	}
}

func TestClassicCutoverRequiresDigestForManifestTrackedFile(t *testing.T) {
	s, root := service(t)
	if _, err := s.Run(context.Background(), root, false, Options{Instructions: true}); err != nil {
		t.Fatal(err)
	}
	oldBytes, err := os.ReadFile("testdata/dyad-planning.txt")
	if err != nil {
		t.Fatal(err)
	}
	oldPath := ".agents/skills/dyad-planning/SKILL.md"
	absolute := filepath.Join(root, oldPath)
	if err := os.MkdirAll(filepath.Dir(absolute), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(absolute, oldBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	manifestFile := filepath.Join(root, manifestPath)
	data, err := os.ReadFile(manifestFile)
	if err != nil {
		t.Fatal(err)
	}
	var state manifest
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	state.Files[oldPath] = ""
	state.Owned[oldPath] = true
	data, err = json.MarshalIndent(state, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestFile, append(data, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	preview, err := s.Run(context.Background(), root, true, Options{Skills: true, Migrating: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Conflicts) != 1 || !strings.Contains(preview.Conflicts[0], "ownership digest") {
		t.Fatalf("manifest hash gap was not surfaced: %+v", preview)
	}
	if got, err := os.ReadFile(absolute); err != nil || !bytes.Equal(got, oldBytes) {
		t.Fatalf("tracked Classic file changed: %q err=%v", got, err)
	}
}

func TestUserSetupUpdateRetiresOnlyManifestOwnedOldSkill(t *testing.T) {
	s, root := service(t)
	home := t.TempDir()
	s.userHome = func() (string, error) { return home, nil }
	s.userInstructions = func(home string) (string, error) { return filepath.Join(home, ".codex", "AGENTS.md"), nil }
	if _, err := s.Run(context.Background(), root, false, Options{Scope: "user", Instructions: true}); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(home, ".agents", "dyad", "setup.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var state manifest
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	oldRel := filepath.Join(".agents", "skills", "dyad-migration", "SKILL.md")
	oldPath := filepath.Join(home, oldRel)
	oldBytes := []byte("owned old user skill\n")
	if err := os.MkdirAll(filepath.Dir(oldPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldPath, oldBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	key := filepath.ToSlash(oldPath)
	state.Files[key] = digest(oldBytes)
	state.Owned[key] = true
	data, err = json.MarshalIndent(state, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, append(data, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	options := Options{Scope: "user", Instructions: true, Skills: true, Update: true}
	preview, err := s.Run(context.Background(), root, true, options)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fmtActions(preview.Actions), oldPath) {
		t.Fatalf("user-scope retirement missing from preview: %+v", preview.Actions)
	}
	options.ExpectedPlan = preview.PlanDigest
	if _, err := s.Run(context.Background(), root, false, options); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatalf("owned old user skill remains: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".agents", "skills", "dyad", "references", "init.md")); err != nil {
		t.Fatalf("new user skill was not installed: %v", err)
	}
}

func TestSetupUpdateRetryPrunesAlreadyRemovedOwnedSkillFromManifest(t *testing.T) {
	s, root := service(t)
	if _, err := s.Run(context.Background(), root, false, Options{Skills: true}); err != nil {
		t.Fatal(err)
	}
	manifestFile := filepath.Join(root, manifestPath)
	data, err := os.ReadFile(manifestFile)
	if err != nil {
		t.Fatal(err)
	}
	var state manifest
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	oldPath := ".agents/skills/dyad-planning/SKILL.md"
	state.Files[oldPath] = digest([]byte("already removed"))
	state.Owned[oldPath] = true
	data, err = json.MarshalIndent(state, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestFile, append(data, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	options := Options{Skills: true, Update: true}
	preview, err := s.Run(context.Background(), root, true, options)
	if err != nil {
		t.Fatal(err)
	}
	options.ExpectedPlan = preview.PlanDigest
	if _, err := s.Run(context.Background(), root, false, options); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(manifestFile)
	if err != nil {
		t.Fatal(err)
	}
	state = manifest{}
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	if _, ok := state.Files[oldPath]; ok {
		t.Fatalf("retry left absent old target in manifest: %+v", state.Files)
	}
	options.ExpectedPlan = ""
	again, err := s.Run(context.Background(), root, false, options)
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range again.Actions {
		if action.Action != "unchanged" {
			t.Fatalf("retry was not idempotent: %+v", again.Actions)
		}
	}
}

func TestSetupConflictAndSymlinkArePreflighted(t *testing.T) {
	for _, kind := range []string{"different skill", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			s, root := service(t)
			if err := os.MkdirAll(filepath.Join(root, ".agents", "skills", "dyad"), 0o755); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(root, ".agents", "skills", "dyad", "SKILL.md")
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
	if preview.Scope != "user" || !strings.Contains(fmtActions(preview.Actions), filepath.Join(home, ".agents/skills/dyad/SKILL.md")) {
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
	for _, path := range []string{".agents/skills/dyad/SKILL.md", ".agents/dyad/setup.json"} {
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
	if _, err := os.Stat(filepath.Join(home, ".agents", "skills", "dyad", "SKILL.md")); err != nil {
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
	data, err := os.ReadFile(filepath.Join(root, ".agents", "skills", "dyad", "SKILL.md"))
	if err != nil || !bytes.Contains(data, []byte("name: dyad")) {
		t.Fatalf("new Dyad skill was not installed: %q err=%v", data, err)
	}
	for _, path := range []string{
		".agents/skills/dyad-planning/SKILL.md",
		".agents/skills/dyad-migration/SKILL.md",
		".claude/skills/dyad-planning/SKILL.md",
		".claude/skills/dyad-migration/SKILL.md",
	} {
		if _, err := os.Lstat(filepath.Join(root, path)); !os.IsNotExist(err) {
			t.Fatalf("recognized Classic skill was not retired at %s: %v", path, err)
		}
	}
}

func TestMigrationForceReplacesOnlyMarkedClassicContent(t *testing.T) {
	s, root := service(t)
	old, err := os.ReadFile("testdata/classic-instructions.txt")
	if err != nil {
		t.Fatal(err)
	}
	old = bytes.Replace(old, []byte("local project task ledger"), []byte("customized task ledger"), 1)
	original := append(append([]byte("project guidance\n\n"), old...), []byte("other guidance\n")...)
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), original, 0o644); err != nil {
		t.Fatal(err)
	}
	oldSkillPath := filepath.Join(root, ".agents", "skills", "dyad-planning", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(oldSkillPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldSkillPath, []byte("user-edited Classic skill\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	options := Options{Instructions: true, Skills: true, Migrating: true, ForceReplace: true}
	preview, err := s.Run(context.Background(), root, true, options)
	if err != nil {
		t.Fatal(err)
	}
	if !preview.ForceReplaced {
		t.Fatalf("preview did not report force replacement: %+v", preview)
	}
	if len(preview.Conflicts) != 0 {
		t.Fatalf("forced preview conflicts: %v", preview.Conflicts)
	}
	unchanged, _ := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if !bytes.Equal(unchanged, original) {
		t.Fatal("forced preview modified instructions")
	}
	if err := os.Mkdir(filepath.Join(root, ".dyad"), 0o755); err != nil {
		t.Fatal(err)
	}
	options.ExpectedPlan = preview.PlanDigest
	if _, err := s.Run(context.Background(), root, false, options); err != nil {
		t.Fatal(err)
	}
	actual, _ := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if string(actual) != "project guidance\n\n"+instructions+"other guidance\n" {
		t.Fatalf("forced replacement changed content outside markers: %q", actual)
	}
	if _, err := os.Lstat(oldSkillPath); !os.IsNotExist(err) {
		t.Fatalf("modified Classic skill was not retired: %v", err)
	}
}

func TestMigrationForceDoesNotReplaceUnmarkedClassicContent(t *testing.T) {
	s, root := service(t)
	original := []byte("project guidance\nUse `start_task` to claim work.\n")
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), original, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Run(context.Background(), root, true, Options{Instructions: true, Migrating: true, ForceReplace: true}); err == nil {
		t.Fatal("unmarked Classic instructions were accepted with force")
	}
	got, _ := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if !bytes.Equal(got, original) {
		t.Fatal("forced preview changed unmarked instructions")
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
