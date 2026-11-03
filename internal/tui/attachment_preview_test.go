package tui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/tui/termimage"
)

func TestAttachmentMarkdownReader(t *testing.T) {
	m, _ := attachmentModel(t, 120, 30)
	m = prepareAttachmentPreview(t, m)
	if !m.drawer.Previewing() {
		t.Fatal("attachment preview did not open")
	}

	frame := ansi.Strip(m.View().Content)
	for _, want := range []string{
		"ATT-1  oauth.md", "MARKDOWN 1/5", "OAuth discovery",
		"Authorization code", "PKCE", "Refresh tokens rotate.",
	} {
		if !strings.Contains(frame, want) {
			t.Fatalf("reader is missing %q:\n%s", want, frame)
		}
	}
	if line, _ := m.footerLayout(); !strings.Contains(line, "h/l section") || !strings.Contains(line, "t contents") {
		t.Fatalf("reader footer = %q", line)
	}

	m, _ = send(t, m, keyPress('l'))
	frame = ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "MARKDOWN 2/5") || !strings.Contains(frame, "The client redirects with a challenge.") {
		t.Fatalf("section navigation did not move the body:\n%s", frame)
	}

	m, _ = send(t, m, specialKey(tea.KeyEscape))
	if m.drawer.Previewing() || !m.drawer.Open() {
		t.Fatal("esc did not return to the attachment list")
	}
	m, _ = send(t, m, specialKey(tea.KeyEscape))
	if m.drawer.Open() {
		t.Fatal("second esc did not close the drawer")
	}
}

func TestAttachmentMarkdownTOCAtNarrowWidth(t *testing.T) {
	m, _ := attachmentModel(t, 80, 24)
	m = prepareAttachmentPreview(t, m)
	if m.drawer.TOCVisible() {
		t.Fatal("narrow reader kept a ToC rail")
	}

	m, _ = send(t, m, keyPress('t'))
	if !m.drawer.TOCMode() {
		t.Fatal("t did not open the full-width ToC")
	}
	frame := ansi.Strip(m.View().Content)
	for _, want := range []string{"TOC 1/5", "Authorization code", "PKCE", "Operations"} {
		if !strings.Contains(frame, want) {
			t.Fatalf("ToC is missing %q:\n%s", want, frame)
		}
	}
	if line, _ := m.footerLayout(); !strings.Contains(line, "enter read") {
		t.Fatalf("ToC footer = %q", line)
	}

	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	if m.drawer.TOCMode() {
		t.Fatal("enter did not return to the section body")
	}
	frame = ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "MARKDOWN 2/5") || !strings.Contains(frame, "The client redirects with a challenge.") {
		t.Fatalf("ToC selection did not open the section:\n%s", frame)
	}
}

func TestAttachmentMarkdownSectionJump(t *testing.T) {
	m, _ := attachmentModel(t, 60, 12)
	m = prepareAttachmentPreview(t, m)
	m, _ = send(t, m, keyPress('G'))
	frame := ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "MARKDOWN 5/5") || !strings.Contains(frame, "# Operations") {
		t.Fatalf("G did not jump to the last section:\n%s", frame)
	}
	if strings.Contains(frame, "# OAuth discovery") {
		t.Fatalf("last section still shows the document head:\n%s", frame)
	}
}

func TestAttachmentTextReader(t *testing.T) {
	m, _ := textReaderModel(t)
	m = leader(t, m, 'f', 't')
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, keyPress('j'))
	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("text preview returned no command")
	}
	m, _ = send(t, m, runCmd(t, cmd))

	frame := ansi.Strip(m.View().Content)
	for _, want := range []string{"ATT-3  notes.txt", "TEXT 4L", "    1 alpha", "    2     indented code", "    4 final line", "PARTIAL"} {
		if !strings.Contains(frame, want) {
			t.Fatalf("text reader is missing %q:\n%s", want, frame)
		}
	}
	if !strings.Contains(frame, "preview truncated at") {
		t.Fatalf("text reader did not explain the partial window:\n%s", frame)
	}
}

func TestAttachmentTextGolden(t *testing.T) {
	m, _ := textReaderModel(t)
	m = leader(t, m, 'f', 't')
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, keyPress('j'))
	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("text preview returned no command")
	}
	m, _ = send(t, m, runCmd(t, cmd))

	got := m.View().Content
	path := filepath.Join("testdata", "attachment_text_80x24.golden")
	if *updateGolden {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if got != string(want) {
		t.Fatalf("frame mismatch\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
	for i, line := range strings.Split(got, "\n") {
		if width := lipgloss.Width(line); width != 80 {
			t.Fatalf("line %d is %d cells wide, want 80: %q", i, width, line)
		}
	}
}

func TestAttachmentSystemOpen(t *testing.T) {
	m, loader := attachmentModel(t, 80, 24)
	m = prepareAttachmentImage(t, m)
	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("non-text enter returned no command")
	}
	m, _ = send(t, m, runCmd(t, cmd))
	if len(loader.opened) != 1 || loader.opened[0] != 2 {
		t.Fatalf("opened = %v, want ATT-2", loader.opened)
	}
	if m.drawer.Previewing() {
		t.Fatal("non-text enter opened a reader")
	}

	// o is the explicit system action and works from the list too.
	other, otherLoader := attachmentModel(t, 80, 24)
	other = prepareAttachments(t, other)
	other, cmd = send(t, other, keyPress('o'))
	if cmd == nil {
		t.Fatal("o returned no command")
	}
	other, _ = send(t, other, runCmd(t, cmd))
	if len(otherLoader.opened) != 1 || otherLoader.opened[0] != 1 {
		t.Fatalf("opened = %v, want ATT-1 after o", otherLoader.opened)
	}
}

func TestAttachmentSystemOpenFailureStaysInDrawer(t *testing.T) {
	m, loader := attachmentModel(t, 80, 24)
	loader.openErr = errors.New("no desktop session")
	m = prepareAttachmentImage(t, m)
	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("open returned no command")
	}
	m, _ = send(t, m, runCmd(t, cmd))
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "! no desktop session") {
		t.Fatalf("drawer is missing the open failure:\n%s", frame)
	}
}

func TestAttachmentPreviewFailureStaysInReader(t *testing.T) {
	m, loader := attachmentModel(t, 80, 24)
	loader.previewErr = errors.New("read failed")
	m = prepareAttachments(t, m)
	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("preview returned no command")
	}
	m, _ = send(t, m, runCmd(t, cmd))
	if !m.drawer.Previewing() {
		t.Fatal("preview failure closed the reader")
	}
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "! read failed") {
		t.Fatalf("reader is missing the failure:\n%s", frame)
	}
}

// attachmentModel loads the fixture and its TSK-2 detail, matching the golden
// harness.
func attachmentModel(t *testing.T, width, height int) (Model, *fakeLoader) {
	t.Helper()
	m, loader := sizedLoaded(t, baseOptions(), width, height)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, detailMsg{taskID: core.TaskID(2), detail: fixtureDetail()[2]})
	return m, loader
}

// textReaderModel adds a plain-text attachment to the fixture task and a
// preview window that forces the partial label.
func textReaderModel(t *testing.T) (Model, *fakeLoader) {
	t.Helper()
	loader := newFakeLoader()
	item := attachment.Attachment{
		ID:        3,
		ProjectID: 1,
		TaskID:    ptrTaskID(2),
		Filename:  "notes.txt",
		Path:      "/home/dev/.config/dyad/attachments/proj_1/ef56-notes.txt",
		MediaType: "text/plain",
		Size:      4096,
		CreatedAt: baseTime,
	}
	content := "alpha\n    indented code\n\nfinal line\n"
	loader.attachments = append(loader.attachments, item)
	loader.previews[item.ID] = attachment.Preview{
		Attachment: item,
		Data:       []byte(content),
		Size:       item.Size,
		Truncated:  true,
	}
	detail := fixtureDetail()[2]
	detail.Attachments = append(detail.Attachments, item)
	loader.details[2] = detail

	backend := Backend{Loader: loader, Editor: loader, Catalog: loader, Opener: loader}
	m := docketModel(New(context.Background(), backend, baseOptions()))
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m, _ = send(t, m, loadedMsgFor(t, loader))
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, detailMsg{taskID: core.TaskID(2), detail: detail})
	return m, loader
}

// imageReaderModel loads a Kitty-capable model with an image preview for
// ATT-2 and opens the attachment drawer on it.
func imageReaderModel(t *testing.T, width, height int) (Model, *fakeLoader) {
	t.Helper()
	loader := newFakeLoader()
	item := fixtureAttachments()[1]
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewNRGBA(image.Rect(0, 0, 640, 480))); err != nil {
		t.Fatalf("encode fixture png: %v", err)
	}
	loader.imagePreviews = map[core.AttachmentID]attachment.ImagePreview{
		item.ID: {
			Attachment: item,
			PNG:        pngData.Bytes(),
			Width:      640,
			Height:     480,
			Size:       item.Size,
		},
	}
	backend := Backend{Loader: loader, Editor: loader, Catalog: loader, Opener: loader}
	options := baseOptions()
	options.Images = termimage.Support{Kitty: true}
	m := docketModel(New(context.Background(), backend, options))
	m, _ = send(t, m, tea.WindowSizeMsg{Width: width, Height: height})
	m, _ = send(t, m, loadedMsgFor(t, loader))
	m, _ = send(t, m, tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, detailMsg{taskID: core.TaskID(2), detail: fixtureDetail()[2]})
	m = leader(t, m, 'f', 't')
	m, _ = send(t, m, keyPress('j'))
	return m, loader
}

func TestAttachmentImageReader(t *testing.T) {
	m, loader := imageReaderModel(t, 80, 24)
	if !m.attachmentPreviews(fixtureAttachments()[1]) {
		t.Fatal("image attachment is not marked previewable")
	}
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "PREVIEW   enter \u00b7 image reader") {
		t.Fatalf("detail does not offer the image reader:\n%s", frame)
	}

	m, load := send(t, m, specialKey(tea.KeyEnter))
	if load == nil {
		t.Fatal("image enter returned no load command")
	}
	m, upload := send(t, m, runCmd(t, load))
	if upload == nil {
		t.Fatal("image load returned no upload command")
	}
	msg := runCmd(t, upload)
	raw, ok := msg.(tea.RawMsg)
	if !ok {
		t.Fatalf("upload message = %T, want tea.RawMsg", msg)
	}
	sequence := fmt.Sprint(raw.Msg)
	for _, want := range []string{"a=t,f=100,q=2,i=2", "a=p,U=1,i=2,p=1", "c=", "r="} {
		if !strings.Contains(sequence, want) {
			t.Fatalf("upload is missing %q:\n%q", want, sequence)
		}
	}

	if !m.drawer.ImageMode() || !m.drawer.Previewing() {
		t.Fatal("image reader did not open")
	}
	id, cols, rows, ok := m.drawer.ImagePlacement()
	if !ok || id != 2 || cols <= 0 || rows <= 0 {
		t.Fatalf("placement = (%d, %d, %d, %t)", id, cols, rows, ok)
	}

	content := m.View().Content
	if !strings.Contains(content, "ATT-2  dashboard.png") || !strings.Contains(content, "IMAGE 640x480") {
		t.Fatalf("reader chrome is missing the image identity:\n%s", ansi.Strip(content))
	}
	for _, want := range []string{"\U0010EEEE\u0305\u0305", "\x1b[38;2;0;0;2m", "PNG \u00b7 47 KiB"} {
		if !strings.Contains(content, want) {
			t.Fatalf("reader is missing %q:\n%s", want, ansi.Strip(content))
		}
	}
	for index, line := range strings.Split(content, "\n") {
		if width := lipgloss.Width(line); width != 80 {
			t.Fatalf("image frame line %d is %d cells wide, want 80", index, width)
		}
	}
	if line, _ := m.footerLayout(); !strings.Contains(line, "o system") ||
		!strings.Contains(line, "esc back") || strings.Contains(line, "j/k scroll") {
		t.Fatalf("image reader footer = %q", line)
	}
	if len(loader.opened) != 0 {
		t.Fatalf("opened = %v, want no system launch", loader.opened)
	}

	m, place := send(t, m, tea.WindowSizeMsg{Width: 60, Height: 12})
	if place == nil {
		t.Fatal("resize did not re-place the image")
	}
	if got := fmt.Sprint(runCmd(t, place).(tea.RawMsg).Msg); !strings.Contains(got, "a=p,U=1,i=2,p=1") {
		t.Fatalf("resize placement = %q", got)
	}

	m, remove := send(t, m, specialKey(tea.KeyEscape))
	if m.drawer.Previewing() {
		t.Fatal("esc did not leave the image reader")
	}
	if remove == nil {
		t.Fatal("esc did not free the image")
	}
	if got := fmt.Sprint(runCmd(t, remove).(tea.RawMsg).Msg); !strings.Contains(got, "a=d,d=I,i=2") {
		t.Fatalf("image delete = %q", got)
	}
	if !m.drawer.Open() {
		t.Fatal("esc closed the drawer instead of returning to the list")
	}
}

func TestAttachmentImageReaderFailureStaysInReader(t *testing.T) {
	m, loader := imageReaderModel(t, 80, 24)
	loader.imageErr = errors.New("decode failed")
	m, load := send(t, m, specialKey(tea.KeyEnter))
	if load == nil {
		t.Fatal("image enter returned no load command")
	}
	m, upload := send(t, m, runCmd(t, load))
	if upload != nil {
		t.Fatal("failed image load emitted an upload")
	}
	if !m.drawer.Previewing() || !m.drawer.ImageMode() {
		t.Fatal("image failure closed the reader")
	}
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "! decode failed") {
		t.Fatalf("reader is missing the failure:\n%s", frame)
	}
	if line, _ := m.footerLayout(); !strings.Contains(line, "esc back") || !strings.Contains(line, "o system") {
		t.Fatalf("failed image footer = %q", line)
	}
}

func TestAttachmentImageNeedsAddressableProfile(t *testing.T) {
	m, loader := imageReaderModel(t, 80, 24)
	m, _ = send(t, m, tea.ColorProfileMsg{Profile: colorprofile.ASCII})
	if m.imagesAvailable() {
		t.Fatal("ASCII profile reported image capability")
	}
	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("fallback enter returned no command")
	}
	m, _ = send(t, m, runCmd(t, cmd))
	if m.drawer.Previewing() {
		t.Fatal("ASCII profile opened the image reader")
	}
	if len(loader.opened) != 1 || loader.opened[0] != 2 {
		t.Fatalf("opened = %v, want ATT-2", loader.opened)
	}
}
