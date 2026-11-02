package attachment

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/albetnov/dyad/internal/core"
)

const markdownFixture = `# OAuth discovery

Intro.

## Refresh tokens

Rotate.

### Rotation window

Details.

` + "```text" + `
# Not a heading
` + "```" + `

## Refresh tokens ##

Duplicate.

# Next
Tail.`

func TestMarkdownSections(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepository{}
	service := newTextService(t, dir, repo)
	created := addTextAttachment(t, service, dir, "spec.md", markdownFixture)

	sections, err := service.MarkdownSections(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("MarkdownSections() error = %v", err)
	}
	want := []MarkdownSection{
		{ID: "oauth-discovery", Title: "OAuth discovery", Level: 1, StartLine: 1, EndLine: 20},
		{ID: "refresh-tokens", Title: "Refresh tokens", Level: 2, StartLine: 5, EndLine: 16},
		{ID: "rotation-window", Title: "Rotation window", Level: 3, StartLine: 9, EndLine: 16},
		{ID: "refresh-tokens-1", Title: "Refresh tokens", Level: 2, StartLine: 17, EndLine: 20},
		{ID: "next", Title: "Next", Level: 1, StartLine: 21, EndLine: 22},
	}
	if len(sections) != len(want) {
		t.Fatalf("sections = %+v, want %+v", sections, want)
	}
	for i := range want {
		if sections[i] != want[i] {
			t.Fatalf("section %d = %+v, want %+v", i, sections[i], want[i])
		}
	}
}

func TestMarkdownSectionsCacheAndDelete(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepository{}
	service := newTextService(t, dir, repo)
	created := addTextAttachment(t, service, dir, "spec.md", markdownFixture)

	if _, err := service.MarkdownSections(context.Background(), created.ID); err != nil {
		t.Fatalf("MarkdownSections() error = %v", err)
	}
	if _, ok := service.markdownCache.Load(created.ID); !ok {
		t.Fatal("section index was not cached")
	}
	if err := os.Remove(created.Path); err != nil {
		t.Fatalf("remove stored file: %v", err)
	}
	if _, err := service.MarkdownSections(context.Background(), created.ID); err != nil {
		t.Fatalf("cached MarkdownSections() error = %v", err)
	}
	if _, err := service.Delete(context.Background(), created.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, ok := service.markdownCache.Load(created.ID); ok {
		t.Fatal("section index survived delete")
	}
}

func TestReadRangesByLineAndSection(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepository{}
	service := newTextService(t, dir, repo)
	created := addTextAttachment(t, service, dir, "spec.md", markdownFixture)

	ranges, err := service.ReadRanges(context.Background(), created.ID, []RangeInput{
		{Section: "refresh-tokens"},
		{StartLine: 21, EndLine: 22},
		{StartLine: 3},
		{Section: "Rotation window"},
	})
	if err != nil {
		t.Fatalf("ReadRanges() error = %v", err)
	}
	if len(ranges) != 4 {
		t.Fatalf("ranges = %+v", ranges)
	}
	if ranges[0].Section != "refresh-tokens" || ranges[0].Title != "Refresh tokens" ||
		ranges[0].StartLine != 5 || ranges[0].EndLine != 16 {
		t.Fatalf("section range = %+v", ranges[0])
	}
	if got := string(ranges[0].Data); got != "## Refresh tokens\n\nRotate.\n\n### Rotation window\n\nDetails.\n\n```text\n# Not a heading\n```\n\n" {
		t.Fatalf("section content = %q", got)
	}
	if got := string(ranges[1].Data); got != "# Next\nTail." {
		t.Fatalf("line range = %q", got)
	}
	if got := string(ranges[2].Data); got != "Intro.\n" {
		t.Fatalf("single line = %q", got)
	}
	if ranges[3].Section != "rotation-window" || ranges[3].StartLine != 9 || ranges[3].EndLine != 16 {
		t.Fatalf("title range = %+v", ranges[3])
	}
}

func TestReadRangesPlainText(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepository{}
	service := newTextService(t, dir, repo)
	created := addTextAttachment(t, service, dir, "notes.txt", "alpha\nbeta\ngamma\n")

	ranges, err := service.ReadRanges(context.Background(), created.ID, []RangeInput{{StartLine: 2, EndLine: 3}})
	if err != nil {
		t.Fatalf("ReadRanges() error = %v", err)
	}
	if len(ranges) != 1 || string(ranges[0].Data) != "beta\ngamma\n" {
		t.Fatalf("ranges = %+v", ranges)
	}

	_, err = service.ReadRanges(context.Background(), created.ID, []RangeInput{{Section: "beta"}})
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("section on plain text error = %v", err)
	}
}

func TestReadRangesRejectsInvalidInput(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepository{}
	service := newTextService(t, dir, repo)
	markdown := addTextAttachment(t, service, dir, "spec.md", markdownFixture)
	plain := addTextAttachment(t, service, dir, "notes.txt", "alpha\nbeta\n")
	binary := addTextAttachment(t, service, dir, "image.png", "\x89PNG")

	tests := []struct {
		name   string
		id     core.AttachmentID
		inputs []RangeInput
	}{
		{name: "no ranges", id: markdown.ID},
		{name: "zero start", id: markdown.ID, inputs: []RangeInput{{StartLine: 0}}},
		{name: "end before start", id: markdown.ID, inputs: []RangeInput{{StartLine: 3, EndLine: 2}}},
		{name: "beyond end", id: plain.ID, inputs: []RangeInput{{StartLine: 3, EndLine: 4}}},
		{name: "section and lines", id: markdown.ID, inputs: []RangeInput{{Section: "next", StartLine: 1}}},
		{name: "missing section", id: markdown.ID, inputs: []RangeInput{{Section: "missing"}}},
		{name: "binary", id: binary.ID, inputs: []RangeInput{{StartLine: 1}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := service.ReadRanges(context.Background(), tt.id, tt.inputs)
			if !errors.Is(err, core.ErrInvalidInput) {
				t.Fatalf("error = %v, want invalid input", err)
			}
		})
	}
}

func TestMarkdownSectionsRequireMarkdown(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepository{}
	service := newTextService(t, dir, repo)
	created := addTextAttachment(t, service, dir, "notes.txt", "alpha\n")

	if _, err := service.MarkdownSections(context.Background(), created.ID); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("MarkdownSections() error = %v", err)
	}
}

func addTextAttachment(t *testing.T, service *Service, dir, name, content string) Attachment {
	t.Helper()
	created, err := service.Add(context.Background(), AddInput{
		ProjectID:  1,
		SourcePath: writeTestFile(t, dir, name, content),
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	return created
}
