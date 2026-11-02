package cli

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/search"
)

func sampleAttachment() attachment.Attachment {
	taskNumber := core.TaskNumber(7)
	return attachment.Attachment{
		ID:         core.AttachmentID(3),
		ProjectID:  core.ProjectID(1),
		TaskID:     ptrTaskID(7),
		TaskNumber: &taskNumber,
		Filename:   "spec.md",
		Path:       "/tmp/dyad/attachments/proj_1/abc.md",
		MediaType:  "text/markdown",
		Size:       42,
		Caption:    "Auth spec",
		CreatedAt:  time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC),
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

func TestAttachmentShowContentAndPathCommands(t *testing.T) {
	var got attachment.ReadInput
	deps := Deps{
		Attachments: AttachmentDeps{
			Get: func(_ context.Context, id core.AttachmentID) (attachment.Attachment, error) {
				if id != 3 {
					t.Fatalf("Get id = %v", id)
				}
				return sampleAttachment(), nil
			},
			Read: func(_ context.Context, input attachment.ReadInput) (attachment.Content, error) {
				got = input
				return attachment.Content{
					Attachment: sampleAttachment(),
					Data:       []byte("hello"),
					Offset:     input.Offset,
					Size:       9,
					Truncated:  true,
					NextOffset: 5,
				}, nil
			},
		},
	}

	out, errOut, err := execute(t, deps, "attachment", "show", "dyad://attachment/ATT-3", "--content", "--offset", "0", "--limit", "5")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got.ID != 3 || got.Offset != 0 || got.Limit != 5 {
		t.Fatalf("ReadInput = %+v", got)
	}
	if out != "hello" {
		t.Fatalf("stdout = %q", out)
	}
	if !strings.Contains(errOut, "truncated at 5 of 9 bytes; continue with --offset 5") {
		t.Fatalf("stderr = %q", errOut)
	}

	out, errOut, err = execute(t, deps, "attachment", "path", "ATT-3")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if out != sampleAttachment().Path+"\n" || errOut != "" {
		t.Fatalf("stdout = %q, stderr = %q", out, errOut)
	}

	if _, _, err := execute(t, deps, "attachment", "show", "ATT-3", "--content", "--json"); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("error = %v, want ErrInvalidInput", err)
	}
	if _, _, err := execute(t, deps, "attachment", "show", "dyad://task/TSK-1"); err == nil {
		t.Fatal("unknown URI error = nil, want error")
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

func TestAttachmentUpdateAndSupersedeCommands(t *testing.T) {
	var (
		gotUpdate    attachment.UpdateInput
		gotSupersede [2]core.AttachmentID
	)

	deps := Deps{
		Attachments: AttachmentDeps{
			Update: func(_ context.Context, input attachment.UpdateInput) (attachment.Attachment, error) {
				gotUpdate = input
				updated := sampleAttachment()
				updated.ID = core.AttachmentID(4)
				if input.Caption != nil {
					updated.Caption = *input.Caption
				}
				return updated, nil
			},
			Supersede: func(_ context.Context, id, supersededBy core.AttachmentID) (attachment.Attachment, error) {
				gotSupersede = [2]core.AttachmentID{id, supersededBy}
				return sampleAttachment(), nil
			},
			List: func(_ context.Context, input attachment.ListInput) ([]attachment.Attachment, error) {
				if !input.IncludeSuperseded {
					t.Fatalf("ListInput = %+v, want superseded revisions", input)
				}
				return []attachment.Attachment{sampleAttachment()}, nil
			},
		},
	}

	out, _, err := execute(t, deps, "attachment", "update", "ATT-3", "./spec.md", "--caption", "second revision")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if gotUpdate.ID != 3 || gotUpdate.SourcePath != "./spec.md" || gotUpdate.Caption == nil || *gotUpdate.Caption != "second revision" {
		t.Fatalf("UpdateInput = %+v", gotUpdate)
	}
	if !strings.Contains(out, "ATT-4") {
		t.Fatalf("stdout = %q", out)
	}

	if _, _, err := execute(t, deps, "attachment", "update", "ATT-3", "./spec.md"); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if gotUpdate.Caption != nil {
		t.Fatalf("UpdateInput caption = %v, want nil", *gotUpdate.Caption)
	}

	if _, _, err := execute(t, deps, "attachment", "supersede", "ATT-3", "--by", "dyad://attachment/ATT-4"); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if gotSupersede != [2]core.AttachmentID{3, 4} {
		t.Fatalf("Supersede args = %v", gotSupersede)
	}

	if _, _, err := execute(t, deps, "attachment", "supersede", "ATT-3"); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("error = %v, want ErrInvalidInput", err)
	}

	if _, _, err := execute(t, deps, "attachment", "list", "TSK-7", "--all"); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
}

func TestAttachmentCheckoutCommand(t *testing.T) {
	var gotDir string
	deps := Deps{
		Attachments: AttachmentDeps{
			Download: func(_ context.Context, id core.AttachmentID, dir string) (attachment.Download, error) {
				if id != 3 {
					t.Fatalf("Download id = %v", id)
				}
				gotDir = dir
				return attachment.Download{
					Attachment: sampleAttachment(),
					Path:       filepath.Join(dir, "ATT-3-spec.md"),
				}, nil
			},
		},
	}

	out, errOut, err := execute(t, deps, "attachment", "checkout", "ATT-3", "--out", "/tmp/checkout")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if errOut != "" {
		t.Fatalf("stderr = %q", errOut)
	}
	if gotDir != "/tmp/checkout" {
		t.Fatalf("download dir = %q", gotDir)
	}
	if strings.TrimSpace(out) != "/tmp/checkout/ATT-3-spec.md" {
		t.Fatalf("stdout = %q", out)
	}

	out, _, err = execute(t, deps, "attachment", "checkout", "ATT-3", "--out", "/tmp/checkout", "--json")
	if err != nil {
		t.Fatalf("Execute(--json) error = %v", err)
	}
	var output attachmentDownloadOutput
	if err := json.Unmarshal([]byte(out), &output); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if output.ID != "ATT-3" || output.URI != "dyad://attachment/ATT-3" || output.Path != "/tmp/checkout/ATT-3-spec.md" {
		t.Fatalf("output = %+v", output)
	}
	if output.Filename != "spec.md" || output.MediaType != "text/markdown" || output.Size != 42 {
		t.Fatalf("output = %+v", output)
	}
}

func TestAttachmentDeleteCommand(t *testing.T) {
	var (
		got    core.AttachmentID
		result = attachment.DeleteResult{
			Deleted: []core.AttachmentID{5},
			Current: new(core.AttachmentID(3)),
		}
	)
	deps := Deps{
		Attachments: AttachmentDeps{
			Delete: func(_ context.Context, id core.AttachmentID) (attachment.DeleteResult, error) {
				got = id
				return result, nil
			},
		},
	}

	if _, _, err := execute(t, deps, "attachment", "delete", "ATT-5"); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("Execute(without --yes) error = %v, want ErrInvalidInput", err)
	}

	out, errOut, err := execute(t, deps, "attachment", "delete", "ATT-5", "--yes")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if errOut != "" {
		t.Fatalf("stderr = %q", errOut)
	}
	if got != 5 {
		t.Fatalf("Delete id = %v", got)
	}
	if want := "Deleted ATT-5\nATT-3 is now current\n"; out != want {
		t.Fatalf("stdout = %q, want %q", out, want)
	}

	result = attachment.DeleteResult{Deleted: []core.AttachmentID{1, 2, 3}}
	out, _, err = execute(t, deps, "attachment", "delete", "ATT-2", "--yes", "--json")
	if err != nil {
		t.Fatalf("Execute(--json) error = %v", err)
	}
	var output attachmentDeleteOutput
	if err := json.Unmarshal([]byte(out), &output); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if len(output.Deleted) != 3 || output.Current != "" {
		t.Fatalf("output = %+v", output)
	}
	if output.Deleted[0] != "ATT-1" || output.Deleted[2] != "ATT-3" {
		t.Fatalf("deleted = %v", output.Deleted)
	}

	out, _, err = execute(t, deps, "attachment", "delete", "ATT-2", "--yes")
	if err != nil {
		t.Fatalf("Execute(chain) error = %v", err)
	}
	if want := "Deleted 3 revisions: ATT-1, ATT-2, ATT-3\n"; out != want {
		t.Fatalf("stdout = %q, want %q", out, want)
	}
}
