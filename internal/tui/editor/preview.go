package editor

import (
	"fmt"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/albetnov/dyad/internal/tui/render"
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

	lines, err := render.Markdown(value, m.width, m.styles.Markdown)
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
