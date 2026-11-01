package editor

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/glamour/v2"
	glamouransi "charm.land/glamour/v2/ansi"
	"github.com/charmbracelet/x/ansi"
)

// previewCache keeps the rendered description until the source, the card
// width, or the stylesheet changes, so View never pays for a re-render.
type previewCache struct {
	value string
	width int
	lines []string
	ready bool
}

// Previewing reports whether the description preview has taken over the modal.
func (m *Model) Previewing() bool {
	return m.Modal() && m.preview
}

// DescriptionFocused reports whether the caret is in the description field.
func (m *Model) DescriptionFocused() bool {
	return m.Modal() && !m.preview && m.focus == DescriptionField
}

// togglePreview swaps the form and the rendered description. The draft and its
// caret are untouched, so Ctrl+P returns to the same editing position.
func (m *Model) togglePreview() {
	if !m.Modal() {
		return
	}
	m.preview = !m.preview
	m.previewScroll = 0
	if !m.preview {
		m.syncScroll()
	}
}

// previewKey drives the read-only preview: Ctrl+P returns to the form, Ctrl+S
// saves, Esc cancels, and the navigation keys scroll the rendered document.
func (m *Model) previewKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case msg.Code == 'p' && msg.Mod.Contains(tea.ModCtrl):
		m.togglePreview()
		return nil
	case msg.Code == 's' && msg.Mod.Contains(tea.ModCtrl):
		return m.submit()
	case msg.Code == tea.KeyEscape:
		m.Close()
		return nil
	case key.Matches(msg, m.keys.Up):
		m.scrollPreview(-1)
	case key.Matches(msg, m.keys.Down):
		m.scrollPreview(1)
	case key.Matches(msg, m.keys.PageUp):
		m.scrollPreview(-max(1, m.height-2))
	case key.Matches(msg, m.keys.PageDown):
		m.scrollPreview(max(1, m.height-2))
	case key.Matches(msg, m.keys.Top):
		m.previewScroll = 0
	case key.Matches(msg, m.keys.Bottom):
		m.previewScroll = m.previewMaxScroll()
	}
	return nil
}

// previewView returns the visible window of the rendered description, padded to
// the card's text height.
func (m *Model) previewView() []string {
	lines := m.previewSourceLines()
	height := max(1, m.height)
	start := clamp(m.previewScroll, 0, max(0, len(lines)-height))
	out := make([]string, 0, height)
	for i := range height {
		if index := start + i; index < len(lines) {
			out = append(out, lines[index])
		} else {
			out = append(out, "")
		}
	}
	return out
}

// previewSourceLines renders the description Markdown or returns the cached
// lines. An empty draft keeps an explicit empty state instead of a blank card.
func (m *Model) previewSourceLines() []string {
	value := m.descriptionValue()
	if m.previewCache.ready && m.previewCache.value == value && m.previewCache.width == m.width {
		return m.previewCache.lines
	}

	lines, err := renderMarkdown(value, m.width, m.styles.Markdown)
	switch {
	case err != nil:
		lines = []string{m.styles.Held.Render("! " + err.Error())}
	case len(lines) == 0:
		lines = []string{m.styles.Muted.Render("nothing to preview yet")}
	}
	m.previewCache = previewCache{value: value, width: m.width, lines: lines, ready: true}
	return lines
}

// previewMaxScroll is the last scroll position that still fills the card.
func (m *Model) previewMaxScroll() int {
	return max(0, len(m.previewSourceLines())-max(1, m.height))
}

func (m *Model) scrollPreview(delta int) {
	m.previewScroll = clamp(m.previewScroll+delta, 0, m.previewMaxScroll())
}

// previewRight is the card edge label: the rendered state and, when the
// document scrolls, the current row.
func (m *Model) previewRight() string {
	total := len(m.previewSourceLines())
	if total <= m.height {
		return "MARKDOWN"
	}
	start := clamp(m.previewScroll, 0, max(0, total-m.height))
	return fmt.Sprintf("MARKDOWN %d/%d", start+1, total)
}

// descriptionValue is the raw Markdown draft.
func (m *Model) descriptionValue() string {
	if DescriptionField >= len(m.fields) {
		return ""
	}
	return m.fields[DescriptionField].value
}

// renderMarkdown turns the description into width-bounded terminal lines.
// Leading and trailing blank rows are dropped; internal blank lines stay so
// paragraphs keep their shape.
func renderMarkdown(text string, width int, style glamouransi.StyleConfig) ([]string, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	renderer, err := glamour.NewTermRenderer(
		glamour.WithStyles(style),
		glamour.WithWordWrap(max(1, width)),
	)
	if err != nil {
		return nil, err
	}
	rendered, err := renderer.Render(text)
	if err != nil {
		return nil, err
	}

	raw := strings.Split(strings.ReplaceAll(rendered, "\r\n", "\n"), "\n")
	lines := make([]string, 0, len(raw))
	for _, line := range raw {
		lines = append(lines, ansi.Truncate(line, max(1, width), "..."))
	}
	for len(lines) > 0 && blankLine(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && blankLine(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	return lines, nil
}

func blankLine(line string) bool {
	return strings.TrimSpace(ansi.Strip(line)) == ""
}
