package cli

import (
	"bytes"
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
	for _, expected := range []string{"--apply", "--archive-table", "--database", "--json", "--project", "--all", "current project"} {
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
