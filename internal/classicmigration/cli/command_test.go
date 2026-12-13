package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"

	"github.com/albetnov/dyad/internal/setup"
	"github.com/albetnov/dyad/internal/workspace"
	"github.com/spf13/cobra"
	"strings"
	"testing"
)

func TestProjectAndArchiveFlagParsing(t *testing.T) {
	ids, err := parseProjectIDs([]string{"1", "42"})
	if err != nil || len(ids) != 2 || ids[0] != 1 || ids[1] != 42 {
		t.Fatalf("parseProjectIDs() = %v, %v", ids, err)
	}
	if _, err := parseProjectIDs([]string{"0"}); err == nil {
		t.Fatal("parseProjectIDs() accepted zero")
	}
	archives, err := parseArchiveTables([]string{"future_rows=preserve for review"})
	if err != nil || archives["future_rows"] != "preserve for review" {
		t.Fatalf("parseArchiveTables() = %v, %v", archives, err)
	}
	if _, err := parseArchiveTables([]string{"future_rows"}); err == nil {
		t.Fatal("parseArchiveTables() accepted a missing reason")
	}
}

func TestCommandHelpDocumentsDryRunAndExplicitApply(t *testing.T) {
	var output bytes.Buffer
	command := NewCommand(&output)
	command.SetOut(&output)
	command.SetErr(&output)
	command.SetArgs([]string{"classic", "--help"})
	if err := command.Execute(); err != nil {
		t.Fatalf("Execute help error = %v", err)
	}
	for _, expected := range []string{"--apply", "--archive-table", "--database", "--json", "--project", "--all", "--force-agent-cutover", "current project"} {
		if !strings.Contains(output.String(), expected) {
			t.Fatalf("help output missing %q:\n%s", expected, output.String())
		}
	}
}

func TestAllAndProjectFlagsCannotBeCombined(t *testing.T) {
	var output bytes.Buffer
	command := NewCommand(&output)
	command.SetArgs([]string{"classic", "--all", "--project", "1"})
	if err := command.Execute(); err == nil || !strings.Contains(err.Error(), "--all cannot be combined") {
		t.Fatalf("expected selection error, got %v", err)
	}
}

type cutoverGit struct{ root string }

func (g cutoverGit) TopLevel(context.Context, string) (string, error)        { return g.root, nil }
func (g cutoverGit) IsIgnored(context.Context, string, string) (bool, error) { return false, nil }

func TestCutoverPreviewAndApply(t *testing.T) {
	root := t.TempDir()
	git := cutoverGit{root: root}
	svc := setup.NewService(git, workspace.NewService(git))
	cmd := &cobra.Command{}
	plans, err := planCutovers(cmd, svc, []string{root}, []string{"codex"}, false, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".dyad")); !os.IsNotExist(err) {
		t.Fatalf("preview wrote workspace: %v", err)
	}
	if err := os.Mkdir(filepath.Join(root, ".dyad"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := applyCutovers(cmd, svc, plans, nil, false, false); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"AGENTS.md", ".agents/skills/dyad/SKILL.md", ".agents/skills/dyad/references/plan.md", ".codex/config.toml"} {
		if _, err := os.Stat(filepath.Join(root, name)); err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
	}
}

func TestMigrationApplyPromptNamesForceReplacement(t *testing.T) {
	title, description, affirmative, negative := migrationApplyPrompt(true)
	for _, expected := range []string{"Replace modified Classic agent files", "will be discarded", "outside the markers is kept"} {
		if !strings.Contains(title+" "+description, expected) {
			t.Fatalf("forced prompt missing %q: %q %q", expected, title, description)
		}
	}
	if affirmative != "Replace and apply" || negative != "Cancel" {
		t.Fatalf("forced prompt buttons = %q/%q", affirmative, negative)
	}
	title, description, affirmative, negative = migrationApplyPrompt(false)
	if title != "Apply this migration and agent cutover?" || description != "" || affirmative != "Apply migration" || negative != "Cancel" {
		t.Fatalf("default prompt = %q %q %q/%q", title, description, affirmative, negative)
	}
}

func TestCutoverPreviewForceReplacesModifiedMarkedInstructions(t *testing.T) {
	root := t.TempDir()
	git := cutoverGit{root: root}
	svc := setup.NewService(git, workspace.NewService(git))
	modified := "<!-- dyad:begin -->\n## Dyad\n\ncustomized task ledger\n<!-- dyad:end -->\n"
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("project guidance\n\n"+modified+"other guidance\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := &cobra.Command{}
	if _, err := planCutovers(cmd, svc, []string{root}, []string{"codex"}, false, false, false); err == nil {
		t.Fatal("modified marked instructions were accepted without force")
	}
	plans, err := planCutovers(cmd, svc, []string{root}, []string{"codex"}, false, false, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 1 || !plans[0].Setup.ForceReplaced {
		t.Fatalf("forced preview = %+v", plans)
	}
	got, _ := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if string(got) != "project guidance\n\n"+modified+"other guidance\n" {
		t.Fatal("forced preview modified AGENTS.md")
	}
}

func TestCutoverApplyRejectsSkillConflictsBeforeAnyWrites(t *testing.T) {
	root := t.TempDir()
	git := cutoverGit{root: root}
	svc := setup.NewService(git, workspace.NewService(git))
	oldPath := filepath.Join(root, ".agents", "skills", "dyad-planning", "SKILL.md")
	oldBytes := []byte("user-edited Classic skill\n")
	if err := os.MkdirAll(filepath.Dir(oldPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldPath, oldBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := &cobra.Command{}
	cmd.Flags().Bool("apply", false, "")
	if err := cmd.Flags().Set("apply", "true"); err != nil {
		t.Fatal(err)
	}
	_, err := planCutovers(cmd, svc, []string{root}, []string{"codex"}, false, false, false)
	if err == nil || !strings.Contains(err.Error(), "agent skill cutover has conflicts") {
		t.Fatalf("apply accepted a modified Classic skill: %v", err)
	}
	if got, err := os.ReadFile(oldPath); err != nil || !bytes.Equal(got, oldBytes) {
		t.Fatalf("modified Classic skill changed: %q err=%v", got, err)
	}
	if _, err := os.Stat(filepath.Join(root, ".agents", "skills", "dyad")); !os.IsNotExist(err) {
		t.Fatalf("conflicted cutover wrote the replacement skill: %v", err)
	}
}
