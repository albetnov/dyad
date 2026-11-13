package glance

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/albetnov/dyad/internal/tui/render"
	"github.com/albetnov/dyad/internal/tui/theme"
)

// field is a compact text owner for the profile modals. It keeps its own rune
// cursor and soft wrapping so Update stays pure and the card needs no blink
// commands.
type field struct {
	value     string
	cursor    int
	multiline bool
}

func newField(value string, multiline bool) field {
	return field{value: value, cursor: len([]rune(value)), multiline: multiline}
}

// Value returns the current text.
func (f *field) Value() string {
	return f.value
}

// SetValue replaces the text and puts the caret at its end.
func (f *field) SetValue(value string) {
	f.value = value
	f.cursor = len([]rune(value))
}

// HandleKey applies one key to the field. It reports whether the field consumed
// it; Enter falls through for single-line fields, and Up/Down fall through for
// single-line fields.
func (f *field) HandleKey(msg tea.KeyPressMsg, width int) bool {
	runes := []rune(f.value)
	switch msg.Code {
	case tea.KeyLeft:
		f.cursor = max(0, f.cursor-1)
		return true
	case tea.KeyRight:
		f.cursor = min(len(runes), f.cursor+1)
		return true
	case tea.KeyHome:
		if f.multiline {
			wrapped := wrapField(f.value, width)
			row, _ := caretLine(wrapped, f.cursor)
			f.cursor = wrapped.starts[row]
			return true
		}
		f.cursor = 0
		return true
	case tea.KeyEnd:
		if f.multiline {
			wrapped := wrapField(f.value, width)
			row, _ := caretLine(wrapped, f.cursor)
			f.cursor = wrapped.ends[row]
			return true
		}
		f.cursor = len(runes)
		return true
	case tea.KeyUp:
		if !f.multiline {
			return false
		}
		f.moveLine(-1, width)
		return true
	case tea.KeyDown:
		if !f.multiline {
			return false
		}
		f.moveLine(1, width)
		return true
	case tea.KeyEnter:
		if !f.multiline {
			return false
		}
		f.insert("\n")
		return true
	case tea.KeyBackspace:
		if f.cursor > 0 {
			f.value = string(runes[:f.cursor-1]) + string(runes[f.cursor:])
			f.cursor--
		}
		return true
	case tea.KeyDelete:
		if f.cursor < len(runes) {
			f.value = string(runes[:f.cursor]) + string(runes[f.cursor+1:])
		}
		return true
	}
	if msg.Text == "" || msg.Mod&(tea.ModCtrl|tea.ModAlt) != 0 {
		return false
	}
	f.insert(msg.Text)
	return true
}

func (f *field) insert(text string) {
	if f.multiline {
		text = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\t", "    ").Replace(text)
	} else {
		text = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "\t", " ").Replace(text)
	}
	if text == "" {
		return
	}
	runes := []rune(f.value)
	at := clamp(f.cursor, 0, len(runes))
	inserted := []rune(text)
	next := make([]rune, 0, len(runes)+len(inserted))
	next = append(next, runes[:at]...)
	next = append(next, inserted...)
	next = append(next, runes[at:]...)
	f.value = string(next)
	f.cursor = at + len(inserted)
}

func (f *field) moveLine(delta, width int) {
	wrapped := wrapField(f.value, width)
	row, col := caretLine(wrapped, f.cursor)
	target := clamp(row+delta, 0, len(wrapped.lines)-1)
	limit := wrapped.ends[target] - wrapped.starts[target]
	f.cursor = wrapped.starts[target] + min(col, limit)
}

// View renders the visible lines for the field at width and height. The caret
// is a reversed cell; the window follows it.
func (f *field) View(width, height int, focused bool, styles theme.Styles) []string {
	width = max(1, width)
	height = max(1, height)
	base := lipgloss.NewStyle()

	if !f.multiline {
		return []string{render.Spans(width, base,
			render.InputSpans(styles, f.value, f.cursor, width, focused)...)}
	}

	wrapped := wrapField(f.value, width)
	row, col := caretLine(wrapped, f.cursor)
	start := clamp(row-height+1, 0, max(0, len(wrapped.lines)-height))

	lines := make([]string, 0, height)
	for index := start; index < len(wrapped.lines) && len(lines) < height; index++ {
		text := wrapped.lines[index]
		if index != row || !focused {
			lines = append(lines, render.Spans(width, base, render.Span{Text: text}))
			continue
		}
		runes := []rune(text)
		col = clamp(col, 0, len(runes))
		before := string(runes[:col])
		after := string(runes[col:])
		lines = append(lines, render.Spans(width, base,
			render.Span{Text: before},
			render.Span{Text: " ", Style: styles.Caret.Underline(false)},
			render.Span{Text: after},
		))
	}
	for len(lines) < height {
		lines = append(lines, render.Spans(width, base))
	}
	return lines
}

// wrappedField is a value broken into the lines the field actually shows.
type wrappedField struct {
	lines  []string
	starts []int
	ends   []int
}

// wrapField soft-wraps the value at width cells and keeps the rune offsets of
// every visual line, so the caret and vertical movement agree with the render.
func wrapField(value string, width int) wrappedField {
	width = max(1, width)
	runes := []rune(value)
	wrapped := wrappedField{}
	appendParagraph := func(start, end int) {
		lineStart, i, col, lastSpace := start, start, 0, -1
		for i < end {
			r := runes[i]
			rw := lipgloss.Width(string(r))
			if col+rw > width && i > lineStart {
				breakAt := i
				if lastSpace >= lineStart {
					breakAt = lastSpace + 1
				}
				wrapped.lines = append(wrapped.lines, string(runes[lineStart:breakAt]))
				wrapped.starts = append(wrapped.starts, lineStart)
				wrapped.ends = append(wrapped.ends, breakAt)
				lineStart, i, col, lastSpace = breakAt, breakAt, 0, -1
				continue
			}
			if col+rw > width && i == lineStart {
				col += rw
				i++
				continue
			}
			col += rw
			if r == ' ' {
				lastSpace = i
			}
			i++
		}
		wrapped.lines = append(wrapped.lines, string(runes[lineStart:end]))
		wrapped.starts = append(wrapped.starts, lineStart)
		wrapped.ends = append(wrapped.ends, end)
	}

	start := 0
	for i, r := range runes {
		if r == '\n' {
			appendParagraph(start, i)
			start = i + 1
		}
	}
	appendParagraph(start, len(runes))
	return wrapped
}

// caretLine reports the wrapped line holding the cursor and its column.
func caretLine(wrapped wrappedField, cursor int) (row, col int) {
	for i := range wrapped.starts {
		if cursor <= wrapped.ends[i] {
			return i, cursor - wrapped.starts[i]
		}
	}
	last := len(wrapped.starts) - 1
	return last, cursor - wrapped.starts[last]
}
