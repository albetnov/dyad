package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/project"
)

func projectFixture() project.Project {
	return project.Project{
		ID:          core.ProjectID(1),
		Name:        "Dyad",
		Description: "",
		RootPath:    "/tmp/dyad",
	}
}

func TestProjectShowCommand(t *testing.T) {
	deps := Deps{
		Projects: ProjectDeps{
			Current: func(context.Context) (project.Project, error) {
				fixture := projectFixture()
				fixture.Description = "## Cover"
				return fixture, nil
			},
		},
	}

	out, errOut, err := execute(t, deps, "project", "show", "--json")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if errOut != "" {
		t.Fatalf("stderr = %q", errOut)
	}
	var output projectOutput
	if err := json.Unmarshal([]byte(out), &output); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if output.ID != "PROJ-1" || output.Description != "## Cover" {
		t.Fatalf("output = %+v", output)
	}
}

func TestProjectDescribeCommand(t *testing.T) {
	var gotDescription string
	deps := Deps{
		Projects: ProjectDeps{
			Current: func(context.Context) (project.Project, error) {
				return projectFixture(), nil
			},
			UpdateDescription: func(_ context.Context, _ core.ProjectID, description string) (project.Project, error) {
				gotDescription = description
				fixture := projectFixture()
				fixture.Description = description
				return fixture, nil
			},
		},
	}

	if _, _, err := execute(t, deps, "project", "describe", "##", "Cover", "text"); err != nil {
		t.Fatalf("describe text error = %v", err)
	}
	if gotDescription != "## Cover text" {
		t.Fatalf("description = %q", gotDescription)
	}

	file := filepath.Join(t.TempDir(), "cover.md")
	if err := os.WriteFile(file, []byte("# From file\n"), 0o600); err != nil {
		t.Fatalf("write description file: %v", err)
	}
	if _, _, err := execute(t, deps, "project", "describe", "--file", file); err != nil {
		t.Fatalf("describe file error = %v", err)
	}
	if gotDescription != "# From file\n" {
		t.Fatalf("description = %q", gotDescription)
	}

	if _, _, err := execute(t, deps, "project", "describe", "--clear"); err != nil {
		t.Fatalf("describe clear error = %v", err)
	}
	if gotDescription != "" {
		t.Fatalf("cleared description = %q", gotDescription)
	}

	if _, _, err := execute(t, deps, "project", "describe"); err == nil {
		t.Fatal("describe with no input error = nil")
	}
	if _, _, err := execute(t, deps, "project", "describe", "text", "--clear"); err == nil {
		t.Fatal("describe conflicting input error = nil")
	}
}

func TestProjectAttachCommand(t *testing.T) {
	var got attachment.AddInput
	deps := Deps{
		Attachments: AttachmentDeps{
			Add: func(_ context.Context, input attachment.AddInput) (attachment.Attachment, error) {
				got = input
				projectOwned := sampleAttachment()
				projectOwned.TaskID = nil
				return projectOwned, nil
			},
		},
	}

	out, errOut, err := execute(t, deps, "project", "attach", "./cover.md", "--caption", "Cover")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if errOut != "" {
		t.Fatalf("stderr = %q", errOut)
	}
	if got.TaskID != nil || got.SourcePath != "./cover.md" || got.Caption != "Cover" {
		t.Fatalf("AddInput = %+v", got)
	}
	if !strings.Contains(out, "PROJ") || !strings.Contains(out, "spec.md") {
		t.Fatalf("output = %q", out)
	}
}
