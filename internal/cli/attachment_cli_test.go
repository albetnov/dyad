package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/search"
)

func sampleAttachment() attachment.Attachment {
	return attachment.Attachment{
		ID:        core.AttachmentID(3),
		ProjectID: core.ProjectID(1),
		TaskID:    ptrTaskID(7),
		Filename:  "spec.md",
		Path:      "/tmp/dyad/attachments/proj_1/abc.md",
		MediaType: "text/markdown",
		Size:      42,
		Caption:   "Auth spec",
		CreatedAt: time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC),
	}
}

func TestAttachmentAddCommand(t *testing.T) {
	var got attachment.AddInput
	deps := Deps{
		Attachments: AttachmentDeps{
			Add: func(_ context.Context, input attachment.AddInput) (attachment.Attachment, error) {
				got = input
				return sampleAttachment(), nil
			},
		},
	}

	out, errOut, err := execute(t, deps, "attachment", "add", "TSK-7", "./spec.md", "--caption", "Auth spec", "--json")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if errOut != "" {
		t.Fatalf("stderr = %q", errOut)
	}
	if got.TaskID == nil || *got.TaskID != 7 || got.SourcePath != "./spec.md" || got.Caption != "Auth spec" {
		t.Fatalf("AddInput = %+v", got)
	}

	var output attachmentOutput
	if err := json.Unmarshal([]byte(out), &output); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if output.ID != "ATT-3" || output.URI != "dyad://attachment/ATT-3" || output.TaskID != "TSK-7" {
		t.Fatalf("output = %+v", output)
	}
}

func TestAttachmentListAndShowCommands(t *testing.T) {
	deps := Deps{
		Attachments: AttachmentDeps{
			List: func(_ context.Context, input attachment.ListInput) ([]attachment.Attachment, error) {
				if input.TaskID == nil || *input.TaskID != 7 {
					t.Fatalf("ListInput = %+v", input)
				}
				return []attachment.Attachment{sampleAttachment()}, nil
			},
			Get: func(_ context.Context, id core.AttachmentID) (attachment.Attachment, error) {
				if id != 3 {
					t.Fatalf("Get id = %v", id)
				}
				return sampleAttachment(), nil
			},
		},
	}

	out, _, err := execute(t, deps, "attachment", "list", "TSK-7")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if !strings.Contains(out, "ATT-3") || !strings.Contains(out, "spec.md") {
		t.Fatalf("stdout = %q", out)
	}

	out, _, err = execute(t, deps, "attachment", "show", "ATT-3", "--json")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if !strings.Contains(out, `"uri":"dyad://attachment/ATT-3"`) {
		t.Fatalf("stdout = %q", out)
	}
}

func TestSearchCommand(t *testing.T) {
	var got search.Input
	deps := Deps{
		Search: SearchDeps{
			Search: func(_ context.Context, input search.Input) ([]search.Result, error) {
				got = input
				return []search.Result{{
					Kind:        search.KindDecision,
					ID:          "DEC-2",
					ProjectID:   4,
					ProjectName: "Alpha",
					Title:       "Use signed cookies",
					Snippet:     "OAuth [callback] needs a session",
				}}, nil
			},
		},
	}

	out, _, err := execute(t, deps, "search", "oauth", "callback", "--kind", "decision", "--project", "PROJ-4", "--limit", "5")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got.Text != "oauth callback" || got.Kind != "decision" || got.Limit != 5 {
		t.Fatalf("SearchInput = %+v", got)
	}
	if got.ProjectID == nil || *got.ProjectID != 4 {
		t.Fatalf("ProjectID = %v", got.ProjectID)
	}
	if !strings.Contains(out, "Alpha  decision  DEC-2  Use signed cookies") {
		t.Fatalf("stdout = %q", out)
	}
	if !strings.Contains(out, "OAuth [callback] needs a session") {
		t.Fatalf("stdout = %q", out)
	}
}

func TestSearchCommandJSON(t *testing.T) {
	deps := Deps{
		Search: SearchDeps{
			Search: func(_ context.Context, _ search.Input) ([]search.Result, error) {
				return []search.Result{{
					Kind:        search.KindTask,
					ID:          "TSK-1",
					ProjectID:   1,
					ProjectName: "Dyad",
					Title:       "OAuth middleware",
				}}, nil
			},
		},
	}

	out, _, err := execute(t, deps, "search", "oauth", "--json")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}

	var output []searchResultOutput
	if err := json.Unmarshal([]byte(out), &output); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if len(output) != 1 || output[0].ID != "TSK-1" || output[0].Kind != "task" || output[0].ProjectName != "Dyad" {
		t.Fatalf("output = %+v", output)
	}
}

func TestSearchCommandRejectsInvalidProject(t *testing.T) {
	deps := Deps{
		Search: SearchDeps{
			Search: func(_ context.Context, _ search.Input) ([]search.Result, error) {
				t.Fatal("Search was called with an invalid project")
				return nil, nil
			},
		},
	}

	if _, _, err := execute(t, deps, "search", "oauth", "--project", "nope"); err == nil {
		t.Fatal("Execute() error = nil, want error")
	}
}

func ptrTaskID(id core.TaskID) *core.TaskID { return &id }
