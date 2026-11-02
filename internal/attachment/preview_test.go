package attachment

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/core"
)

func TestPreviewMarkdownWindow(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepository{}
	service := newTextService(t, dir, repo)
	created := addTextAttachment(t, service, dir, "spec.md", markdownFixture)

	preview, err := service.Preview(context.Background(), created.ID, DefaultPreviewLimit)
	if err != nil {
		t.Fatalf("Preview() error = %v", err)
	}
	if string(preview.Data) != markdownFixture || preview.Size != int64(len(markdownFixture)) || preview.Truncated {
		t.Fatalf("preview = %+v", preview)
	}
	if len(preview.Sections) == 0 || preview.Sections[0].ID != "oauth-discovery" {
		t.Fatalf("sections = %+v", preview.Sections)
	}
}

func TestPreviewTruncatesAndKeepsSectionsInsideTheWindow(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepository{}
	service := newTextService(t, dir, repo)
	content := "# First\n\nalpha\n\n# Second\n\nbeta\n"
	created := addTextAttachment(t, service, dir, "spec.md", content)

	// A window that ends after the first heading but before the second keeps
	// one section and marks the read partial.
	preview, err := service.Preview(context.Background(), created.ID, len("# First\n\nalpha\n"))
	if err != nil {
		t.Fatalf("Preview() error = %v", err)
	}
	if !preview.Truncated || int64(len(preview.Data)) >= preview.Size {
		t.Fatalf("preview = %+v", preview)
	}
	if len(preview.Sections) != 1 || preview.Sections[0].ID != "first" {
		t.Fatalf("sections = %+v", preview.Sections)
	}
	if preview.Sections[0].EndLine > len(TextLines(preview.Data)) {
		t.Fatalf("section end %d beyond %d lines", preview.Sections[0].EndLine, len(TextLines(preview.Data)))
	}
}

func TestPreviewPlainTextHasNoSections(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepository{}
	service := newTextService(t, dir, repo)
	created := addTextAttachment(t, service, dir, "notes.txt", "alpha\nbeta\n")

	preview, err := service.Preview(context.Background(), created.ID, DefaultPreviewLimit)
	if err != nil {
		t.Fatalf("Preview() error = %v", err)
	}
	if len(preview.Sections) != 0 || string(preview.Data) != "alpha\nbeta\n" {
		t.Fatalf("preview = %+v", preview)
	}
}

func TestPreviewRejectsBinaryAndInvalidLimits(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepository{}
	service := newTextService(t, dir, repo)
	binary := addTextAttachment(t, service, dir, "image.png", "\x89PNG")
	text := addTextAttachment(t, service, dir, "notes.txt", "alpha\n")

	if _, err := service.Preview(context.Background(), binary.ID, DefaultPreviewLimit); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("binary preview error = %v", err)
	}
	if _, err := service.Preview(context.Background(), text.ID, MaxReadLimit+1); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("limit preview error = %v", err)
	}
	if _, err := service.Preview(context.Background(), 0, DefaultPreviewLimit); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("missing id preview error = %v", err)
	}
}

func TestTextLinesTrailingNewline(t *testing.T) {
	if got := len(TextLines([]byte("a\nb\n"))); got != 2 {
		t.Fatalf("line count = %d, want 2", got)
	}
	if got := strings.Join(TextLines([]byte("a\nb")), ""); got != "a\nb" {
		t.Fatalf("lines = %q", got)
	}
}
