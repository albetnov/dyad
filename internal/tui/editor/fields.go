package editor

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
)

// inputField is one form field with a rune cursor. A multiline field keeps the
// newlines the user types; a single-line field folds them into spaces. The
// cursor and the wrapping stay in this component so Update stays pure and the
// form needs no cursor blink commands.
type inputField struct {
	label     string
	value     string
	cursor    int
	multiline bool
	checklist bool
}

// handleKey applies one key to the field. width is the field's visible cell
// width; a multiline field needs it to move between wrapped lines.
func (f *inputField) handleKey(msg tea.KeyPressMsg, width int) {
	runes := []rune(f.value)
	switch msg.Code {
	case tea.KeyLeft:
		f.cursor = max(0, f.cursor-1)
		return
	case tea.KeyRight:
		f.cursor = min(len(runes), f.cursor+1)
		return
	case tea.KeyUp:
		if f.multiline {
			f.moveLine(-1, width)
		}
		return
	case tea.KeyDown:
		if f.multiline {
			f.moveLine(1, width)
		}
		return
	case tea.KeyHome:
		if f.multiline {
			f.cursor = f.lineStart(width)
			return
		}
		f.cursor = 0
		return
	case tea.KeyEnd:
		if f.multiline {
			f.cursor = f.lineEnd(width)
			return
		}
		f.cursor = len(runes)
		return
	case tea.KeyEnter:
		if f.multiline {
			if f.checklist {
				f.newChecklistLine(width)
			} else {
				f.insert("\n")
			}
		}
		return
	case tea.KeyBackspace:
		if f.checklist && f.removeEmptyChecklistLine() {
			return
		}
		if f.cursor > 0 {
			f.value = string(runes[:f.cursor-1]) + string(runes[f.cursor:])
			f.cursor--
		}
		return
	case tea.KeyDelete:
		if f.cursor < len(runes) {
			f.value = string(runes[:f.cursor]) + string(runes[f.cursor+1:])
		}
		return
	case tea.KeySpace:
		f.insert(" ")
		return
	}
	if msg.Text == "" || msg.Mod&(tea.ModCtrl|tea.ModAlt) != 0 {
		return
	}
	f.insert(msg.Text)
}

func (f *inputField) insert(text string) {
	if !f.multiline {
		text = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(text)
	} else {
		text = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\t", "    ").Replace(text)
	}
	if text == "" {
		return
	}
	if f.checklist && strings.TrimSpace(f.value) == "" &&
		len([]rune(text)) == 1 && !strings.ContainsAny(text, "\r\n[") {
		f.value = "[ ] "
		f.cursor = len([]rune(f.value))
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

// newChecklistLine starts the next criterion as an unchecked checkbox. The
// cursor is already at the caret, so the prefix lands on the new line.
func (f *inputField) newChecklistLine(width int) {
	if strings.TrimSpace(f.value) == "" {
		f.insert("[ ] ")
		return
	}
	f.insert("\n[ ] ")
}

// removeEmptyChecklistLine deletes a lone checkbox and the newline that starts
// it, so Backspace on an empty item joins the previous line. It reports whether
// it consumed the key.
func (f *inputField) removeEmptyChecklistLine() bool {
	start, end := f.logicalLine()
	if f.cursor != end {
		return false
	}
	switch string([]rune(f.value)[start:end]) {
	case "[ ] ", "[ ]", "[x] ", "[x]":
	default:
		return false
	}

	runes := []rune(f.value)
	if start > 0 && runes[start-1] == '\n' {
		f.value = string(runes[:start-1]) + string(runes[end:])
		f.cursor = start - 1
		return true
	}
	f.value = string(runes[:start]) + string(runes[end:])
	f.cursor = start
	return true
}

// toggleCheck flips the checkbox on the caret's line. A line without a mark
// gains a checked box, so plain text can become an item without retyping.
func (f *inputField) toggleCheck() {
	start, end := f.logicalLine()
	runes := []rune(f.value)
	line := string(runes[start:end])

	switch {
	case strings.HasPrefix(line, "[x]"), strings.HasPrefix(line, "[X]"):
		runes[start+1] = ' '
	case strings.HasPrefix(line, "[ ]"):
		runes[start+1] = 'x'
	default:
		prefix := []rune("[x] ")
		next := make([]rune, 0, len(runes)+len(prefix))
		next = append(next, runes[:start]...)
		next = append(next, prefix...)
		next = append(next, runes[start:]...)
		runes = next
		f.cursor += len(prefix)
	}

	f.value = string(runes)
	f.cursor = clamp(f.cursor, 0, len(runes))
}

// logicalLine returns the rune range of the caret's line, ignoring soft wraps.
func (f *inputField) logicalLine() (start, end int) {
	runes := []rune(f.value)
	at := clamp(f.cursor, 0, len(runes))
	start = at
	for start > 0 && runes[start-1] != '\n' {
		start--
	}
	end = at
	for end < len(runes) && runes[end] != '\n' {
		end++
	}
	return start, end
}

// moveLine moves the cursor one wrapped line up or down, keeping the column.
func (f *inputField) moveLine(delta, width int) {
	wrapped := wrapField(f.value, width)
	row, col := caretLine(wrapped, f.cursor)
	target := clamp(row+delta, 0, len(wrapped.lines)-1)
	limit := wrapped.ends[target] - wrapped.starts[target]
	f.cursor = wrapped.starts[target] + min(col, limit)
}

// lineStart is the start of the cursor's wrapped line.
func (f *inputField) lineStart(width int) int {
	wrapped := wrapField(f.value, width)
	row, _ := caretLine(wrapped, f.cursor)
	return wrapped.starts[row]
}

// lineEnd is the end of the cursor's wrapped line.
func (f *inputField) lineEnd(width int) int {
	wrapped := wrapField(f.value, width)
	row, _ := caretLine(wrapped, f.cursor)
	return wrapped.ends[row]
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
				// Keep a rune wider than the field intact on its own line.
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

// taskFormFields fills the shared task form from a task. A zero task yields the
// empty create form. Criteria and description are textareas; the rest are
// single-line values or selects.
func taskFormFields(t task.Task) []inputField {
	parent := ""
	if t.ParentID != nil {
		parent = t.ParentID.String()
	}
	fields := []inputField{
		{label: "TITLE", value: t.Title},
		{label: "PARENT", value: parent},
		{label: "SCOPES", value: formatScopes(t.PathScopes)},
		{label: "CRITERIA", value: formatCriteria(t.AcceptanceCriteria), multiline: true, checklist: true},
		{label: "DESC", value: t.Description, multiline: true},
	}
	for i := range fields {
		fields[i].cursor = len([]rune(fields[i].value))
	}
	return fields
}

func parseParentField(value string) (*core.TaskID, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parent, err := core.ParseTaskID(value)
	if err != nil {
		return nil, err
	}
	return &parent, nil
}

func splitScopes(value string) []string {
	parts := strings.Split(value, ",")
	scopes := make([]string, 0, len(parts))
	for _, part := range parts {
		if scope := strings.TrimSpace(part); scope != "" {
			scopes = append(scopes, scope)
		}
	}
	return scopes
}

func formatScopes(scopes []string) string {
	return strings.Join(scopes, ", ")
}

// parseCriteria reads one criterion per line: "[x] done thing" or
// "[ ] pending thing". Semicolons are accepted too, so a pasted one-line list
// keeps working.
func parseCriteria(value string) []task.AcceptanceCriterion {
	parts := strings.FieldsFunc(value, func(r rune) bool { return r == '\n' || r == ';' })
	criteria := make([]task.AcceptanceCriterion, 0, len(parts))
	for _, part := range parts {
		text := strings.TrimSpace(part)
		if text == "" {
			continue
		}
		satisfied := false
		switch {
		case strings.HasPrefix(strings.ToLower(text), "[x]"):
			satisfied = true
			text = strings.TrimSpace(text[3:])
		case strings.HasPrefix(text, "[ ]"):
			text = strings.TrimSpace(text[3:])
		}
		if text == "" {
			continue
		}
		criteria = append(criteria, task.AcceptanceCriterion{Text: text, Satisfied: satisfied})
	}
	return criteria
}

func formatCriteria(criteria []task.AcceptanceCriterion) string {
	parts := make([]string, 0, len(criteria))
	for _, criterion := range criteria {
		mark := "[ ]"
		if criterion.Satisfied {
			mark = "[x]"
		}
		parts = append(parts, mark+" "+criterion.Text)
	}
	return strings.Join(parts, "\n")
}
